package engine

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/metacubex/mihomo/config"
)

// Never include raw rules, server settings, DNS addresses or provider URLs in a diff.
type profileImpact struct {
	Added     nodeDelta `json:"added"`
	Removed   nodeDelta `json:"removed"`
	Changed   nodeDelta `json:"changed"`
	Before    int       `json:"before"`
	After     int       `json:"after"`
	NewRules  int       `json:"newRules"`
	LostRules int       `json:"lostRules"`
	Order     bool      `json:"order"`
	DNS       bool      `json:"dns"`
	Overrides bool      `json:"overrides"`
	Providers bool      `json:"providers"`
	SubRules  bool      `json:"subRules"`
	Stars     int       `json:"stars"`
	Choices   int       `json:"choices"`
	Watches   int       `json:"watches"`
	Orphans   int       `json:"orphans"`
}

func groupsByName(raw *config.RawConfig) map[string]map[string]any {
	groups := map[string]map[string]any{}
	for _, row := range raw.ProxyGroup {
		if name, ok := row["name"].(string); ok {
			groups[name] = row
		}
	}
	return groups
}
func stringList(val any) []string {
	if v, ok := val.([]string); ok {
		return v
	}
	var result []string
	if list, ok := val.([]any); ok {
		for _, x := range list {
			if v, ok := x.(string); ok {
				result = append(result, v)
			}
		}
	}
	return result
}
func calculateImpact(p, q Profile, mobile bool) *profileImpact {
	a, err := p.prepare(mobile)
	if err != nil {
		return nil
	}
	b, err := q.prepare(mobile)
	if err != nil {
		q.Policy = localPolicy{}
		b, err = q.prepare(mobile)
		if err != nil {
			return nil
		}
	}
	x, y := groupsByName(a), groupsByName(b)
	d := &profileImpact{Before: len(a.Rule), After: len(b.Rule), DNS: !reflect.DeepEqual(a.DNS, b.DNS) || !reflect.DeepEqual(a.Hosts, b.Hosts), Overrides: len(p.Policy.DNS) > 0 || p.Policy.DNSMode != "" || len(p.Policy.Fallback) > 0 || p.Policy.StrictDNS, Providers: !reflect.DeepEqual(a.ProxyProvider, b.ProxyProvider) || !reflect.DeepEqual(a.RuleProvider, b.RuleProvider), SubRules: !reflect.DeepEqual(a.SubRules, b.SubRules)}
	for _, name := range slices.Sorted(maps.Keys(x)) {
		if y[name] == nil {
			d.Removed.add(name)
		} else if !reflect.DeepEqual(x[name], y[name]) {
			d.Changed.add(name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(y)) {
		if x[name] == nil {
			d.Added.add(name)
		}
	}
	rules := map[string]int{}
	for _, line := range a.Rule {
		rules[line]++
	}
	for _, line := range b.Rule {
		rules[line]--
	}
	for _, delta := range rules {
		if delta > 0 {
			d.LostRules += delta
		} else {
			d.NewRules -= delta
		}
	}
	d.Order = d.NewRules+d.LostRules == 0 && !slices.Equal(a.Rule, b.Rule)
	old, next := nodeIndex(a), nodeIndex(b)
	for _, name := range p.Favorites {
		if old[name] != nil && next[name] == nil {
			d.Stars++
		}
	}
	for group, node := range p.Selected {
		g := y[group]
		if group == "GLOBAL" {
			if old[node] != nil && next[node] == nil || x[node] != nil && y[node] == nil {
				d.Choices++
			}
			continue
		}
		if g == nil || g["type"] != "select" || old[node] != nil && next[node] == nil || x[node] != nil && y[node] == nil ||
			(!slices.Contains(stringList(g["proxies"]), node) && len(stringList(g["use"])) == 0 && g["include-all"] != true && g["include-all-proxies"] != true && g["include-all-providers"] != true) {
			d.Choices++
		}
	}
	for _, w := range p.watches() {
		if w.Group != "GLOBAL" && y[w.Group]["type"] != "select" {
			d.Watches++
		}
	}
	for _, r := range p.Policy.Extra {
		if r.Disabled {
			continue
		}
		fields := strings.Split(r.Text, ",")
		n := len(fields) - 1
		if strings.TrimSpace(fields[n]) == "no-resolve" {
			n--
		}
		if n < 1 {
			continue
		}
		target := strings.TrimSpace(fields[n])
		if (x[target] != nil || old[target] != nil) && next[target] == nil && y[target] == nil {
			d.Orphans++
		}
	}
	for _, s := range p.Policy.Sets {
		if !s.Disabled && (x[s.Target] != nil || old[s.Target] != nil) && y[s.Target] == nil && next[s.Target] == nil {
			d.Orphans++
		}
	}
	return d
}
func (e *Engine) compareProfiles(r Request) (any, error) {
	a, b := e.profiles.index(r.ID), e.profiles.index(r.Value)
	if r.ID == "" || r.Value == "" || a < 0 || b < 0 || a == b {
		return nil, errChangedCatalog
	}
	p, q := e.profiles.Entries[a], e.profiles.Entries[b]
	d, err := compareSources(p.YAML, q.YAML, true)
	if err != nil {
		return nil, err
	}
	d.Impact = calculateImpact(p, q, e.mobile)
	return d, nil
}
