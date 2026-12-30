package engine

import (
	"errors"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
)

var errGlobalExit = errors.New("无法确定全局出口，请在节点页的 GLOBAL 组选择远程节点后再切换")

// Resolve the effective rules, after local overrides and subscription updates.
func matchTarget(cfg *config.Config) string {
	for _, rule := range cfg.Rules {
		if rule.RuleType() == C.MATCH {
			return rule.Adapter()
		}
	}
	return ""
}

// Use actual group members, including provider nodes not indexed in cfg.Proxies.
// An empty group or a load balancer with no single current exit is ambiguous.
func selectedLeaf(p C.Proxy) C.Proxy {
	seen := make(map[string]bool)
	for p != nil && !seen[p.Name()] {
		seen[p.Name()] = true
		if eligible(p) {
			return p
		}
		g, ok := p.Adapter().(outboundgroup.ProxyGroup)
		if !ok {
			return nil
		}
		name := g.Now()
		p = nil
		for _, n := range g.Proxies() {
			if n.Name() == name {
				p = n
				break
			}
		}
	}
	return nil
}

// Called before activating global mode, including startup, reloads and scenes.
// Respect a valid explicit choice. Never assume DIRECT (mihomo's implicit
// first member) is the intended global exit. Don't guess among unrelated nodes.
func (e *Engine) globalForMode(p Profile) (func(), error) {
	// An implicit, automatically inherited exit should track a new rule-mode
	// selection on re-entry. Never replace a user's saved GLOBAL preference.
	follow := false
	if p.Mode != "global" && e.library && p.Selected["GLOBAL"] == "" {
		if proxy := e.active.Proxies["GLOBAL"]; proxy != nil {
			if g, ok := proxy.Adapter().(*outboundgroup.Selector); ok {
				providers := g.Providers()
				follow = len(providers) == 1 && providers[0].Name() == provider.ReservedName
			}
		}
	}
	return chooseGlobal(e.active.Proxies, e.matchRoute, follow)
}

// Offline mode changes use the same effective rules without opening sockets,
// initializing providers or replacing the running config.
func (e *Engine) checkStoppedGlobal(p Profile) error {
	raw, err := p.prepare(e.mobile)
	if err != nil {
		return err
	}
	if e.store {
		if err := prepareStore(raw); err != nil {
			return err
		}
	}
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		return coreFailure(raw, p, err)
	}
	defer b.Release()
	if !e.library && !e.store {
		restoreChoices(b.Proxies, cachefile.Cache().SelectedMap())
	}
	restoreChoices(b.Proxies, p.Selected)
	var root string
	for _, line := range raw.Rule {
		tp, _, target, _ := RC.ParseRulePayload(line, true)
		if tp == "MATCH" {
			root = target
			break
		}
	}
	_, err = chooseGlobal(b.Proxies, root, false)
	return err
}

func chooseGlobal(proxies map[string]C.Proxy, root string, follow bool) (func(), error) {
	proxy := proxies["GLOBAL"]
	if proxy == nil {
		return nil, errGlobalExit
	}
	if !follow && encryptedRoute(proxy, make(map[string]bool)) {
		return nil, nil
	}
	g, ok := proxy.Adapter().(*outboundgroup.Selector)
	if !ok {
		return nil, errGlobalExit
	}
	prev := g.Now()
	members := g.Proxies()
	want := selectedLeaf(proxies[root])
	var only, group string
	count := 0
	for _, member := range members {
		if eligible(member) {
			count++
			only = member.Name()
			if want != nil && member.Name() == want.Name() {
				group = member.Name()
				break
			}
		} else if member.Name() == root && encryptedRoute(member, make(map[string]bool)) {
			group = root
		}
	}
	if group == "" && count == 1 {
		group = only
	}
	if group == "" || g.Set(group) != nil {
		return nil, errGlobalExit
	}
	undo := func() { _ = g.Set(prev) }
	if !encryptedRoute(proxy, make(map[string]bool)) {
		undo()
		return nil, errGlobalExit
	}
	return undo, nil
}

func restoreChoices(proxies map[string]C.Proxy, choices map[string]string) {
	for group, name := range choices {
		if proxy := proxies[group]; proxy != nil {
			if sel, ok := proxy.Adapter().(outboundgroup.SelectAble); ok {
				_ = sel.Set(name)
			}
		}
	}
}

// Apply selections before publishing the config. A late cache restore must
// not replace the validated global choice when the tunnel starts.
func prepareRoutes(cfg *config.Config, p Profile, legacy bool) error {
	if legacy {
		restoreChoices(cfg.Proxies, cachefile.Cache().SelectedMap())
	}
	restoreChoices(cfg.Proxies, p.Selected)
	if cfg.General.Mode == tunnel.Global {
		_, err := chooseGlobal(cfg.Proxies, matchTarget(cfg), false)
		return err
	}
	return nil
}
