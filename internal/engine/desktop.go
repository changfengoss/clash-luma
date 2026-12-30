package engine

import (
	"errors"
	"io"
	"time"
)

// DesktopNetwork keeps OS permissions and changes outside profile parsing.
type DesktopNetwork interface {
	ProxyEnabled() bool
	SetProxy(port int) error // zero restores the snapshot
	OpenTun() (io.ReadWriteCloser, error)
}

func (e *Engine) AttachDesktop(n DesktopNetwork) { e.network = n }

func (e *Engine) shutdown() error {
	e.cancelTunRetry()
	// Never remove a live listener while the OS still needs it.
	if e.network != nil && e.network.ProxyEnabled() {
		if err := e.network.SetProxy(0); err != nil {
			return err
		}
	}
	e.stop()
	e.proxyCheck = ""
	e.warning = ""
	return nil
}

func (e *Engine) control(r Request, p Profile) (any, error) {
	if e.network == nil {
		return nil, errors.New("此系统不支持桌面网络控制")
	}
	if r.Action == "tun" {
		e.cancelTunRetry()
		e.recovery.attempts = nil
	}
	wasOff := e.active == nil
	if r.Enabled && wasOff {
		if err := e.start(p, nil); err != nil {
			return nil, err
		}
	}
	var err error
	if r.Action == "system" {
		port := 0
		if r.Enabled {
			port = p.Port
		}
		err = e.network.SetProxy(port)
		e.checkProxy()
	} else if r.Enabled && e.device == nil {
		err = e.enableTun(p, e.network.OpenTun)
	} else if !r.Enabled && e.device != nil {
		cfg, problem := compile(p, false, false)
		e.closeTun()
		if problem == nil {
			e.apply(cfg, p)
		} else {
			err = errors.New("TUN 已关闭，请重启内核以还原 DNS")
		}
	}
	if err != nil {
		if wasOff && !e.network.ProxyEnabled() {
			e.stop()
		}
		return nil, err
	}
	if r.Action == "tun" || e.recovery.attempt == 0 {
		e.warning = ""
	}
	return e.state(p), nil
}

func (e *Engine) enableTun(p Profile, open func() (io.ReadWriteCloser, error)) error {
	if err := e.finishGeo(); err != nil {
		return err
	}
	cfg, err := compile(p, true, false)
	if err != nil {
		return err
	}
	device, err := open()
	if err != nil {
		release(cfg)
		return err
	}
	flow, err := e.newStack(device)
	if err != nil {
		_ = device.Close()
		release(cfg)
		return errors.New("无法启动 TUN 协议栈")
	}
	e.device, e.flow = device, flow
	e.apply(cfg, p)
	if d, ok := device.(interface{ Done() <-chan struct{} }); ok {
		go func() {
			<-d.Done()
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.device == device {
				e.closeTun()
				e.session.TunDrops++
				e.warning = "TUN 辅助进程已断开。请检查系统网络后重新开启。"
				e.events.add("warn", "网络", e.warning)
				if cfg, err := compile(e.profiles.active(), false, false); err == nil {
					e.apply(cfg, e.profiles.active())
				}
				if d, ok := device.(interface{ Resident() bool }); ok && d.Resident() {
					e.retryResidentTun()
				}
			}
		}()
	}
	return nil
}

func (e *Engine) closeTun() {
	if e.device == nil {
		return
	}
	_ = e.device.Close()
	_ = e.flow.Close()
	e.device, e.flow = nil, nil
}

// OS menu callbacks must never block waiting for the engine mutex. Only
// navigation is allowed here. Network operations still use the regular UI.
type desktopPanel struct {
	name  string
	until time.Time
}

func (e *Engine) QueuePanel(name string) {
	if e.mobile || (name != "route" && name != "health") {
		return
	}
	e.panel.Store(&desktopPanel{name, time.Now().Add(30 * time.Second)})
}

func (e *Engine) takePanel() string {
	if p := e.panel.Swap(nil); p != nil && time.Now().Before(p.until) {
		return p.name
	}
	return ""
}

// Switches is a cheap, nonblocking snapshot for the OS menu.
type Switches struct {
	English                                                              bool
	Running, System, Tun, Busy, Guard, TunPending, Offline, ProxyWarning bool
	Mode                                                                 string
}

func (e *Engine) Switches() Switches {
	if !e.mu.TryLock() {
		return Switches{Busy: true, English: e.English()}
	}
	defer e.mu.Unlock()
	mode := ""
	if e.library {
		mode = e.profiles.active().Mode
	}
	return Switches{English: e.English(), Offline: e.linkDown, ProxyWarning: e.proxyCheck != "" && e.proxyCheck != "matched", Mode: mode, Guard: e.directBlocked(), Running: e.active != nil, System: e.network != nil && e.network.ProxyEnabled(), Tun: e.device != nil, TunPending: e.recovery.attempt > 0}
}

// LoginState is read back from the OS, including pending macOS user approval.
type LoginState struct {
	Supported bool `json:"supported"`
	Enabled   bool `json:"enabled"`
	Pending   bool `json:"pending"`
}

type loginController interface {
	LoginStatus() (LoginState, error)
	SetLogin(bool) error
}

func (e *Engine) login(r Request) (any, error) {
	service, ok := e.network.(loginController)
	if !ok {
		if r.Action == "login" {
			return LoginState{}, nil
		}
		return nil, errors.New("此平台不支持登录自启")
	}
	if r.Action == "setLogin" {
		if err := service.SetLogin(r.Enabled); err != nil {
			return nil, err
		}
	}
	return service.LoginStatus()
}

// TunServiceStatus describes the OS broker, independently of the TUN switch.
type TunServiceStatus struct {
	Supported bool `json:"supported"`
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
	Busy      bool `json:"busy"`
}

type serviceController interface {
	TunServiceStatus() (TunServiceStatus, error)
	SetTunService(bool) error
}

func (e *Engine) tunService(r Request) (TunServiceStatus, error) {
	service, ok := e.network.(serviceController)
	if !ok || e.mobile {
		if r.Action == "tunService" {
			return TunServiceStatus{}, nil
		}
		return TunServiceStatus{}, errors.New("当前环境不支持 TUN 常驻服务")
	}
	if r.Action != "tunService" {
		if !r.Enabled {
			return TunServiceStatus{}, errors.New("请先确认服务更改")
		}
		if e.device != nil {
			return TunServiceStatus{}, errors.New("请先关闭 TUN 模式")
		}
		e.cancelTunRetry()
		if err := service.SetTunService(r.Action == "installService"); err != nil {
			return TunServiceStatus{}, err
		}
	}
	return service.TunServiceStatus()
}
