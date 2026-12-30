package engine

import (
	"errors"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
)

type monitor struct {
	ProbeLimit   int      `json:"probeLimit,omitempty"`
	Target       string   `json:"target,omitempty"`
	BackupProbe  bool     `json:"backupProbe,omitempty"`
	ExtraRegions []string `json:"extraRegions,omitempty"`
	Strategy     string   `json:"strategy,omitempty"`
	Region       string   `json:"region,omitempty"`
	Group        string   `json:"group"`
	Minutes      int      `json:"minutes"`
}

func (m *monitor) valid() bool {
	if m == nil {
		return true
	}
	if (m.ProbeLimit != 0 && (m.ProbeLimit < 2 || m.ProbeLimit > roundLimit)) || m.Group == "" || !validRegion(m.Region) || !m.validTargets() {
		return false
	}
	switch m.Strategy {
	case "", "failover", "stable", "fastest", "quality":
	default:
		return false
	}
	switch m.Minutes {
	case 1, 5, 10, 30, 60:
		return true
	}
	return false
}

func (e *Engine) setMonitor(p Profile, r Request) (any, error) {
	if r.ID != p.ID {
		return nil, errors.New("配置已切换，请重新选择")
	}
	if r.Enabled {
		if e.active == nil || e.active.Proxies[r.Group] == nil {
			return nil, errors.New("请先启动代理")
		}
		g, ok := e.active.Proxies[r.Group].Adapter().(interface {
			outboundgroup.ProxyGroup
			outboundgroup.SelectAble
		})
		if !ok {
			return nil, errors.New("该策略组不支持选择节点")
		}
		w := &monitor{ProbeLimit: r.ProbeLimit, Group: r.Group, Minutes: r.Minutes, Strategy: r.Strategy, Region: r.Region, ExtraRegions: r.ExtraRegions, Target: r.Target, BackupProbe: r.BackupProbe}
		if !w.validTargets() {
			return nil, errors.New("请检查候选地区及 HTTPS 检测地址")
		}
		if !w.valid() {
			return nil, errors.New("请选择检测间隔")
		}
		remote, match := false, false
		current := g.Now()
		for _, n := range g.Proxies() {
			if !eligible(n) {
				continue
			}
			if n.Name() == current {
				remote = true
			}
			if w.matches(n.Name()) {
				match = true
			}
		}
		if !remote {
			return nil, errors.New("请先选中一个远程节点")
		}
		if !match {
			return nil, errNoCandidates
		}
		p.replaceWatch(r.Group, w)
		if !p.validWatches() {
			return nil, errors.New("最多同时开启 6 个智能选路组")
		}
	} else {
		p.replaceWatch(r.Group, nil)
	}
	if err := e.save(p); err != nil {
		return nil, err
	}
	if e.batch != nil && e.batch.status.Minutes == 0 {
		e.cancelBatch()
	}
	e.dropWatch(r.Group)
	if r.Enabled && !e.linkDown {
		e.queueWatch(p.watch(r.Group))
	} else {
		e.pumpWatches()
	}
	return e.state(p), nil
}
func (e *Engine) resumeMonitor(p Profile) {
	e.resetSmart()
	if e.linkDown || e.active == nil || !p.validWatches() {
		return
	}
	for _, w := range p.watches() {
		e.queueWatch(w)
	}
}

var errNoCandidates = errors.New("所选地区没有可用的远程节点")

type smartState struct {
	group, message, winner string
	probed                 int
	history                map[string]*track
	cursor                 int
	timer                  *time.Timer
	wait                   int
	retries                int
	candidate              string
}

func (e *Engine) resetSmart() {
	if t := e.smart.timer; t != nil {
		t.Stop()
	}
	for _, s := range e.otherSmart {
		if s.timer != nil {
			s.timer.Stop()
		}
	}
	e.otherSmart = nil
	e.dueWatches = nil
	e.smart = smartState{}
}

