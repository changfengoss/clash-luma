// Package sysproxy leases just the OS settings Luma needs, with recovery
// after an interrupted session. Calls are serialized by the engine.
package sysproxy

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
)

type values map[string]string
type backend interface {
	target() (string, error)
	read(string) (values, error)
	desired(values, int) values
	write(string, values, values) error
}
type lease struct {
	Target  string
	Before  values
	Applied values
}
type Manager struct {
	path    string
	os      backend
	pending *lease
}

var errChanged = errors.New("系统代理已被其他程序修改，Luma 已保留当前设置")
var errRestore = errors.New("无法还原系统代理，请检查权限后重试。恢复记录已保留")

func open(dir string, b backend) (*Manager, error) {
	m := &Manager{path: filepath.Join(dir, "proxy-restore.json"), os: b}
	data, err := os.ReadFile(m.path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	var s lease
	if err != nil || json.Unmarshal(data, &s) != nil || s.Before == nil || s.Applied == nil || s.Target == "" {
		return nil, errors.New("无法读取系统代理恢复记录")
	}
	m.pending = &s
	if err = m.restore(); err != nil {
		return nil, err
	}
	return m, nil
}
func (m *Manager) ProxyEnabled() bool { return m.pending != nil }

func (m *Manager) SetProxy(port int) error {
	if port == 0 {
		return m.restore()
	}
	if port < 1024 || port > 65535 {
		return errors.New("无效的代理端口")
	}
	if m.pending != nil {
		return nil
	}
	target, err := m.os.target()
	if err != nil {
		return err
	}
	before, err := m.os.read(target)
	if err != nil {
		return err
	}
	s := &lease{target, before, m.os.desired(before, port)}
	if maps.Equal(before, s.Applied) {
		return errors.New("系统已经使用此地址，请先关闭原有代理")
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(m.path), ".proxy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), m.path) != nil {
		return errors.New("无法保存系统代理备份，未修改系统设置")
	}
	m.pending = s
	err = m.os.write(target, before, s.Applied)
	if err == nil {
		now, readErr := m.os.read(target)
		if readErr == nil && maps.Equal(now, s.Applied) {
			return nil
		}
		err = errors.New("系统代理更改未生效")
	}
	if undo := m.restore(); undo != nil {
		return undo
	}
	return err
}
func (m *Manager) restore() error {
	s := m.pending
	if s == nil {
		return nil
	}
	current, err := m.os.read(s.Target)
	if err != nil {
		return errRestore
	}
	// Never write old settings over a later change by another application.
	if maps.Equal(current, s.Applied) {
		if err := m.os.write(s.Target, s.Applied, s.Before); err != nil {
			return errRestore
		}
		v, err := m.os.read(s.Target)
		if err != nil || !maps.Equal(v, s.Before) {
			return errRestore
		}
	}
	if err := os.Remove(m.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errRestore
	}
	m.pending = nil
	return nil
}

// CheckProxy compares the current service and settings with the active lease.
// A mismatch does not release the lease. The original service still needs to
// be restored on explicit disable, even if the default network has changed.
func (m *Manager) CheckProxy() string {
	s := m.pending
	if s == nil {
		return ""
	}
	target, err := m.os.target()
	if err != nil || target == "" {
		return "unknown"
	}
	if target != s.Target {
		return "network"
	}
	current, err := m.os.read(target)
	if err != nil {
		return "unknown"
	}
	if !maps.Equal(current, s.Applied) {
		return "changed"
	}
	return "matched"
}
