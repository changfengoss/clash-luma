//go:build darwin || linux

package engine

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

// NewSharedProtected opens the app and packet tunnel's encrypted iOS library.
// Do not hold the file lock during downloads, core compilation or VPN lifetime.
func NewSharedProtected(dir string, key []byte) (*Engine, error) {
	if !filepath.IsAbs(dir) {
		return nil, os.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &catalogSync{}
	s.coordinate = func(work func() error) error {
		f, err := os.OpenFile(filepath.Join(dir, ".catalog.lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			return errChangedCatalog
		}
		defer unix.Flock(int(f.Fd()), unix.LOCK_UN)
		return work()
	}
	var e *Engine
	err := s.coordinate(func() error {
		var err error
		e, err = NewProtected(dir, true, key, true)
		if err != nil {
			return err
		}
		s.stamp, err = e.stamp()
		return err
	})
	if err != nil {
		return nil, err
	}
	e.shared = s
	return e, nil
}
