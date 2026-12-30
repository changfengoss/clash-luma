package engine

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/metacubex/mihomo/config"
	"go.yaml.in/yaml/v3"
)

// The form can change only scalar fields it understands. Never run a profile,
// expand an alias, or round-trip unknown options through a JS object.
type nodeEdit struct {
	Op     string            `json:"op"`
	Index  int               `json:"index"`
	Fields map[string]string `json:"fields"`
}
type formNode struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Line     int    `json:"line"`
	Editable bool   `json:"editable"`
}

var errNodeSource = errors.New("此配置包含高级 YAML 结构，请在原文中编辑")
var errNodeConflict = errors.New("本地保留的节点与新订阅冲突，请先检查节点或取消本地保留")
var scalarFields = []string{"name", "type", "server", "port", "password", "username", "uuid", "cipher", "tls", "sni", "servername", "udp"}

func formProtocol(t string) bool {
	switch t {
	case "ss", "trojan", "vmess", "vless", "http", "socks5", "anytls", "hysteria2", "tuic":
		return true
	}
	return false
}

type nodeDocument struct {
	doc         yaml.Node
	root, nodes *yaml.Node
}

func plainTree(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode || n.Tag == "!!merge" {
		return false
	}
	if n.Kind == yaml.MappingNode {
		keys := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || keys[k.Value] {
				return false
			}
			keys[k.Value] = true
		}
	}
	for _, c := range n.Content {
		if !plainTree(c) {
			return false
		}
	}
	return true
}

func readNodes(source string) (*nodeDocument, error) {
	if len(source) > MaxProfile {
		return nil, errors.New("文件超过 2 MiB")
	}
	if strings.TrimSpace(source) == "" {
		source = "proxies: []"
	}
	d := new(nodeDocument)
	dec := yaml.NewDecoder(strings.NewReader(source))
	if err := dec.Decode(&d.doc); err != nil {
		return nil, yamlFailure(source, err)
	}
	if len(d.doc.Content) != 1 || dec.Decode(new(yaml.Node)) != io.EOF || !plainTree(&d.doc) {
		return nil, errNodeSource
	}
	d.root = d.doc.Content[0]
	if d.root.Kind != yaml.MappingNode {
		return nil, errNodeSource
	}
	d.nodes = yamlField(d.root, "proxies")
	if d.nodes == nil {
		d.nodes = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		d.root.Content = append(d.root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "proxies"}, d.nodes)
	}
	if d.nodes.Kind != yaml.SequenceNode {
		return nil, errNodeSource
	}
	return d, nil
}
func (d *nodeDocument) encode() (string, error) {
	// Large flow-style subscriptions are easier to edit as a block list.
	d.nodes.Style = 0
	var buf strings.Builder
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if enc.Encode(&d.doc) != nil || enc.Close() != nil {
		return "", errNodeSource
	}
	if buf.Len() > MaxProfile {
		return "", errors.New("文件超过 2 MiB")
	}
	return buf.String(), nil
}
func nodeValue(n *yaml.Node, key string) string {
	if v := yamlField(n, key); v != nil {
		return v.Value
	}
	return ""
}
func nodeFields(n *yaml.Node) (map[string]string, error) {
	if !formProtocol(nodeValue(n, "type")) || yamlField(n, "ports") != nil || yamlField(n, "token") != nil {
		return nil, errNodeSource
	}
	// Case variants are ambiguous to the underlying field decoder.
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i].Value
		if key != strings.ToLower(key) && slices.Contains(scalarFields, strings.ToLower(key)) {
			return nil, errNodeSource
		}
	}
	values := map[string]string{}
	for _, key := range scalarFields {
		if v := yamlField(n, key); v != nil {
			if v.Kind != yaml.ScalarNode || strings.ContainsAny(v.Value, "\n\r\x00") {
				return nil, errNodeSource
			}
			values[key] = v.Value
		}
	}
	return values, nil
}

