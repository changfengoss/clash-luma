package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/mmdb"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

const maxGeoSize = 128 << 20
const geoIdleTimeout = 45 * time.Second

// The user chooses a route in Luma. Tray, recovery and late provider
// initialization must never let mihomo download silently via a direct route.
func init() { geodata.SetExternalDownloads(true) }

var (
	errGeoRestart        = errors.New("重新获取完整地区数据")
	errGeoChanged        = errors.New("配置已更新，请重新启动并选择下载方式")
	errGeoRoute          = errors.New("所选下载线路不可用，请重新选择")
	errGeoInvalid        = errors.New("地区数据文件校验失败，请更换线路重试")
	errGeoStorage        = errors.New("无法保存地区数据，请检查可用空间")
	errGeoConnectTimeout = errors.New("连接地区数据源超时，请更换线路后重试")
	errGeoStalled        = errors.New("连续 45 秒未收到地区数据，请重试或更换线路")
	errGeoInterrupted    = errors.New("地区数据传输中断，请重试或更换线路")
)

type geoFile struct {
	name, path, source string
	dat                bool
}

type geoPlan struct {
	Route     *geoSchedule     `json:"route,omitempty"`
	Assets    []geoAsset       `json:"assets,omitempty"`
	Job       *geoProgress     `json:"job,omitempty"`
	Policy    *geoSchedule     `json:"policy,omitempty"`
	Partial   map[string]int64 `json:"partial,omitempty"`
	ID        string           `json:"id"`
	Revision  uint64           `json:"revision"`
	Files     []string         `json:"files"`
	Nodes     []string         `json:"nodes"`
	Preferred string           `json:"preferred,omitempty"`
	Direct    bool             `json:"direct"`
}

