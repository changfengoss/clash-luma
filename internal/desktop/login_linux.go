package desktop

import (
	"errors"
	"luma.local/client/internal/engine"
	"os"
	"path/filepath"
	"strings"
)

const loginMarker = "[Desktop Entry]\nType=Application\nName=Luma\nX-Luma-Managed=true\n"

func loginFile() (string, string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\n\r\t%\x60$\\\"") {
		return "", "", errors.New("请将 Luma 移至不含特殊字符的路径再启用登录自启")
	}
	return filepath.Join(dir, "autostart", "app.luma.client.desktop"), loginMarker + "Exec=\"" + exe + "\"\nTerminal=false\n", nil
}
func (c linuxControls) LoginStatus() (engine.LoginState, error) {
	p, expected, err := loginFile()
	s := engine.LoginState{Supported: true}
	if err != nil {
		return s, err
	}
	v, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil || !strings.HasPrefix(string(v), loginMarker) {
		return s, errors.New("登录项由其他程序管理")
	}
	s.Enabled = string(v) == expected
	return s, nil
}
func (c linuxControls) SetLogin(enabled bool) error {
	if _, err := c.LoginStatus(); err != nil {
		return err
	}
	p, value, err := loginFile()
	if err != nil {
		return err
	}
	if !enabled {
		if err = os.Remove(p); os.IsNotExist(err) {
			return nil
		}
		return err
	}
	dir := filepath.Dir(p)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".luma-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(value)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), p)
}
