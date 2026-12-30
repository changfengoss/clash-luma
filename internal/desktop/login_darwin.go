package desktop

import (
	"errors"
	"runtime"
	"sync"

	"github.com/ebitengine/purego/objc"
	"luma.local/client/internal/engine"
)

// Register the main GUI application with macOS 13+ ServiceManagement.
// The OS owns approval and the entry shown in System Settings.
var serviceManagement = sync.OnceValue(func() error { return load("ServiceManagement") })

func macLogin(change *bool) (engine.LoginState, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var state engine.LoginState
	if serviceManagement() != nil {
		return state, errors.New("无法加载 macOS 登录项服务")
	}
	pool := send(cls("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	service := send(cls("SMAppService"), "mainAppService")
	if service == 0 {
		return state, errors.New("请从「应用程序」中的 Luma.app 启动")
	}
	status := send(service, "status")
	if change != nil && *change != (status == 1 || status == 2) {
		op := "registerAndReturnError:"
		if !*change {
			op = "unregisterAndReturnError:"
		}
		if !objc.Send[bool](service, objc.RegisterName(op), id(0)) {
			return state, errors.New("macOS 未接受登录项更改，请检查应用签名和系统设置中的登录项")
		}
		status = send(service, "status")
	}
	if status > 2 {
		return state, errors.New("找不到应用，请先将 Luma.app 放进「应用程序」")
	}
	state.Supported = true
	state.Enabled = status == 1
	state.Pending = status == 2
	return state, nil
}
func (controls) LoginStatus() (engine.LoginState, error) { return macLogin(nil) }
func (controls) SetLogin(enabled bool) error             { _, err := macLogin(&enabled); return err }
