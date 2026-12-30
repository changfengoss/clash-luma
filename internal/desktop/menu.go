package desktop

import (
	"encoding/json"
	"luma.local/client/internal/engine"
)

const (
	show = 1 + iota
	power
	system
	tun
	quit
	ruleMode
	globalMode
	directMode
	panelRoute
	panelHealth
)

// Only operational state is shown on shared screens. Never put node
// names, profile names or addresses into the native menus or tooltips.
func statusTitle(s engine.Switches) string {
	return Text(s.English, statusLabel(s))
}

func statusLabel(s engine.Switches) string {
	switch {
	case s.Busy:
		return "正在处理…"
	case s.TunPending:
		return "正在恢复 TUN"
	case s.ProxyWarning && s.System:
		return "请检查系统代理"
	case !s.Running:
		return "代理未启动"
	case s.Offline:
		return "等待网络恢复"
	case s.Tun && s.System:
		return "TUN 和系统代理已开启"
	case s.Tun:
		return "TUN 已开启"
	case s.System:
		return "系统代理已开启"
	default:
		return "仅本地代理运行中"
	}
}

func canPick(s engine.Switches) bool {
	return s.Running && !s.Offline && !s.Busy && !s.TunPending
}

func tunTitle(s engine.Switches) string {
	return Text(s.English, tunLabel(s))
}

func tunLabel(s engine.Switches) string {
	if s.TunPending {
		return "取消 TUN 恢复"
	}
	return "TUN 模式"
}

func powerTitle(s engine.Switches) string {
	return Text(s.English, powerLabel(s))
}

func powerLabel(s engine.Switches) string {
	if s.Busy {
		return "正在处理…"
	}
	if s.Running {
		return "停止代理"
	}
	return "启动代理"
}
func toggle(e *engine.Engine, cmd int) string {
	s := e.Switches()
	if s.Busy {
		return Text(s.English, "正在处理其他操作，请稍后再试")
	}
	var req engine.Request
	switch cmd {
	case power:
		req.Action = "start"
		if s.Running {
			req.Action = "stop"
		}
	case system:
		req.Action = "system"
		req.Enabled = !s.System
	case tun:
		req.Action = "tun"
		req.Enabled = !s.Tun && !s.TunPending
	case ruleMode, globalMode, directMode:
		req.Action = "mode"
		req.Value = map[int]string{ruleMode: "rule", globalMode: "global", directMode: "direct"}[cmd]
	default:
		return ""
	}
	b, _ := json.Marshal(req)
	var result struct{ Error string }
	_ = json.Unmarshal([]byte(e.Call(string(b))), &result)
	return Text(e.English(), result.Error)
}

// A second launcher can reveal the existing window, without receiving
// any network controls or details of the current profile.
var present = make(chan struct{}, 1)

func Present() {
	select {
	case present <- struct{}{}:
	default:
	}
}
