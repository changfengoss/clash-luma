package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mockTun struct {
	net.Conn
	done chan struct{}
}

func TestGeoDesktopStartPaths(t *testing.T) {
	e, system, run := withDesktop(t)
	p := e.profiles.active()
	old := p.ID
	p.YAML = geoProfile
	p.Name = "Geo"
	selected := run(Request{Action: "add", Profile: p, UseAfterSave: true})
	if selected.Current == old || selected.Running || e.active != nil {
		t.Fatal("offline save did not select a new profile")
	}
	plan := geoTestPlan(t, e, selected.Current)
	if strings.Join(plan.Files, ",") != "GeoIP,GeoSite,ASN" {
		t.Fatal(plan)
	}
	bad := p
	bad.YAML = "rules: ['GEOSITE,cn,Unknown']"
	if _, err := e.do(Request{Action: "add", Profile: bad, UseAfterSave: true}); err == nil || e.profiles.Current != selected.Current {
		t.Fatal("invalid profile changed selection")
	}
	for _, action := range []string{"start", "system", "tun"} {
		if _, err := e.do(Request{Action: action, Enabled: true}); !errors.Is(err, errGeoMissing) {
			t.Fatalf("%s must return the missing data hint, got %v", action, err)
		}
		if system.ProxyEnabled() || system.device != nil || e.active != nil {
			t.Fatal("preflight changed the network")
		}
	}
	run(Request{Action: "activate", ID: old})
	run(Request{Action: "start"})
	if _, err := e.do(Request{Action: "geoPlan", ID: old}); !errors.Is(err, errGeoChanged) {
		t.Fatal("unexpected live plan without a TUN transition")
	}
	if _, err := e.do(Request{Action: "geoPlan", ID: old, ForTun: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.do(Request{Action: "save", ID: old, Profile: p}); !errors.Is(err, errGeoMissing) || e.active == nil || e.profiles.active().YAML == p.YAML {
		t.Fatal("live validation or rollback failed", err)
	}
	if _, err := e.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err == nil {
		t.Fatal("live save and start allowed")
	}
}

func (d *mockTun) Done() <-chan struct{} { return d.done }

type mockSystem struct {
	port                 int
	denyRestore, denyTun bool
	device               *mockTun
	peer                 net.Conn
}

func (m *mockSystem) ProxyEnabled() bool { return m.port != 0 }
func (m *mockSystem) SetProxy(port int) error {
	if port == 0 && m.denyRestore {
		return errors.New("denied")
	}
	m.port = port
	return nil
}
func (m *mockSystem) OpenTun() (io.ReadWriteCloser, error) {
	if m.denyTun {
		return nil, errors.New("cancelled")
	}
	c, peer := net.Pipe()
	m.peer = peer
	m.device = &mockTun{c, make(chan struct{})}
	return m.device, nil
}

// The desktop proxy binds both protocols to one port. A TCP ephemeral
// port can already be in use by a UDP socket on the same machine.
func listenTestTCPWithUDPPort(t *testing.T) net.Listener {
	t.Helper()
	var lastErr error
	for range 10 {
		tcp, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		udp, err := net.ListenPacket("udp4", tcp.Addr().String())
		if err == nil {
			udp.Close()
			return tcp
		}
		tcp.Close()
		lastErr = err
	}
	t.Fatalf("no port available for both TCP and UDP: %v", lastErr)
	return nil
}

func withDesktop(t *testing.T) (*Engine, *mockSystem, func(Request) State) {
	t.Helper()
	dir := t.TempDir()
	legacy := example()
	free := listenTestTCPWithUDPPort(t)
	legacy.Port = free.Addr().(*net.TCPAddr).Port
	free.Close()
	legacy.Name = "迁移配置"
	if err := writeJSON(dir, "profile.json", legacy); err != nil {
		t.Fatal(err)
	}
	e, err := New(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if e.profiles.active().Name != legacy.Name {
		t.Fatal("legacy profile not imported")
	}
	m := new(mockSystem)
	e.AttachDesktop(m)
	t.Cleanup(func() {
		m.denyRestore = false
		e.Stop()
		if m.peer != nil {
			m.peer.Close()
		}
	})
	return e, m, func(r Request) State {
		t.Helper()
		v, err := e.do(r)
		if err != nil {
			t.Fatal(r.Action, err)
		}
		return v.(State)
	}
}
func TestDesktopControls(t *testing.T) {
	e, m, run := withDesktop(t)
	m.denyTun = true
	on := Request{Action: "tun", Enabled: true}
	if _, err := e.do(on); err == nil || e.Switches().Running {
		t.Fatal("cancelled cold start")
	}
	s := run(Request{Action: "system", Enabled: true})
	if !s.Desktop || !s.SystemProxy || !s.Running || m.port != s.Port {
		t.Fatal(s)
	}
	if _, err := e.do(on); err == nil || !e.Switches().Running {
		t.Fatal("cancel stopped active proxy")
	}
	m.denyTun = false
	if s = run(on); !s.Tun || !s.SystemProxy {
		t.Fatal(s)
	}
	if s = run(Request{Action: "tun"}); s.Tun || !s.Running || !s.SystemProxy {
		t.Fatal(s)
	}
	m.peer.Close()
	close(m.device.done)
	run(on)
	m.peer.Close()
	close(m.device.done)
	deadline := time.Now().Add(3 * time.Second)
	for {
		s = run(Request{Action: "state"})
		if !s.Tun {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("TUN did not notice helper exit")
		}
		time.Sleep(time.Millisecond)
	}
	if s.Warning == "" || !s.Running || !s.SystemProxy {
		t.Fatal(s)
	}
	m.denyRestore = true
	if err := e.Stop(); err == nil || !e.Switches().Running {
		t.Fatal("listener stopped before settings restored")
	}
	m.denyRestore = false
	if err := e.Stop(); err != nil || e.Switches() != (Switches{Mode: "rule"}) {
		t.Fatal(err, e.Switches())
	}
}

func TestSubscriptionLifecycle(t *testing.T) {
	e, _, run := withDesktop(t)
	initial := run(Request{Action: "start"})
	run(Request{Action: "select", Group: "默认线路", Value: "REJECT"})
	const url = "https://example.org/private-token"
	data := sample + "\n# sample-password"
	var failure error
	e.download = func(_ context.Context, addr string) (subscription, error) {
		if addr != url {
			t.Fatal("unexpected URL")
		}
		return subscription{YAML: data}, failure
	}
	p := Profile{Name: "第二个", URL: url, Port: initial.Port}
	s := run(Request{Action: "add", Profile: p})
	if s.Current != initial.Current || len(s.Profiles) != 2 || !s.Profiles[1].Remote {
		t.Fatal(s)
	}
	id := s.Profiles[1].ID
	s = run(Request{Action: "refresh", ID: id})
	if s.RefreshChanged == nil || *s.RefreshChanged || s.Current != initial.Current {
		t.Fatal("unchanged inactive subscription should not switch profiles")
	}
	got := e.Call(`{"action":"state"}`)
	if strings.Contains(got, "refreshChanged") || strings.Contains(got, "private-token") || strings.Contains(got, "sample-password") {
		t.Fatal("exposed private data in status")
	}
	selected := func(s State) string {
		for _, g := range s.Groups {
			if g.Name == "默认线路" {
				return g.Current
			}
		}
		return ""
	}
	if selected(run(Request{Action: "activate", ID: id})) != "DIRECT" {
		t.Fatal("unexpected inherited selection")
	}
	if selected(run(Request{Action: "activate", ID: initial.Current})) != "REJECT" {
		t.Fatal("selection not restored")
	}
	s = run(Request{Action: "activate", ID: id})
	if !s.Running || s.Current != id {
		t.Fatal("live switch failed")
	}
	active := e.active
	path := filepath.Join(e.dir, "profiles.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.do(Request{Action: "delete", ID: id}); err == nil {
		t.Fatal("deleted active profile")
	}
	p.Port = 1024
	if _, err := e.do(Request{Action: "save", ID: id, Profile: p}); err == nil {
		t.Fatal("changed live port")
	}
	data = "proxies: ["
	for _, failure = range []error{nil, errors.New("offline")} {
		if _, err := e.do(Request{Action: "refresh", ID: id}); err == nil {
			t.Fatal("bad update applied")
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, before) || active != e.active {
			t.Fatal("update modified previous configuration")
		}
	}
	failure = nil
	data = sample + "\n# refreshed"
	s = run(Request{Action: "refresh", ID: id})
	if s.RefreshChanged == nil || !*s.RefreshChanged || active == e.active || e.profiles.active().YAML != data {
		t.Fatal("new content was not applied")
	}
	active = e.active
	s = run(Request{Action: "refresh", ID: id})
	if s.RefreshChanged == nil || *s.RefreshChanged || active != e.active {
		t.Fatal("refreshing unchanged content should not reload the active core")
	}
	run(Request{Action: "delete", ID: initial.Current})
	run(Request{Action: "stop"})
	again, err := New(e.dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.profiles.Entries) != 1 || again.profiles.Current != id || again.profiles.active().URL != url {
		t.Fatal("catalog persistence")
	}
	legacy, err := again.loadLegacy()
	if err != nil || legacy.Name != "迁移配置" {
		t.Fatal("legacy profile modified")
	}
}
