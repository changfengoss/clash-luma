package engine

import (
	"errors"
	"io"
	"slices"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
)

// A node can appear in several groups. Its exact name within one profile
// identifies the same favorite everywhere, even after a subscription refresh.
func (e *Engine) favorite(r Request, p Profile) (any, error) {
	if r.ID != p.ID || r.Value == "" {
		return nil, errors.New("当前配置已改变，请重新选择")
	}
	fav := slices.Clone(p.Favorites)
	i := slices.Index(fav, r.Value)
	if r.Enabled && i < 0 {
		if e.active == nil || e.active.Proxies[r.Group] == nil {
			return nil, errors.New("请先启动代理并选择策略组")
		}
		group, ok := e.active.Proxies[r.Group].Adapter().(outboundgroup.ProxyGroup)
		found := false
		if ok {
			for _, n := range group.Proxies() {
				if n.Name() == r.Value && eligible(n) {
					found = true
					break
				}
			}
		}
		if !found {
			return nil, errors.New("请选择可用的远程节点")
		}
		fav = append(fav, r.Value)
	} else if !r.Enabled && i >= 0 {
		fav = slices.Delete(fav, i, i+1)
	} else {
		return e.state(p), nil
	}
	p.Favorites = fav
	if err := e.save(p); err != nil {
		return nil, err
	}
	return e.state(p), nil
}

type residentOpener interface {
	OpenResidentTun() (io.ReadWriteCloser, error)
}

func (e *Engine) startupMode(mode string, p Profile) (any, error) {
	switch mode {
	case "off":
		mode = ""
	case "local", "system", "tun":
		if e.mobile || e.network == nil {
			return nil, errors.New("仅桌面客户端支持该连接方式")
		}
		if mode == "tun" {
			svc, ok := e.network.(serviceController)
			if !ok {
				return nil, errors.New("请先安装 TUN 常驻服务")
			}
			info, err := svc.TunServiceStatus()
			if err != nil || !info.Running {
				return nil, errors.New("请先安装并启动 TUN 常驻服务")
			}
		}
	case "vpn":
		if !e.mobile {
			return nil, errors.New("仅 Android 支持此选项")
		}
	default:
		return nil, errors.New("无效的自动连接方式")
	}
	c := e.profiles
	c.Startup = mode
	if err := e.commit(c); err != nil {
		return nil, err
	}
	return e.state(p), nil
}

// StartPreferred runs once on interactive desktop launch, never on a window
// reopen. Automatic TUN must not fall back to a new elevation prompt.
func (e *Engine) StartPreferred() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mobile || e.network == nil || e.startupChecked {
		return
	}
	e.startupChecked = true
	mode := e.profiles.Startup
	if mode == "" || e.active != nil {
		return
	}
	p := e.profiles.active()
	var err error
	switch mode {
	case "local":
		err = e.start(p, nil)
	case "system":
		_, err = e.control(Request{Action: "system", Enabled: true}, p)
	case "tun":
		resident, ok := e.network.(residentOpener)
		if !ok {
			err = errors.New("TUN 常驻服务不可用")
			break
		}
		if err = e.start(p, nil); err == nil {
			if err = e.enableTun(p, resident.OpenResidentTun); err != nil {
				e.stop()
			}
		}
	default:
		err = errors.New("请在偏好设置中重新选择连接方式")
	}
	if err != nil {
		e.warning = "启动时自动连接失败。" + err.Error()
		e.events.add("warn", "客户端", "启动时自动连接失败")
		return
	}
	e.events.add("info", "客户端", "启动时自动连接成功")
}

// TakeVPNStartup is consumed once per Android process. Only the visible
// Activity may start the service, after checking existing VPN consent.
func (e *Engine) TakeVPNStartup() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.mobile || !e.library || e.startupChecked {
		return false
	}
	e.startupChecked = true
	return e.profiles.Startup == "vpn" && e.active == nil && e.checkVPN(e.profiles.active()) == nil
}
