package engine

import (
	"errors"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type layoutPrefs struct {
	Accent   string   `json:"accent,omitempty"`
	Compact  bool     `json:"compact,omitempty"`
	PinModes bool     `json:"pinModes,omitempty"`
	Order    []string `json:"order,omitempty"`
	Hidden   []string `json:"hidden,omitempty"`
	Sort     string   `json:"sort,omitempty"`
	Pin      bool     `json:"pin,omitempty"`
}

func (l layoutPrefs) valid() bool {
	switch l.Accent {
	case "", "violet", "blue", "jade", "rose", "amber":
	default:
		return false
	}
	switch l.Sort {
	case "", "default", "region", "kind", "delay", "speed", "name", "failures":
	default:
		return false
	}
	keys := []string{"dashboard", "access", "charts", "current", "assets"}
	if len(l.Order) > 0 && len(l.Order) != len(keys) {
		return false
	}
	for _, list := range [][]string{l.Order, l.Hidden} {
		for i, k := range list {
			if !slices.Contains(keys, k) || slices.Contains(list[:i], k) {
				return false
			}
		}
	}
	return true
}
func (e *Engine) setLayout(r Request, p Profile) (any, error) {
	if !r.Layout.valid() {
		return nil, errors.New("无效的外观设置")
	}
	c := e.profiles
	c.Layout = r.Layout
	if r.Value != "" {
		switch r.Value {
		case "system", "light", "dark":
			c.Theme = r.Value
		default:
			return nil, errors.New("无效的主题")
		}
	}
	if err := e.commit(c); err != nil {
		return nil, err
	}
	return e.state(p), nil
}

type nodeLabel struct {
	Alias string `json:"alias,omitempty"`
	Note  string `json:"note,omitempty"`
}

func (l nodeLabel) valid() bool {
	return utf8.RuneCountInString(l.Alias) <= 48 && utf8.RuneCountInString(l.Note) <= 200 && strings.IndexFunc(l.Alias+l.Note, unicode.IsControl) < 0
}
func (p Profile) validExtras() bool {
	if !p.validWatches() || len(p.Labels) > 2048 || !p.Budget.valid() {
		return false
	}
	for name, l := range p.Labels {
		if name == "" || len(name) > 512 || !l.valid() {
			return false
		}
	}
	return true
}
func (e *Engine) clearMeasures() { e.measures = nil; e.rates = nil; e.measureSerial++ }
func (e *Engine) observeDelay(name string, ms int) {
	if e.measures == nil {
		e.measures = map[string]*track{}
	}
	if e.measures[name] == nil {
		if len(e.measures) >= 4096 {
			return
		}
		e.measures[name] = &track{}
	}
	e.measures[name].add(ms, time.Now())
	e.measureSerial++
}

type nodeMeasure struct {
	MeasuredAt int64 `json:"measuredAt,omitempty"`
	Delay      int   `json:"delay,omitempty"`
	Rate       int64 `json:"rate,omitempty"`
	Failures   int   `json:"failures,omitempty"`
	Similar    bool  `json:"similar,omitempty"`
}

func (e *Engine) nodeMeasure(name string) nodeMeasure {
	m := nodeMeasure{Rate: e.rates[name]}
	if h := e.measures[name]; h != nil && len(h.samples) > 0 {
		m.MeasuredAt = h.measuredAt
		m.Delay = h.samples[len(h.samples)-1]
		for i := len(h.samples) - 1; i >= 0 && h.samples[i] <= 0; i-- {
			m.Failures++
		}
	}
	return m
}

// Compare endpoints inside the engine. Only return a flag, never host,
// destination, provider credentials or a stable identifier for the server.
func (e *Engine) nodeSummary() map[string]nodeMeasure {
	result := map[string]nodeMeasure{}
	byAddr := map[string]string{}
	seen := map[string]bool{}
	for _, proxy := range e.active.Proxies {
		g, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
		if !ok || g.Hidden() {
			continue
		}
		for _, n := range g.Proxies() {
			name := n.Name()
			if !eligible(n) || seen[name] {
				continue
			}
			seen[name] = true
			m := e.nodeMeasure(name)
			if addr := n.Addr(); addr != "" {
				k := n.Type().String() + "\x00" + addr
				if first, ok := byAddr[k]; ok {
					prior := result[first]
					prior.Similar = true
					result[first] = prior
					m.Similar = true
				} else {
					byAddr[k] = name
				}
			}
			if m != (nodeMeasure{}) {
				result[name] = m
			}
		}
	}
	return result
}
func (e *Engine) nodeAction(r Request, p Profile) (any, error) {
	if e.active == nil || r.ID != p.ID {
		return nil, errChangedCatalog
	}
	if r.Action == "nodeSummary" {
		return e.nodeSummary(), nil
	}
	proxy := e.active.Proxies[r.Group]
	if proxy == nil {
		return nil, errNodeChanged
	}
	group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
	if !ok || group.Hidden() {
		return nil, errNodeChanged
	}
	nodes := map[string]C.Proxy{}
	for _, n := range group.Proxies() {
		if eligible(n) {
			nodes[n.Name()] = n
		}
	}
	if r.Action == "nodeLabel" || r.Action == "nodeInfo" {
		if nodes[r.Value] == nil || r.Value == "" {
			return nil, errNodeChanged
		}
		if r.Action == "nodeInfo" {
			samples := []int{}
			if h := e.measures[r.Value]; h != nil {
				samples = slices.Clone(h.samples)
			}
			return map[string]any{"samples": samples, "labels": p.Labels[r.Value], "metric": e.nodeMeasure(r.Value)}, nil
		}
		l := nodeLabel{strings.TrimSpace(r.Labels.Alias), strings.TrimSpace(r.Labels.Note)}
		p.Labels = maps.Clone(p.Labels)
		if p.Labels == nil {
			p.Labels = map[string]nodeLabel{}
		}
		if l == (nodeLabel{}) {
			delete(p.Labels, r.Value)
		} else {
			p.Labels[r.Value] = l
		}
		if !p.validExtras() {
			return nil, errors.New("请检查别名和备注长度，最多标注 2048 个节点")
		}
	} else {
		if len(r.Names) == 0 || len(r.Names) > 256 {
			return nil, errors.New("每次请选择 1 至 256 个节点")
		}
		wanted := map[string]bool{}
		for _, name := range r.Names {
			if nodes[name] == nil || wanted[name] {
				return nil, errNodeChanged
			}
			wanted[name] = true
		}
		if r.Action == "subsetBatch" {
			if p.Monitor != nil || e.batch != nil && (e.batch.status.Running || e.batch.status.Auto) {
				return nil, errors.New("请先停止当前测速或智能选路")
			}
			if err := e.probeSelection(r.Group, false, 0, wanted); err != nil {
				return nil, err
			}
			return e.state(p), nil
		}
		fav := slices.Clone(p.Favorites)
		if r.Enabled {
			for _, name := range r.Names {
				if !slices.Contains(fav, name) {
					fav = append(fav, name)
				}
			}
		} else {
			fav = slices.DeleteFunc(fav, func(s string) bool { return wanted[s] })
		}
		p.Favorites = fav
	}
	if err := e.save(p); err != nil {
		return nil, err
	}
	return e.state(p), nil
}
