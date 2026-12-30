package engine

import (
	"errors"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/config"
)

type customRule struct {
	Text     string `json:"text"`
	Disabled bool   `json:"disabled,omitempty"`
}
type localPolicy struct {
	DNSMode    string       `json:"dnsMode,omitempty"`
	StrictDNS  bool         `json:"strictDNS,omitempty"`
	Fallback   []string     `json:"fallback,omitempty"`
	Sets       []localSet   `json:"sets,omitempty"`
	Muted      []string     `json:"muted,omitempty"`
	Extra      []customRule `json:"extra,omitempty"`
	IPv6       *bool        `json:"ipv6,omitempty"`
	Concurrent *bool        `json:"concurrent,omitempty"`
	Unified    *bool        `json:"unified,omitempty"`
	Sniff      *bool        `json:"sniff,omitempty"`
	DNS        []string     `json:"dns,omitempty"`
}

func (o localPolicy) apply(r *config.RawConfig) error {
	if len(o.Extra) > 500 || len(o.DNS) > 8 {
		return errors.New("最多支持 500 条本地规则和 8 个 DNS 服务器")
	}
	prefix := make([]string, 0, len(o.Extra))
	for _, rule := range o.Extra {
		line := strings.TrimSpace(rule.Text)
		if line == "" || len(line) > 2048 || strings.ContainsAny(line, "\r\n") {
			return errors.New("每条规则需为单行且不超过 2048 字节")
		}
		if !rule.Disabled {
			prefix = append(prefix, line)
		}
	}
	prefix, err := o.addSets(r, prefix)
	if err != nil {
		return err
	}
	if len(o.Muted) > 500 {
		return errors.New("最多可停用 500 条原始规则")
	}
	muted := make(map[string]bool, len(o.Muted))
	for _, line := range o.Muted {
		muted[line] = true
	}
	for _, line := range r.Rule {
		if !muted[line] {
			prefix = append(prefix, line)
		}
	}
	if len(prefix) == 0 {
		return errors.New("请至少保留一条生效的规则")
	}
	r.Rule = prefix
	for field, val := range map[*bool]*bool{&r.IPv6: o.IPv6, &r.TCPConcurrent: o.Concurrent, &r.UnifiedDelay: o.Unified, &r.Sniffer.Enable: o.Sniff} {
		if val != nil {
			*field = *val
		}
	}
	if len(o.DNS) > 0 {
		for _, addr := range o.DNS {
			if len(addr) > 512 || strings.TrimSpace(addr) == "" || strings.ContainsAny(addr, "\r\n") {
				return errors.New("无效的 DNS 服务器地址")
			}
		}
		r.DNS.Enable = true
		r.DNS.NameServer = slices.Clone(o.DNS)
	}
	return o.dnsOptions(r)
}

type policyView struct {
	Providers []providerSummary `json:"providers,omitempty"`
	ID        string            `json:"id"`
	Revision  uint64            `json:"revision"`
	Policy    localPolicy       `json:"policy"`
	Rules     []string          `json:"rules"`
	Targets   []string          `json:"targets"`
}

func (e *Engine) policy(r Request, p Profile) (any, error) {
	if r.Action == "policy" {
		// Expose only the routing lines and target names, never the original YAML.
		view := policyView{ID: p.ID, Revision: p.Revision, Policy: p.Policy, Targets: []string{"DIRECT", "REJECT"}}
		p.Policy = localPolicy{}
		raw, err := p.prepare(false)
		if err != nil {
			return nil, err
		}
		view.Rules = raw.Rule
		view.Providers = providers(raw)
		for _, set := range [][]map[string]any{raw.ProxyGroup, raw.Proxy} {
			for _, entry := range set {
				if name, ok := entry["name"].(string); ok && name != "" {
					view.Targets = append(view.Targets, name)
				}
			}
		}
		return view, nil
	}
	if r.ID != p.ID || r.Revision == nil || *r.Revision != p.Revision {
		return nil, errors.New("配置已切换或更新，请重新加载规则")
	}
	p.Policy = r.Profile.Policy
	cfg, err := e.prepareChange(&p, e.active != nil)
	if err != nil {
		return nil, err
	}
	p.Revision++
	if err = e.save(p); err != nil {
		release(cfg)
		return nil, err
	}
	if e.active != nil {
		e.apply(cfg, p)
	} else {
		release(cfg)
	}
	e.events.add("info", "客户端", "已应用本地规则和覆写")
	return e.state(p), nil
}
