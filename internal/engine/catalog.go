package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/profile"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Profile URLs and YAML never appear in the polling or tray responses.
type summary struct {
	Revision uint64      `json:"revision,omitempty"`
	Folder   string      `json:"folder,omitempty"`
	Inbox    bool        `json:"inbox,omitempty"`
	Sample   bool        `json:"sample,omitempty"`
	Mixed    bool        `json:"mixed,omitempty"`
	MixStale bool        `json:"mixStale,omitempty"`
	Budget   usageBudget `json:"budget"`
	Usage    *usage      `json:"usage,omitempty"`
	updateStatus
	Hours   int    `json:"hours"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Updated int64  `json:"updated"`
	Remote  bool   `json:"remote"`
	Port    int    `json:"port"`
}
type catalog struct {
	Folders     []profileFolder           `json:"folders,omitempty"`
	LooseClosed bool                      `json:"looseClosed,omitempty"`
	Scenes      map[string][]scene        `json:"scenes,omitempty"`
	Mixes       map[string]*mixPlan       `json:"mixes,omitempty"`
	DAV         *davBase                  `json:"dav,omitempty"`
	Layout      layoutPrefs               `json:"layout"`
	AppMeter    bool                      `json:"appMeter,omitempty"`
	Versions    map[string][]savedVersion `json:"versions,omitempty"`
	GeoAuto     map[string]*geoSchedule   `json:"geoAuto,omitempty"`
	TunRecovery bool                      `json:"tunRecovery,omitempty"`
	Guard       bool                      `json:"guard,omitempty"`
	Startup     string                    `json:"startup,omitempty"`
	Theme       string                    `json:"theme,omitempty"`
	Current     string                    `json:"current"`
	Entries     []Profile                 `json:"entries"`
}

func (c catalog) index(id string) int {
	if id == "" {
		id = c.Current
	}
	return slices.IndexFunc(c.Entries, func(p Profile) bool { return p.ID == id })
}
func (c catalog) active() Profile { return c.Entries[c.index("")] }

func newID() string {
	var id [12]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (e *Engine) openCatalog() error {
	b, err := e.readProfile("profiles.json")
	if errors.Is(err, os.ErrNotExist) {
		// On protected mobile installs the legacy file is already encrypted.
		p, err := e.loadLegacy()
		if err != nil {
			return err
		}
		p.ID = newID()
		return e.commit(catalog{Current: p.ID, Entries: []Profile{p}})
	}
	defer clear(b)
	var loaded catalog
	if err != nil || json.Unmarshal(b, &loaded) != nil || loaded.Current == "" || loaded.index("") < 0 {
		return errors.New("无法读取 profiles.json，已保留原文件")
	}
	// Keep profiles accessible if layout preferences are from a newer build.
	if !loaded.Layout.valid() {
		loaded.Layout = layoutPrefs{}
	}
	seen := make(map[string]bool, len(loaded.Entries))
	for _, p := range loaded.Entries {
		if p.ID == "" || seen[p.ID] {
			return errors.New("配置列表损坏，已保留原文件")
		}
		seen[p.ID] = true
	}
	if !validFolders(loaded.Folders, loaded.Entries) {
		return errors.New("分组信息损坏，已保留原文件")
	}
	e.replaceCatalog(loaded)
	return nil
}

func (e *Engine) commit(c catalog) error {
	if e.shared != nil {
		return e.saveShared(c)
	}
	if err := e.writeProfile("profiles.json", c); err != nil {
		return err
	}
	e.replaceCatalog(c)
	return nil
}

func (e *Engine) replaceCatalog(c catalog) {
	if e.batch != nil {
		if id := e.batch.status.Folder; id != "" {
			if !sameFolderSources(e.profiles.Entries, c.Entries, id) {
				e.cancelBatch()
			}
		} else if e.active == nil && (e.profiles.Current != c.Current || e.profiles.active().YAML != c.active().YAML) {
			e.cancelBatch()
		}
	}
	e.profiles = c
	e.vpnChecked, e.vpnProblem = false, nil

	e.restorePreview = nil
	e.davPreview = nil
	e.davSerial++
	if v := e.review; v != nil {
		idx := c.index(v.old.ID)
		if idx < 0 || c.Entries[idx].URL != v.old.URL || c.Entries[idx].Revision != v.old.Revision {
			e.review = nil
			e.reviewTimer.Stop()
		}
	}
	if e.geo != nil && !e.geo.current(c) {
		e.clearGeo()
	}
}
func (e *Engine) load() (Profile, error) {
	if !e.library {
		return e.loadLegacy()
	}
	return e.profiles.active(), nil
}
func (e *Engine) save(p Profile) error {
	if !e.library {
		return e.writeProfile("profile.json", p)
	}
	c := e.profiles
	c.Entries = slices.Clone(c.Entries)
	c.Entries[c.index("")] = p
	return e.commit(c)
}

func compile(p Profile, vpn, mobile bool) (*config.Config, error) {
	return (&Engine{}).compile(p, vpn, mobile)
}
func (e *Engine) compile(p Profile, vpn, mobile bool) (*config.Config, error) {
	return e.parseProfile(&p, vpn, mobile, false)
}

// Stopped and inactive profiles are parsed locally. No validation-only object can
// reach apply, including during a hot reload or a background refresh.
func (e *Engine) prepareChange(p *Profile, live bool) (*config.Config, error) {
	local := e.library && !live
	return e.parseProfile(p, e.mobile || live && e.device != nil, false, local)
}

var errGeoDownload = errors.New("地区数据下载失败，请检查网络后重试")
var errGeoMissing = errors.New("缺少地区数据，请在概览重新启动并选择下载方式")
var errCoreConfig = errors.New("内核校验失败，请检查节点、规则与所需数据文件")

func (e *Engine) parseProfile(p *Profile, vpn, mobile, local bool) (*config.Config, error) {
	raw, err := p.prepare(vpn)
	if err != nil {
		return nil, err
	}
	return e.parsePrepared(p, raw, mobile, local)
}

func (e *Engine) parsePrepared(p *Profile, raw *config.RawConfig, mobile, local bool) (*config.Config, error) {
	var err error
	// Preserve the built-in example as an offline draft, never as a live route.
	enforce := e.store && !(local && p.YAML == sample && p.URL == "")
	if enforce {
		if err := prepareStore(raw); err != nil {
			return nil, err
		}
	}
	if err := checkNodePorts(raw.Proxy); err != nil {
		return nil, err
	}
	raw.Profile.StoreSelected = false
	var cfg *config.Config
	var counts map[string]int
	if local {
		var b *config.Bootstrap
		b, err = config.InspectRawConfig(raw)
		if err == nil {
			defer b.Release()
			if enforce {
				if problem := checkStoreRoutes(raw, b.Proxies, *p); problem != nil {
					return nil, problem
				}
			}
			counts = b.RuleCounts()
		}
	} else {
		cfg, err = config.ParseRawConfig(raw)
		if err == nil && enforce {
			if problem := checkStoreRoutes(raw, cfg.Proxies, *p); problem != nil {
				release(cfg)
				return nil, problem
			}
		}
	}
	if errors.Is(err, geodata.ErrDownload) {
		return nil, errGeoMissing
	}
	if err != nil {
		return nil, coreFailure(raw, *p, err)
	}
	// mihomo skips malformed inline entries. Reject a partial snapshot.
	for _, set := range p.Policy.Sets {
		if set.Disabled {
			continue
		}
		count, ok := counts[set.Name]
		if cfg != nil {
			provider := cfg.RuleProviders[set.Name]
			ok = provider != nil
			if ok {
				count = provider.Count()
			}
		}
		if !ok || count != len(set.Entries) {
			release(cfg)
			return nil, fmt.Errorf("规则集「%s」包含内核无法识别的条目", set.Name)
		}
	}
	if cfg != nil {
		if err := prepareRoutes(cfg, *p, mobile && !e.store); err != nil {
			release(cfg)
			return nil, err
		}
	}
	p.Mode = raw.Mode.String()
	return cfg, nil
}

func (e *Engine) apply(cfg *config.Config, p Profile) {
	e.cancelDiagnosis()
	e.cancelSpeed()
	e.cancelBatch()
	old := e.active
	if old != nil {
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool { _ = c.Close(); return true })
	}
	if e.library && e.traffic.owner != p.ID {
		e.recordTraffic(true)
		e.traffic.owner = p.ID
		e.startFlows()
	}
	e.clearMeasures()
	if e.library && e.sceneState.Last != "" && !slices.ContainsFunc(e.profiles.Scenes[p.ID], func(s scene) bool { return s.ID == e.sceneState.Last }) {
		e.sceneState.Last = ""
		e.sceneState.Skipped = false
	}
	func() {
		nodeResolverMu.Lock()
		defer nodeResolverMu.Unlock()
		executor.ApplyConfig(cfg, true)
		// Legacy mobile profiles still persist explicit selections in mihomo's cache.
		if !e.library && !e.store {
			profile.StoreSelected.Store(true)
		}
		e.installDNS()
	}()
	e.strictDNS.Store(p.Policy.StrictDNS)
	e.active = cfg
	e.matchRoute = matchTarget(cfg)
	e.resumeMonitor(p)
	e.scheduleGeo(30 * time.Second)
	if old != nil {
		e.session.Reloads++
		release(old)
	}
}

func (e *Engine) changeProfile(req Request) (any, error) {
	c := e.profiles
	c.Entries = slices.Clone(c.Entries)
	idx := c.index(req.ID)
	if req.Action != "add" && idx < 0 {
		return nil, errors.New("找不到该配置")
	}
	var p Profile
	if idx >= 0 {
		p = c.Entries[idx]
	}
	switch req.Action {
	case "edit":
		return p, nil
	case "delete":
		if p.ID == c.Current {
			return nil, errors.New("请先切换到其他配置")
		}
		c.Entries = slices.Delete(c.Entries, idx, idx+1)
		c.GeoAuto = maps.Clone(c.GeoAuto)
		delete(c.GeoAuto, p.ID)
		c.forgetVersions(p.ID)
		c.setMix(p.ID, nil)
		c.Scenes = maps.Clone(c.Scenes)
		delete(c.Scenes, p.ID)
		if err := e.commit(c); err != nil {
			return nil, err
		}
		e.clearFailure(p.ID)
		delete(e.updates, p.ID)
		e.recordTraffic(true)
		return e.state(c.active()), nil
	case "activate":
		if p.ID == c.Current {
			return e.state(p), nil
		}
		c.Current = p.ID
	case "refresh":
		p.YAML = req.Value
		p.Usage = req.Profile.Usage
	case "add", "save":
		if req.Action == "save" && req.Folder != "" {
			if req.Folder != p.Folder {
				return nil, errFolder
			}
			c.revealFolder(p.Folder)
		}
		if req.Action == "save" && c.Mixes[p.ID] != nil {
			return nil, errors.New("请使用组合编辑器修改此配置")
		}
		if req.Action == "save" && req.Revision != nil && p.Revision != *req.Revision {
			return nil, errors.New("配置已在后台更新，请先保留你的修改，再重新打开编辑页")
		}
		if req.Action == "add" {
			if req.Folder != "" && folderIndex(c.Folders, req.Folder) < 0 {
				return nil, errFolder
			}
			p = Profile{ID: newID(), Folder: req.Folder, Inbox: req.inbox}
			c.revealFolder(p.Folder)
			idx = len(c.Entries)
			c.Entries = append(c.Entries, p)
		}
		// Select atomically with the save. Starting and any platform consent
		// happen separately after the user has resolved missing files.
		if req.UseAfterSave {
			if e.active != nil {
				return nil, errors.New("请先停止代理或 VPN 再保存并启动")
			}
			c.Current = p.ID
		}
		oldURL, oldYAML := p.URL, p.YAML
		if p.URL != strings.TrimSpace(req.Profile.URL) {
			p.Labels = nil
			p.Budget = usageBudget{}
		}
		p.Name = strings.TrimSpace(req.Profile.Name)
		if req.Action == "add" && p.Name != "" && len([]rune(p.Name)) <= 60 {
			p.Name = uniqueProfileName(c.Entries, p.Name)
		}
		p.URL = strings.TrimSpace(req.Profile.URL)
		if p.URL != "" {
			p.Inbox = false
		}
		if p.URL == "" || p.URL != oldURL {
			p.Usage = nil
		}
		if p.URL != "" && req.Profile.Usage != nil {
			p.Usage = req.Profile.Usage
		}
		p.YAML = req.Profile.YAML
		p.Port = req.Profile.Port
		p.LocalNodes = nil
		if p.URL != "" {
			p.LocalNodes = slices.Clone(req.Profile.LocalNodes)
			if len(p.LocalNodes) > 256 {
				return nil, errNodeConflict
			}
		}
		p.Hours = req.Profile.Hours
		if !allowedInterval(p.Hours) || (p.URL == "" && p.Hours != 0) {
			return nil, errors.New("请选择有效的订阅更新间隔")
		}
		if req.Profile.Mode != "" || oldYAML != p.YAML {
			p.Mode = req.Profile.Mode
		}
		if p.Name == "" || len([]rune(p.Name)) > 60 {
			return nil, errors.New("配置名称长度为 1–60 个字符")
		}
		if p.URL != "" && (!validURL(p.URL) || len(p.URL) > 8192) {
			return nil, errors.New("请输入有效的 HTTPS 订阅地址")
		}
		if p.URL != "" && (strings.TrimSpace(p.YAML) == "" || (p.URL != oldURL && oldYAML == p.YAML)) {
			data, err := e.downloadProfile(context.Background(), p.URL)
			if err != nil {
				return nil, err
			}
			if len(p.LocalNodes) > 0 {
				return nil, errNodeConflict
			}
			p.YAML = data.YAML
			p.Usage = data.Usage
		} else {
			preview, err := parseImport(p.YAML, false)
			if err != nil {
				return nil, err
			}
			p.YAML = preview.YAML
			if len(p.LocalNodes) > 0 {
				doc, err := readNodes(p.YAML)
				if err != nil {
					return nil, err
				}
				found := map[string]bool{}
				for _, n := range doc.nodes.Content {
					found[nodeValue(n, "name")] = true
				}
				for _, name := range p.LocalNodes {
					if name == "" || !found[name] {
						return nil, errNodeConflict
					}
					delete(found, name)
				}
			}
		}
	default:
		return nil, errors.New("无效的配置操作")
	}
	if e.store && req.UseAfterSave && p.YAML == sample {
		return nil, errMissingEndpoint
	}
	active := c.Current == p.ID
	if active && e.active != nil && p.Port != e.profiles.active().Port {
		return nil, fmt.Errorf("运行时请使用当前端口 %d，或先停止代理再切换端口", e.profiles.active().Port)
	}
	// An unchanged subscription or a name/schedule edit does not need a
	// second core parse and must not interrupt established connections.
	prev := c.Entries[idx]
	if prev.URL != "" && p.URL != prev.URL {
		c.forgetVersions(p.ID)
	}
	if prev.URL != "" && prev.URL == p.URL && prev.YAML != p.YAML {
		before, _ := config.UnmarshalRawConfig([]byte(prev.YAML))
		count := 0
		if before != nil {
			count = len(before.Proxy)
			if req.Action == "refresh" && !req.rollback {
				next, err := config.UnmarshalRawConfig([]byte(p.YAML))
				if err != nil {
					return nil, errCoreConfig
				}
				if lostNodes(before, next) {
					if e.store && active && e.active != nil {
						return nil, errMissingEndpoint
					}
					return nil, errEmptyNodes
				}
			}
		}
		if err := c.remember(prev, count); err != nil {
			return nil, err
		}
	}
	if req.Action != "activate" && req.Action != "add" && p.YAML == prev.YAML && p.Mode == prev.Mode && p.Port == prev.Port {
		if e.store && e.active == nil && (p.YAML != sample || p.URL != "") {
			if err := e.checkVPN(p); err != nil {
				return nil, err
			}
		}
		p.Updated = time.Now().Unix()
		if req.Action == "save" {
			p.Revision++
		}
		c.Entries[idx] = p
		if err := e.commit(c); err != nil {
			return nil, err
		}
		e.clearFailure(p.ID)
		return e.state(c.active()), nil
	}
	cfg, err := e.prepareChange(&p, active && e.active != nil)
	if err != nil {
		return nil, err
	}
	if req.Action != "activate" {
		p.Revision++
		p.Updated = time.Now().Unix()
	}
	c.Entries[idx] = p
	if err := e.commit(c); err != nil {
		release(cfg)
		return nil, err
	}
	if req.Action == "save" || req.Action == "refresh" {
		e.clearFailure(p.ID)
	}
	if active && e.active != nil {
		e.apply(cfg, p)
	} else {
		release(cfg)
	}
	return e.state(c.active()), nil
}

func (p *Profile) selectNode(group, node string) {
	p.Selected = maps.Clone(p.Selected)
	if p.Selected == nil {
		p.Selected = map[string]string{}
	}
	p.Selected[group] = node
}

// Keep names unambiguous across folders, including add requests from a stale
// import preview. Never rename an existing entry when editing or refreshing.
func uniqueProfileName(entries []Profile, name string) string {
	used := make(map[string]bool, len(entries))
	for _, p := range entries {
		used[strings.ToLower(p.Name)] = true
	}
	candidate := name
	for i := 2; used[strings.ToLower(candidate)]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		runes := []rune(name)
		candidate = strings.TrimSpace(string(runes[:min(len(runes), 60-len(suffix))])) + suffix
	}
	return candidate
}
