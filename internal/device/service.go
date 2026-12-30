//go:build windows || darwin

package device

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Manage(install bool) error {
	installed, _, busy, err := Status()
	if err != nil {
		return err
	}
	if busy {
		return errBusy
	}
	if installed == install {
		return nil
	}
	op := "remove:"
	if install {
		op = "install:"
	}
	c, err := launch(op)
	if err != nil {
		return err
	}
	c.Close()
	for range 30 {
		present, running, _, problem := Status()
		if problem == nil && present == install && running == install {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	return errService
}

// Only a separately elevated, interactive operation may register or remove
// the service. The resident listener has no installation or removal command.
func Helper(arg string) error {
	op, id, ok := strings.Cut(arg, ":")
	if !ok {
		id = arg
		op = ""
	}
	if op == "run" {
		if !validOwner(id) {
			return permission
		}
		return runResident(id)
	}
	if op != "" && op != "install" && op != "remove" {
		return permission
	}
	conn, err := helperConnection(id)
	if err != nil {
		return err
	}
	defer conn.Close()
	if op == "" {
		return serveTun(conn)
	}
	owner, err := peerOwner(conn)
	if err != nil || !validOwner(owner) {
		return permission
	}
	if op == "install" {
		err = installResident(owner)
	} else {
		err = removeResident()
	}
	if err != nil {
		conn.Write([]byte{0})
		return err
	}
	_, err = conn.Write([]byte{ready})
	return err
}

// Copy only this executable to an OS-protected, fixed location. Stage next
// to the destination, then publish without replacing any existing file.
func installCopy(dst string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	return installFile(dst, src, 0755)
}

func installFile(dst string, data io.Reader, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".luma-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err = io.Copy(tmp, data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Link(tmp.Name(), dst)
}

func removeIfPresent(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("remove service file: %w", err)
	}
	return nil
}
