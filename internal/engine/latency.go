package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

type batchStatus struct {
	Folder         string             `json:"folder,omitempty"`
	All            bool               `json:"all,omitempty"`
	Inline         []string           `json:"inline,omitempty"`
	CandidateCount int                `json:"candidateCount,omitempty"`
	Quality        map[string]quality `json:"quality,omitempty"`
	Best           string             `json:"best,omitempty"`
	Backup         map[string]bool    `json:"backup,omitempty"`
	Minutes        int                `json:"minutes,omitempty"`
	Group          string             `json:"group"`
	Running        bool               `json:"running"`
	Auto           bool               `json:"auto"`
	Total          int                `json:"total"`
	Times          map[string]int     `json:"times"`
	Fastest        string             `json:"fastest,omitempty"`
	Message        string             `json:"message,omitempty"`
}
type batchJob struct {
	release  func()
	primary  string
	fallback bool
	remote   bool
	selected string
	mu       sync.Mutex
	status   batchStatus
	cancel   context.CancelFunc
	drained  chan struct{}
	timer    *time.Timer
}

func (j *batchJob) snapshot() *batchStatus {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.status
	s.Times = maps.Clone(s.Times)
	s.Backup = maps.Clone(s.Backup)
	s.Quality = maps.Clone(s.Quality)
	return &s
}
func eligible(n C.Proxy) bool {
	switch n.Type() {
	case C.Direct, C.Reject, C.RejectDrop, C.Compatible, C.Pass, C.PassRule, C.Rematch, C.Dns, C.Relay, C.Selector, C.Fallback, C.URLTest, C.LoadBalance:
		return false
	}
	return true
}

func probe(ctx context.Context, n C.Proxy) (uint16, error) {
	return testEndpoint(ctx, n, C.DefaultTestURL)
}

// Called with the engine lock. Workers do not take this lock until all probes
// have released their proxies, so profile changes can wait for safe disposal.
func (e *Engine) cancelBatch() {
	if j := e.batch; j != nil {
		e.batch = nil
		j.cancel()
		if j.timer != nil {
			j.timer.Stop()
		}
		<-j.drained
	}
}
func (e *Engine) beginBatch(name string, auto bool) error {
	return e.beginProbes(name, auto, 0)
}

// A profile-wide round is read-only. An explicit inline request is required
// when disconnected, so a stale click can never silently change test paths.
func (e *Engine) testAllNodes(r Request, p Profile) error {
	folder := r.Target == "folder"
	if !e.library || r.ID == "" || p.ID != r.ID || r.Enabled || (!folder && (r.Target == "inline") != (e.active == nil)) {

		return errChangedCatalog
	}
	if e.linkDown {
		return errors.New("等待网络恢复")
	}
	if e.active != nil && p.Monitor != nil || e.batch != nil && (e.batch.status.Running || e.batch.status.Auto) {
		return errors.New("请先停止当前测速或智能选路")
	}
	if s := e.speed.snapshot(); s != nil && s.Running {
		return errors.New("请先停止下载测速")
	}
	var nodes []C.Proxy
	seen := make(map[string]bool)
	add := func(node C.Proxy) {
		if node != nil && eligible(node) && !seen[node.Name()] {
			seen[node.Name()] = true
			nodes = append(nodes, node)
		}
	}
	job := &batchJob{status: batchStatus{All: true}, primary: C.DefaultTestURL}
	if !folder && e.active != nil {
		// Include independent endpoints and dynamic group members. A group
		// or a built-in route is never used as a substitute for an endpoint.
		for _, node := range e.active.Proxies {
			add(node)
			if g, ok := node.Adapter().(outboundgroup.ProxyGroup); ok {
				for _, member := range g.Proxies() {
					add(member)
				}
			}
		}
		slices.SortFunc(nodes, func(a, b C.Proxy) int { return strings.Compare(a.Name(), b.Name()) })
	} else {
		// Build a private adapter set. No provider fetch, chained dialers,
		// listener changes or writes to the active profile's latency history.
		local := config.DefaultRawConfig()
		profiles := []Profile{p}
		if folder {
			if folderIndex(e.profiles.Folders, r.Folder) < 0 {
				return errFolder
			}
			job.status.Folder = r.Folder
			profiles = e.profiles.Entries
		}
		endpoints := map[[32]byte]bool{}
		for i, source := range profiles {
			if folder && (source.Folder != r.Folder || source.YAML == sample) {
				continue
			}
			raw, err := source.prepare(e.mobile)
			if err != nil {
				return err
			}
			if e.store {
				if err := validateStoreNodes(raw); err != nil {
					return err
				}
			}
			for _, n := range raw.Proxy {
				if _, chained := n["dialer-proxy"]; chained {
					continue
				}
				if folder {
					if !mixRemote(n) {
						continue
					}
					key, err := endpointFieldsKey(n)
					if err != nil {
						return err
					}
					if endpoints[key] {
						continue
					}
					endpoints[key] = true
					if len(endpoints) > 8192 {
						return errMixSize
					}
					n["name"] = fmt.Sprintf("%d · %s / %s", i+1, source.Name, n["name"])
				}
				local.Proxy = append(local.Proxy, n)
			}
		}
		b, err := config.InspectRawConfig(local)
		if err != nil {
			return errCoreConfig
		}
		job.release = b.Release
		for _, n := range local.Proxy {
			name, _ := n["name"].(string)
			add(b.Proxies[name])
		}
		for _, n := range nodes {
			job.status.Inline = append(job.status.Inline, n.Name())
		}
	}
	if len(nodes) == 0 {
		if job.release != nil {
			job.release()
		}
		if folder {
			return errors.New("分组中没有可独立测速的内置节点")
		}
		return errors.New("当前配置没有可测试的远程节点")
	}
	e.cancelBatch()
	job.status.CandidateCount = len(nodes)
	e.launchProbes(job, nodes)
	return nil
}
func (e *Engine) beginProbes(name string, auto bool, minutes int) error {
	return e.probeSelection(name, auto, minutes, nil)
}
func (e *Engine) probeSelection(name string, auto bool, minutes int, selected map[string]bool) error {
	if e.linkDown {
		return errors.New("等待网络恢复")
	}
	if e.active == nil {
		return errors.New("请先启动代理")
	}
	g := e.active.Proxies[name]
	if g == nil {
		return errors.New("策略组不存在")
	}
	group, ok := g.Adapter().(outboundgroup.ProxyGroup)
	if !ok {
		return errors.New("请选择策略组")
	}
	if _, ok := group.(outboundgroup.SelectAble); (auto || minutes != 0) && !ok {
		return errors.New("该策略组不支持手动选择")
	}
	var nodes []C.Proxy
	var policy *monitor
	if minutes > 0 && e.library {
		if w := e.profiles.active().watch(name); w != nil {
			policy = w
		}
	}
	current := group.Now()
	remote := false
	for _, n := range group.Proxies() {
		if eligible(n) {
			if n.Name() == current {
				remote = true
			}
			if selected != nil && !selected[n.Name()] {
				continue
			}
			if !policy.matches(n.Name()) {
				continue
			}
			nodes = append(nodes, n)
		}
	}
	if len(nodes) == 0 {
		if policy != nil && policy.Region != "" {
			return errNoCandidates
		}
		return errors.New("该组没有可测的远程节点")
	}
	e.cancelBatch()
	count := len(nodes)
	if policy != nil && (policy.Strategy == "quality" || policy.ProbeLimit > 0 || len(e.profiles.active().Watches) > 0) {
		tracker := e.smartFor(name)
		limit := policy.ProbeLimit
		if limit == 0 {
			limit = roundLimit
		}
		nodes = tracker.sampleLimit(nodes, current, time.Now(), limit)
	}
	j := &batchJob{selected: current, status: batchStatus{Minutes: minutes, Group: name, Auto: auto}}
	j.primary = C.DefaultTestURL
	if policy != nil {
		j.primary = primaryURL(policy.Target)
		j.fallback = policy.BackupProbe
	}
	j.status.CandidateCount = count
	j.remote = remote
	e.launchProbes(j, nodes)
	return nil
}

