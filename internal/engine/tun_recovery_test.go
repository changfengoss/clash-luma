package engine

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type serviceLink struct {
	net.Conn
	done     chan struct{}
	once     sync.Once
	resident bool
}

func (d *serviceLink) Resident() bool        { return d.resident }
func (d *serviceLink) Done() <-chan struct{} { return d.done }
func (d *serviceLink) Close() error {
	d.once.Do(func() { d.Conn.Close(); close(d.done) })
	return nil
}

type recoveryService struct {
	*testResident
	resident  bool
	userOpens atomic.Int32
	autoOpens atomic.Int32
	endpoints chan net.Conn
	pending   chan context.Context
}

func (s *recoveryService) link(resident bool) (io.ReadWriteCloser, error) {
	a, b := net.Pipe()
	s.endpoints <- b
	return &serviceLink{Conn: a, done: make(chan struct{}), resident: resident}, nil
}
func (s *recoveryService) OpenTun() (io.ReadWriteCloser, error) {
	s.userOpens.Add(1)
	return s.link(s.resident)
}
func (s *recoveryService) RecoverTun(ctx context.Context) (io.ReadWriteCloser, error) {
	s.autoOpens.Add(1)
	if s.pending != nil {
		s.pending <- ctx
		<-ctx.Done() // emulate a late success after the user stops
	}
	return s.link(true)
}

func recoveryFixture(t *testing.T) (*Engine, *recoveryService, func(Request) State) {
	e, m, run := withDesktop(t)
	svc := &recoveryService{testResident: &testResident{mockSystem: m, status: TunServiceStatus{Supported: true}}, resident: true, endpoints: make(chan net.Conn, 8)}
	e.AttachDesktop(svc)
	pref := Request{Action: "tunRecovery", Enabled: true}
	if run(Request{Action: "state"}).TunRecovery {
		t.Fatal("opt-in must start off")
	}
	if _, err := e.do(pref); err == nil {
		t.Fatal("accepted missing service")
	}
	svc.status.Running, svc.status.Installed = true, true
	if !run(pref).TunRecovery {
		t.Fatal("preference missing")
	}
	if err := e.openCatalog(); err != nil || !e.profiles.TunRecovery {
		t.Fatal("preference not persisted", err)
	}
	return e, svc, run
}
func dropService(e *Engine, svc *recoveryService, run func(Request) State) {
	run(Request{Action: "system", Enabled: true})
	run(Request{Action: "tun", Enabled: true})
	e.mu.Lock()
	e.device.(*serviceLink).Close()
	e.mu.Unlock()
	(<-svc.endpoints).Close()
}
func awaitRecovery(t *testing.T, run func(Request) State, ready func(State) bool) State {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for {
		s := run(Request{Action: "state"})
		if ready(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out: waiting=%d tun=%v", s.TunRetry, s.Tun)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func TestResidentReconnect(t *testing.T) {
	e, svc, run := recoveryFixture(t)
	dropService(e, svc, run)
	s := awaitRecovery(t, run, func(s State) bool { return s.TunRetry == 1 })
	if s.Tun || s.Session.TunDrops != 1 || !s.SystemProxy || !s.Running {
		t.Fatal("incorrect fallback")
	}
	s = awaitRecovery(t, run, func(s State) bool { return s.Tun })
	if s.TunRetry != 0 || !s.SystemProxy || s.Session.TunRestores != 1 || s.Session.Starts != 1 || s.Warning != "" || svc.userOpens.Load() != 1 || svc.autoOpens.Load() != 1 {
		t.Fatal("unexpected reconnect state")
	}
	run(Request{Action: "tun"})
	(<-svc.endpoints).Close()
	if s = run(Request{Action: "state"}); s.TunRetry != 0 || s.Tun {
		t.Fatal("reconnected after user disabled TUN")
	}
}
func TestCancelInFlightTun(t *testing.T) {
	e, svc, run := recoveryFixture(t)
	svc.pending = make(chan context.Context, 1)
	dropService(e, svc, run)
	var ctx context.Context
	select {
	case ctx = <-svc.pending:
	case <-time.After(10 * time.Second):
		t.Fatal("no retry")
	}
	run(Request{Action: "stop"})
	if ctx.Err() == nil {
		t.Fatal("pending attach not cancelled")
	}
	select {
	case peer := <-svc.endpoints:
		defer peer.Close()
		peer.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
			t.Fatal("late interface not released", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no late response")
	}
	s := run(Request{Action: "state"})
	if s.Tun || s.Running || s.SystemProxy || s.TunRetry != 0 || s.Session.TunRestores != 0 {
		t.Fatal("late success undid stop")
	}
}
func TestTunRetryBoundaries(t *testing.T) {
	for _, mode := range []string{"temporary", "preference", "stop", "switch", "remove", "budget"} {
		t.Run(mode, func(t *testing.T) {
			e, svc, run := recoveryFixture(t)
			svc.resident = mode != "temporary"
			dropService(e, svc, run)
			s := awaitRecovery(t, run, func(s State) bool { return !s.Tun })
			if mode == "temporary" {
				if s.TunRetry != 0 {
					t.Fatal("temporary session was retried")
				}
				return
			}
			if s.TunRetry != 1 {
				t.Fatal("missing pending recovery")
			}
			switch mode {
			case "preference":
				run(Request{Action: "tunRecovery"})
			case "stop":
				run(Request{Action: "stop"})
			case "switch":
				run(Request{Action: "tun"})
			case "remove":
				if _, err := e.do(Request{Action: "removeService", Enabled: true}); err != nil {
					t.Fatal(err)
				}
			case "budget":
				e.mu.Lock()
				e.cancelTunRetry()
				now := time.Now()
				e.recovery.attempts = []time.Time{now, now, now}
				e.retryResidentTun()
				e.mu.Unlock()
				if run(Request{Action: "state"}).Warning != exhaustedTun {
					t.Fatal("missing retry limit warning")
				}
			}
			if run(Request{Action: "state"}).TunRetry != 0 || svc.autoOpens.Load() != 0 {
				t.Fatal("retry not cancelled")
			}
		})
	}
	now := time.Now()
	var r tunRecoveryState
	for i, want := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 0} {
		if got := r.next(now); got != want {
			t.Fatal(i, got)
		}
	}
	if r.next(now.Add(10*time.Minute)) != 2*time.Second {
		t.Fatal("budget did not reopen")
	}
}
