package engine

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/metacubex/mihomo/config"
)

const versionLimit = 5

var errEmptyNodes = errors.New("订阅已移除所有节点和提供器，保留原配置")

// Only source content is versioned. URL, billing data, port, selections and
// local rules belong to the live profile. Neither edit nor export sees this map.
type savedVersion struct {
	Mix     *mixPlan `json:"mix,omitempty"`
	Key     string   `json:"key"`
	Updated int64    `json:"updated"`
	Nodes   int      `json:"nodes"`
	Data    []byte   `json:"data"`
}

func (c *catalog) forgetVersions(id string) {
	c.Versions = maps.Clone(c.Versions)
	delete(c.Versions, id)
}
func (c *catalog) remember(p Profile, nodes int) error {
	var b bytes.Buffer
	w, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	if _, err := io.WriteString(w, p.YAML); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	item := savedVersion{c.Mixes[p.ID], newID(), p.Updated, nodes, b.Bytes()}
	prev := c.Versions[p.ID]
	c.Versions = maps.Clone(c.Versions)
	if c.Versions == nil {
		c.Versions = make(map[string][]savedVersion)
	}
	c.Versions[p.ID] = append([]savedVersion{item}, prev[:min(len(prev), versionLimit-1)]...)
	return nil
}
func (v savedVersion) source() (string, error) {
	r, err := gzip.NewReader(bytes.NewReader(v.Data))
	if err == nil {
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, MaxProfile+1))
		if err == nil && len(b) > 0 && len(b) <= MaxProfile && utf8.Valid(b) {
			return string(b), nil
		}
	}
	return "", errors.New("历史版本损坏，未修改当前配置")
}

type versionInfo struct {
	Key     string `json:"key"`
	Updated int64  `json:"updated"`
	Nodes   int    `json:"nodes"`
}
type nodeDelta struct {
	Count int      `json:"count"`
	Names []string `json:"names,omitempty"`
}

func (d *nodeDelta) add(s string) {
	d.Count++
	if len(d.Names) < 12 && utf8.RuneCountInString(s) <= 80 {
		d.Names = append(d.Names, s)
	}
}

type versionPreview struct {
	Impact    *profileImpact `json:"impact,omitempty"`
	Blocked   bool           `json:"blocked,omitempty"`
	Token     string         `json:"token"`
	Added     nodeDelta      `json:"added"`
	Removed   nodeDelta      `json:"removed"`
	Changed   nodeDelta      `json:"changed"`
	Providers bool           `json:"providers"`
	Same      bool           `json:"same"`
	Before    int            `json:"before"`
	After     int            `json:"after"`
}
type pendingVersion struct {
	mix      *mixPlan
	token    string
	until    time.Time
	old      Profile
	data     subscription
	rollback bool
}

func nodeIndex(p *config.RawConfig) map[string]map[string]any {
	nodes := make(map[string]map[string]any, len(p.Proxy))
	for _, n := range p.Proxy {
		if name, ok := n["name"].(string); ok {
			nodes[name] = n
		}
	}
	return nodes
}
func hasRemote(raw *config.RawConfig) bool {
	if len(raw.ProxyProvider) > 0 {
		return true
	}
	for _, n := range raw.Proxy {
		kind, _ := n["type"].(string)
		switch strings.ToLower(kind) {
		case "", "direct", "reject", "reject-drop", "dns", "pass", "compatible":
			continue
		}
		return true
	}
	return false
}
func lostNodes(a, b *config.RawConfig) bool { return hasRemote(a) && !hasRemote(b) }