func (e *Engine) launchProbes(j *batchJob, nodes []C.Proxy) {
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel, j.drained = cancel, make(chan struct{})
	j.status.Total, j.status.Running = len(nodes), true
	j.status.Times, j.status.Backup = map[string]int{}, map[string]bool{}
	e.batch = j
	go e.runProbes(ctx, j, nodes)
}

func (e *Engine) runProbes(ctx context.Context, j *batchJob, nodes []C.Proxy) {
	work := make(chan C.Proxy)
	var wg sync.WaitGroup
	for range min(4, len(nodes)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range work {
				if ctx.Err() != nil {
					return
				}
				result := e.measure(ctx, n, j.primary, j.fallback, j.status.Minutes > 0 && n.Name() == j.selected, 4*time.Second)
				j.mu.Lock()
				j.status.Times[n.Name()] = result.elapsed
				if result.fallback {
					j.status.Backup[n.Name()] = true
				}
				j.mu.Unlock()
			}
		}()
	}
send:
	for _, n := range nodes {
		select {
		case work <- n:
		case <-ctx.Done():
			break send
		}
	}
	close(work)
	wg.Wait()
	if j.release != nil {
		j.release()
		j.release = nil
	}
	close(j.drained)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.batch != j || ctx.Err() != nil {
		return
	}
	s := &j.status
	s.Running = false
	for _, n := range nodes {
		key := n.Name()
		if len(s.Inline) == 0 {
			e.observeDelay(key, s.Times[key])
		}
		if ms := s.Times[key]; ms > 0 && (s.Fastest == "" || ms < s.Times[s.Fastest]) {
			s.Fastest = key
		}
	}
	s.Message = "已完成批量测速"
	if s.Fastest == "" {
		s.Message = "没有可用的测速结果，保留当前选择"
	}
	if s.Minutes > 0 {
		e.finishMonitor(j)
	} else if s.Auto {
		if s.Fastest != "" {
			if err := e.choose(s.Group, s.Fastest); err != nil {
				s.Message = "未能应用优选节点"
			} else {
				s.Message = "已选择低延迟节点"
			}
		}
		j.timer = time.AfterFunc(10*time.Minute, func() {
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.batch == j {
				if err := e.beginBatch(s.Group, true); err != nil {
					s.Auto = false
					s.Message = err.Error()
				}
			}
		})
	}
	e.events.add("info", "测速", s.Message)
	if s.Minutes > 0 {
		e.pumpWatches()
	}
}
