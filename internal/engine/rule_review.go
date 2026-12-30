package engine

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	R "github.com/metacubex/mihomo/rules"
	RC "github.com/metacubex/mihomo/rules/common"
)

type ruleNotice struct {
	Line    int    `json:"line"`
	Earlier int    `json:"earlier"`
	Kind    string `json:"kind"`
}
type ruleReport struct {
	Extra    []customRule `json:"extra,omitempty"`
	Added    int          `json:"added"`
	Repeated int          `json:"repeated"`
	Notices  []ruleNotice `json:"notices"`
	Total    int          `json:"total"`
}

func analyzeRules(items []customRule) []ruleNotice {
	notices := []ruleNotice{}
	type first struct {
		line   int
		target string
	}
	seen := map[string]first{}
	suffix := map[string]int{}
	terminal := 0
	for i, rule := range items {
		if rule.Disabled {
			continue
		}
		tp, v, target, params := RC.ParseRulePayload(rule.Text, true)
		domain := tp == "DOMAIN" || tp == "DOMAIN-SUFFIX"
		if domain || tp == "DOMAIN-KEYWORD" {
			v = strings.ToLower(v)
		}
		key := tp + "\x00" + v + "\x00" + strings.Join(params, "\x00")
		kind := ""
		earlier := 0
		if prev, ok := seen[key]; ok {
			earlier = prev.line
			kind = "duplicate"
			if target != prev.target {
				kind = "conflict"
			}
		} else if terminal > 0 {
			earlier = terminal
			kind = "shadow"
		} else if domain {
			for part := v; part != ""; {
				if n := suffix[part]; n != 0 && (earlier == 0 || n < earlier) {
					earlier = n
					kind = "shadow"
				}
				_, part, _ = strings.Cut(part, ".")
			}
		}
		if kind != "" {
			notices = append(notices, ruleNotice{i + 1, earlier, kind})
			continue
		}
		seen[key] = first{i + 1, target}
		if tp == "DOMAIN-SUFFIX" {
			suffix[v] = i + 1
		}
		if tp == "MATCH" {
			terminal = i + 1
		}
	}
	return notices
}

// The draft uses the same offline validator as saving a stopped profile.
// No policy is committed, no DNS lookup is issued and no proxy is selected.
func (e *Engine) reviewRules(r Request, p Profile) (any, error) {
	if r.ID != p.ID || r.Revision == nil || *r.Revision != p.Revision {
		return nil, errors.New("配置已切换或更新，请重新加载规则")
	}
	p.Policy = r.Profile.Policy
	var report ruleReport
	if r.Action == "importRules" {
		lines, err := setEntries(r.Value)
		if err != nil {
			return nil, err
		}
		existing := map[string]bool{}
		for _, v := range p.Policy.Extra {
			existing[strings.TrimSpace(v.Text)] = true
		}
		for _, line := range lines {
			if existing[line] {
				report.Repeated++
				continue
			}
			existing[line] = true
			report.Extra = append(report.Extra, customRule{Text: line})
			if len(report.Extra)+len(p.Policy.Extra) > 500 {
				return nil, errors.New("最多支持 500 条本地规则和 8 个 DNS 服务器")
			}
		}
		report.Added = len(report.Extra)
		p.Policy.Extra = append(slices.Clone(p.Policy.Extra), report.Extra...)
	}
	cfg, err := e.prepareChange(&p, false)
	if err != nil {
		return nil, err
	}
	release(cfg)
	raw, err := p.prepare(e.mobile)
	if err != nil {
		return nil, err
	}
	if r.Action == "traceRules" {
		return traceRules(r, raw.Rule, p.Policy)
	}
	report.Total = len(raw.Rule)
	report.Notices = analyzeRules(p.Policy.Extra)
	return report, nil
}

type traceReport struct {
	Matched      int    `json:"matched"`
	Line         string `json:"line,omitempty"`
	Target       string `json:"target,omitempty"`
	Checked      int    `json:"checked"`
	Unknown      int    `json:"unknown"`
	FirstUnknown int    `json:"firstUnknown,omitempty"`
}