type geoProgress struct {
	Automatic bool   `json:"automatic,omitempty"`
	Resumable bool   `json:"resumable,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
	ID        string `json:"id"`
	File      string `json:"file"`
	Index     int    `json:"index"`
	Count     int    `json:"count"`
	Received  int64  `json:"received"`
	Total     int64  `json:"total"`
	Phase     string `json:"phase"`
	Message   string `json:"message,omitempty"`
}

type geoJob struct {
	managed, automatic bool
	request            Request
	status             geoProgress // protected by Engine.mu, as are profile and route changes
	profile            string
	revision           uint64
	guard              bool
	live               bool // a desktop user can enable TUN after starting the local proxy
	cancel             context.CancelFunc
}

func (j *geoJob) current(c catalog) bool {
	return c.Current == j.profile && c.active().Revision == j.revision && c.Guard == j.guard
}

func (e *Engine) clearGeo() {
	if e.geoRetry != nil {
		e.geoRetry.Stop()
		e.geoRetry = nil
	}
	if e.geo != nil {
		e.geo.cancel()
		e.geo = nil
	}
}

func (e *Engine) finishGeo() error {
	if e.geo.busy() {
		return errors.New("请等待地区数据下载完成")
	}
	e.clearGeo()
	return nil
}

// Use the same loaders as mihomo, but inspect a staging file before publishing
// it. A pre-existing, truncated database must also offer the download choice.
func (f geoFile) valid(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxGeoSize {
		return false
	}
	if !f.dat {
		return mmdb.Verify(path)
	}
	loader, err := geodata.GetGeoDataLoader("memconservative")
	if err != nil {
		return false
	}
	if f.name == "GeoSite" {
		items, err := loader.LoadSiteByPath(filepath.Base(path), "CN")
		return err == nil && len(items) > 0
	}
	items, err := loader.LoadIPByPath(filepath.Base(path), "CN")
	return err == nil && len(items) > 0
}

func geoFiles(raw *config.RawConfig, b *config.Bootstrap) []geoFile {
	return slices.DeleteFunc(requiredGeoFiles(raw, b), func(f geoFile) bool { return f.valid(f.path) })
}

func requiredGeoFiles(raw *config.RawConfig, b *config.Bootstrap) []geoFile {
	var files []geoFile
	// Never take a download URL or local destination from a subscription or UI.
	u := config.DefaultRawConfig().GeoXUrl
	if b.Requirements.GeoIP {
		if raw.GeodataMode {
			files = append(files, geoFile{"GeoIP", C.Path.GeoIP(), u.GeoIp, true})
		} else {
			files = append(files, geoFile{"GeoIP", C.Path.MMDB(), u.Mmdb, false})
		}
	}
	if b.Requirements.GeoSite {
		files = append(files, geoFile{"GeoSite", C.Path.GeoSite(), u.GeoSite, true})
	}
	if b.Requirements.ASN {
		files = append(files, geoFile{"ASN", C.Path.ASN(), u.ASN, false})
	}
	return files
}

func geoNodes(b *config.Bootstrap) map[string]C.Proxy {
	nodes := make(map[string]C.Proxy)
	ambiguous := make(map[string]bool)
	add := func(n C.Proxy) {
		name := n.Name()
		if !eligible(n) || n.ProxyInfo().DialerProxy != "" || strings.TrimSpace(name) == "" || ambiguous[name] {
			return
		}
		if _, duplicate := nodes[name]; duplicate {
			delete(nodes, name)
			ambiguous[name] = true
			return
		}
		nodes[name] = n
	}
	for _, n := range b.Proxies {
		add(n)
	}
	for _, provider := range b.Providers {
		if provider.VehicleType() == P.Inline {
			for _, n := range provider.Proxies() {
				add(n)
			}
		}
	}
	return nodes
}

// Called under the engine lock. Network IO runs in the job, never on the
// native request worker. The chosen node is owned by this single preview.
func (e *Engine) geoRequest(r Request, p Profile) (any, error) {
	if r.Action == "geoStatus" || r.Action == "geoCancel" || r.Action == "geoPause" {
		j := e.geo
		if j == nil || r.ID != j.status.ID {
			return nil, errGeoChanged
		}
		if r.Action == "geoPause" && !j.managed {
			return nil, errGeoChanged
		}
		if r.Action == "geoPause" && j.busy() {
			j.cancel()
			j.status.Phase = "paused"
		}
		if r.Action == "geoCancel" {
			e.clearGeo()
			j.status.Phase = "cancelled"
		}
		if !j.current(e.profiles) {
			e.clearGeo()
			return nil, errGeoChanged
		}
		return j.status, nil
	}
	live := e.active != nil
	managed := r.Action == "geoList" || r.Action == "geoFetch" || r.Action == "geoPolicy"
	if e.geo.busy() && (r.Action == "geoFetch" || e.geo.managed && (r.Action == "geoPlan" || r.Action == "geoBegin")) {
		return nil, errGeoBusy
	}
	if p.ID != r.ID || !managed && live && (!r.ForTun || e.mobile || e.network == nil || e.device != nil) {
		return nil, errGeoChanged
	}
	if (r.Action == "geoBegin" || r.Action == "geoFetch" || r.Action == "geoPolicy") && (r.Revision == nil || *r.Revision != p.Revision) {
		return nil, errGeoChanged
	}
	// A fresh user-initiated start supersedes any abandoned WebView job.
	if r.Action == "geoPlan" {
		e.clearGeo()
	}
	if r.Action == "geoPolicy" && !r.Enabled {
		return e.updateGeoPolicy(p, r)
	}
	raw, err := p.prepare(e.mobile || r.ForTun || e.device != nil)
	if err != nil {
		return nil, err
	}
	if e.store {
		if err = prepareStore(raw); err != nil {
			return nil, err
		}
	}
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		return nil, errCoreConfig
	}
	if e.store {
		if err := checkStoreRoutes(raw, b.Proxies, p); err != nil {
			b.Release()
			return nil, err
		}
	}
	handedOff := false
	defer func() {
		if !handedOff {
			b.Release()
		}
	}()
	var files []geoFile
	if managed {
		files = allAssets(raw)
	} else {
		files = geoFiles(raw, b)
	}
	nodes := geoNodes(b)
	if r.Action == "geoPlan" || r.Action == "geoList" {
		plan := geoPlan{ID: p.ID, Revision: p.Revision, Direct: !e.directBlocked(), Files: []string{}, Nodes: []string{}}
		for _, f := range files {
			if managed {
				plan.Assets = append(plan.Assets, describeAsset(f, requiredGeoFiles(raw, b)))
			}
			plan.Files = append(plan.Files, f.name)
			if p := f.partial(); p.Size > 0 {
				if plan.Partial == nil {
					plan.Partial = make(map[string]int64)
				}
				plan.Partial[f.name] = p.Size
			}
		}
		if len(files) > 0 {
			for name := range nodes {
				plan.Nodes = append(plan.Nodes, name)
			}
			sort.Strings(plan.Nodes)
			for _, name := range p.Selected {
				if nodes[name] != nil && (plan.Preferred == "" || name < plan.Preferred) {
					plan.Preferred = name
				}
			}
		}
		if managed {
			if e.geo != nil && e.geo.managed {
				job := e.geo.status
				plan.Job = &job
				plan.Route = &geoSchedule{ID: p.ID, Group: e.geo.request.Group, Value: e.geo.request.Value}
			}
			if auto := e.profiles.GeoAuto[p.ID]; auto != nil && auto.ID == p.ID {
				plan.Policy = auto
			}
		}
		return plan, nil
	}
	var node C.Proxy
	switch r.Group {
	case "direct":
		if e.directBlocked() || r.Value != "" {
			return nil, errGeoRoute
		}
	case "node":
		node = nodes[r.Value]
		if node == nil {
			return nil, errGeoRoute
		}
	default:
		return nil, errGeoRoute
	}
	if r.Action == "geoPolicy" {
		return e.updateGeoPolicy(p, r)
	}
	if managed {
		if e.linkDown {
			return nil, errors.New("等待网络恢复")
		}
		if r.Asset == "due" && !r.scheduled {
			return nil, errGeoRoute
		}
		files, err = chooseAssets(files, requiredGeoFiles(raw, b), r.Asset, time.Now())
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return geoProgress{Phase: "done"}, nil
		}
	}
	e.clearGeo()
	ctx, cancel := context.WithCancel(context.Background())
	j := &geoJob{status: geoProgress{ID: newID(), Phase: "connecting", Count: len(files)}, profile: p.ID, revision: p.Revision, guard: e.profiles.Guard, live: live, cancel: cancel}
	j.managed, j.automatic = managed, r.Asset == "due" && managed
	j.status.Automatic = j.automatic
	if managed {
		j.request = Request{Action: r.Action, ID: p.ID, Revision: &j.revision, Group: r.Group, Value: r.Value, Asset: r.Asset, scheduled: r.scheduled}
	}
	e.geo = j
	handedOff = true
	go func() {
		defer func() {
			if recover() != nil {
				e.mu.Lock()
				j.status.Phase, j.status.Message = "failed", errGeoDownload.Error()
				e.mu.Unlock()
			}
		}()
		defer b.Release()
		defer cancel()
		e.runGeo(ctx, j, files, geoClient(ctx, node))
	}()
	return j.status, nil
}

func validGeoURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

func geoClient(ctx context.Context, node C.Proxy) *http.Client {
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true,
		DialContext: (&net.Dialer{Timeout: geoIdleTimeout}).DialContext}
	if node != nil {
		tr = nodeTransport(ctx, node)
	}
	return &http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !validGeoURL(r.URL) {
			return http.ErrUseLastResponse
		}
		r.Header.Del("Referer")
		return nil
	}}
}

// A selected-node failure never retries over the system's default network.
// Files that completed before cancellation or an error remain reusable.
func (e *Engine) runGeo(ctx context.Context, j *geoJob, files []geoFile, client *http.Client) {
	defer client.CloseIdleConnections()
	var err error
	for index, f := range files {
		e.mu.Lock()
		if !e.geoCurrent(ctx, j) {
			e.mu.Unlock()
			return
		}
		j.status = geoProgress{Automatic: j.automatic, ID: j.status.ID, File: f.name, Index: index + 1, Count: len(files), Phase: "connecting"}
		e.mu.Unlock()
		err = e.fetchGeo(ctx, j, client, f)
		// Make one bounded resume attempt on an interrupted stream. Keep
		// the original transport, including a user-selected node.
		if errors.Is(err, errGeoInterrupted) && f.partial().Size > 0 {
			e.mu.Lock()
			if !e.geoCurrent(ctx, j) {
				e.mu.Unlock()
				return
			}
			j.status.Phase = "retrying"
			e.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			err = e.fetchGeo(ctx, j, client, f)
		}
		if err != nil {
			break
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.geoCurrent(ctx, j) {
		return
	}
	if err != nil {
		j.status.Phase = "failed"
		j.status.Message = err.Error()
	} else {
		j.status.Phase = "done"
	}
}

func (e *Engine) geoCurrent(ctx context.Context, j *geoJob) bool {
	return ctx.Err() == nil && e.geo == j && (e.active != nil) == j.live && j.current(e.profiles)
}

type geoWriter struct {
	e    *Engine
	j    *geoJob
	ctx  context.Context
	idle *time.Timer
}

func (w geoWriter) Write(p []byte) (int, error) {
	// Only incoming bytes count as progress. Never revive an expired timer.
	if len(p) > 0 && !w.idle.Reset(geoIdleTimeout) {
		return 0, errGeoStalled
	}
	w.e.mu.Lock()
	defer w.e.mu.Unlock()
	if !w.e.geoCurrent(w.ctx, w.j) {
		return 0, context.Canceled
	}
	w.j.status.Received += int64(len(p))
	return len(p), nil
}

func (e *Engine) transferGeo(ctx context.Context, j *geoJob, client *http.Client, f geoFile, part geoPartial) error {
	// Cancel a blocked HTTP read without cancelling the whole job. The
	// original job context remains responsible for cancellation during
	// validation and publication of the completed file.
	transfer, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(transfer, http.MethodGet, f.source, nil)
	if err != nil || !validGeoURL(req.URL) {
		return errGeoDownload
	}
	req.Header.Set("User-Agent", "clash.meta/"+Version)
	req.Header.Set("Accept-Encoding", "identity")
	if part.Size > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", part.Size))
		req.Header.Set("If-Range", part.Tag)
	}
	timer := time.AfterFunc(geoIdleTimeout, cancel)
	defer timer.Stop()
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
	}
	if !timer.Stop() || errors.Is(err, context.DeadlineExceeded) {
		return errGeoConnectTimeout
	}
	if err != nil {
		return errGeoDownload
	}
	if !identityEncoding(resp) {
		return errGeoInvalid
	}
	if resp.StatusCode == http.StatusOK {
		if part.Size > 0 {
			f.discardPart()
		}
		part = geoPartial{Source: f.source, Tag: resp.Header.Get("ETag"), Total: resp.ContentLength}
	} else if part.Size > 0 && (resp.StatusCode == http.StatusRequestedRangeNotSatisfiable || resp.StatusCode == http.StatusPartialContent && !part.matches(resp)) {
		return errGeoRestart
	} else if !part.matches(resp) {
		return errGeoDownload
	}
	if resp.ContentLength > maxGeoSize {
		return errGeoInvalid
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), ".luma-geo-"+filepath.Base(f.path)+"-*")
	if err != nil {
		return errGeoStorage
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	sink := io.MultiWriter(tmp, hash)
	if part.Size > 0 && !f.copyPrefix(sink, part) {
		return errGeoRestart
	}
	e.mu.Lock()
	if !e.geoCurrent(ctx, j) {
		e.mu.Unlock()
		return errGeoChanged
	}
	j.status.Phase, j.status.Total = "downloading", max(part.Total, 0)
	j.status.Received, j.status.Offset = part.Size, part.Size
	j.status.Resumable = strongETag(part.Tag) && part.Total > 0
	e.mu.Unlock()
	// Headers have their own timeout. From here on, each non-empty write
	// grants a fresh idle interval, with no limit on total transfer time.
	timer.Reset(geoIdleTimeout)
	progress := geoWriter{e: e, j: j, ctx: ctx, idle: timer}
	checkpoint := &geoCheckpoint{f: f, part: part, file: tmp, hash: hash, last: time.Now(), size: part.Size}
	n, copyErr := io.Copy(io.MultiWriter(progress, sink, checkpoint), io.LimitReader(resp.Body, maxGeoSize-part.Size+1))
	expired := !timer.Stop()
	closeErr := tmp.Close()
	var diskErr *os.PathError
	if closeErr != nil || errors.As(copyErr, &diskErr) {
		return errGeoStorage
	}
	size := part.Size + n
	if n > 0 && size < part.Total {
		if part.Stage != "" && part.Stage != filepath.Base(tmp.Name()) {
			defer os.Remove(f.partialPath(part))
		}
		part.Size, part.Digest = size, [32]byte(hash.Sum(nil))
		f.keepPart(tmp.Name(), part)
	}
	if expired || errors.Is(copyErr, errGeoStalled) {
		return errGeoStalled
	}
	if ctx.Err() != nil {
		return errGeoChanged
	}
	if copyErr != nil || (part.Total >= 0 && size != part.Total) {
		return errGeoInterrupted
	}
	if size < 1 || size > maxGeoSize {
		return errGeoInvalid
	}
	e.mu.Lock()
	if !e.geoCurrent(ctx, j) {
		e.mu.Unlock()
		return errGeoChanged
	}
	j.status.Phase = "verifying"
	e.mu.Unlock()
	if !f.valid(tmp.Name()) {
		f.discardPart()
		return errGeoInvalid
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.geoCurrent(ctx, j) {
		return errGeoChanged
	}
	publish := func() error {
		if e.shared != nil {
			stamp, err := e.stamp()
			if err != nil || !e.shared.unchanged(stamp) {
				return errGeoChanged
			}
		}
		if os.Rename(tmp.Name(), f.path) != nil {
			return errGeoStorage
		}
		f.discardPart()
		return nil
	}
	// The iOS app and tunnel may write the catalog independently. Take
	// the App Group lock only for the final revision check and rename.
	if e.shared != nil {
		return e.shared.coordinate(publish)
	}
	return publish()
}
