package engine

import "testing"

type statusSystem struct {
	*mockSystem
	status string
}

func (m *statusSystem) CheckProxy() string { return m.status }

func TestDesktopNetworkRefresh(t *testing.T) {
	e, m, run := withDesktop(t)
	net := &statusSystem{m, "matched"}
	e.AttachDesktop(net)
	if _, err := e.do(Request{Action: "refreshNetwork"}); err == nil {
		t.Fatal("refresh started stopped proxy")
	}
	s := run(Request{Action: "system", Enabled: true})
	generation := e.DesktopSession()
	if generation == 0 || s.ProxyCheck != "matched" {
		t.Fatal("missing initial lease status")
	}
	e.ObserveDesktopNetwork(generation, false, false)
	net.status = "network"
	e.ObserveDesktopNetwork(generation, false, false)
	e.ObserveDesktopNetwork(generation, false, false)
	s = run(Request{Action: "state"})
	if s.Session.Refreshes != 1 || s.ProxyCheck != "network" || !s.SystemProxy {
		t.Fatal("did not detect service change exactly once")
	}
	net.status = "matched"
	s = run(Request{Action: "refreshNetwork"})
	if s.Session.Refreshes != 2 || s.ProxyCheck != "matched" {
		t.Fatal("manual refresh")
	}
	run(Request{Action: "tun", Enabled: true})
	tun := e.device
	net.status = "changed"
	e.ObserveDesktopNetwork(generation, true, true)
	s = run(Request{Action: "state"})
	if s.Session.Refreshes != 3 || s.Session.Wakes != 1 || s.Session.Starts != 1 || s.ProxyCheck != "changed" || !s.Tun || !s.SystemProxy || tun != e.device || m.port != s.Port {
		t.Fatal("wake changed proxy or restarted TUN", s.Session)
	}
	net.status = "never show raw system values"
	e.ObserveDesktopNetwork(generation, false, false)
	if run(Request{Action: "state"}).ProxyCheck != "unknown" {
		t.Fatal("unexpected status escaped")
	}
	run(Request{Action: "stop"})
	close(m.device.done)
	e.ObserveDesktopNetwork(generation, true, true)
	if e.DesktopSession() != 0 {
		t.Fatal("restart after stop")
	}
	run(Request{Action: "start"})
	e.ObserveDesktopNetwork(generation, true, true)
	s = run(Request{Action: "state"})
	if s.Session.Refreshes != 3 || s.Session.Wakes != 1 || s.ProxyCheck != "" || s.Tun || s.SystemProxy {
		t.Fatal("stale refresh")
	}
}
