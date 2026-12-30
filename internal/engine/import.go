package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/common/convert"
	"github.com/metacubex/mihomo/common/yaml"
)

type importPreview struct {
	NodesOnly  bool   `json:"nodesOnly,omitempty"`
	Duplicates int    `json:"duplicates,omitempty"`
	YAML       string `json:"yaml,omitempty"`
	URL        string `json:"url,omitempty"`
	Count      int    `json:"count,omitempty"`
	Format     string `json:"format"`
	Name       string `json:"name,omitempty"`
}

var invalidLinks = errors.New("无法解析全部节点链接，请检查格式和协议，未导入任何节点")

// Only explicit, unambiguous per-link flags may turn off verification.
// Some converters synthesize a true default (notably for SOCKS).
var certKeys = []string{"allowInsecure", "insecure", "skip-cert-verify", "skipCertVerify", "allow_insecure"}

func linkCertFlag(values url.Values) (bool, error) {
	var seen, skip bool
	for _, key := range certKeys {
		for _, value := range values[key] {
			flag, err := strconv.ParseBool(value)
			if err != nil || (seen && flag != skip) {
				return false, invalidLinks
			}
			seen, skip = true, flag
		}
	}
	return skip, nil
}

func decodeImport(src string) (string, bool) {
	if !strings.Contains(src, ":") {
		compact := strings.Join(strings.Fields(src), "")
		if raw, problem := convert.TryDecodeBase64(compact); problem == nil && utf8.Valid(raw) && strings.Contains(string(raw), ":") {
			return strings.TrimPrefix(string(raw), "\ufeff"), true
		}
	}
	return src, false
}

// Parse locally. A subscription address is only returned to the editor for
// explicit review. Never follow URLs embedded in downloaded data.
func parseImport(input string, allowAddress bool) (out importPreview, err error) {
	defer func() {
		if recover() != nil {
			out = importPreview{}
			err = invalidLinks
		}
	}()
	if len(input) > MaxProfile || !utf8.ValidString(input) {
		return out, errors.New("请使用 2 MiB 以内的 UTF-8 配置")
	}
	src := strings.TrimSpace(strings.TrimPrefix(input, "\ufeff"))
	if src == "" {
		return out, errors.New("导入内容为空")
	}
	src, encoded := decodeImport(src)
	if encoded {
		src = strings.TrimSpace(src)
	}
	if allowAddress && len(src) <= 32768 {
		if address, problem := InstallAddress(src); problem == nil {
			return importPreview{URL: address, Format: "HTTPS 订阅"}, nil
		}
	}
	header := strings.ToLower(src[:min(len(src), 32)])
	if strings.HasPrefix(header, "<!doctype html") || strings.HasPrefix(header, "<html") {
		return out, &editorFault{errors.New("收到的是网页，请检查订阅地址"), editorIssue{Code: "html", Decoded: encoded}}
	}
	if strings.HasPrefix(src, "{") || strings.HasPrefix(src, "[") {
		if preview, recognized, problem := parseOutbounds(src, encoded); recognized {
			return preview, problem
		}
	}
	var links []string
	var lines []int
	var skipCert []bool
	offset := 0
	if !encoded {
		offset = strings.Count(input[:strings.Index(input, src)], "\n")
	}
	invalid := func(code string, idx, line int) error {
		return &editorFault{invalidLinks, editorIssue{Code: code, Section: "links", Item: idx + 1, Line: offset + line, Decoded: encoded}}
	}
	for i, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		scheme, _, found := strings.Cut(line, "://")
		if len(links) == 0 && (!found || strings.ContainsAny(scheme, " :\t")) {
			if !encoded {
				return importPreview{YAML: input, Format: "YAML"}, nil
			}
			return importPreview{YAML: src, Format: "Base64 YAML"}, nil
		}
		if !found || len(line) > 65536 || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			return out, invalid("link", len(links), i+1)
		}
		switch strings.ToLower(scheme) {
		case "ss", "ssr", "vmess", "vless", "trojan", "socks", "socks5", "socks5h", "hysteria", "hysteria2", "hy2", "tuic", "anytls":
		default:
			return out, invalid("scheme", len(links), i+1)
		}
		beforeFragment, _, _ := strings.Cut(line, "#")
		_, query, _ := strings.Cut(beforeFragment, "?")
		flags, _ := url.ParseQuery(query)
		if strings.EqualFold(scheme, "vmess") {
			// V2RayN exports use both Base64 alphabets. The core expects
			// standard Base64 and a ps field even when the name is omitted.
			_, body, _ := strings.Cut(line, "://")
			if !strings.Contains(body, "@") {
				raw, problem := convert.TryDecodeBase64(body)
				var doc map[string]json.RawMessage
				if problem != nil || json.Unmarshal(raw, &doc) != nil || doc == nil {
					return out, invalid("link", len(links), i+1)
				}
				for _, key := range certKeys {
					if raw, ok := doc[key]; ok {
						flags.Add(key, strings.Trim(string(raw), `"`))
					}
				}
				if doc["ps"] == nil {
					doc["ps"] = json.RawMessage(`""`)
					raw, _ = json.Marshal(doc)
				}
				line = "vmess://" + base64.StdEncoding.EncodeToString(raw)
			}
		}
		skip, problem := linkCertFlag(flags)
		if problem != nil {
			return out, invalid("certificate", len(links), i+1)
		}
		skipCert = append(skipCert, skip)
		lines = append(lines, i+1)
		links = append(links, line)
		if len(links) > 4096 {
			return out, errors.New("一次最多导入 4096 条链接")
		}
	}
	if len(links) == 0 {
		return out, invalidLinks
	}
	nodes, err := convert.ConvertsV2Ray([]byte(strings.Join(links, "\n")))
	if err != nil || len(nodes) != len(links) {
		// Only failed lists pay for finding the first rejected link. Keep
		// the all-or-nothing result even when preceding links were valid.
		for i, link := range links {
			one, problem := convert.ConvertsV2Ray([]byte(link))
			if problem != nil || len(one) != 1 {
				return out, invalid("link", i, lines[i])
			}
		}
		return out, invalidLinks
	}
	for i, node := range nodes {
		if node["server"] == nil || node["server"] == "" || node["port"] == nil || node["port"] == "" {
			return out, invalid("link", i, lines[i])
		}
		switch node["type"] {
		case "vless", "vmess":
			if id, ok := node["uuid"].(string); !ok || strings.TrimSpace(id) == "" {
				return out, invalid("link", i, lines[i])
			}
		case "trojan":
			if node["password"] == nil || node["password"] == "" {
				return out, invalid("link", i, lines[i])
			}
		}
		if aid, ok := node["alterId"]; ok {
			node["alterid"] = aid
			delete(node, "alterId")
		}
		delete(node, "skip-cert-verify")
		if skipCert[i] {
			switch node["type"] {
			case "trojan", "hysteria", "hysteria2", "tuic", "anytls", "vless", "vmess":
				node["skip-cert-verify"] = true
			}
		}
	}
	format := "节点链接"
	if encoded {
		format = "Base64 节点列表"
	}
	return importNodes(nodes, format)
}

