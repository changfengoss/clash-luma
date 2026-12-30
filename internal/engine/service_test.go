package engine

import (
	"errors"
	"testing"
)

type testResident struct {
	*mockSystem
	status TunServiceStatus
	deny   bool
}

func (s *testResident) TunServiceStatus() (TunServiceStatus, error) { return s.status, nil }
func (s *testResident) SetTunService(on bool) error {
	if s.deny {
		return errors.New("cancelled")
	}
	s.status.Installed = on
	s.status.Running = on
	return nil
}
func TestServiceConfirmation(t *testing.T) {
	e, m, run := withDesktop(t)
	install := Request{Action: "installService", Enabled: true}
	remove := Request{Action: "removeService", Enabled: true}
	if _, err := e.do(install); err == nil {
		t.Fatal("unsupported service")
	}
	s := &testResident{mockSystem: m, deny: true, status: TunServiceStatus{Supported: true}}
	e.AttachDesktop(s)
	if _, err := e.do(install); err == nil || s.status.Installed {
		t.Fatal("cancelled install")
	}
	s.deny = false
	if _, err := e.do(Request{Action: "installService"}); err == nil || s.status.Installed {
		t.Fatal("missing confirmation")
	}
	if _, err := e.do(install); err != nil || !s.status.Installed || !s.status.Running || run(Request{Action: "state"}).Running {
		t.Fatal("unexpected activation", err)
	}
	run(Request{Action: "tun", Enabled: true})
	if _, err := e.do(remove); err == nil || !s.status.Installed {
		t.Fatal("live removal")
	}
	run(Request{Action: "tun"})
	close(m.device.done)
	if _, err := e.do(remove); err != nil || s.status.Installed || s.status.Running {
		t.Fatal("service was not removed", err, s.status)
	}
	// The device exit watcher can briefly hold e.mu here. Switches is a
	// nonblocking tray snapshot and returns Busy while that lock is held.
	state := run(Request{Action: "state"})
	if !state.Running || state.Tun {
		t.Fatalf("after service removal: running=%v tun=%v", state.Running, state.Tun)
	}
}
