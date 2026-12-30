package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/metacubex/mihomo/common/yaml"
	"github.com/metacubex/mihomo/config"
)

// Keep user-managed sets as snapshots in the per-profile overlay. Pulling a
// remote source updates only the editor, never the currently running rules.
type localSet struct {
	Hours    int      `json:"hours,omitempty"`
	Name     string   `json:"name"`
	Behavior string   `json:"behavior"`
	Target   string   `json:"target"`
	Disabled bool     `json:"disabled,omitempty"`
	URL      string   `json:"url,omitempty"`
	Updated  int64    `json:"updated,omitempty"`
	Entries  []string `json:"entries"`
}
type providerSummary struct {
	Name     string `json:"name"`
	Behavior string `json:"behavior"`
	Remote   bool   `json:"remote"`
}

func providers(raw *config.RawConfig) []providerSummary {
	var list []providerSummary
	for name, v := range raw.RuleProvider {
		behavior, _ := v["behavior"].(string)
		list = append(list, providerSummary{name, behavior, v["type"] == "http"})
	}
	slices.SortFunc(list, func(a, b providerSummary) int { return strings.Compare(a.Name, b.Name) })
	return list
}
func (e *Engine) fetchSet(address string) (localSet, error) {
	if !validURL(address) || len(address) > 8192 {
		return localSet{}, errors.New("请输入有效的 HTTPS 规则集地址")
	}
	data, err := e.download(context.Background(), address)
	if err != nil {
		return localSet{}, errors.New("无法读取规则集，请检查 HTTPS 地址和网络")
	}
	lines, err := setEntries(data.YAML)
	if err != nil {
		return localSet{}, err
	}
	return localSet{Entries: lines, URL: address, Updated: time.Now().Unix()}, nil
}
func setEntries(input string) ([]string, error) {
	if len(input) > MaxProfile {
		return nil, errors.New("规则集超过 2 MiB")
	}
	src := strings.TrimPrefix(input, "\ufeff")
	lines := strings.Split(src, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || line == "---" {
			continue
		}
		if strings.HasPrefix(line, "payload:") || strings.HasPrefix(line, "rules:") || strings.HasPrefix(line, "{") {
			var doc struct {
				Payload []string `yaml:"payload"`
				Rules   []string `yaml:"rules"`
			}
			if yaml.Unmarshal([]byte(src), &doc) != nil {
				return nil, errors.New("规则集 YAML 格式有误")
			}
			lines = doc.Payload
			if lines == nil {
				lines = doc.Rules
			}
		}
		break
	}
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) > 2048 || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			return nil, errors.New("每条规则需为单行，长度不超过 2048 字节")
		}
		result = append(result, line)
	}
	if len(result) == 0 || len(result) > 50000 {
		return nil, errors.New("请提供 1 至 50000 条规则，支持文本和 YAML payload")
	}
	return result, nil
}
func (o localPolicy) addSets(raw *config.RawConfig, prefix []string) ([]string, error) {
	if len(o.Sets) > 64 {
		return nil, errors.New("最多支持 64 个本地规则集")
	}
	if len(o.Sets) == 0 {
		return prefix, nil
	}
	seen := make(map[string]bool)
	size := 0
	if raw.RuleProvider == nil {
		raw.RuleProvider = make(map[string]map[string]any)
	}
	for _, s := range o.Sets {
		if s.Name == "" || len([]rune(s.Name)) > 64 || strings.TrimSpace(s.Name) != s.Name || strings.ContainsAny(s.Name, ",()") || strings.IndexFunc(s.Name, unicode.IsControl) >= 0 {
			return nil, errors.New("规则集名称需为 1–64 个字符，不能包含逗号或括号")
		}
		if seen[s.Name] || raw.RuleProvider[s.Name] != nil {
			return nil, fmt.Errorf("规则集「%s」与已有名称重复", s.Name)
		}
		seen[s.Name] = true
		if s.Target == "" || strings.ContainsAny(s.Target, ",\r\n") {
			return nil, errors.New("请选择规则集目标策略")
		}
		if !allowedInterval(s.Hours) || (s.Hours != 0 && s.URL == "") {
			return nil, errors.New("定时更新需要有效的规则集地址和更新间隔")
		}
		if s.URL != "" && (!validURL(s.URL) || len(s.URL) > 8192) {
			return nil, errors.New("规则集地址必须使用 HTTPS")
		}
		if len(s.Entries) == 0 || len(s.Entries) > 50000 {
			return nil, errors.New("每个规则集需包含 1 至 50000 条规则")
		}
		for i, line := range s.Entries {
			size += len(line) + 1
			if size > MaxProfile {
				return nil, errors.New("当前配置的本地规则集合计超过 2 MiB")
			}
			valid := line != "" && len(line) <= 2048 && strings.TrimSpace(line) == line && strings.IndexFunc(line, unicode.IsControl) < 0
			switch s.Behavior {
			case "domain":
				valid = valid && !strings.ContainsAny(line, " /,:#") && strings.Trim(line, "+.*") != ""
			case "ipcidr":
				_, err := netip.ParsePrefix(line)
				valid = valid && err == nil
			case "classical":
				kind, content, found := strings.Cut(line, ",")
				valid = valid && found && content != "" && kind != "" && kind != "MATCH" && kind != "RULE-SET" && kind != "SUB-RULE"
			default:
				return nil, errors.New("不支持的规则集类型")
			}
			if !valid {
				return nil, fmt.Errorf("规则集「%s」第 %d 行格式有误", s.Name, i+1)
			}
		}
		if s.Disabled {
			continue
		}
		raw.RuleProvider[s.Name] = map[string]any{"type": "inline", "behavior": s.Behavior, "payload": s.Entries}
		prefix = append(prefix, "RULE-SET,"+s.Name+","+s.Target)
	}
	return prefix, nil
}
