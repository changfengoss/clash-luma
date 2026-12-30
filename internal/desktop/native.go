//go:build windows || darwin

package desktop

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"luma.local/client/internal/device"
	"luma.local/client/internal/engine"
	"luma.local/client/internal/sysproxy"
)

const Native = true

type controls struct{ *sysproxy.Manager }

func (controls) RecoverTun(ctx context.Context) (io.ReadWriteCloser, error) {
	return device.RecoverResident(ctx)
}
func (controls) OpenResidentTun() (io.ReadWriteCloser, error) { return device.OpenResident() }
func (controls) OpenTun() (io.ReadWriteCloser, error)         { return device.Open() }
func Helper(id string) error                                  { return device.Helper(id) }

func Setup(e *engine.Engine, lock *os.File) error {
	m, err := sysproxy.Open(filepath.Dir(lock.Name()))
	if err != nil {
		return err
	}
	e.AttachDesktop(controls{m})
	return nil
}
func Lock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if !exclusive(f) {
		_ = f.Close()
		return nil, errors.New("Luma 已在运行，请从系统托盘或菜单栏打开")
	}
	return f, nil
}

func (controls) TunServiceStatus() (engine.TunServiceStatus, error) {
	installed, running, busy, err := device.Status()
	return engine.TunServiceStatus{Supported: true, Installed: installed, Running: running, Busy: busy}, err
}
func (controls) SetTunService(install bool) error { return device.Manage(install) }
