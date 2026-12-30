package engine

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/config"
	"go.yaml.in/yaml/v3"
)

// Locations are one-based. Only fixed codes and numbers may cross the bridge.
// A YAML/core error can contain an entire credential, rule or subscription URL.
type editorIssue struct {
	Code    string `json:"code"`
	Section string `json:"section,omitempty"`
	Item    int    `json:"item,omitempty"`
	Field   string `json:"field,omitempty"`
	Line    int    `json:"line,omitempty"`
	Decoded bool   `json:"decoded,omitempty"`
}

type editorFault struct {
	cause  error
	detail editorIssue
}

func (e *editorFault) Error() string { return e.cause.Error() }
func (e *editorFault) Unwrap() error { return e.cause }

func atItem(cause error, code, section string, index int, field string) error {
	return &editorFault{cause, editorIssue{Code: code, Section: section, Item: index + 1, Field: field}}
}

var yamlLine = regexp.MustCompile(`(?m)^(?:yaml: |  )?line ([0-9]+):`)
var corePosition = regexp.MustCompile(`^(proxy |rules\[|proxy group |proxy group\[)([0-9]+)(?:\]?:|\] \[)`)

func yamlFailure(source string, err error) error {
	issue := editorIssue{Code: "yaml"}
	if pos := yamlLine.FindStringSubmatch(err.Error()); pos != nil {
		issue.Line, _ = strconv.Atoi(pos[1])
		issue.Line = min(issue.Line, 1+strings.Count(source, "\n"))
	}
	switch {
	case strings.Contains(err.Error(), "already defined"):
		issue.Code = "key"
	case strings.Contains(err.Error(), "cannot unmarshal"):
		issue.Code = "shape"
	case strings.Contains(err.Error(), "expected ',' or ']'"), strings.Contains(err.Error(), "expected ',' or '}'"):
		issue.Code = "bracket"
	}
	i := 0
	for line := range strings.SplitSeq(source, "\n") {
		i++
		if strings.HasPrefix(strings.TrimLeft(line, " "), "\t") {
			issue.Code, issue.Line = "tab", i
			break
		}
	}
	return &editorFault{errors.New("YAML 格式有误，请检查缩进、模式和字段类型"), issue}
}

// Some adapters defer port validation until dial time. Check conventional
// single-port protocols only. Port hopping and multi-peer formats have their
// own validation in mihomo.
func checkNodePorts(nodes []map[string]any) error {
	for i, node := range nodes {
		switch node["type"] {
		case "ss", "ssr", "vmess", "vless", "trojan", "socks5", "http", "tuic", "anytls":
		default:
			continue
		}
		v, exists := node["port"]
		if !exists {
			continue
		} // Let the adapter resolve alternate spelling and required fields.
		var port int
		switch n := v.(type) {
		case string:
			port, _ = strconv.Atoi(strings.TrimSpace(n))
		case int:
			port = n
		case float64:
			if n == float64(int(n)) {
				port = int(n)
			}
		}
		if port < 1 || port > 65535 {
			return atItem(errCoreConfig, "port", "proxies", i, "port")
		}
	}
	return nil
}

