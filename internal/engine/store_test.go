//go:build darwin || linux

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestBeta18StorePaths(t *testing.T) {
	for _, platform := range []string{"ios", "android"} {
		t.Run(platform, func(t *testing.T) {
			dir, key := t.TempDir(), make([]byte, 32)
			newClient := func() *Engine {
				var e *Engine
				var err error
				if platform == "ios" {
					e, err = NewSharedProtected(dir, key)
				} else {
					e, err = NewProtected(dir, true, key, true)
				}
				if err != nil {
					t.Fatal(err)
				}
				return e
			}
			e := newClient()
			defer e.Stop()
			run := func(r Request, expected error) any {
				t.Helper()
				result, err := e.do(r)
				if !errors.Is(err, expected) {
					t.Fatalf("%s: got %v, want %v", r.Action, err, expected)
				}
				return result
			}
			initial := run(Request{Action: "state"}, nil).(State)
			if !initial.Store || !initial.Guard || initial.VPNIssue != "missing" {
				t.Fatal("new install", initial.VPNIssue)
			}
			run(Request{Action: "guard"}, errStoreGuard)
			run(Request{Action: "mode", Value: "direct"}, errStoreGuard)
			run(Request{Action: "vpnCheck"}, errMissingEndpoint)
			run(Request{Action: "geoPlan", ID: initial.Current}, errMissingEndpoint)
			if platform == "android" {
				if err := e.StartAndroidVPN(func() (io.ReadWriteCloser, error) {
					t.Fatal("requested a device for sample")
					return nil, nil
				}); !errors.Is(err, errMissingEndpoint) {
					t.Fatal(err)
				}
			}
			p := protectedFixture()
			replace := func(y string) string { return strings.Replace(p.YAML, "MATCH,TestGroup", y, 1) }
			for _, y := range []string{
				replace("MATCH,DIRECT"), replace("MATCH,COMPATIBLE"), replace("MATCH,REJECT"),
				replace("MATCH,DIRECT','MATCH,Test"), replace("DOMAIN,example.org,Test"),
				strings.Replace(p.YAML, "[Test, DIRECT]", "[DIRECT, Test]", 1),
				strings.Replace(p.YAML, "[Test, DIRECT]", "[DIRECT]", 1),
				strings.Replace(p.YAML, "type: select", "type: fallback, url: https://example.org, interval: 0", 1),
				strings.Replace(p.YAML, "proxy-groups:", "proxy-groups:\n  - {name: GLOBAL, type: select, proxies: [DIRECT, Test]}", 1),
				strings.Replace(p.YAML, "[Test, DIRECT]", "[Nested]}\n  - {name: Nested, type: select, proxies: [DIRECT]", 1),
			} {
				bad := p
				bad.YAML = y
				run(Request{Action: "parseImport", Value: y}, errStoreRoute)
				run(Request{Action: "add", Profile: bad, UseAfterSave: true}, errStoreRoute)
				if e.profiles.Current != initial.Current || len(e.profiles.Entries) != 1 {
					t.Fatal("bad profile committed")
				}
			}
			p.Mode = "direct"
			run(Request{Action: "add", Profile: p}, errStoreGuard)
			p.Mode = "rule"
			p.YAML = replace("DOMAIN,example.org,DIRECT','MATCH,TestGroup")
			state := run(Request{Action: "add", Profile: p, UseAfterSave: true}, nil).(State)
			if state.VPNIssue != "" || !state.Guard || state.Sample {
				t.Fatal("ready state", state.VPNIssue)
			}
			run(Request{Action: "vpnCheck"}, nil)
			if geoTestPlan(t, e, state.Current).Direct {
				t.Fatal("direct bootstrap allowed")
			}
			a, b := net.Pipe()
			defer b.Close()
			if err := e.StartVPN(a); err != nil {
				t.Fatal(err)
			}
			live := run(Request{Action: "state"}, nil).(State)
			if !live.Running || live.VPNRoute != "TestGroup" || !live.Guard {
				t.Fatal("incorrect live route", live.VPNRoute)
			}
			for _, name := range []string{"DIRECT", "COMPATIBLE"} {
				proxy := e.active.Proxies[name]
				meta := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: 12345}
				if c, err := proxy.ListenPacketContext(context.Background(), meta); !errors.Is(err, C.ErrDirectBlocked) {
					if c != nil {
						c.Close()
					}
					t.Fatal("UDP fallback", name, err)
				}
				meta.NetWork = C.TCP
				if c, err := proxy.DialContext(context.Background(), meta); !errors.Is(err, C.ErrDirectBlocked) {
					if c != nil {
						c.Close()
					}
					t.Fatal("TCP fallback", name, err)
				}
			}
			run(Request{Action: "select", Group: "TestGroup", Value: "DIRECT"}, errStoreRoute)
			run(Request{Action: "mode", Value: "direct"}, errStoreGuard)
			if _, err := e.do(Request{Action: "sceneSave", ID: state.Current, Scene: scene{Name: "Bad", Group: "TestGroup", Node: "DIRECT", Trigger: "manual", Mode: "rule"}}); err == nil {
				t.Fatal("unsafe scene accepted")
			}
			if e.profiles.active().Mode != "rule" || e.profiles.active().Selected["TestGroup"] == "DIRECT" {
				t.Fatal("rejected change persisted")
			}
			result := run(Request{Action: "mode", Value: "global"}, nil).(State)
			if result.VPNRoute != "GLOBAL" || result.Groups[0].Current != "Test" {
				t.Fatal("unsafe global default")
			}
			if platform == "android" {
				current := e.active
				p.YAML = replace("MATCH,DIRECT")
				run(Request{Action: "save", ID: state.Current, Profile: p}, errStoreRoute)
				if current != e.active || e.profiles.active().YAML == p.YAML {
					t.Fatal("replaced running profile")
				}
			}
		})
	}
}

