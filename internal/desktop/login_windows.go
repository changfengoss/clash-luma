package desktop

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
	"luma.local/client/internal/engine"
)

// Only the current user's visible startup item is managed. No elevation,
// command interpreter, parameters supplied by the UI, or automatic proxy start.
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const loginName = "Luma Desktop"

var loginError = errors.New("无法修改 Windows 登录启动项，请检查用户权限")

func loginCommand() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", loginError
	}
	return `"` + path + `"`, nil
}
func readLogin(k registry.Key, cmd string) (bool, error) {
	value, kind, err := k.GetStringValue(loginName)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, loginError
	}
	if kind != registry.SZ || !strings.EqualFold(value, cmd) {
		return false, errors.New("同名启动项指向其他位置，请先从原位置关闭登录自启")
	}
	return true, nil
}
func (controls) LoginStatus() (engine.LoginState, error) {
	s := engine.LoginState{Supported: true}
	cmd, err := loginCommand()
	if err != nil {
		return s, err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, errors.New("无法读取 Windows 登录启动项")
	}
	defer k.Close()
	s.Enabled, err = readLogin(k, cmd)
	return s, err
}
func (controls) SetLogin(on bool) error {
	cmd, err := loginCommand()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return loginError
	}
	defer k.Close()
	current, err := readLogin(k, cmd)
	if err != nil || on == current {
		return err
	}
	if on {
		err = k.SetStringValue(loginName, cmd)
	} else {
		err = k.DeleteValue(loginName)
	}
	if err != nil {
		return loginError
	}
	return nil
}
