//go:build !windows && !darwin

package desktop

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

func Lock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("Luma 已在运行，请从桌面或托盘打开")
	}
	return f, nil
}
