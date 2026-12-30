package engine

import (
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

type linkReview struct {
	Total      int           `json:"total"`
	Passed     int           `json:"passed"`
	Duplicates int           `json:"duplicates"`
	Unverified int           `json:"unverified,omitempty"`
	Decoded    bool          `json:"decoded,omitempty"`
	Issues     []editorIssue `json:"issues"`
	YAML       string        `json:"yaml,omitempty"`
}

var errIndependent = errors.New("仅支持逐行检查独立节点链接，完整配置请整体校验")

// No fetching or changes to the catalog. A second explicit request with the
// original text is required to produce a replacement draft.
func (e *Engine) reviewLinks(input string, apply bool) (linkReview, error) {
	var result linkReview
	if len(input) > MaxProfile {
		return result, errors.New("文件超过 2 MiB")
	}
	source, decoded := decodeImport(strings.TrimPrefix(input, "\ufeff"))
	if decoded {
		source = strings.TrimSpace(source)
	}
	result.Decoded = decoded
	result.Issues = []editorIssue{}
	seen := map[[32]byte]bool{}
	var accepted []string
	line := 0
	hasLink := false
	for raw := range strings.SplitSeq(source, "\n") {
		line++
		s := strings.TrimSpace(raw)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		// Fail closed for YAML mappings, lists, rules, directives, or embedded
		// subscription URLs. They are never eligible for a partial import.
		scheme, _, link := strings.Cut(s, "://")
		if !link {
			if strings.ContainsAny(s, ":{}[],") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "%") || s == "..." {
				return linkReview{}, errIndependent
			}
		} else if scheme == "" || strings.ContainsAny(scheme, " \t:{}[]#\"',") ||
			strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "luma") || strings.EqualFold(scheme, "clash") {
			return linkReview{}, errIndependent
		}
		hasLink = hasLink || link
		result.Total++
		if result.Total > 4096 {
			return linkReview{}, errors.New("一次最多导入 4096 条链接")
		}
		var key [32]byte
		var skipCert bool
		issue := editorIssue{Code: "link"}
		if link {
			key, skipCert, issue = e.reviewLink(s)
		}
		if issue.Code == "" && seen[key] {
			issue.Code = "identical"
			result.Duplicates++
		}
		if issue.Code != "" {
			issue.Section, issue.Item, issue.Line, issue.Decoded = "links", result.Total, line, decoded
			result.Issues = append(result.Issues, issue)
			continue
		}
		seen[key] = true
		result.Passed++
		if skipCert {
			result.Unverified++
		}
		accepted = append(accepted, s)
	}
	if !hasLink {
		return linkReview{}, errIndependent
	}
	if apply && result.Passed > 0 {
		doc, err := parseImport(strings.Join(accepted, "\n"), false)
		if err != nil {
			return linkReview{}, err
		}
		if _, err = e.previewImport(doc.YAML, ""); err != nil {
			return linkReview{}, err
		}
		result.YAML = doc.YAML
	}
	return result, nil
}
func (e *Engine) reviewLink(s string) (key [32]byte, skipCert bool, issue editorIssue) {
	// Untrusted decoders should not prevent reviewing the remaining lines.
	defer func() {
		if recover() != nil {
			issue = editorIssue{Code: "link"}
		}
	}()
	doc, err := parseImport(s, false)
	if err == nil && doc.Count == 1 {
		d, problem := readNodes(doc.YAML)
		if problem == nil && len(d.nodes.Content) == 1 {
			n := d.nodes.Content[0]
			if _, err = e.inspectNode(n, false); err == nil {
				if key, problem := endpointKey(n); problem == nil {
					return key, nodeValue(n, "skip-cert-verify") == "true", editorIssue{}
				}
			}
		}
	}
	var fault *editorFault
	if errors.As(err, &fault) {
		return key, false, fault.detail
	}
	return key, false, editorIssue{Code: "link"}
}

// Only offer a fix for an actual indentation error. Never modify quoted
// secrets or block scalar payloads. The caller still has to confirm it.
func (e *Engine) repairIndent(source string) (any, error) {
	if len(source) > MaxProfile {
		return nil, errors.New("文件超过 2 MiB")
	}
	rows := strings.Split(source, "\n")
	var changed []int
	for i, s := range rows {
		body := strings.TrimLeft(s, " \t")
		indent := s[:len(s)-len(body)]
		if strings.Contains(indent, "\t") {
			changed = append(changed, i+1)
			rows[i] = strings.ReplaceAll(indent, "\t", "  ") + body
		}
	}
	if len(changed) == 0 || yaml.Unmarshal([]byte(source), new(yaml.Node)) == nil {
		return nil, errNodeSource
	}
	fixed := strings.Join(rows, "\n")
	d, err := readNodes(fixed)
	if err != nil {
		return nil, err
	}
	var multiline func(*yaml.Node) bool
	multiline = func(n *yaml.Node) bool {
		if n.Kind == yaml.ScalarNode && (n.Style&(yaml.FoldedStyle|yaml.LiteralStyle) != 0 || strings.Contains(n.Value, "\n")) {
			return true
		}
		for _, c := range n.Content {
			if multiline(c) {
				return true
			}
		}
		return false
	}
	if multiline(&d.doc) {
		return nil, errNodeSource
	}
	if _, err = e.previewImport(fixed, ""); err != nil {
		return nil, err
	}
	return map[string]any{"lines": changed, "yaml": fixed}, nil
}