// Resolve the core's item index while its effective config is available. Group
// sorting and local rule overrides can change the order relative to the draft.
func coreFailure(raw *config.RawConfig, p Profile, err error) error {
	msg := err.Error()
	pos := corePosition.FindStringSubmatch(msg)
	if pos != nil {
		i, problem := strconv.Atoi(pos[2])
		if problem != nil {
			return errCoreConfig
		}
		switch pos[1] {
		case "proxy ":
			if i >= len(raw.Proxy) {
				return errCoreConfig
			}
			n := raw.Proxy[i]
			_, unset, _ := strings.Cut(msg, "has unset fields: ")
			for _, field := range []string{"type", "name", "server", "port", "password", "uuid", "cipher"} {
				if n[field] == nil && (field == "type" || strings.Contains(", "+unset+",", ", "+field+",")) {
					return atItem(errCoreConfig, "missing", "proxies", i, field)
				}
			}
			if strings.Contains(msg, "unsupport proxy type") {
				return atItem(errCoreConfig, "protocol", "proxies", i, "type")
			}
			if _, ok := n["port"]; ok && (strings.Contains(msg, "'port'") || strings.Contains(msg, "invalid port")) {
				return atItem(errCoreConfig, "port", "proxies", i, "port")
			}
			return atItem(errCoreConfig, "node", "proxies", i, "")
		case "rules[":
			if len(p.Policy.Muted)+len(p.Policy.Extra)+len(p.Policy.Sets) > 0 || i >= len(raw.Rule) {
				return atItem(errCoreConfig, "override", "rules", -1, "")
			}
			code := "rule"
			if strings.Contains(msg, "not found") {
				code = "reference"
			}
			return atItem(errCoreConfig, code, "rules", i, "")
		default:
			if i < len(raw.ProxyGroup) {
				// For a sorted group, prefer its original name over the new index.
				if name, ok := raw.ProxyGroup[i]["name"].(string); ok {
					if source, problem := config.UnmarshalRawConfig([]byte(p.YAML)); problem == nil {
						for j, g := range source.ProxyGroup {
							if g["name"] == name {
								return atItem(errCoreConfig, "group", "proxy-groups", j, "")
							}
						}
					}
				} else {
					return atItem(errCoreConfig, "missing", "proxy-groups", i, "name")
				}
			}
			return atItem(errCoreConfig, "group", "proxy-groups", -1, "")
		}
	}
	if strings.Contains(msg, "duplicate name") {
		seen := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "COMPATIBLE": true, "PASS": true, "PASS-RULE": true}
		for i, n := range raw.Proxy {
			name, _ := n["name"].(string)
			if seen[name] {
				return atItem(errCoreConfig, "duplicate", "proxies", i, "name")
			}
			seen[name] = true
		}
		if original, problem := config.UnmarshalRawConfig([]byte(p.YAML)); problem == nil {
			for i, g := range original.ProxyGroup {
				name, _ := g["name"].(string)
				if seen[name] {
					return atItem(errCoreConfig, "duplicate", "proxy-groups", i, "name")
				}
				seen[name] = true
			}
		}
		return atItem(errCoreConfig, "duplicate", "proxy-groups", -1, "")
	}
	if strings.HasPrefix(msg, "DNS ") || strings.HasPrefix(msg, "dns.") || strings.Contains(msg, "nameserver") {
		return atItem(errCoreConfig, "dns", "dns", -1, "")
	}
	return errCoreConfig
}

func yamlField(n *yaml.Node, name string) *yaml.Node {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == name {
				return n.Content[i+1]
			}
		}
	}
	return nil
}

func (d *editorIssue) locate(source string) {
	if d.Section == "" || d.Line != 0 || d.Decoded || len(source) > MaxProfile {
		return
	}
	// Only resolve positions in the text the user can actually edit.
	if !strings.Contains(source, ":") {
		d.Decoded = true
		return
	}
	if d.Section == "proxies" && d.Item > 0 {
		index := 0
		i := 0
		for line := range strings.SplitSeq(source, "\n") {
			i++
			s := strings.TrimSpace(line)
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			scheme, _, ok := strings.Cut(s, "://")
			if !ok || strings.ContainsAny(scheme, " :\t") {
				break
			}
			index++
			if index == d.Item {
				d.Line = i
				d.Section = "links"
				return
			}
		}
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(source), &doc) != nil || len(doc.Content) == 0 {
		return
	}
	node := yamlField(doc.Content[0], d.Section)
	if node == nil {
		return
	}
	if d.Item > 0 {
		if node.Kind != yaml.SequenceNode || d.Item > len(node.Content) {
			return
		}
		node = node.Content[d.Item-1]
	}
	if field := yamlField(node, d.Field); d.Field != "" && field != nil {
		node = field
	}
	d.Line = node.Line
}

// Attach details only to interactive editing. Keep background refresh, tray,
// diagnostics, logs and older clients on the existing stable error contract.
func editorDetail(req Request, err error) *editorIssue {
	var source string
	switch req.Action {
	case "editNodes", "repairIndent", "parseImport", "previewImport":
		source = req.Value
	case "save", "add":
		source = req.Profile.YAML
	case "download", "appendNodes", "previewAppend", "mergeDraft":
	default:
		return nil
	}
	var d editorIssue
	var fault *editorFault
	var fetch *fetchError
	switch {
	case errors.As(err, &fault):
		d = fault.detail
	case errors.Is(err, errMissingEndpoint):
		d.Code = "emptyNodes"
	case errors.Is(err, errStoreGuard):
		d.Code = "direct"
	case errors.Is(err, errStoreRoute):
		d.Code = "route"
	case errors.Is(err, errStoreNode):
		d.Code = "secure"
	case errors.Is(err, invalidLinks):
		d.Code = "link"
	case errors.Is(err, errCoreConfig):
		d.Code = "config"
	case errors.As(err, &fetch):
		d.Code = "fetch-" + fetch.category
	default:
		return nil
	}
	if source != "" {
		if !strings.Contains(source, ":") && (d.Code == "shape" || d.Code == "yaml" || d.Code == "bracket" || d.Code == "tab" || d.Code == "key") {
			if decoded, problem := parseImport(source, false); problem == nil && decoded.Format == "Base64 YAML" {
				d.Decoded = true
			} else {
				d.Code = "encoding"
				d.Line = 0
			}
		}
		d.locate(source)
	}
	return &d
}