func writeFields(n *yaml.Node, values map[string]string) error {
	for _, key := range scalarFields {
		value, change := values[key]
		if !change {
			continue
		}
		if len(value) > 8192 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return errNodeSource
		}
		old := yamlField(n, key)
		if value == "" {
			if old != nil {
				for i := 1; i < len(n.Content); i += 2 {
					if n.Content[i] == old {
						n.Content = slices.Delete(n.Content, i-1, i+1)
						break
					}
				}
			}
			continue
		}
		if old != nil && old.Value == value {
			continue
		}
		var a any = value
		switch key {
		case "port":
			port, err := strconv.Atoi(value)
			if err != nil || port < 1 || port > 65535 {
				return atItem(errCoreConfig, "port", "proxies", 0, "port")
			}
			a = port
		case "tls", "udp":
			if value != "true" && value != "false" {
				return errNodeSource
			}
			a = value == "true"
		}
		if old == nil {
			old = new(yaml.Node)
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, old)
		}
		before, after, foot := old.HeadComment, old.LineComment, old.FootComment
		if old.Encode(a) != nil {
			return errNodeSource
		}
		old.HeadComment, old.LineComment, old.FootComment = before, after, foot
	}
	for _, key := range []string{"name", "type", "server", "port"} {
		if strings.TrimSpace(nodeValue(n, key)) == "" {
			return atItem(errCoreConfig, "missing", "proxies", 0, key)
		}
	}
	if !formProtocol(nodeValue(n, "type")) || strings.ContainsAny(nodeValue(n, "name"), ",\r\n") {
		return errNodeSource
	}
	return nil
}

// Validate the candidate using the same adapters and store restrictions as a
// full import. Only a separate, explicit button authorizes a network request.
func (e *Engine) inspectNode(n *yaml.Node, probe bool) (int, error) {
	var node map[string]any
	if n.Decode(&node) != nil {
		return 0, errNodeSource
	}
	raw := config.DefaultRawConfig()
	raw.Proxy = []map[string]any{node}
	if err := checkNodePorts(raw.Proxy); err != nil {
		return 0, err
	}
	if e.store {
		if err := validateStoreNodes(raw); err != nil {
			return 0, err
		}
	}
	name, _ := node["name"].(string)
	if name == "" {
		return 0, atItem(errCoreConfig, "missing", "proxies", 0, "name")
	}
	switch node["type"] {
	case "ss", "trojan", "anytls", "hysteria2", "tuic":
		if nodeValue(n, "password") == "" && nodeValue(n, "token") == "" {
			return 0, atItem(errCoreConfig, "missing", "proxies", 0, "password")
		}
	}
	if kind, _ := node["type"].(string); formProtocol(kind) {
		if nodeValue(n, "server") == "" {
			return 0, atItem(errCoreConfig, "missing", "proxies", 0, "server")
		}
		if yamlField(n, "ports") == nil {
			port, err := strconv.Atoi(nodeValue(n, "port"))
			if err != nil || port < 1 || port > 65535 {
				return 0, atItem(errCoreConfig, "port", "proxies", 0, "port")
			}
		}
	}
	if name == "GLOBAL" {
		return 0, atItem(errCoreConfig, "duplicate", "proxies", 0, "name")
	}
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		return 0, coreFailure(raw, Profile{}, err)
	}
	defer b.Release()
	if !probe {
		return 0, nil
	}
	proxy := b.Proxies[name]
	if proxy == nil || !eligible(proxy) || node["dialer-proxy"] != nil || (e.store && !encryptedRoute(proxy, map[string]bool{})) {
		return 0, errors.New("请保存配置后在策略组中测试此节点")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ms, err := e.probe(ctx, proxy)
	if err != nil {
		return 0, errors.New("节点或测试站点无响应，请检查服务器、端口与认证信息")
	}
	return int(ms), nil
}

