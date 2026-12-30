package engine

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dlclark/regexp2"
	"github.com/metacubex/mihomo/config"
	"go.yaml.in/yaml/v3"
)

// Input identifiers and recipes stay on this device. Only the independently
// usable snapshot travels in backup / sync, where IDs can be remapped.
type mixInput struct {
	ID       string `json:"id"`
	Slot     int    `json:"slot"`
	Revision uint64 `json:"revision"`
}
type mixGroup struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
	Members []string `json:"members"`
}
type mixPlan struct {
	Dedup   bool       `json:"dedup,omitempty"`
	Name    string     `json:"name"`
	Inputs  []mixInput `json:"inputs"`
	Groups  []mixGroup `json:"groups"`
	Default string     `json:"default"`
}
type mixTicket struct {
	id, token string
	plan      mixPlan
	serial    uint64
	until     time.Time
}

var errMix = errors.New("请检查组合来源、组名和成员，至少保留一个可用成员")
var errMixChain = errors.New("备用来源依赖其他策略或链式代理，请将它设为主来源或先拆分配置")
var errMixSize = errors.New("组合超过 2 MiB 或节点过多，请减少来源和手选节点")

func (c catalog) staleMix(plan *mixPlan) bool {
	if plan == nil {
		return false
	}
	for _, s := range plan.Inputs {
		i := c.index(s.ID)
		if i < 0 || c.Entries[i].Revision != s.Revision {
			return true
		}
	}
	return false
}
func (c *catalog) setMix(id string, plan *mixPlan) {
	c.Mixes = maps.Clone(c.Mixes)
	if plan == nil {
		delete(c.Mixes, id)
		return
	}
	if c.Mixes == nil {
		c.Mixes = make(map[string]*mixPlan)
	}
	c.Mixes[id] = plan
}
func mixRemote(node map[string]any) bool {
	switch strings.ToLower(fmt.Sprint(node["type"])) {
	case "direct", "reject", "reject-drop", "dns", "pass", "compatible", "relay", "bypass":
		return false
	}
	return true
}
func mixName(s string) bool {
	return strings.TrimSpace(s) == s && s != "" && utf8.RuneCountInString(s) <= 60 && !strings.ContainsAny(s, ",\r\n") && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (e *Engine) mixSource(id string) (Profile, *config.RawConfig, error) {
	idx := e.profiles.index(id)
	if idx < 0 || id == "" || e.profiles.Mixes[id] != nil {
		return Profile{}, nil, errChangedCatalog
	}
	p := e.profiles.Entries[idx]
	p0 := p
	p0.Policy = localPolicy{}
	raw, err := p0.prepare(e.mobile)
	return p, raw, err
}
func (e *Engine) mixMembers(id string) (any, error) {
	p, raw, err := e.mixSource(id)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, n := range raw.Proxy {
		if name, ok := n["name"].(string); ok && mixRemote(n) {
			names = append(names, name)
		}
	}
	return map[string]any{"nodes": names, "providers": len(raw.ProxyProvider), "groups": slices.Sorted(maps.Keys(groupsByName(raw))), "revision": p.Revision}, nil
}

type mixPool struct{ nodes, providers []string }

// Resolve broad primary selectors against the primary source only. Otherwise
// include-all would silently route traffic over newly imported backups.
func freezePrimary(raw *config.RawConfig) error {
	names := slices.Sorted(maps.Keys(nodeIndex(raw)))
	for _, g := range raw.ProxyGroup {
		all := g["include-all"] == true
		if all || g["include-all-providers"] == true {
			g["use"] = slices.Sorted(maps.Keys(raw.ProxyProvider))
		}
		if all || g["include-all-proxies"] == true {
			rows := stringList(g["proxies"])
			filter, _ := g["filter"].(string)
			var regs []*regexp2.Regexp
			if filter != "" {
				for _, pattern := range strings.Split(filter, "`") {
					re, err := regexp2.Compile(pattern, regexp2.None)
					if err != nil {
						return errMix
					}
					re.MatchTimeout = 60 * time.Millisecond
					regs = append(regs, re)
				}
			}
			for _, name := range names {
				if len(regs) == 0 {
					rows = append(rows, name)
					continue
				}
				for _, re := range regs {
					ok, err := re.MatchString(name)
					if err != nil {
						return errMix
					}
					if ok {
						rows = append(rows, name)
						break
					}
				}
			}
			g["proxies"] = rows
		}
		for _, k := range []string{"include-all", "include-all-proxies", "include-all-providers"} {
			delete(g, k)
		}
	}
	return nil
}

func (e *Engine) compose(id string, plan mixPlan) (Profile, Profile, error) {
	var q, old Profile
	bad := func(err error) (Profile, Profile, error) { return Profile{}, Profile{}, err }
	if len(plan.Inputs) < 1 || len(plan.Inputs) > 8 || len(plan.Groups) < 1 || len(plan.Groups) > 16 || !mixName(plan.Name) {
		return bad(errMix)
	}
	if id != "" {
		idx := e.profiles.index(id)
		if idx < 0 || e.profiles.Mixes[id] == nil {
			return bad(errChangedCatalog)
		}
		old = e.profiles.Entries[idx]
		q = old
	}
	pools := map[string]mixPool{}
	// Keep primary references intact. A duplicate secondary member points
	// to the original endpoint, even when it was selected by source slot.
	endpoints := map[[32]byte]string{}
	aliases := map[string]string{}
	canonical := func(name string) string {
		if alias := aliases[name]; alias != "" {
			return alias
		}
		return name
	}
	slots := map[int]bool{}
	known := map[string]bool{}
	var base *config.RawConfig
	doc := map[string]any{}
	for i, s := range plan.Inputs {
		if s.Slot < 1 || s.Slot > 999 || slots[s.Slot] || (i == 0) != (s.Slot == 1) {
			return bad(errMix)
		}
		if _, ok := pools[s.ID]; ok {
			return bad(errMix)
		}
		slots[s.Slot] = true
		p, raw, err := e.mixSource(s.ID)
		if err != nil {
			return bad(err)
		}
		if s.Revision != p.Revision {
			return bad(errChangedCatalog)
		}
		pool := mixPool{}
		prefix := ""
		if i == 0 {
			if id == "" {
				old = p
				q = Profile{Port: p.Port, Mode: "rule", Policy: p.Policy}
				q.Policy.Sets = slices.Clone(q.Policy.Sets)
				for k := range q.Policy.Sets {
					q.Policy.Sets[k].Hours = 0
				}
			}
			if yaml.Unmarshal([]byte(p.YAML), &doc) != nil || doc == nil {
				return bad(errCoreConfig)
			}
			base = raw
			if len(plan.Inputs) > 1 {
				if err := freezePrimary(base); err != nil {
					return bad(err)
				}
			}
			if base.ProxyProvider == nil {
				base.ProxyProvider = map[string]map[string]any{}
			}
		} else {
			prefix = fmt.Sprintf("S%d · ", s.Slot)
		}
		for _, node := range raw.Proxy {
			if !mixRemote(node) {
				continue
			}
			name, ok := node["name"].(string)
			if !ok || name == "" || known[prefix+name] {
				return bad(errMix)
			}
			name = prefix + name
			if plan.Dedup {
				key, err := endpointFieldsKey(node)
				if err != nil {
					return bad(err)
				}
				if previous := endpoints[key]; previous != "" {
					aliases[name] = previous
				} else {
					endpoints[key] = name
				}
			}
			if i > 0 {
				if v, ok := node["dialer-proxy"]; ok && v != "" && v != "DIRECT" {
					return bad(errMixChain)
				}
				if aliases[name] == "" {
					node["name"] = name
					base.Proxy = append(base.Proxy, node)
				}
			}
			known[name] = true
			pool.nodes = append(pool.nodes, name)
		}
		for _, k := range slices.Sorted(maps.Keys(raw.ProxyProvider)) {
			key := prefix + k
			if i > 0 {
				src := raw.ProxyProvider[k]
				if base.ProxyProvider[key] != nil {
					return bad(errMix)
				}
				override, ok := src["override"].(map[string]any)
				if !ok && src["override"] != nil {
					return bad(errMix)
				}
				if override == nil {
					override = map[string]any{}
				}
				for _, link := range []any{src["proxy"], src["dialer-proxy"], override["dialer-proxy"]} {
					if link != nil && link != "" && link != "DIRECT" {
						return bad(errMixChain)
					}
				}
				prev, _ := override["additional-prefix"].(string)
				override["additional-prefix"] = key + " · " + prev
				src["override"] = override
				base.ProxyProvider[key] = src
			}
			pool.providers = append(pool.providers, key)
		}
		if len(known) > 8192 {
			return bad(errMixSize)
		}
		if i > 0 && len(pool.nodes)+len(pool.providers) == 0 {
			return bad(errMix)
		}
		pools[s.ID] = pool
	}

	named := map[string]bool{}
	used := map[string]bool{}
	owner := map[string]string{}
	for key, pool := range pools {
		for _, n := range pool.nodes {
			owner[n] = key
		}
	}
	for _, g := range plan.Groups {
		if !mixName(g.Name) || known[g.Name] || named[g.Name] || len(g.Sources) > 8 || len(g.Members) > 8192 {
			return bad(errMix)
		}
		named[g.Name] = true
		m := map[string]any{"name": g.Name, "type": g.Kind}
		switch g.Kind {
		case "select":
		case "url-test", "fallback", "load-balance":
			m["url"] = primaryURL("google")
			m["interval"] = 300
			m["lazy"] = true
			if g.Kind == "url-test" {
				m["tolerance"] = 50
			}
			if g.Kind == "load-balance" {
				m["strategy"] = "consistent-hashing"
			}
		default:
			return bad(errMix)
		}
		var nodes, providers []string
		seen := map[string]bool{}
		for _, key := range g.Sources {
			pool, ok := pools[key]
			if !ok || len(pool.nodes)+len(pool.providers) == 0 {
				return bad(errMix)
			}
			used[key] = true
			for _, n := range pool.nodes {
				n = canonical(n)
				if !seen[n] {
					nodes = append(nodes, n)
					seen[n] = true
				}
			}
			for _, k := range pool.providers {
				if !slices.Contains(providers, k) {
					providers = append(providers, k)
				}
			}
		}
		for _, name := range g.Members {
			if !known[name] {
				return bad(errors.New("手选节点已失效，请重新选择或移除缺失成员"))
			}
			used[owner[name]] = true
			name = canonical(name)
			if !seen[name] {
				nodes = append(nodes, name)
				seen[name] = true
			}
		}
		if len(nodes)+len(providers) == 0 {
			return bad(errMix)
		}
		if len(nodes) > 0 {
			m["proxies"] = nodes
		}
		if len(providers) > 0 {
			m["use"] = providers
		}
		index := slices.IndexFunc(base.ProxyGroup, func(x map[string]any) bool { return x["name"] == g.Name })
		if index < 0 {
			base.ProxyGroup = append(base.ProxyGroup, m)
		} else {
			base.ProxyGroup[index] = m
		}
	}
	for _, s := range plan.Inputs[1:] {
		if !used[s.ID] {
			return bad(errors.New("每个备用来源至少需要加入一个策略组"))
		}
	}
	if plan.Default != "" {
		if !named[plan.Default] {
			return bad(errMix)
		}
		end := "MATCH," + plan.Default
		replaced := false
		for i, line := range base.Rule {
			kind, _, _ := strings.Cut(line, ",")
			if strings.EqualFold(strings.TrimSpace(kind), "MATCH") || strings.EqualFold(strings.TrimSpace(kind), "FINAL") {
				base.Rule[i] = end
				replaced = true
				break
			}
		}
		if !replaced {
			base.Rule = append(base.Rule, end)
		}
	}
	doc["proxies"] = base.Proxy
	doc["proxy-groups"] = base.ProxyGroup
	if len(base.ProxyProvider) > 0 {
		doc["proxy-providers"] = base.ProxyProvider
	}
	doc["rules"] = base.Rule
	doc["mode"] = q.Mode
	b, err := yaml.Marshal(doc)
	if err != nil || len(b) > MaxProfile {
		return bad(errMixSize)
	}
	q.YAML = string(b)
	q.Name = plan.Name
	return old, q, nil
}

func (e *Engine) saveMix(q Profile, plan *mixPlan) (any, error) {
	c := e.profiles
	c.Entries = slices.Clone(c.Entries)
	active := q.ID != "" && q.ID == c.Current && e.active != nil
	if q.ID != "" {
		old := c.Entries[c.index(q.ID)]
		if old.YAML != q.YAML {
			raw, err := old.prepare(e.mobile)
			if err != nil {
				return nil, err
			}
			if err := c.remember(old, len(raw.Proxy)); err != nil {
				return nil, err
			}
		} else {
			active = false
		}
	}
	cfg, err := e.prepareChange(&q, active)
	if err != nil {
		return nil, err
	}
	q.Updated = time.Now().Unix()
	q.Revision++
	if q.ID == "" {
		q.ID = newID()
		c.revealFolder(q.Folder)
		c.Entries = append(c.Entries, q)
	} else {
		c.Entries[c.index(q.ID)] = q
	}
	c.setMix(q.ID, plan)
	if err = e.commit(c); err != nil {
		release(cfg)
		return nil, err
	}
	if active {
		e.apply(cfg, q)
	} else {
		release(cfg)
	}
	return e.state(c.active()), nil
}
func (e *Engine) mixRequest(r Request) (any, error) {
	switch r.Action {
	case "mixMembers":
		return e.mixMembers(r.ID)
	case "compareProfiles":
		return e.compareProfiles(r)
	case "mixPlan":
		if m := e.profiles.Mixes[r.ID]; m != nil {
			return m, nil
		}
	case "previewMix":
		e.mixPreview = nil
		p, q, err := e.compose(r.ID, r.Mix)
		if err != nil {
			return nil, err
		}
		diff, err := compareSources(p.YAML, q.YAML, false)
		if err != nil {
			return nil, err
		}
		diff.Impact = calculateImpact(p, q, e.mobile)
		cfg, err := e.prepareChange(&q, false)
		if err != nil {
			if diff.Impact != nil && diff.Impact.Orphans > 0 {
				diff.Blocked = true
				return diff, nil
			}
			return nil, err
		}
		release(cfg)
		diff.Token = newID()
		e.mixPreview = &mixTicket{r.ID, diff.Token, r.Mix, e.davSerial, time.Now().Add(5 * time.Minute)}
		return diff, nil
	case "applyMix":
		t := e.mixPreview
		if t == nil || !r.Enabled || t.token != r.Token || t.id != r.ID || t.serial != e.davSerial || !time.Now().Before(t.until) {
			return nil, errChangedCatalog
		}
		e.mixPreview = nil
		_, q, err := e.compose(r.ID, t.plan)
		if err != nil {
			return nil, err
		}
		if q.ID == "" && r.Folder != "" {
			if folderIndex(e.profiles.Folders, r.Folder) < 0 {
				return nil, errFolder
			}
			q.Folder = r.Folder
		}
		return e.saveMix(q, &t.plan)
	}
	return nil, errChangedCatalog
}
