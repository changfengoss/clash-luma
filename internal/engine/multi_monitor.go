package engine

import (
	"slices"
	"time"
)

const maxMonitors = 6

// Keep the original field readable for pre-Beta 13 profiles. Extra groups
// are ordered, and every configuration change uses a fresh slice.
func (p Profile) watches() []*monitor {
	if p.Monitor == nil {
		return nil
	}
	return append([]*monitor{p.Monitor}, p.Watches...)
}
func (p Profile) watch(group string) *monitor {
	for _, w := range p.watches() {
		if w != nil && w.Group == group {
			return w
		}
	}
	return nil
}
func (p Profile) validWatches() bool {
	if p.Monitor == nil {
		return len(p.Watches) == 0
	}
	if len(p.Watches) >= maxMonitors {
		return false
	}
	names := map[string]bool{}
	for _, w := range p.watches() {
		if w == nil || !w.valid() || names[w.Group] {
			return false
		}
		names[w.Group] = true
	}
	return true
}
func (p *Profile) replaceWatch(group string, next *monitor) {
	ws := p.watches()
	i := slices.IndexFunc(ws, func(w *monitor) bool { return w.Group == group })
	if next != nil {
		if i < 0 {
			ws = append(ws, next)
		} else {
			ws[i] = next
		}
	} else if group == "" {
		ws = nil
	} else if i >= 0 {
		ws = slices.Delete(ws, i, i+1)
	}
	p.Monitor = nil
	p.Watches = nil
	if len(ws) > 0 {
		p.Monitor = ws[0]
		p.Watches = ws[1:]
	}
}

type watchStatus struct {
	*monitor
	Queued  bool   `json:"queued,omitempty"`
	Running bool   `json:"running,omitempty"`
	Recheck int    `json:"recheck,omitempty"`
	Message string `json:"message,omitempty"`
	Winner  string `json:"winner,omitempty"`
	Probed  int    `json:"probed,omitempty"`
}

func (e *Engine) smartFor(name string) *smartState {
	if s := e.otherSmart[name]; s != nil {
		return s
	}
	if e.smart.group == "" || e.smart.group == name {
		e.smart.group = name
		return &e.smart
	}
	if e.otherSmart == nil {
		e.otherSmart = map[string]*smartState{}
	}
	s := &smartState{group: name}
	e.otherSmart[name] = s
	return s
}
func (e *Engine) watchStatuses(p Profile) []watchStatus {
	var out []watchStatus
	for _, w := range p.watches() {
		s := e.smartFor(w.Group)
		out = append(out, watchStatus{monitor: w, Queued: slices.Contains(e.dueWatches, w), Running: e.batch != nil && e.batch.status.Group == w.Group && e.batch.status.Running, Recheck: s.wait, Message: s.message, Winner: s.winner, Probed: s.probed})
	}
	return out
}
func (e *Engine) dropWatch(group string) {
	if group == "" {
		e.cancelBatch()
		e.resetSmart()
		return
	}
	if e.batch != nil && e.batch.status.Group == group {
		e.cancelBatch()
	}
	e.dueWatches = slices.DeleteFunc(e.dueWatches, func(w *monitor) bool { return w.Group == group })
	s := e.smartFor(group)
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = smartState{}
	delete(e.otherSmart, group)
}

// At most one four-worker round runs at once, regardless of group count.
// A completed round or cancellation releases the next queued group.
func (e *Engine) queueWatch(w *monitor) {
	if !slices.Contains(e.dueWatches, w) {
		e.dueWatches = append(e.dueWatches, w)
	}
	e.pumpWatches()
}
func (e *Engine) pumpWatches() {
	if e.active == nil || e.linkDown || e.batch != nil && e.batch.status.Running {
		return
	}
	for len(e.dueWatches) > 0 {
		w := e.dueWatches[0]
		e.dueWatches = e.dueWatches[1:]
		if e.profiles.active().watch(w.Group) != w {
			continue
		}
		if err := e.beginProbes(w.Group, false, w.Minutes); err == nil {
			return
		}
		e.smartFor(w.Group).message = "策略组或指定地区暂无可测节点"
		e.scheduleSmart(w, time.Duration(w.Minutes)*time.Minute, false)
	}
}
