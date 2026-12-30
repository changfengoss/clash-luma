package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

const smartFixture = `proxies:
 - {name: HK 01, type: trojan, server: 127.0.0.1, port: 41001, password: private-fixture}
 - {name: Tokyo 02, type: trojan, server: 127.0.0.1, port: 41002, password: private-fixture}
 - {name: 大阪 03, type: trojan, server: 127.0.0.1, port: 41003, password: private-fixture}
proxy-groups:
 - {name: Private, type: select, proxies: [HK 01, Tokyo 02, 大阪 03, DIRECT]}
rules: ["MATCH,Private"]`

func smartDesktop(t *testing.T) (*Engine, func(Request) State, Request) {
	t.Helper()
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = smartFixture
	run(Request{Action: "save", ID: p.ID, Profile: p})
	run(Request{Action: "start"})
	return e, run, Request{Action: "monitor", ID: p.ID, Group: "Private", Enabled: true, Strategy: "fastest", Minutes: 5, Region: "JP"}
}

func waitRound(t *testing.T, run func(Request) State) State {
	t.Helper()
	limit := time.Now().Add(6 * time.Second)
	for time.Now().Before(limit) {
		s := run(Request{Action: "state"})
		if s.Batch != nil && !s.Batch.Running {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no completed check")
	return State{}
}

func TestSmartRegionAndManualOverride(t *testing.T) {
	for name, want := range map[string]string{"🇸🇬 Tokyo": "SG", "高速｜ＴＷ-02": "TW", "HK03": "HK", "印度尼西亚": "ID", "Dallas Business": "?", "Hong Kong 2": "HK", "大阪": "JP", "US-01": "US"} {
		if got := nodeRegion(name); got != want {
			t.Error(name, got)
		}
	}
	e, run, r := smartDesktop(t)
	for _, bad := range []string{"US", "*", "jp"} {
		invalid := r
		invalid.Region = bad
		if _, err := e.do(invalid); err == nil {
			t.Fatal("accepted missing or invalid region")
		}
	}
	var count atomic.Int32
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		count.Add(1)
		if nodeRegion(n.Name()) != "JP" {
			t.Error("probe outside region", n.Name())
		}
		if n.Name() == "Tokyo 02" {
			return 42, nil
		}
		return 100, nil
	}
	run(r)
	s := waitRound(t, run)
	if s.Batch.Total != 2 || count.Load() != 2 || e.profiles.active().Selected[r.Group] != "Tokyo 02" {
		t.Fatal(s.Batch)
	}
	run(Request{Action: "stop"})
	run(Request{Action: "start"})
	if s = waitRound(t, run); s.Monitor.Region != "JP" || s.Monitor.Strategy != "fastest" {
		t.Fatal("lost smart setting")
	}
	token := e.DesktopSession()
	e.DesktopOffline(token)
	if s = run(Request{Action: "state"}); !s.LinkDown || s.Batch != nil || !s.Running {
		t.Fatal("did not suspend monitor")
	}
	e.ObserveDesktopNetwork(token, true, false)
	e.ObserveDesktopNetwork(token, true, true)
	if s = run(Request{Action: "state"}); s.LinkDown || s.Recheck != 2 || !s.Running {
		t.Fatal("recheck not scheduled")
	}
	s = waitRound(t, run)
	if count.Load() != 6 || s.Recheck != 0 {
		t.Fatal("duplicate or missing network recovery", count.Load())
	}
	s = run(Request{Action: "select", Group: r.Group, Value: "HK 01"})
	if s.Monitor != nil || s.Batch != nil || e.profiles.active().Selected[r.Group] != "HK 01" {
		t.Fatal("manual selection lost")
	}
	e.ObserveDesktopNetwork(token, true, false)
	if e.smart.timer != nil {
		t.Fatal("manual override scheduled network probes")
	}
}

func TestSmartStable(t *testing.T) {
	j := &batchJob{selected: "current", remote: true, status: batchStatus{Times: map[string]int{"current": 200, "new": 151}, Fastest: "new"}}
	var s smartState
	w := &monitor{Strategy: "stable"}
	want := func(ok bool) {
		t.Helper()
		if got, msg := s.decision(w, j, "current"); got != ok {
			t.Fatal(msg)
		}
	}
	want(false)
	j.status.Times["new"] = 150
	want(false)
	want(true)
	j.status.Times["current"] = 400
	j.status.Times["new"] = 330
	want(false)
	want(false)
	w.Strategy = "fastest"
	want(true)
	w.Strategy = "failover"
	want(false)
	j.status.Times["current"] = -1
	want(true)
	j.status.Fastest = ""
	want(false)
}

func TestSmartBoundedRecovery(t *testing.T) {
	e, run, r := smartDesktop(t)
	e.probe = func(context.Context, C.Proxy) (uint16, error) { return 0, errors.New("offline") }
	run(r)
	for _, wait := range []int{5, 15, 30, 0} {
		s := waitRound(t, run)
		if s.Recheck != wait || s.Batch.Fastest != "" {
			t.Fatal("recovery budget", s.Recheck)
		}
		e.mu.Lock()
		if wait != 0 {
			e.scheduleSmart(e.profiles.active().Monitor, time.Millisecond, true)
		}
		e.mu.Unlock()
		if wait != 0 {
			deadline := time.Now().Add(3 * time.Second)
			for {
				e.mu.Lock()
				changed := e.smart.retries != map[int]int{5: 1, 15: 2, 30: 3}[wait]
				e.mu.Unlock()
				if changed {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("no next retry")
				}
				time.Sleep(time.Millisecond)
			}
		}
	}
	run(Request{Action: "stop"})
	if e.smart.timer != nil || e.batch != nil {
		t.Fatal("stale recovery timer")
	}
}

func TestDiagnosticChecksAndCancellation(t *testing.T) {
	e, run, r := smartDesktop(t)
	req := Request{Action: "diagnose", ID: r.ID, Enabled: true, Group: r.Group, Value: "HK 01"}
	e.lookup = func(context.Context) bool { return true }
	e.probe = func(_ context.Context, n C.Proxy) (uint16, error) {
		if n.Name() != "HK 01" {
			t.Error("not current node")
		}
		return 25, nil
	}
	v, err := e.do(req)
	if err != nil {
		t.Fatal(err)
	}
	d := v.(diagnosis)
	if d.Core != "ok" || d.Port != "ok" || d.DNS != "ok" || d.Node != "ok" || d.Delay != 25 {
		t.Fatal(d)
	}
	report, _ := json.Marshal(d)
	for _, unsafe := range []string{"Private", "127.0.0.1", "HK 01", "fixture", "http"} {
		if strings.Contains(string(report), unsafe) {
			t.Fatal("private data in diagnostics")
		}
	}
	req.Value = "DIRECT"
	if res, err := e.do(req); err != nil || res.(diagnosis).Node != "skip" {
		t.Fatal("unexpected route", err)
	}
	run(Request{Action: "stop"})
	run(Request{Action: "guard", Enabled: true})
	run(Request{Action: "start"})
	e.lookup = func(context.Context) bool { t.Error("DNS guard bypass"); return false }
	if res, err := e.do(req); err != nil || res.(diagnosis).DNS != "guard" {
		t.Fatal("guard", err)
	}
	entered := make(chan struct{})
	e.probe = func(c context.Context, _ C.Proxy) (uint16, error) { close(entered); <-c.Done(); return 0, c.Err() }
	done := make(chan error, 1)
	req.Value = "HK 01"
	go func() { _, err := e.do(req); done <- err }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("check did not start")
	}
	run(Request{Action: "stop"})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted stale report")
		}
	case <-time.After(time.Second):
		t.Fatal("stop blocked")
	}
}
