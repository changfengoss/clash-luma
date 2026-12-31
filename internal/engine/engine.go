// Package engine owns the single, process-global mihomo instance.
package engine

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/mixed"
	"github.com/metacubex/mihomo/listener/socks"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type Engine struct {
	matchRoute         string
	english            atomic.Bool
	panel              atomic.Pointer[desktopPanel]
	draftKey           cipher.AEAD
	inspector          *inspectedDNS
	sceneState         sceneState
	mixPreview         *mixTicket
	deviceKeys         DeviceKeys
	migrating          bool
	inbound            string
	wakeImport         func()
	resourceGate       sync.Mutex
	davMu              sync.Mutex
	davPreview         *davTicket
	davSerial          uint64
	davTransport       http.RoundTripper
	geoTimer, geoRetry *time.Timer
	wifiReady          bool
	shared             *catalogSync
	vault              cipher.AEAD
	store              bool
	vpnChecked         bool
	vpnProblem         error
	speed              *speedJob
	geo                *geoJob
	geoIO              sync.Mutex
	strictDNS          atomic.Bool
	traffic            trafficHistory
	flows              *flowBook
	appOwner           AppOwner
	measureSerial      uint64
	measures           map[string]*track
	rates              map[string]int64
	autoArchive        *archiveSchedule
	restorePreview     *restoreTicket

	setRetry        map[setKey]time.Time
	startupChecked  bool
	updater         func(string, string, string) (any, error)
	batch           *batchJob
	linkDown        bool
	smart           smartState
	otherSmart      map[string]*smartState
	dueWatches      []*monitor
	diagnostic      *diagnosticRun
	review          *pendingVersion
	reviewTimer     *time.Timer
	lookup          func(context.Context) bool
	endpointTest    endpointTest
	probe           func(context.Context, C.Proxy) (uint16, error)
	mu              sync.Mutex
	profiles        catalog
	updates         map[string]updateStatus
	updateEvents    chan struct{}
	scheduleMu      sync.Mutex
	scheduleOffline bool
	scheduleCancel  context.CancelFunc
	scheduleWake    chan struct{}
	events          eventLog
	library         bool
	download        func(context.Context, string) (subscription, error)
	network         DesktopNetwork
	device          io.ReadWriteCloser
	flow            io.Closer
	warning         string
	proxyCheck      string
	recovery        tunRecoveryState
	dir             string
	mobile          bool
	active          *config.Config
	started         time.Time
	session         sessionStats
	closers         []io.Closer
}

func New(dir string, mobile bool) (*Engine, error) {
	return newEngine(dir, mobile, !mobile || runtime.GOOS == "android")
}
func newEngine(dir string, mobile, library bool) (*Engine, error) {
	return openEngine(dir, mobile, library, nil, false)
}

func openEngine(dir string, mobile, library bool, vault cipher.AEAD, store bool) (*Engine, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("需要绝对路径")
	}
	home := filepath.Join(dir, "mihomo")
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	C.Version = Version
	C.SetHomeDir(home)
	log.SetLevel(log.SILENT)
	e := &Engine{vault: vault, store: store, probe: probe, endpointTest: testEndpoint, lookup: checkDNS, dir: dir, mobile: mobile, library: library, download: download}
	if !mobile {
		e.english.Store(DesktopLanguage(dir) == "en")
	}
	if vault != nil {
		if err := e.protectExisting(); err != nil {
			return nil, err
		}
	}
	if library {
		e.setRetry = make(map[setKey]time.Time)
		e.updates = make(map[string]updateStatus)
		e.scheduleWake = make(chan struct{}, 1)
		e.updateEvents = make(chan struct{}, 1)
		e.events.add("info", "客户端", "Luma 已就绪 · mihomo "+Version)
		if err := e.openCatalog(); err != nil {
			return nil, err
		}
		e.loadFailures()
		e.loadHistory()
	}
	return e, nil
}

