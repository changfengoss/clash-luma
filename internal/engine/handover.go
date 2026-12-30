package engine

import (
	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/resolver"
	"time"
)

// Pause scheduled probes without stopping the proxy, changing routes, or
// treating an unavailable uplink as failure of every node in the group.
func (e *Engine) NetworkUnavailable() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mobile && e.active != nil {
		e.pauseLink()
	}
}

func (e *Engine) DesktopOffline(session uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.mobile && e.active != nil && session != 0 && session == e.session.Starts {
		e.pauseLink()
	}
}

func (e *Engine) pauseLink() {
	if e.linkDown {
		return
	}
	e.linkDown = true
	e.sceneState.Kind = ""
	e.resetDNSRows()
	e.pauseManagedGeo()
	e.scheduleGeo(0)
	e.cancelDiagnosis()
	e.resetSmart()
	e.clearMeasures()
	e.cancelSpeed()
	e.cancelBatch()
	e.events.add("info", "网络", "网络已断开，等待恢复")
}

// NetworkChanged invalidates DNS clients bound to the previous uplink. Keep
// the VPN, the chosen node, and any surviving application connections intact.
func (e *Engine) NetworkChanged() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.mobile || e.active == nil {
		return
	}
	e.refreshNetwork("网络已切换，已刷新接口与 DNS 缓存")
}

func (e *Engine) refreshNetwork(message string) {
	e.resetDNSRows()
	e.cancelDiagnosis()
	e.pauseManagedGeo()
	e.linkDown = false
	e.resumeManagedGeo()
	e.scheduleGeo(30 * time.Second)
	e.clearMeasures()
	e.cancelSpeed()
	e.cancelBatch()
	if e.library {
		e.resetSmart()
		for _, w := range e.profiles.active().watches() {
			e.scheduleSmart(w, 2*time.Second, true)
		}
	}
	iface.FlushCache()
	resolver.ClearCache()
	resolver.ResetConnection()
	e.session.Refreshes++
	e.events.add("info", "网络", message)
}

// DesktopSession identifies one uninterrupted run. A delayed wake notification
// for a stopped listener must not touch a new connection.
func (e *Engine) DesktopSession() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mobile || e.active == nil {
		return 0
	}
	return e.session.Starts
}

func (e *Engine) checkProxy() {
	status := ""
	if probe, ok := e.network.(interface{ CheckProxy() string }); ok && e.network.ProxyEnabled() {
		status = probe.CheckProxy()
		switch status {
		case "matched", "network", "changed", "unknown":
		default:
			status = "unknown"
		}
	}
	if e.proxyCheck != status {
		switch status {
		case "network":
			e.events.add("warn", "网络", "当前网络服务已改变，请检查系统代理")
		case "changed":
			e.events.add("warn", "网络", "系统代理已被修改，已保留当前设置")
		case "unknown":
			e.events.add("warn", "网络", "暂时无法核对系统代理")
		case "matched":
			if e.proxyCheck != "" {
				e.events.add("info", "网络", "系统代理设置已匹配")
			}
		}
		e.proxyCheck = status
	}
}

// ObserveDesktopNetwork does not enable a listener, reopen TUN, or modify OS
// settings. The OS proxy check also runs when an address stays the same.
func (e *Engine) ObserveDesktopNetwork(session uint64, changed, wake bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mobile || e.active == nil || session == 0 || session != e.session.Starts {
		return
	}
	before := e.proxyCheck
	e.checkProxy()
	serviceChanged := before != e.proxyCheck && (before == "network" || e.proxyCheck == "network")
	switch {
	case wake:
		e.session.Wakes++
		e.refreshNetwork("系统已唤醒，已刷新接口与 DNS 缓存")
	case changed || serviceChanged || e.linkDown:
		e.refreshNetwork("网络已变化，已刷新接口与 DNS 缓存")
	}
}
