package engine

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/common/convert"
	RC "github.com/metacubex/mihomo/rules/common"
	"go.yaml.in/yaml/v3"
)

// Compare locally. Neither this key nor any fields from the destination YAML
// are part of the preview response. Keep secrets, paths and security options.
func endpointKey(n *yaml.Node) ([32]byte, error) {
	var f map[string]any
	if n.Decode(&f) != nil || f == nil {
		return [32]byte{}, errNodeSource
	}
	return endpointFieldsKey(f)
}

func endpointFieldsKey(fields map[string]any) ([32]byte, error) {
	f := maps.Clone(fields)
	delete(f, "name")
	for _, k := range []string{"server", "sni", "servername"} {
		if v, ok := f[k].(string); ok && !strings.Contains(v, "%") {
			f[k] = strings.ToLower(v)
		}
	}
	if v, ok := f["port"].(string); ok {
		if i, err := strconv.Atoi(v); err == nil {
			f["port"] = i
		}
	}
	// Share links materialize common defaults that JSON exports often omit.
	if f["network"] == "tcp" {
		delete(f, "network")
	}
	if f["skip-cert-verify"] == false {
		delete(f, "skip-cert-verify")
	}
	if f["udp"] == true {
		delete(f, "udp")
	}
	switch f["type"] {
	case "vless", "vmess", "trojan":
		if f["client-fingerprint"] == "chrome" {
			delete(f, "client-fingerprint")
		}
		if f["type"] != "trojan" {
			if f["tls"] == false {
				delete(f, "tls")
			}
			if f["xudp"] == true {
				delete(f, "xudp")
			}
			if f["type"] == "vless" && f["encryption"] == "none" {
				delete(f, "encryption")
			}
		}
		if ws, ok := f["ws-opts"].(map[string]any); ok {
			if headers, ok := ws["headers"].(map[string]any); ok {
				if ua, ok := headers["User-Agent"].(string); ok && convert.IsGeneratedUserAgent(ua) {
					delete(headers, "User-Agent")
				}
				if headers["Host"] == "" {
					delete(headers, "Host")
				}
				if len(headers) == 0 {
					delete(ws, "headers")
				}
			}
		}
	}
	b, err := json.Marshal(f)
	if err != nil {
		return [32]byte{}, errNodeSource
	}
	return sha256.Sum256(b), nil
}

// A full configuration must go through normal import. Never silently throw
// away rules or merge a node referencing a different profile's dialer.
func independentNodes(source string) (*nodeDocument, error) {
	d, err := readNodes(source)
	if err != nil {
		return nil, err
	}
	if len(d.root.Content) != 2 || len(d.nodes.Content) == 0 || len(d.nodes.Content) > 4096 {
		return nil, errIndependent
	}
	for _, n := range d.nodes.Content {
		if n.Kind != yaml.MappingNode || nodeValue(n, "name") == "" || nodeValue(n, "server") == "" || yamlField(n, "dialer-proxy") != nil {
			return nil, errIndependent
		}
	}
	return d, nil
}

type nodeAddition struct {
	Revision   uint64 `json:"revision"`
	Added      int    `json:"added"`
	Duplicates int    `json:"duplicates"`
	Renamed    int    `json:"renamed"`
	Unverified int    `json:"unverified,omitempty"`
}

// Only extend the unfiltered manual default selector. Preserve order, choice,
// automatic and special-purpose groups, and all rules. A proxies-only profile
// already gets an implicit include-all selector.
func (d *nodeDocument) addToSelector(names []string) {
	groups := yamlField(d.root, "proxy-groups")
	if groups == nil || len(groups.Content) == 0 || len(names) == 0 {
		return
	}
	target := nodeValue(groups.Content[0], "name")
	if rules := yamlField(d.root, "rules"); rules != nil && len(rules.Content) > 0 {
		target = ""
		for _, r := range rules.Content {
			if kind, _, name, _ := RC.ParseRulePayload(r.Value, true); kind == "MATCH" {
				target = name
				break
			}
		}
	}
	for _, g := range groups.Content {
		if target == "" || nodeValue(g, "name") != target || nodeValue(g, "type") != "select" {
			continue
		}
		members := yamlField(g, "proxies")
		if members == nil || members.Kind != yaml.SequenceNode || len(members.Content) == 0 {
			return
		}
		for _, k := range []string{"include-all", "include-all-proxies", "filter", "exclude-filter", "exclude-type"} {
			if v := nodeValue(g, k); v != "" && v != "false" {
				return
			}
		}
		for _, name := range names {
			members.Content = append(members.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name})
		}
		return
	}
}

