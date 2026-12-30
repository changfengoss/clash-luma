package engine

import (
	"github.com/metacubex/mihomo/common/yaml"
	"github.com/metacubex/mihomo/config"
)

type storeNodeDraft struct {
	YAML       string `json:"yaml"`
	Count      int    `json:"count"`
	Skipped    int    `json:"skipped"`
	Unverified int    `json:"unverified,omitempty"`
}

// Offer a separate, local draft after a store policy failure. Never modify
// a subscription, follow providers, or turn off an option to make a node pass.
func (e *Engine) previewStoreNodes(source string) (storeNodeDraft, error) {
	var empty storeNodeDraft
	if !e.store {
		return empty, errStoreNode
	}
	d, err := readNodes(source)
	if err != nil || len(d.nodes.Content) == 0 || len(d.nodes.Content) > 4096 {
		return empty, errNodeSource
	}
	var keep []map[string]any
	for _, n := range d.nodes.Content {
		var node map[string]any
		if n.Decode(&node) != nil || nodeValue(n, "name") == "" || nodeValue(n, "server") == "" || yamlField(n, "dialer-proxy") != nil {
			continue
		}
		raw := &config.RawConfig{Proxy: []map[string]any{node}}
		if validateStoreNodes(raw) == nil && checkNodePorts(raw.Proxy) == nil {
			keep = append(keep, node)
		}
	}
	if len(keep) == 0 {
		return empty, errMissingEndpoint
	}
	// Strip unrelated settings and comments. Validate the exact serialized
	// draft (including the default route) through the normal store path.
	body, err := yaml.Marshal(map[string]any{"proxies": keep})
	if err != nil || len(body) > MaxProfile {
		return empty, errNodeSource
	}
	draft := importPreview{YAML: string(body)}
	if err := e.classifyNodes(&draft); err != nil {
		return empty, err
	}
	nodes, err := e.inspectImport(draft.YAML, "")
	if err != nil || len(nodes) == 0 || len(nodes) > len(keep) {
		return empty, errNodeSource
	}
	return storeNodeDraft{YAML: draft.YAML, Count: len(nodes), Skipped: len(d.nodes.Content) - len(nodes), Unverified: unverifiedCount(nodes)}, nil
}