// Executed with e.mu held. Neither a stopped session nor a replacement
// profile can inherit a deferred recovery or a stability vote.
func (e *Engine) scheduleSmart(w *monitor, delay time.Duration, retry bool) {
	tracker := e.smartFor(w.Group)
	if tracker.timer != nil {
		tracker.timer.Stop()
	}
	tracker.wait = 0
	if retry {
		tracker.wait = int(delay / time.Second)
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if tracker.timer != timer || e.active == nil || e.linkDown || e.profiles.active().watch(w.Group) != w {
			return
		}
		tracker.wait = 0
		e.queueWatch(w)
	})
	tracker.timer = timer
}

// Require two successive rounds with both an absolute and a relative
// improvement. A failed current node is already confirmed by a second probe.
func (s *smartState) decision(w *monitor, j *batchJob, current string) (bool, string) {
	b := j.status
	ms := b.Times[current]
	next := b.Fastest
	if w.Strategy == "quality" {
		next = b.Best
	}
	prev := s.candidate
	s.candidate = ""
	switch {
	case current != j.selected:
		return false, "已手动切换，下轮重新检测"
	case !j.remote:
		return false, "当前选择不是远程节点，保留选择"
	case next == "":
		return false, "没有可用节点，保留当前选择"
	case ms == 0 && w.Region != "":
		return true, "已选择指定地区的节点"
	case ms < 0:
		return true, "当前节点复测失败，已切换至可用节点"
	case w.Strategy == "quality" && ms > 0:
		if b.Quality[next].Score-b.Quality[current].Score >= 6 {
			if prev == next {
				return true, "连续两轮评分领先，已切换节点"
			}
			s.candidate = next
			return false, "发现更稳定节点，等待下一轮确认"
		}
		return false, "当前节点正常"
	case ms == 0 || ms <= b.Times[next]:
		return false, "当前节点正常"
	case w.Strategy == "fastest":
		return true, "已选择低延迟节点"
	case w.Strategy == "stable":
		gain := ms - b.Times[next]
		if gain >= 50 && gain*4 >= ms {
			if prev == next {
				return true, "连续两轮明显更快，已切换节点"
			}
			s.candidate = next
			return false, "发现更快节点，等待下一轮确认"
		}
	}
	return false, "当前节点正常"
}

func (e *Engine) finishMonitor(j *batchJob) {
	s := &j.status
	w := e.profiles.active().watch(s.Group)
	tracker := e.smartFor(s.Group)
	if w == nil || w.Group != s.Group {
		return
	}
	g := e.active.Proxies[s.Group].Adapter().(outboundgroup.ProxyGroup)
	if w.Strategy == "quality" {
		tracker.record(s, g.Now(), time.Now())
	}
	change, msg := tracker.decision(w, j, g.Now())
	s.Message = msg
	if change {
		winner := s.Fastest
		if w.Strategy == "quality" {
			winner = s.Best
		}
		// A provider could have refreshed its members while probes ran.
		valid := false
		for _, n := range g.Proxies() {
			if n.Name() == winner && eligible(n) && w.matches(n.Name()) {
				valid = true
				break
			}
		}
		if !valid || e.choose(s.Group, winner) != nil {
			s.Message = "智能选路失败，保留原选择"
		}
	}
	tracker.message = s.Message
	tracker.winner = s.Fastest
	if w.Strategy == "quality" {
		tracker.winner = s.Best
	}
	tracker.probed = len(s.Times)
	// Bound the extra traffic on a dead network. A network change will
	// start a fresh recovery window independent of the regular schedule.
	delays := [...]int{5, 15, 30}
	if j.remote && s.Fastest == "" && tracker.retries < len(delays) {
		d := delays[tracker.retries]
		tracker.retries++
		e.scheduleSmart(w, time.Duration(d)*time.Second, true)
		return
	}
	tracker.retries = 0
	e.scheduleSmart(w, time.Duration(s.Minutes)*time.Minute, false)
}