type Request struct {
	Folder       string `json:"folder,omitempty"`
	inbox        bool
	Draft        *editorDraft `json:"draft,omitempty"`
	Node         nodeEdit     `json:"node"`
	NodeVersion  string       `json:"nodeVersion,omitempty"`
	Scene        scene        `json:"scene"`
	Mix          mixPlan      `json:"mix"`
	ProbeLimit   int          `json:"probeLimit,omitempty"`
	DAV          davInput     `json:"dav"`
	Choices      []string     `json:"choices"`
	Layout       layoutPrefs  `json:"layout"`
	Labels       nodeLabel    `json:"labels"`
	Names        []string     `json:"names"`
	Token        string       `json:"token"`
	Day          int          `json:"day"`
	Limit        int          `json:"limit"`
	Archive      string       `json:"archive"`
	rollback     bool
	scheduled    bool     // internal timer only, never accepted from a bridge
	Asset        string   `json:"asset,omitempty"`
	Target       string   `json:"target,omitempty"`
	BackupProbe  bool     `json:"backupProbe,omitempty"`
	ExtraRegions []string `json:"extraRegions,omitempty"`
	Strategy     string   `json:"strategy,omitempty"`
	Region       string   `json:"region,omitempty"`
	ForTun       bool     `json:"forTun,omitempty"`
	UseAfterSave bool     `json:"useAfterSave,omitempty"`
	MiB          int      `json:"mib,omitempty"`
	Minutes      int      `json:"minutes,omitempty"`
	Password     string   `json:"password,omitempty"`
	Revision     *uint64  `json:"revision,omitempty"`
	ID           string   `json:"id"`
	Enabled      bool     `json:"enabled"`
	Action       string   `json:"action"`
	Profile      Profile  `json:"profile"`
	Group        string   `json:"group"`
	Value        string   `json:"value"`
}
type Choice struct {
	Eligible bool   `json:"eligible,omitempty"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}
type Group struct {
	Choice
	Current    string   `json:"current"`
	Selectable bool     `json:"selectable"`
	Nodes      []Choice `json:"nodes"`
}

// Counts belong to one engine instance and never enter the profile store.
type sessionStats struct {
	Wakes       uint64 `json:"wakes,omitempty"`
	TunDrops    uint64 `json:"tunDrops,omitempty"`
	TunRestores uint64 `json:"tunRestores,omitempty"`
	Starts      uint64 `json:"starts"`
	Stops       uint64 `json:"stops"`
	Reloads     uint64 `json:"reloads"`
	Refreshes   uint64 `json:"refreshes"`
}

type State struct {
	Folders        []profileFolder      `json:"folders,omitempty"`
	LooseClosed    bool                 `json:"looseClosed,omitempty"`
	Drafts         draftStorage         `json:"drafts"`
	NodeVersion    string               `json:"nodeVersion,omitempty"`
	NodesUnchanged bool                 `json:"nodesUnchanged,omitempty"`
	RefreshChanged *bool                `json:"refreshChanged,omitempty"` // Only on successful manual refresh, after merging local nodes.
	Scenes         []scene              `json:"scenes,omitempty"`
	Automation     sceneState           `json:"automation"`
	HasDNS         bool                 `json:"hasDNS"`
	Capturing      bool                 `json:"capturing,omitempty"`
	Monitors       []watchStatus        `json:"monitors,omitempty"`
	PanelReady     bool                 `json:"panelReady,omitempty"`
	ImportReady    bool                 `json:"importReady,omitempty"`
	MeasureSerial  uint64               `json:"measureSerial,omitempty"`
	Layout         layoutPrefs          `json:"layout"`
	Labels         map[string]nodeLabel `json:"labels,omitempty"`
	AppMeter       bool                 `json:"appMeter,omitempty"`
	CanMeter       bool                 `json:"canMeter,omitempty"`
	ArchiveActive  bool                 `json:"archiveActive,omitempty"`
	Today          *trafficDay          `json:"today,omitempty"`
	GeoJob         *geoProgress         `json:"geoJob,omitempty"`
	LinkDown       bool                 `json:"linkDown,omitempty"`
	Recheck        int                  `json:"recheck,omitempty"`
	ProxyCheck     string               `json:"proxyCheck,omitempty"`
	TunRecovery    bool                 `json:"tunRecovery,omitempty"`
	TunRetry       int                  `json:"tunRetry,omitempty"`
	Session        sessionStats         `json:"session"`
	Protected      bool                 `json:"protected,omitempty"`
	VPNRoute       string               `json:"vpnRoute"`
	VPNIssue       string               `json:"vpnIssue,omitempty"`
	Store          bool                 `json:"store,omitempty"`
	Guard          bool                 `json:"guard,omitempty"`
	StrictDNS      bool                 `json:"strictDNS,omitempty"`
	Speed          *speedStatus         `json:"speed,omitempty"`
	Monitor        *monitor             `json:"monitor,omitempty"`
	Favorites      []string             `json:"favorites,omitempty"`
	Startup        string               `json:"startup,omitempty"`
	Batch          *batchStatus         `json:"batch,omitempty"`
	Theme          string               `json:"theme,omitempty"`
	Current        string               `json:"current,omitempty"`
	Profiles       []summary            `json:"profiles,omitempty"`
	Desktop        bool                 `json:"desktop"`
	SystemProxy    bool                 `json:"systemProxy"`
	Tun            bool                 `json:"tun"`
	Warning        string               `json:"warning,omitempty"`
	Version        string               `json:"version"`
	Platform       string               `json:"platform"`
	VPN            bool                 `json:"vpn"`
	Name           string               `json:"name"`
	Sample         bool                 `json:"sample"`
	Port           int                  `json:"port"`
	Mode           string               `json:"mode"`
	Running        bool                 `json:"running"`
	Seconds        int64                `json:"seconds"`
	Up             int64                `json:"up"`
	Down           int64                `json:"down"`
	Uploaded       int64                `json:"uploaded"`
	Downloaded     int64                `json:"downloaded"`
	Connections    int                  `json:"connections"`
	Rules          int                  `json:"rules"`
	Groups         []Group              `json:"groups"`
}

func (e *Engine) state(p Profile) State { return e.snapshot(p, "") }

func (e *Engine) snapshot(p Profile, previous string) State {
	s := State{ImportReady: e.inbound != "", Protected: e.vault != nil && !e.migrating, Store: e.store, Version: Version, Platform: runtime.GOOS, VPN: e.mobile, Name: p.Name, Sample: p.YAML == sample,
		Port: p.Port, Mode: p.Mode, Running: e.active != nil, Groups: []Group{}}
	if e.library && p.ID == e.profiles.Current {
		s.Mode = e.profiles.active().Mode
	}
	s.PanelReady = e.panel.Load() != nil
	s.Drafts = e.draftStatus()
	s.Session = e.session
	s.Scenes = slices.Clone(e.profiles.Scenes[p.ID])
	s.Automation = e.sceneState
	s.HasDNS = e.inspector != nil
	s.Capturing = e.inspector != nil && e.inspector.journal.Load() != nil
	s.MeasureSerial = e.measureSerial
	s.Layout = e.profiles.Layout
	s.Labels = p.Labels
	s.AppMeter = e.profiles.AppMeter
	s.CanMeter = e.appOwner != nil
	s.ArchiveActive = e.autoArchive != nil
	if e.library && !e.traffic.broken && e.traffic.days != nil && (e.shared == nil || s.Running) {
		e.recordTraffic(false)
		date := time.Now().Format(time.DateOnly)
		day := e.traffic.days[p.ID][date]
		day.Date = date
		s.Today = &day
	}
	if e.geo != nil && e.geo.managed {
		job := e.geo.status
		s.GeoJob = &job
	}
	s.Guard = e.directBlocked()
	s.VPNIssue = e.vpnIssue(p)
	s.StrictDNS = p.Policy.StrictDNS
	s.Speed = e.speed.snapshot()
	s.Current = p.ID
	s.Favorites = p.Favorites
	s.Startup = e.profiles.Startup
	s.Monitor = p.Monitor
	s.Monitors = e.watchStatuses(p)
	s.LinkDown = e.linkDown
	if len(s.Monitors) > 0 {
		s.Recheck = s.Monitors[0].Recheck
	}
	s.Batch = e.batch.snapshot()
	s.Folders = e.profiles.Folders
	s.LooseClosed = e.profiles.LooseClosed
	s.Theme = e.profiles.Theme
	if s.Theme == "" {
		s.Theme = "system"
	}
	for _, item := range e.profiles.Entries {
		s.Profiles = append(s.Profiles, summary{Revision: item.Revision, Folder: item.Folder, Inbox: item.Inbox, Sample: item.YAML == sample, Mixed: e.profiles.Mixes[item.ID] != nil, MixStale: e.profiles.staleMix(e.profiles.Mixes[item.ID]), Budget: item.Budget, Usage: item.Usage, ID: item.ID, Name: item.Name, Updated: item.Updated, Remote: item.URL != "", Port: item.Port, Hours: item.Hours, updateStatus: e.updates[item.ID]})
	}
	if e.network != nil {
		s.Desktop = true
		s.SystemProxy = e.network.ProxyEnabled()
		if s.SystemProxy {
			s.ProxyCheck = e.proxyCheck
		}
		s.Tun = e.device != nil
		s.Warning = e.warning
		s.TunRecovery = e.profiles.TunRecovery
		s.TunRetry = e.recovery.attempt
	}
	if !s.Running {
		return s
	}
	s.Seconds = int64(time.Since(e.started).Seconds())
	mgr := statistic.DefaultManager
	s.Up, s.Down = mgr.Now()
	s.Uploaded, s.Downloaded = mgr.Total()
	mgr.Range(func(c statistic.Tracker) bool { s.Connections++; return true })
	s.Rules = len(tunnel.Rules())
	switch s.Mode {
	case "rule":
		s.VPNRoute = e.matchRoute
	case "global":
		s.VPNRoute = "GLOBAL"
	}
	members := make(map[string][]C.Proxy)
	for name, proxy := range tunnel.Proxies() {
		g, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
		if !ok || g.Hidden() {
			continue
		}
		_, canSelect := g.(outboundgroup.SelectAble)
		out := Group{Choice: Choice{Name: name, Kind: proxy.Type().String()}, Current: g.Now(), Selectable: canSelect, Nodes: []Choice{}}
		members[name] = g.Proxies()
		s.Groups = append(s.Groups, out)
	}
	sort.Slice(s.Groups, func(i, j int) bool {
		a, b := s.Groups[i].Name, s.Groups[j].Name
		if a == "GLOBAL" || b == "GLOBAL" {
			return (a == "GLOBAL") == (p.Mode == "global")
		}
		return a < b
	})
	s.fillNodes(members, previous)
	return s
}

func release(cfg *config.Config) { cfg.Release() }

func (e *Engine) start(p Profile, device io.ReadWriteCloser) error {
	return e.startWithTunnel(p, device, nil)
}

// StartAndroidVPN delays installing system routes until the core is ready.
// The opener must check for cancellation and must not call back into Engine.
func (e *Engine) StartAndroidVPN(open func() (io.ReadWriteCloser, error)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.mobile || !e.library || e.shared != nil || open == nil {
		return os.ErrInvalid
	}
	return e.startWithTunnel(e.profiles.active(), nil, open)
}

func (e *Engine) startWithTunnel(p Profile, device io.ReadWriteCloser, open func() (io.ReadWriteCloser, error)) error {
	if e.active != nil {
		return errors.New("代理已启动")
	}
	if err := e.finishGeo(); err != nil {
		return err
	}
	if e.mobile != (device != nil || open != nil) {
		return errors.New("请通过系统 VPN 授权启动")
	}
	e.cancelBatch()
	outbound.SetDirectBlocked(e.directBlocked())
	cfg, err := e.compile(p, e.mobile, !e.library)
	if err != nil {
		outbound.SetDirectBlocked(false)
		return err
	}
	statistic.DefaultManager.ResetStatistic()
	e.traffic.up, e.traffic.down = 0, 0
	e.apply(cfg, p)
	if open != nil {
		device, err = open()
		if err != nil || device == nil {
			if device != nil {
				_ = device.Close()
			}
			e.stop()
			return errors.New("无法创建 VPN 接口")
		}
	}
	if device != nil {
		flow, err := e.newStack(device)
		if err != nil {
			if open != nil {
				_ = device.Close()
			}
			e.stop()
			return errors.New("无法启动 IP 协议栈")
		}
		e.closers = []io.Closer{device, flow}
	} else {
		addr := fmt.Sprintf("127.0.0.1:%d", p.Port)
		tcp, err := mixed.New(addr, tunnel.Tunnel)
		if err != nil {
			e.stop()
			return errors.New("无法监听 TCP，请检查端口是否被占用")
		}
		e.closers = []io.Closer{tcp}
		udp, err := socks.NewUDP(addr, tunnel.Tunnel)
		if err != nil {
			e.stop()
			return errors.New("无法监听 UDP，请更换本地端口")
		}
		e.closers = append(e.closers, udp)
	}
	e.started = time.Now()
	e.session.Starts++
	e.triggerScene("startup")
	return nil
}

// StartVPN takes ownership of the device, including on failure.
func (e *Engine) StartVPN(device io.ReadWriteCloser) (err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() {
		if err != nil {
			_ = device.Close()
		}
	}()
	if e.shared != nil {
		if e.active != nil {
			return errors.New("代理已启动")
		}
		if err := e.syncCatalog(); err != nil {
			return err
		}
		// Invalidate offline saves already in flight, including a slow download
		// that started before a launch from iOS Settings.
		if err := e.commit(e.profiles); err != nil {
			return err
		}
	}
	p, err := e.load()
	if err != nil {
		return err
	}
	return e.start(p, device)
}
func (e *Engine) stop() {
	e.disableDNS()
	e.sceneState = sceneState{}
	e.cancelDiagnosis()
	e.resetSmart()
	e.linkDown = false
	e.wifiReady = false
	if e.geoTimer != nil {
		e.geoTimer.Stop()
		e.geoTimer = nil
	}
	e.clearGeo()
	e.cancelTunRetry()
	e.cancelSpeed()
	e.cancelBatch()
	e.closeTun()
	if e.active == nil {
		return
	}
	tunnel.OnSuspend()
	for _, c := range e.closers {
		_ = c.Close()
	}
	e.closers = nil
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool { _ = c.Close(); return true })
	e.recordTraffic(true)
	e.traffic.owner = ""
	e.stopFlows()
	e.clearMeasures()
	release(e.active)
	e.active = nil
	if !e.started.IsZero() {
		e.session.Stops++
		e.started = time.Time{}
	}
	outbound.SetDirectBlocked(false)
}
func (e *Engine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shutdown()
}

func (e *Engine) AttachUpdates(fn func(string, string, string) (any, error)) { e.updater = fn }

func (e *Engine) do(r Request) (result any, err error) {
	if r.Action == "language" {
		return e.desktopLanguage(r.Value)
	}
	if e.shared != nil {
		e.shared.calls.Lock()
		defer e.shared.calls.Unlock()
		if err := e.sharedRequest(r); err != nil {
			return nil, err
		}
	}
	switch r.Action {
	case "draftEnable", "draftRead", "draftWrite", "draftDrop":
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.draftAction(r)
	case "editNodes":
		return e.editNodeSource(r.Value, r.Node)
	case "previewStoreNodes":
		return e.previewStoreNodes(r.Value)
	case "reviewLinks":
		return e.reviewLinks(r.Value, r.Enabled)
	case "repairIndent":
		return e.repairIndent(r.Value)
	}
	if r.Action == "previewImport" {
		// The draft is already local. Never interpret it as a URL to download.
		e.mu.Lock()
		defer e.mu.Unlock()
		nodes, err := e.inspectImport(r.Value, r.ID)
		summary := map[string]int{"count": len(nodes)}
		if n := unverifiedCount(nodes); n != 0 {
			summary["unverified"] = n
		}
		return summary, err
	}
	if r.Action == "parseImport" {
		preview, err := parseImport(r.Value, true)
		if err == nil && e.store && preview.YAML != "" {
			err = e.checkVPN(Profile{YAML: preview.YAML, Port: 7890})
		}
		if err == nil && preview.YAML != "" {
			err = e.classifyNodes(&preview)
		}
		return preview, err
	}
	if e.library {
		switch r.Action {
		case "searchProfiles":
			return e.searchProfiles(r.Value), nil
		case "resourceUpdate":
			return e.updateResource(r)
		case "davTest", "davCompare", "davApply", "davStatus":
			return e.webDAV(r)
		case "previewRefresh":
			return e.previewRefresh(r)
		case "exitCheck":
			return e.exitCheck(r)
		case "dnsQuery":
			return e.dnsQuery(r)
		case "diagnose":
			return e.diagnose(r)
		case "openSupport", "resetUpdateURL", "checkUpdate", "downloadUpdate", "updateInfo", "autoEnable", "autoDisable", "autoCheck", "updateFolder", "backupFolder":
			if e.updater == nil {
				return nil, errors.New("请通过桌面端检查应用更新")
			}
			return e.updater(r.Action, r.Value, r.ID)
		case "refresh":
			return e.refreshInFolder(context.Background(), r.ID, false, r.Folder)
		case "fetchSet":
			return e.fetchSet(r.Value)
		case "download":
			data, err := e.downloadProfile(context.Background(), r.Value)
			if err == nil && len(r.Profile.LocalNodes) > 0 {
				data.YAML, err = e.keepLocalNodes(r.Profile, data.YAML)
			}
			return data, err
		case "logs":
			return e.events.list(false), nil
		case "clearLogs":
			return e.events.list(true), nil
		}
		defer func() { e.events.action(r, err) }()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, err := e.load()
	if err != nil {
		return nil, err
	}
	if e.library {
		switch r.Action {
		case "dnsLog", "dnsClear", "dnsCapture", "dnsFlush":
			return e.dnsLog(r, p)
		case "sceneSave", "sceneDelete", "scenePause", "sceneApply":
			return e.sceneAction(r, p)
		case "takePanel":
			return map[string]string{"panel": e.takePanel()}, nil
		case "takeImport":
			value := e.inbound
			e.inbound = ""
			return map[string]string{"value": value}, nil
		case "previewAppend", "appendNodes", "mergeDraft":
			return e.appendRequest(r)
		case "matchImport":
			return e.matchImport(r.Value)
		case "enableVault":
			return e.enableVault(r)
		case "mixPlan", "mixMembers", "previewMix", "applyMix", "compareProfiles":
			return e.mixRequest(r)
		case "resourceList":
			return e.resources(p)
		case "geoPlan", "geoBegin", "geoStatus", "geoCancel", "geoList", "geoFetch", "geoPause", "geoPolicy":
			return e.geoRequest(r, p)
		case "versions", "previewRollback", "applyVersion":
			return e.versionRequest(r)
		case "privacyDNS":
			if e.shared == nil || e.active != nil || r.ID != p.ID {
				return nil, errChangedCatalog
			}
			// The iOS editor has no advanced override panel. This shortcut owns only its own default.
			if len(p.Policy.DNS) > 0 && (len(p.Policy.DNS) != 1 || p.Policy.DNS[0] != "https://1.1.1.1/dns-query") {
				return nil, errChangedCatalog
			}
			p.Policy.StrictDNS = r.Enabled
			p.Policy.DNS = nil
			if r.Enabled {
				p.Policy.DNS = []string{"https://1.1.1.1/dns-query"}
			}
			r.Profile.Policy = p.Policy
			return e.policy(r, p)
		case "privacyCheck":
			return e.privacyCheck(p)
		case "guard":
			if e.store {
				if !r.Enabled {
					return nil, errStoreGuard
				}
				return e.state(p), nil
			}
			if e.active != nil {
				return nil, errors.New("请先停止代理或 VPN 再修改直连保护")
			}
			c := e.profiles
			c.Guard = r.Enabled
			if err := e.commit(c); err != nil {
				return nil, err
			}
			return e.state(p), nil
		case "speed":
			if err := e.beginSpeed(p, r); err != nil {
				return nil, err
			}
			return e.state(p), nil
		case "cancelSpeed":
			e.cancelSpeed()
			return e.state(p), nil
		case "installUpdate":
			if !r.Enabled || e.network == nil || e.updater == nil {
				return nil, errors.New("请从桌面应用确认安装")
			}
			if e.active != nil || e.network.ProxyEnabled() {
				return nil, errors.New("请先停止代理，再安装更新")
			}
			return e.updater(r.Action, r.Value, r.ID)
		case "monitor":
			return e.setMonitor(p, r)
		case "exportUsage":
			return e.exportUsage(r)
		case "usageReport", "budget", "appMeter":
			return e.usageAction(r, p)
		case "layout":
			return e.setLayout(r, p)
		case "nodeInfo", "nodeLabel", "bulkFavorite", "nodeSummary", "subsetBatch":
			return e.nodeAction(r, p)
		case "archiveList", "autoArchive":
			return e.archiveAction(r, p)
		case "history":
			return e.history(r.ID)
		case "backup", "restore", "previewBackup":
			return e.backup(r)
		case "inspectRules", "importRules", "traceRules":
			return e.reviewRules(r, p)
		case "policy", "applyPolicy":
			if r.Action == "applyPolicy" && e.shared != nil {
				for _, s := range r.Profile.Policy.Sets {
					if s.Hours != 0 {
						return nil, errors.New("iOS 仅支持手动更新订阅")
					}
				}
			}
			return e.policy(r, p)
		case "folder":
			return e.changeFolder(r)
		case "createInbox":
			return e.createInbox(r)
		case "add", "edit", "activate", "delete", "save":
			return e.changeProfile(r)
		case "connections", "disconnect", "disconnectAll":
			return e.connections(r)
		case "refreshNetwork":
			if e.mobile || e.active == nil {
				return nil, errors.New("请先启动桌面代理")
			}
			e.checkProxy()
			e.refreshNetwork("已手动刷新接口与 DNS 缓存")
			return e.state(p), nil
		case "tunRecovery":
			return e.setTunRecovery(p, r.Enabled)
		case "tunService", "installService", "removeService":
			return e.tunService(r)
		case "login", "setLogin":
			return e.login(r)
		case "startupMode":
			return e.startupMode(r.Value, p)
		case "theme":
			if r.Value != "system" && r.Value != "light" && r.Value != "dark" {
				return nil, errors.New("无效的主题")
			}
			c := e.profiles
			c.Theme = r.Value
			if err := e.commit(c); err != nil {
				return nil, err
			}
			return e.state(p), nil
		case "system", "tun":
			return e.control(r, p)
		}
	}
	switch r.Action {
	case "vpnCheck":
		if e.active == nil {
			e.cancelBatch()
		}
		if err := e.checkVPN(p); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	case "state":
		return e.snapshot(p, r.NodeVersion), nil
	case "favorite":
		return e.favorite(r, p)
	case "edit", "download", "example", "save":
		if e.active != nil {
			return nil, errors.New("请先停止代理再编辑配置")
		}
		switch r.Action {
		case "edit":
			return p, nil
		case "example":
			return example(), nil
		case "download":
			return e.downloadProfile(context.Background(), r.Value)
		}
		r.Profile.Favorites = p.Favorites
		p = r.Profile
		preview, err := parseImport(p.YAML, false)
		if err != nil {
			return nil, err
		}
		p.YAML = preview.YAML
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" || len([]rune(p.Name)) > 60 {
			return nil, errors.New("配置名称长度为 1–60 个字符")
		}
		raw, err := p.prepare(e.mobile)
		if err != nil {
			return nil, err
		}
		if e.store {
			if err := prepareStore(raw); err != nil {
				return nil, err
			}
		}
		p.Mode = raw.Mode.String()
		cfg, err := config.ParseRawConfig(raw)
		if err != nil {
			return nil, errors.New("内核校验失败，请检查节点、规则与所需数据文件")
		}
		if e.store {
			err = checkStoreRoutes(raw, cfg.Proxies, p)
		}
		release(cfg)
		if err != nil {
			return nil, err
		}
		if err := e.save(p); err != nil {
			return nil, err
		}
	case "start":
		if err := e.start(p, nil); err != nil {
			return nil, err
		}
	case "stop":
		if err := e.shutdown(); err != nil {
			return nil, err
		}
	case "batch":
		if r.Target == "all" || r.Target == "inline" || r.Target == "folder" {
			if err := e.testAllNodes(r, p); err != nil {
				return nil, err
			}
			break
		}
		if p.Monitor != nil {
			return nil, errors.New("请先关闭智能选路")
		}
		if err := e.beginBatch(r.Group, r.Enabled); err != nil {
			return nil, err
		}
	case "cancelBatch":
		if r.Target == "all" && (r.ID != p.ID || e.batch == nil || !e.batch.status.All) {
			return nil, errChangedCatalog
		}
		if e.active != nil && p.Monitor != nil {
			return nil, errors.New("请先关闭智能选路")
		}
		e.cancelBatch()
	case "mode":
		if r.Value == "direct" && e.store {
			return nil, errStoreGuard
		}
		if r.Value == "direct" && e.profiles.Guard {
			return nil, errors.New("直连保护已开启，请选择规则或全局模式")
		}
		m, ok := tunnel.ModeMapping[r.Value]
		if !ok {
			return nil, errors.New("无效的代理模式")
		}
		var undo func()
		if m == tunnel.Global {
			if e.active != nil {
				undo, err = e.globalForMode(p)
			} else {
				err = e.checkStoppedGlobal(p)
			}
			if err != nil {
				return nil, err
			}
		}
		p.Mode = r.Value
		if err := e.save(p); err != nil {
			if undo != nil {
				undo()
			}
			return nil, err
		}
		if e.active != nil {
			tunnel.SetMode(m)
		}
	case "select", "delay":
		if e.active == nil {
			return nil, errors.New("请先启动代理")
		}
		proxy := tunnel.Proxies()[r.Group]
		if proxy == nil {
			return nil, errors.New("策略组不存在")
		}
		if r.Action == "delay" {
			group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
			if !ok {
				return nil, errors.New("策略组不存在")
			}
			for _, node := range group.Proxies() {
				if node.Name() != r.Value {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
				defer cancel()
				delay, err := node.URLTest(ctx, "https://www.gstatic.com/generate_204", nil)
				if err != nil {
					e.observeDelay(node.Name(), -1)
					return nil, errors.New("测速失败或超时")
				}
				e.observeDelay(node.Name(), int(delay))
				return delay, nil
			}
			return nil, errors.New("节点不存在")
		}
		// A quick picker is bound to the profile, node list and selection the
		// user saw. A reload or a failover must not retarget a pending tap.
		if r.NodeVersion != "" {
			sel, ok := proxy.Adapter().(*outboundgroup.Selector)
			if !ok || r.ID != p.ID || sel.Now() != r.Target || !e.snapshot(p, r.NodeVersion).NodesUnchanged {
				return nil, errSelectionChanged
			}
			found := false
			for _, member := range sel.Proxies() {
				if member.Name() == r.Value && eligible(member) {
					found = true
					break
				}
			}
			if !found {
				return nil, errSelectionChanged
			}
		}
		if e.batch != nil && e.batch.status.Group == r.Group && e.batch.status.Auto {
			e.cancelBatch()
		}
		if err := e.selectNode(r.Group, r.Value, true); err != nil {
			return nil, err
		}
		if e.library {
			p = e.profiles.active()
		}
	default:
		return nil, errors.New("不支持的操作")
	}
	return e.state(p), nil
}

// Call is the same JSON contract for the desktop HTTP and mobile native bridges.
func (e *Engine) Call(body string) (response string) {
	defer func() {
		if recover() != nil {
			response = `{"error":"内核处理失败，请检查配置"}`
		}
	}()
	var req Request
	if len(body) > 6*MaxProfile || json.Unmarshal([]byte(body), &req) != nil {
		return `{"error":"无效请求"}`
	}
	result, err := e.do(req)
	if err != nil {
		reply := map[string]any{"error": err.Error()}
		if issue := editorDetail(req, err); issue != nil {
			reply["issue"] = issue
		}
		result = reply
	}
	b, _ := json.Marshal(result)
	return string(b)
}

var errSelectionChanged = errors.New("线路已变化，请重新选择节点")

// choose runs under the engine lock for both explicit and automatic selection.
func (e *Engine) choose(group, node string) error {
	return e.selectNode(group, node, false)
}

func (e *Engine) selectNode(group, node string, manual bool) error {
	p, err := e.load()
	if err != nil {
		return err
	}
	proxy := e.active.Proxies[group]
	if proxy == nil {
		return errors.New("策略组不存在")
	}
	sel, ok := proxy.Adapter().(outboundgroup.SelectAble)
	g, isGroup := proxy.Adapter().(outboundgroup.ProxyGroup)
	if !ok || !isGroup {
		return errors.New("当前策略组不允许选择节点")
	}
	if e.store && !encryptedRoute(e.active.Proxies[node], make(map[string]bool)) {
		return errStoreRoute
	}
	if (group == "GLOBAL" || p.Mode == "global") && !remoteAfterSelection(e.active.Proxies["GLOBAL"], make(map[string]bool), group, node) {
		return errGlobalExit
	}
	previous := g.Now()
	e.cancelDiagnosis()
	if err := sel.Set(node); err != nil {
		return errors.New("无法切换到这个节点")
	}
	if !e.library {
		cachefile.Cache().SetSelected(group, node)
		return nil
	}
	p.selectNode(group, node)
	// Save a manual override and disable the smart policy in one transaction.
	// Older failover-only profiles retain their original semantics.
	watch := p.watch(group)
	disable := manual && watch != nil && (watch.Strategy != "" || watch.Region != "")
	if disable {
		p.replaceWatch(group, nil)
	}
	if err := e.save(p); err != nil {
		_ = sel.Set(previous)
		return err
	}
	if disable {
		e.dropWatch(group)
		e.pumpWatches()
	}
	return nil
}