func TestBeta18StoreUpgrade(t *testing.T) {
	dir, key := t.TempDir(), make([]byte, 32)
	old, err := NewProtected(dir, true, key, false)
	if err != nil {
		t.Fatal(err)
	}
	p := protectedFixture()
	p.ID = old.profiles.Current
	p.Selected = map[string]string{"TestGroup": "DIRECT"}
	if err = old.save(p); err != nil {
		t.Fatal(err)
	}
	e, err := NewProtected(dir, true, key, true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	if s := e.state(e.profiles.active()); s.VPNIssue != "route" || !s.Guard {
		t.Fatal(s.VPNIssue)
	}
	if err := e.StartAndroidVPN(func() (io.ReadWriteCloser, error) { t.Fatal("unsafe legacy choice"); return nil, nil }); !errors.Is(err, errStoreRoute) {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "guard", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	reopen, err := NewProtected(dir, true, key, false)
	if err != nil || reopen.Switches().Guard {
		t.Fatal("store changed independent guard preference", err)
	}
	if _, err = reopen.do(Request{Action: "mode", Value: "direct"}); err != nil {
		t.Fatal(err)
	}
}

func TestBeta18StoreTransactions(t *testing.T) {
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	p := protectedFixture()
	p.URL = "https://example.org/fixture"
	id := e.profiles.Current
	if _, err = e.do(Request{Action: "save", ID: id, Profile: p}); err != nil {
		t.Fatal(err)
	}
	p = e.profiles.active()
	bad := p
	bad.YAML = strings.Replace(p.YAML, "MATCH,TestGroup", "MATCH,DIRECT", 1)
	// Mixed good/bad backup must not even append its valid first profile.
	if _, err = e.restoreData(Request{Action: "restore", Enabled: true}, portable{Entries: []Profile{p, bad}}); err == nil || len(e.profiles.Entries) != 1 {
		t.Fatal("partial restore", err)
	}
	left, right := net.Pipe()
	defer right.Close()
	if err = e.StartVPN(left); err != nil {
		t.Fatal(err)
	}
	old := e.active
	override := Profile{Policy: localPolicy{Extra: []customRule{{Text: "MATCH,DIRECT"}}}}
	if _, err = e.do(Request{Action: "applyPolicy", ID: id, Revision: &p.Revision, Profile: override}); !errors.Is(err, errStoreRoute) {
		t.Fatal(err)
	}
	data := bad.YAML
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: data}, nil }
	if _, err = e.do(Request{Action: "refresh", ID: id}); !errors.Is(err, errStoreRoute) {
		t.Fatal(err)
	}
	if e.active != old || e.profiles.active().YAML != p.YAML || e.profiles.active().Revision != p.Revision || e.updates[id].Failure != "policy" {
		t.Fatal("bad update changed live state or failure category")
	}
	data = strings.Replace(p.YAML, "MATCH,TestGroup", "DOMAIN,example.org,DIRECT','MATCH,TestGroup", 1)
	if _, err = e.do(Request{Action: "refresh", ID: id}); err != nil || e.active == old {
		t.Fatal("valid update rejected", err)
	}
	meta := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: 12345}
	if _, err = e.active.Proxies["DIRECT"].ListenPacketContext(context.Background(), meta); !errors.Is(err, C.ErrDirectBlocked) {
		t.Fatal("lost guard during reload", err)
	}
}