// Reserve control names and give unnamed or duplicate nodes stable labels.
func importNodes(nodes []map[string]any, format string) (importPreview, error) {
	used := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "GLOBAL": true, "COMPATIBLE": true, "PASS": true, "Luma": true}
	next := make(map[string]int)
	for i, n := range nodes {
		name, _ := n["name"].(string)
		if strings.TrimSpace(name) == "" || strings.Contains(name, ",") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			name = fmt.Sprintf("节点 %d", i+1)
		}
		base := name
		for used[name] {
			next[base] = max(next[base]+1, 2)
			name = fmt.Sprintf("%s-%d", base, next[base])
		}
		used[name] = true
		n["name"] = name
	}
	body, err := yaml.Marshal(map[string]any{"proxies": nodes})
	if err != nil || len(body) > MaxProfile {
		return importPreview{}, errors.New("转换后的配置超过 2 MiB 或格式错误")
	}
	preview := importPreview{YAML: string(body), Count: len(nodes), Format: format}
	if len(nodes) == 1 {
		name := nodes[0]["name"].(string)
		if utf8.RuneCountInString(name) <= 60 && !strings.Contains(name, "://") {
			preview.Name = name
		}
	}
	return preview, nil
}

func (e *Engine) downloadProfile(ctx context.Context, address string) (subscription, error) {
	return readSubscription(ctx, address, e.download)
}
func readSubscription(ctx context.Context, address string, fetch func(context.Context, string) (subscription, error)) (subscription, error) {
	data, err := fetch(ctx, address)
	if err != nil {
		return subscription{}, err
	}
	preview, err := parseImport(data.YAML, false)
	if err != nil {
		failure := &fetchError{"format", "订阅格式无法识别"}
		var fault *editorFault
		if errors.As(err, &fault) {
			return subscription{}, &editorFault{failure, fault.detail}
		}
		return subscription{}, failure
	}
	data.YAML = preview.YAML
	if strings.HasSuffix(preview.Format, " JSON") {
		data.NodeSource = preview.Format
	}
	return data, nil
}

// Preview a new profile using the same local checks as an inactive save.
// Do not echo credentials, mutate the catalog, start a listener or fetch data.
func (e *Engine) previewImport(value, id string) (int, error) {
	nodes, err := e.inspectImport(value, id)
	return len(nodes), err
}

func unverifiedCount(nodes []map[string]any) int {
	n := 0
	for _, node := range nodes {
		if node["skip-cert-verify"] == true {
			n++
		}
	}
	return n
}

func (e *Engine) inspectImport(value, id string) ([]map[string]any, error) {
	draft, err := parseImport(value, false)
	if err != nil {
		return nil, err
	}
	if e.store && draft.YAML == sample {
		return nil, errMissingEndpoint
	}
	p := Profile{YAML: draft.YAML, Port: 7890}
	if id != "" && e.library {
		i := e.profiles.index(id)
		if i < 0 {
			return nil, errChangedCatalog
		}
		original := e.profiles.Entries[i]
		p.Policy, p.Selected = original.Policy, original.Selected
		if original.YAML == draft.YAML {
			p.Mode = original.Mode
		}
	}
	raw, err := p.prepare(e.mobile)
	if err != nil {
		return nil, err
	}
	if _, err := e.parsePrepared(&p, raw, false, true); err != nil {
		return nil, err
	}
	return raw.Proxy, nil
}