func compareSources(old, next string, rollback bool) (versionPreview, error) {
	a, err := config.UnmarshalRawConfig([]byte(old))
	if err != nil {
		return versionPreview{}, errCoreConfig
	}
	b, err := config.UnmarshalRawConfig([]byte(next))
	if err != nil {
		return versionPreview{}, errCoreConfig
	}
	if !rollback && lostNodes(a, b) {
		return versionPreview{}, errEmptyNodes
	}
	x, y := nodeIndex(a), nodeIndex(b)
	diff := versionPreview{Before: len(x), After: len(y), Same: old == next, Providers: len(a.ProxyProvider)+len(b.ProxyProvider) > 0}
	for _, name := range slices.Sorted(maps.Keys(x)) {
		if _, ok := y[name]; !ok {
			diff.Removed.add(name)
		} else if !reflect.DeepEqual(x[name], y[name]) {
			diff.Changed.add(name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(y)) {
		if _, ok := x[name]; !ok {
			diff.Added.add(name)
		}
	}
	return diff, nil
}
func (e *Engine) reviewVersion(p Profile, sub subscription, rollback bool) (versionPreview, error) {
	var problem error
	sub.YAML, problem = e.keepLocalNodes(p, sub.YAML)
	if problem != nil {
		return versionPreview{}, problem
	}
	candidate := p
	candidate.YAML = sub.YAML
	cfg, err := e.prepareChange(&candidate, false)
	if err != nil {
		impact := calculateImpact(p, candidate, e.mobile)
		if impact != nil && impact.Orphans > 0 {
			if d, problem := compareSources(p.YAML, sub.YAML, rollback); problem == nil {
				d.Blocked = true
				d.Impact = impact
				return d, nil
			}
		}
		return versionPreview{}, err
	}
	release(cfg)
	d, err := compareSources(p.YAML, sub.YAML, rollback)
	if err != nil {
		return d, err
	}
	d.Impact = calculateImpact(p, candidate, e.mobile)
	d.Token = newID()
	const ttl = 5 * time.Minute
	e.review = &pendingVersion{nil, d.Token, time.Now().Add(ttl), p, sub, rollback}
	if e.reviewTimer != nil {
		e.reviewTimer.Stop()
	}
	token := d.Token
	e.reviewTimer = time.AfterFunc(ttl, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.review != nil && e.review.token == token {
			e.review = nil
		}
	})
	return d, nil
}
func (e *Engine) versionRequest(r Request) (any, error) {
	idx := e.profiles.index(r.ID)
	if idx < 0 || r.ID == "" || (e.profiles.Entries[idx].URL == "" && e.profiles.Mixes[r.ID] == nil) {
		return nil, errChangedCatalog
	}
	p := e.profiles.Entries[idx]
	versions := e.profiles.Versions[p.ID]
	switch r.Action {
	case "versions":
		result := make([]versionInfo, 0, len(versions))
		for _, v := range versions {
			result = append(result, versionInfo{v.Key, v.Updated, v.Nodes})
		}
		return result, nil
	case "previewRollback":
		for _, v := range versions {
			if v.Key == r.Value {
				s, err := v.source()
				if err != nil {
					return nil, err
				}
				diff, err := e.reviewVersion(p, subscription{YAML: s, Usage: p.Usage}, true)
				if err == nil && !diff.Blocked {
					e.review.mix = v.Mix
				}
				return diff, err
			}
		}
	case "applyVersion":
		v := e.review
		if v == nil || v.token != r.Value || v.old.ID != p.ID || e.updates[p.ID].Fetching || !time.Now().Before(v.until) ||
			p.Revision != v.old.Revision || p.Updated != v.old.Updated || p.URL != v.old.URL || p.YAML != v.old.YAML || !reflect.DeepEqual(p.Usage, v.old.Usage) {
			return nil, errors.New("预览已过期或配置已变化，请重新预览")
		}
		e.review = nil
		e.reviewTimer.Stop()
		if e.profiles.Mixes[p.ID] != nil {
			if !v.rollback || v.mix == nil {
				return nil, errChangedCatalog
			}
			p.YAML = v.data.YAML
			p.Name = v.mix.Name
			return e.saveMix(p, v.mix)
		}
		result, err := e.changeProfile(Request{Action: "refresh", ID: p.ID, Value: v.data.YAML, Profile: Profile{Usage: v.data.Usage}, rollback: v.rollback})
		if err == nil {
			e.clearFailure(p.ID)
		}
		return result, err
	}
	return nil, errChangedCatalog
}

// Download outside the mutex, holding a cancellable lease only when the
// user explicitly requested the selected node. Never fall back to direct.
func (e *Engine) previewRefresh(r Request) (any, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	idx := e.profiles.index(r.ID)
	if idx < 0 || r.ID == "" || e.updates[r.ID].Fetching {
		return nil, errChangedCatalog
	}
	old := e.profiles.Entries[idx]
	if !validURL(old.URL) {
		return nil, errChangedCatalog
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	fetch := e.download
	var job *diagnosticRun
	if r.Enabled {
		node := e.selectedRemote(r)
		if node == nil || r.Target != e.profiles.Current || e.diagnostic != nil {
			return nil, errNodeChanged
		}
		job = &diagnosticRun{cancel, make(chan struct{})}
		e.diagnostic = job
		fetch = func(ctx context.Context, s string) (subscription, error) {
			tr := nodeTransport(ctx, node)
			defer tr.CloseIdleConnections()
			return downloadVia(ctx, s, tr)
		}
	}
	var sub subscription
	var err error
	e.mu.Unlock()
	func() {
		defer e.mu.Lock()
		if job != nil {
			defer close(job.done)
		}
		sub, err = readSubscription(ctx, old.URL, fetch)
	}()
	if job != nil {
		if e.diagnostic != job {
			return nil, errNodeChanged
		}
		e.diagnostic = nil
	}
	if err != nil {
		return nil, err
	}
	idx = e.profiles.index(old.ID)
	if idx < 0 {
		return nil, errChangedCatalog
	}
	p := e.profiles.Entries[idx]
	if p.URL != old.URL || p.Revision != old.Revision || p.YAML != old.YAML || p.Updated != old.Updated || e.updates[p.ID].Fetching || !reflect.DeepEqual(p.Usage, old.Usage) {
		return nil, errChangedCatalog
	}
	return e.reviewVersion(p, sub, false)
}
