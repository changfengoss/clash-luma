package engine

import (
	"errors"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
)

var errStoreRoute = errors.New("商店版需要指向加密节点的默认线路，请检查 MATCH 规则、全局组及当前选择")
var errStoreGuard = errors.New("商店版始终阻止内核直连，无法关闭或切换为直连模式")

// The store requirement is independent of the saved preference. Opening a
// catalog with a different build must not change the user's compatibility setting.
func (e *Engine) directBlocked() bool { return e.store || e.profiles.Guard }

// Apply to a fresh copy of the effective configuration, after local overrides.
// Never edit the source YAML. Explicit DIRECT rules will be denied by the
// adapter, not silently redirected to some other destination.
func prepareStore(raw *config.RawConfig) error {
	if err := validateStoreNodes(raw); err != nil {
		return err
	}
	if len(raw.Proxy) == 0 {
		return errMissingEndpoint
	}
	if raw.Mode == tunnel.Direct {
		return errStoreGuard
	}
	// mihomo's implicit GLOBAL starts with DIRECT. Give it only the validated
	// endpoints, in subscription order. A user-supplied GLOBAL is checked below.
	names := make([]string, 0, len(raw.Proxy))
	for i, n := range raw.Proxy {
		name, _ := n["name"].(string)
		if name == "" {
			return atItem(errStoreNode, "missing", "proxies", i, "name")
		}
		if name == "GLOBAL" {
			return atItem(errStoreNode, "duplicate", "proxies", i, "name")
		}
		names = append(names, name)
	}
	for _, g := range raw.ProxyGroup {
		if g["name"] == "GLOBAL" {
			return nil
		}
	}
	raw.ProxyGroup = append(raw.ProxyGroup, map[string]any{"name": "GLOBAL", "type": "select", "proxies": names})
	return nil
}

// Follow resolved adapters, including filtered and nested groups. A selector
// needs a safe current choice. An automatic group may use any of its members.
func encryptedRoute(p C.Proxy, seen map[string]bool) bool {
	return remoteAfterSelection(p, seen, "", "")
}

// Validate a prospective change without briefly routing live traffic through
// an unsafe option. Automatic groups must remain safe for every fallback.
func remoteAfterSelection(p C.Proxy, seen map[string]bool, changed, next string) bool {
	if p == nil {
		return false
	}
	if valid, ok := seen[p.Name()]; ok {
		return valid
	}
	seen[p.Name()] = false
	group, ok := p.Adapter().(outboundgroup.ProxyGroup)
	if !ok {
		seen[p.Name()] = eligible(p)
		return seen[p.Name()]
	}
	members := group.Proxies()
	if _, manual := p.Adapter().(*outboundgroup.Selector); manual {
		current := group.Now()
		if p.Name() == changed {
			current = next
		}
		for _, n := range members {
			if n.Name() == current {
				seen[p.Name()] = remoteAfterSelection(n, seen, changed, next)
				return seen[p.Name()]
			}
		}
		return false
	}
	for _, n := range members {
		if !remoteAfterSelection(n, seen, changed, next) {
			return false
		}
	}
	seen[p.Name()] = len(members) > 0
	return seen[p.Name()]
}

func checkStoreRoutes(raw *config.RawConfig, proxies map[string]C.Proxy, p Profile) error {
	// Apply saved choices before testing the paths, as opposed to validating
	// defaults and replacing them after the tunnel has already gone live.
	restoreChoices(proxies, p.Selected)
	seen := make(map[string]bool)
	if !encryptedRoute(proxies["GLOBAL"], seen) {
		return errStoreRoute
	}
	// Both modes remain available at runtime. The first catch-all wins,
	// including when another MATCH appears later in the file.
	for i, line := range raw.Rule {
		tp, _, target, _ := RC.ParseRulePayload(line, true)
		if tp == "MATCH" {
			if encryptedRoute(proxies[target], seen) {
				return nil
			}
			if len(p.Policy.Muted)+len(p.Policy.Extra)+len(p.Policy.Sets) == 0 {
				return atItem(errStoreRoute, "route", "rules", i, "")
			}
			break
		}
	}
	return errStoreRoute
}

func (e *Engine) checkVPN(p Profile) error {
	if !e.store {
		return nil
	}
	if p.YAML == sample {
		return errMissingEndpoint
	}
	_, err := e.parseProfile(&p, true, false, true)
	return err
}

// Only the category crosses the status bridge. Avoid repeatedly parsing a
// large subscription during idle polling. Every catalog replacement clears it.
func (e *Engine) vpnIssue(p Profile) string {
	if !e.store || e.active != nil {
		return ""
	}
	if !e.vpnChecked || !e.library {
		e.vpnProblem = e.checkVPN(p)
		e.vpnChecked = true
	}
	switch {
	case e.vpnProblem == nil:
		return ""
	case errors.Is(e.vpnProblem, errMissingEndpoint):
		return "missing"
	case errors.Is(e.vpnProblem, errStoreNode):
		return "node"
	case errors.Is(e.vpnProblem, errStoreRoute), errors.Is(e.vpnProblem, errStoreGuard):
		return "route"
	default:
		return "invalid"
	}
}