func (e *Engine) combineNodes(p Profile, source string) (Profile, nodeAddition, error) {
	info := nodeAddition{Revision: p.Revision}
	if p.YAML == sample || strings.TrimSpace(p.YAML) == "" {
		return p, info, errNodeSource
	}
	incoming, err := independentNodes(source)
	if err != nil {
		return p, info, err
	}
	// Validate every source row even if it would otherwise be skipped as a duplicate.
	if _, err = e.previewImport(source, ""); err != nil {
		return p, info, err
	}
	d, err := readNodes(p.YAML)
	if err != nil {
		return p, info, err
	}
	used := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "GLOBAL": true, "PASS": true, "COMPATIBLE": true, "Luma": true}
	if groups := yamlField(d.root, "proxy-groups"); groups != nil {
		for _, g := range groups.Content {
			used[nodeValue(g, "name")] = true
		}
	}
	seen := map[[32]byte]bool{}
	for _, n := range d.nodes.Content {
		used[nodeValue(n, "name")] = true
		key, problem := endpointKey(n)
		if problem != nil {
			return p, info, problem
		}
		seen[key] = true
	}
	var names []string
	for _, n := range incoming.nodes.Content {
		key, problem := endpointKey(n)
		if problem != nil {
			return p, info, problem
		}
		if seen[key] {
			info.Duplicates++
			continue
		}
		seen[key] = true
		if strings.EqualFold(nodeValue(n, "skip-cert-verify"), "true") {
			info.Unverified++
		}
		label := yamlField(n, "name")
		base := label.Value
		if used[base] {
			info.Renamed++
			for i := 2; used[label.Value]; i++ {
				label.Value = fmt.Sprintf("%s-%d", base, i)
			}
			label.Tag = "!!str"
		}
		used[label.Value] = true
		names = append(names, label.Value)
		d.nodes.Content = append(d.nodes.Content, n)
	}
	info.Added = len(names)
	if info.Added == 0 {
		return p, info, nil
	}
	if len(d.nodes.Content) > 4096 {
		return p, info, errors.New("添加后节点数超过 4096，请选择其他配置")
	}
	if p.URL != "" {
		if len(p.LocalNodes)+info.Added > 256 {
			return p, info, errors.New("订阅最多保留 256 个本地节点，请选择其他配置")
		}
		p.LocalNodes = append(slices.Clone(p.LocalNodes), names...)
	}
	d.addToSelector(names)
	p.YAML, err = d.encode()
	if err != nil {
		return p, info, err
	}
	if _, err = e.prepareChange(&p, false); err != nil {
		return p, info, err
	}
	return p, info, nil
}

// Called under the catalog lock. Recompute the result against the saved
// revision, never accept a replacement profile or a selection from the UI.
func (e *Engine) appendRequest(r Request) (any, error) {
	if r.Action == "mergeDraft" {
		draft := Profile{YAML: r.Profile.YAML, Port: r.Profile.Port, URL: r.Profile.URL, LocalNodes: r.Profile.LocalNodes}
		p, info, err := e.combineNodes(draft, r.Value)
		if err != nil {
			return nil, err
		}
		return struct {
			nodeAddition
			YAML       string   `json:"yaml"`
			LocalNodes []string `json:"localNodes,omitempty"`
		}{info, p.YAML, p.LocalNodes}, nil
	}
	i := e.profiles.index(r.ID)
	if r.ID == "" || i < 0 || e.profiles.Mixes[r.ID] != nil {
		return nil, errChangedCatalog
	}
	p := e.profiles.Entries[i]
	if r.Folder != "" && p.Folder != r.Folder {
		return nil, errFolder
	}
	if r.Action == "appendNodes" && (r.Revision == nil || p.Revision != *r.Revision) {
		return nil, errChangedCatalog
	}
	next, info, err := e.combineNodes(p, r.Value)
	if err != nil {
		return nil, err
	}
	if r.Action == "previewAppend" {
		return info, nil
	}
	if info.Added == 0 {
		return e.state(e.profiles.active()), nil
	}
	return e.changeProfile(Request{Action: "save", ID: p.ID, Revision: r.Revision, Folder: r.Folder, Profile: next})
}

// Limit automatic deduplication to a user-initiated standalone import. Never
// rename or remove the provider's entries during subscription downloads.
func (e *Engine) classifyNodes(preview *importPreview) error {
	d, err := independentNodes(preview.YAML)
	if err != nil {
		return nil
	}
	preview.NodesOnly = true
	if len(d.nodes.Content) == 1 {
		return nil
	}
	seen := map[[32]byte]bool{}
	keep := make([]*yaml.Node, 0, len(d.nodes.Content))
	for _, n := range d.nodes.Content {
		key, problem := endpointKey(n)
		if problem != nil {
			return problem
		}
		if !seen[key] {
			keep = append(keep, n)
			seen[key] = true
		}
	}
	if len(keep) == len(d.nodes.Content) {
		return nil
	}
	if _, err = e.previewImport(preview.YAML, ""); err != nil {
		return err
	}
	preview.Duplicates = len(d.nodes.Content) - len(keep)
	d.nodes.Content = keep
	preview.YAML, err = d.encode()
	preview.Count = len(keep)
	return err
}