func TestBeta19PreviewAndQuickSwitch(t *testing.T) {
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	p := protectedFixture()
	row := strings.Split(p.YAML, "\n")[1]
	p.YAML = strings.Replace(p.YAML, row, row+"\n"+strings.Replace(row, "Test", "Second", 1), 1)
	p.YAML = strings.Replace(p.YAML, "[Test, DIRECT]", "[Test, Second, DIRECT]", 1)
	before := e.profiles.Current
	for _, v := range []string{"https://example.org/secret", "", sample, strings.Replace(p.YAML, "MATCH,TestGroup", "MATCH,DIRECT", 1), strings.Replace(p.YAML, "Second", "Test", 1)} {
		if _, err := e.do(Request{Action: "previewImport", Value: v}); err == nil {
			t.Fatal("invalid preview accepted")
		}
	}
	got, err := e.do(Request{Action: "previewImport", Value: p.YAML})
	if err != nil || got.(map[string]int)["count"] != 2 || before != e.profiles.Current || len(e.profiles.Entries) != 1 || e.active != nil {
		t.Fatal("preview", got, err)
	}
	if _, err = e.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	if err = e.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	result, err := e.do(Request{Action: "state"})
	if err != nil {
		t.Fatal(err)
	}
	s := result.(State)
	r := Request{Action: "select", Group: s.VPNRoute, Value: "Second", ID: s.Current, NodeVersion: s.NodeVersion, Target: "Test"}
	for _, mutate := range []func(*Request){
		func(x *Request) { x.ID = "stale" },
		func(x *Request) { x.Target = "Second" },
		func(x *Request) { x.NodeVersion = "stale" },
		func(x *Request) { x.Value = "DIRECT" },
		func(x *Request) { x.Value = "missing" },
	} {
		bad := r
		mutate(&bad)
		if _, err = e.do(bad); !errors.Is(err, errSelectionChanged) {
			t.Fatalf("stale selection: %v", err)
		}
	}
	if _, err = e.do(r); err != nil || e.profiles.active().Selected[r.Group] != "Second" {
		t.Fatal("switch", err)
	}
	if _, err = e.do(r); !errors.Is(err, errSelectionChanged) {
		t.Fatal("replayed selection", err)
	}
}

func TestBeta19SharedPreviewContract(t *testing.T) {
	e, err := NewSharedProtected(t.TempDir(), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	p := protectedFixture()
	q, err := json.Marshal(Request{Action: "previewImport", Value: p.YAML})
	if err != nil {
		t.Fatal(err)
	}
	if reply := e.Call(string(q)); reply != `{"count":1}` {
		t.Fatal("preview must only return a node count")
	}
	if _, err = e.do(Request{Action: "layout", Layout: layoutPrefs{PinModes: true}}); err != nil {
		t.Fatal(err)
	}
	got, err := e.do(Request{Action: "state"})
	if err != nil || !got.(State).Layout.PinModes || got.(State).VPNIssue != "missing" {
		t.Fatal("layout and sample state", err)
	}
	e.mu.Lock()
	e.observeDelay("Test", 55)
	m := e.nodeMeasure("Test")
	e.mu.Unlock()
	if m.MeasuredAt <= 0 || m.Delay != 55 {
		t.Fatal("missing latency timestamp")
	}
}