func (e *Engine) editNodeSource(source string, edit nodeEdit) (any, error) {
	d, err := readNodes(source)
	if err != nil {
		return nil, err
	}
	rows := d.nodes.Content
	if edit.Op == "list" {
		result := make([]formNode, 0, len(rows))
		for _, n := range rows {
			_, err := nodeFields(n)
			result = append(result, formNode{nodeValue(n, "name"), nodeValue(n, "type"), n.Line, err == nil})
		}
		return result, nil
	}
	i := edit.Index
	if i < -1 || i >= len(rows) {
		return nil, errNodeChanged
	}
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if i >= 0 {
		n = rows[i]
	}
	switch edit.Op {
	case "read":
		return nodeFields(n)
	case "remove":
		if i < 0 {
			return nil, errNodeChanged
		}
		d.nodes.Content = slices.Delete(rows, i, i+1)
	case "apply", "copy", "test":
		if i >= 0 {
			if _, err := nodeFields(n); err != nil {
				return nil, err
			}
			if t, ok := edit.Fields["type"]; ok && t != nodeValue(n, "type") {
				return nil, errNodeSource
			}
		}
		oldName := nodeValue(n, "name")
		if edit.Op == "copy" {
			if i < 0 {
				return nil, errNodeChanged
			}
			n, err = cloneNode(n)
			if err != nil {
				return nil, err
			}
			i = -1
		}
		// mihomo requires the legacy field even for AEAD. Lowercase is also
		// accepted by the decoder and satisfies the store key policy.
		if i < 0 && edit.Op != "copy" && edit.Fields["type"] == "vmess" {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "alterid"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "0"})
		}
		if err := writeFields(n, edit.Fields); err != nil {
			return nil, err
		}
		name := nodeValue(n, "name")
		for j, other := range rows {
			if i != j && nodeValue(other, "name") == name {
				return nil, atItem(errCoreConfig, "duplicate", "proxies", i, "name")
			}
		}
		ms, err := e.inspectNode(n, edit.Op == "test")
		if err != nil {
			return nil, err
		}
		if edit.Op == "test" {
			return map[string]int{"delay": ms}, nil
		}
		if i < 0 {
			d.nodes.Content = append(rows, n)
		} else if oldName != "" && name != oldName {
			d.renameReferences(oldName, name)
		}
	default:
		return nil, errNodeSource
	}
	out, err := d.encode()
	if err != nil {
		return nil, err
	}
	if len(d.nodes.Content) > 0 || len(d.root.Content) > 2 {
		if _, err = e.previewImport(out, ""); err != nil {
			return nil, err
		}
	} else {
		out = ""
	}
	return map[string]string{"yaml": out}, nil
}
func cloneNode(src *yaml.Node) (*yaml.Node, error) {
	b, err := yaml.Marshal(src)
	var dst yaml.Node
	if err != nil || yaml.Unmarshal(b, &dst) != nil || len(dst.Content) != 1 {
		return nil, errNodeSource
	}
	return dst.Content[0], nil
}
func (d *nodeDocument) renameReferences(old, name string) {
	if groups := yamlField(d.root, "proxy-groups"); groups != nil {
		for _, g := range groups.Content {
			if members := yamlField(g, "proxies"); members != nil {
				for _, m := range members.Content {
					if m.Kind == yaml.ScalarNode && m.Value == old {
						m.Value = name
						m.Tag = "!!str"
					}
				}
			}
		}
	}
	for _, n := range d.nodes.Content {
		if via := yamlField(n, "dialer-proxy"); via != nil && via.Kind == yaml.ScalarNode && via.Value == old {
			via.Value = name
			via.Tag = "!!str"
		}
	}
	if rules := yamlField(d.root, "rules"); rules != nil {
		for _, r := range rules.Content {
			parts := strings.Split(r.Value, ",")
			j := len(parts) - 1
			if strings.TrimSpace(parts[j]) == "no-resolve" {
				j--
			}
			if j > 0 && strings.TrimSpace(parts[j]) == old {
				parts[j] = name
				r.Value = strings.Join(parts, ",")
			}
		}
	}
}

// Keep complete local endpoints, never mix local credentials into a new
// server supplied by a subscription. The materialized YAML is the single
// source used by previews, startup, backups and the live engine.
func (e *Engine) keepLocalNodes(p Profile, source string) (string, error) {
	if len(p.LocalNodes) == 0 || source == p.YAML {
		return source, nil
	}
	// Check the upstream payload before overlaying any local endpoints.
	// A pinned node must not hide a corrupt or empty subscription.
	raw, err := (Profile{YAML: source, Port: 7890}).prepare(e.mobile)
	if err != nil {
		return "", err
	}
	if !hasRemote(raw) {
		return "", errEmptyNodes
	}
	if _, err = e.previewImport(source, ""); err != nil {
		return "", err
	}
	old, err := readNodes(p.YAML)
	if err != nil {
		return "", err
	}
	next, err := readNodes(source)
	if err != nil {
		return "", err
	}
	index := map[string]int{}
	for i, n := range next.nodes.Content {
		key := nodeValue(n, "name")
		if _, ok := index[key]; ok {
			return "", errNodeConflict
		}
		index[key] = i
	}
	var added []string
	kept := 0
	for _, n := range old.nodes.Content {
		name := nodeValue(n, "name")
		if !slices.Contains(p.LocalNodes, name) {
			continue
		}
		kept++
		if i, ok := index[name]; ok {
			if nodeValue(next.nodes.Content[i], "type") != nodeValue(n, "type") {
				return "", errNodeConflict
			}
			next.nodes.Content[i] = n
		} else {
			next.nodes.Content = append(next.nodes.Content, n)
			added = append(added, name)
		}
	}
	if kept != len(p.LocalNodes) {
		return "", errNodeConflict
	}
	next.addToSelector(added)
	return next.encode()
}
