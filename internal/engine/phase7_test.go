package engine

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestSwitchOnlyOnConfirmedFailure(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = `proxies:
 - {name: First, type: socks5, server: 127.0.0.1, port: 41001}
 - {name: Second, type: socks5, server: 127.0.0.1, port: 41002}
proxy-groups:
 - {name: Remote, type: select, proxies: [First, Second, DIRECT]}
rules: ["MATCH,Remote"]`
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	req := Request{Action: "monitor", Group: "Remote", Enabled: true, ID: p.ID, Minutes: 1}
	wait := func() {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for time.Now().Before(until) {
			s := run(Request{Action: "state"})
			if s.Batch != nil && !s.Batch.Running {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("probes did not complete")
	}
	var attempts atomic.Int32
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		if n.Name() == "First" {
			if attempts.Add(1) == 1 {
				return 0, errors.New("temporary")
			}
			return 500, nil
		}
		return 15, nil
	}
	run(req)
	wait()
	if attempts.Load() != 2 || e.profiles.active().Selected["Remote"] == "Second" {
		t.Fatal("replaced recovered node")
	}
	run(Request{Action: "stop"})
	if e.batch != nil || e.profiles.active().Monitor == nil {
		t.Fatal("monitor lifetime")
	}
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		if n.Name() == "First" {
			return 0, errors.New("offline")
		}
		return 11, nil
	}
	run(Request{Action: "start"})
	wait()
	if e.profiles.active().Selected["Remote"] != "Second" {
		t.Fatal("did not fail over")
	}
	run(Request{Action: "select", Group: "Remote", Value: "DIRECT"})
	run(Request{Action: "stop"})
	run(Request{Action: "start"})
	wait()
	if e.profiles.active().Selected["Remote"] != "DIRECT" {
		t.Fatal("replaced built-in")
	}
	req.Enabled = false
	if s := run(req); s.Monitor != nil || s.Batch != nil {
		t.Fatal("monitor still active")
	}
	req.Enabled = true
	if _, err := e.do(req); err == nil {
		t.Fatal("enabled for built-in")
	}
}

func TestTrafficAccounting(t *testing.T) {
	e, _, run := withDesktop(t)
	a := e.profiles.active()
	b := run(Request{Action: "add", Profile: a}).Profiles[1].ID
	run(Request{Action: "start"})
	mgr := statistic.DefaultManager
	mgr.PushUploaded(200)
	mgr.PushDownloaded(100)
	e.recordTraffic(true)
	e.recordTraffic(true)
	run(Request{Action: "activate", ID: b})
	mgr.PushDownloaded(400)
	run(Request{Action: "stop"})
	run(Request{Action: "start"})
	mgr.PushUploaded(30)
	run(Request{Action: "stop"})
	e.loadHistory()
	days, _ := e.history(a.ID)
	if len(days) != 30 || days[29].Up != 200 || days[29].Down != 100 {
		t.Fatal(days)
	}
	days, _ = e.history(b)
	if days[29].Up != 30 || days[29].Down != 400 {
		t.Fatal(days)
	}
	old := time.Now().AddDate(0, 0, -31).Format(time.DateOnly)
	e.traffic.days[b][old] = trafficDay{Date: old, Down: 100}
	e.pruneDays(time.Now())
	if _, ok := e.traffic.days[b][old]; ok {
		t.Fatal("old history retained")
	}
	run(Request{Action: "delete", ID: a.ID})
	if _, ok := e.traffic.days[a.ID]; ok {
		t.Fatal("deleted profile retained")
	}
}

func TestRemoteSetSchedule(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	set := localSet{Name: "demo", URL: "https://example.org/rules", Hours: 6, Target: "DIRECT", Behavior: "domain", Entries: []string{"one.test"}}
	p.Policy.Sets = []localSet{set}
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "start"})
	before := e.active
	ctx := context.Background()
	calls := 0
	e.download = func(context.Context, string) (subscription, error) {
		calls++
		return subscription{YAML: "one.test"}, nil
	}
	e.updateSets(ctx)
	e.updateSets(ctx)
	if calls != 1 || e.active != before {
		t.Fatal("unchanged content reloaded")
	}
	p = e.profiles.active()
	p.Policy.Sets[0].Updated = 0
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: "payload: ['+.two.test']"}, nil
	}
	e.updateSets(ctx)
	latest := e.profiles.active()
	if latest.Policy.Sets[0].Entries[0] != "+.two.test" || e.active == before || latest.Revision <= p.Revision {
		t.Fatal("refresh failed")
	}
	before = e.active
	latest.Policy.Sets[0].Updated = 0
	calls = 0
	e.download = func(context.Context, string) (subscription, error) {
		calls++
		return subscription{YAML: "bad rule!"}, nil
	}
	e.updateSets(ctx)
	e.updateSets(ctx)
	if calls != 1 || e.active != before || len(e.setRetry) != 1 {
		t.Fatal("retry/rollback")
	}
	clear(e.setRetry)
	e.download = func(context.Context, string) (subscription, error) {
		cur := e.profiles.active()
		cur.Revision++
		cur.Policy.Sets[0].Disabled = true
		if err := e.save(cur); err != nil {
			t.Fatal(err)
		}
		return subscription{YAML: "late.test"}, nil
	}
	e.updateSets(ctx)
	if !e.profiles.active().Policy.Sets[0].Disabled || e.active != before {
		t.Fatal("stale response applied")
	}
}

func TestEncryptedBackup(t *testing.T) {
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	p.Favorites = []string{"test-node"}
	p.Policy.Sets = []localSet{{Name: "Sites", Entries: []string{"example.org"}, Target: "DIRECT", Behavior: "domain"}}
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	const password = "test-local-only"
	v, err := e.do(Request{Action: "backup", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(v.(map[string]string)["path"])
	if err != nil || strings.Contains(string(file), p.URL) || !strings.HasPrefix(string(file), backupHeader) {
		t.Fatal("bad archive", err)
	}
	req := Request{Action: "previewBackup", Value: string(file), Password: password}
	if _, err = e.do(req); err != nil {
		t.Fatal(err)
	}
	req.Action = "restore"
	req.Enabled = true
	for _, bad := range []Request{
		{Action: "restore", Value: string(file), Password: "wrong-password", Enabled: true},
		{Action: "restore", Value: string(file[:80]) + "AAAA" + string(file[84:]), Password: password, Enabled: true},
	} {
		if _, err = e.do(bad); err == nil || len(e.profiles.Entries) != 1 {
			t.Fatal("accepted corrupted backup")
		}
	}
	run(Request{Action: "start"})
	if _, err = e.do(req); err == nil {
		t.Fatal("restore while active")
	}
	run(Request{Action: "stop"})
	s := run(req)
	got := e.profiles.active()
	if len(s.Profiles) != 2 || got.ID == p.ID || got.URL != p.URL || got.Hours != 6 || len(got.Policy.Sets) != 1 || len(got.Favorites) != 1 {
		t.Fatal("restore failed")
	}
}

func TestInstallNeedsIdleAndConsent(t *testing.T) {
	e, _, run := withDesktop(t)
	launched := 0
	e.AttachUpdates(func(string, string, string) (any, error) { launched++; return nil, nil })
	req := Request{Action: "installUpdate"}
	if _, err := e.do(req); err == nil {
		t.Fatal("missing confirmation")
	}
	req.Enabled = true
	run(Request{Action: "start"})
	if _, err := e.do(req); err == nil || launched != 0 {
		t.Fatal("install while connected")
	}
	run(Request{Action: "stop"})
	if _, err := e.do(req); err != nil || launched != 1 {
		t.Fatal(err)
	}
}