// Restrict simulations to predicates that do not consult the process, files,
// providers or DNS. Unknown preceding predicates make the result provisional.
func offlineMatch(meta *C.Metadata, tp, payload string, params []string) (hit, known bool) {
	switch tp {
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-REGEX", "DOMAIN-WILDCARD", "MATCH", "DST-PORT", "NETWORK":
	case "IP-CIDR", "IP-CIDR6", "IP-SUFFIX":
		if slices.Contains(params, "src") {
			return false, false
		}
		if !meta.DstIP.IsValid() {
			return false, slices.Contains(params, "no-resolve")
		}
	default:
		return false, false
	}
	rule, err := R.ParseRule(tp, payload, "DIRECT", params, nil)
	if err != nil {
		return false, false
	}
	hit, _ = rule.Match(meta, C.RuleMatchHelper{})
	return hit, true
}

func offlineSet(m *C.Metadata, set localSet, params []string) (bool, bool) {
	if slices.Contains(params, "src") {
		return false, false
	}
	switch set.Behavior {
	case "domain":
		var domains trie.DomainSetBuilder
		for _, s := range set.Entries {
			if err := domains.Insert(s); err != nil {
				return false, false
			}
		}
		return domains.Build().Has(m.Host), true
	case "ipcidr":
		if !m.DstIP.IsValid() {
			return false, slices.Contains(params, "no-resolve")
		}
		for _, s := range set.Entries {
			if prefix, err := netip.ParsePrefix(s); err == nil && prefix.Contains(m.DstIP) {
				return true, true
			}
		}
		return false, true
	case "classical":
		certain := true
		for _, s := range set.Entries {
			tp, v, _, flags := RC.ParseRulePayload(s, false)
			hit, known := offlineMatch(m, tp, v, flags)
			if hit {
				return true, true
			}
			certain = certain && known
		}
		return false, certain
	}
	return false, false
}
func traceRules(r Request, rules []string, policy localPolicy) (traceReport, error) {
	var out traceReport
	host := strings.TrimSpace(r.Value)
	port := r.Profile.Port
	if host == "" || len(host) > 253 || port < 1 || port > 65535 || (r.Target != "tcp" && r.Target != "udp") || strings.IndexFunc(host, unicode.IsControl) >= 0 {
		return out, errors.New("请输入域名或 IP、有效端口和网络类型")
	}
	m := &C.Metadata{NetWork: C.TCP, DstPort: uint16(port)}
	if r.Target == "udp" {
		m.NetWork = C.UDP
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		m.DstIP = addr.Unmap()
	} else {
		if strings.ContainsAny(host, "/:?#\x40 \\") || strings.IndexFunc(host, unicode.IsSpace) >= 0 {
			return out, errors.New("仅填写域名或 IP，不含协议、路径与端口")
		}
		m.Host = strings.ToLower(strings.TrimSuffix(host, "."))
		if m.Host == "" {
			return out, errors.New("请输入域名或 IP、有效端口和网络类型")
		}
	}
	sets := map[string]localSet{}
	for _, set := range policy.Sets {
		if !set.Disabled {
			sets[set.Name] = set
		}
	}
	type answer struct{ hit, known bool }
	cache := map[string]answer{}
	for i, line := range rules {
		tp, v, target, params := RC.ParseRulePayload(line, true)
		hit, known := false, false
		if tp == "RULE-SET" {
			if set, ok := sets[v]; ok {
				k := v + "\x00" + strings.Join(params, "\x00")
				if res, ok := cache[k]; ok {
					hit, known = res.hit, res.known
				} else {
					hit, known = offlineSet(m, set, params)
					cache[k] = answer{hit, known}
				}
			}
		} else {
			hit, known = offlineMatch(m, tp, v, params)
		}
		out.Checked++
		if !known {
			out.Unknown++
			if out.FirstUnknown == 0 {
				out.FirstUnknown = i + 1
			}
			continue
		}
		if hit {
			out.Matched = i + 1
			out.Line = line
			out.Target = target
			break
		}
	}
	return out, nil
}
