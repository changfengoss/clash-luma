package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	P "github.com/metacubex/mihomo/constant/provider"
)

type resourceItem struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Phase   string `json:"phase"`
	Count   int    `json:"count"`
	Updated int64  `json:"updated,omitempty"`
	Next    int64  `json:"next,omitempty"`
	Refresh bool   `json:"refresh,omitempty"`
}
type resourceReport struct {
	ID       string         `json:"id"`
	Revision uint64         `json:"revision"`
	Items    []resourceItem `json:"items"`
}

func (e *Engine) resourceSource(kind, name string) P.Provider {
	if e.active == nil {
		return nil
	}
	switch kind {
	case "proxy":
		return e.active.Providers[name]
	case "rule":
		return e.active.RuleProviders[name]
	}
	return nil
}

func (e *Engine) resources(p Profile) (resourceReport, error) {
	out := resourceReport{ID: p.ID, Revision: p.Revision}
	raw, err := p.prepare(e.mobile)
	if err != nil {
		return out, err
	}
	status := e.updates[p.ID]
	main := resourceItem{Kind: "subscription", Name: p.Name, Count: len(raw.Proxy), Phase: "local", Updated: p.Updated}
	if p.URL != "" {
		main.Phase = "ready"
		if status.Fetching {
			main.Phase = "fetching"
		} else if status.FailedAt > 0 {
			main.Phase = "failed"
		}
		if p.Hours > 0 {
			main.Next = max(status.Retry, p.Updated+int64(p.Hours)*3600)
		}
	}
	out.Items = append(out.Items, main)
	owned := map[string]bool{}
	for _, s := range p.Policy.Sets {
		owned[s.Name] = true
		item := resourceItem{Kind: "set", Name: s.Name, Count: len(s.Entries), Updated: s.Updated, Phase: "local"}
		if s.Disabled {
			item.Phase = "disabled"
		} else if s.URL != "" {
			item.Refresh = e.shared == nil || e.active == nil
			item.Phase = "ready"
			retry := e.setRetry[setKey{p.ID, s.Name, s.URL}]
			if !retry.IsZero() {
				item.Phase = "failed"
			}
			if s.Hours > 0 {
				item.Next = max(retry.Unix(), s.Updated+int64(s.Hours)*3600)
			}
		}
		out.Items = append(out.Items, item)
	}
	for _, kind := range []string{"proxy", "rule"} {
		defs := raw.ProxyProvider
		if kind == "rule" {
			defs = raw.RuleProvider
		}
		for name, params := range defs {
			if kind == "rule" && owned[name] {
				continue
			}
			item := resourceItem{Kind: kind, Name: name, Phase: "standby", Count: -1}
			if params["type"] == "inline" {
				item.Phase = "inline"
				if lines, ok := params["payload"].([]any); ok {
					item.Count = len(lines)
				}
			}
			if source := e.resourceSource(kind, name); source != nil {
				if c, ok := source.(interface{ Count() int }); ok {
					item.Count = c.Count()
				}
				if source.VehicleType() == P.HTTP {
					item.Phase = "ready"
					item.Refresh = true
					if t, ok := source.(interface{ ResourceStatus() (time.Time, string) }); ok {
						stamp, phase := t.ResourceStatus()
						if !stamp.IsZero() {
							item.Updated = stamp.Unix()
						}
						item.Phase = phase
					}
					if item.Count == 0 && item.Phase == "ready" {
						item.Phase = "empty"
					}
				}
			}
			out.Items = append(out.Items, item)
		}
	}
	slices.SortStableFunc(out.Items[1:], func(a, b resourceItem) int { return strings.Compare(a.Kind+"\x00"+a.Name, b.Kind+"\x00"+b.Name) })
	return out, nil
}

// Refresh one known resource. The bridge cannot supply a URL, cache path or credentials.
func (e *Engine) updateResource(r Request) (any, error) {
	if !r.Enabled || !e.resourceGate.TryLock() {
		return nil, errors.New("请确认更新，或等待正在更新的资源")
	}
	defer e.resourceGate.Unlock()
	e.mu.Lock()
	p := e.profiles.active()
	active := e.active
	if r.ID != p.ID || r.Revision == nil || *r.Revision != p.Revision {
		e.mu.Unlock()
		return nil, errChangedCatalog
	}
	if r.Group == "set" {
		if e.shared != nil && active != nil {
			e.mu.Unlock()
			return nil, errors.New("请先断开 VPN 再更新本地规则集")
		}
		i := slices.IndexFunc(p.Policy.Sets, func(s localSet) bool { return s.Name == r.Value && !s.Disabled && validURL(s.URL) })
		if i < 0 {
			e.mu.Unlock()
			return nil, errChangedCatalog
		}
		s := p.Policy.Sets[i]
		e.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return e.syncSet(ctx, setKey{p.ID, s.Name, s.URL}, &p.Revision)
	}
	src := e.resourceSource(r.Group, r.Value)
	if src == nil || src.VehicleType() != P.HTTP {
		e.mu.Unlock()
		return nil, errors.New("请先连接，再更新远程资源")
	}
	e.mu.Unlock()
	err := src.Update()
	e.mu.Lock()
	defer e.mu.Unlock()
	if active != e.active || e.profiles.Current != p.ID || e.profiles.active().Revision != p.Revision {
		return nil, errChangedCatalog
	}
	if err != nil {
		return nil, errors.New("资源更新失败，请检查网络和文件格式")
	}
	return map[string]bool{"ok": true}, nil
}
