package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/log"
)

func scheduled(t *testing.T, e *Engine) Profile {
	t.Helper()
	p := e.profiles.active()
	p.URL = "https://example.org/private-address"
	p.Name = "private-name"
	p.Hours = 6
	p.Updated = time.Now().Add(-7 * time.Hour).Unix()
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestScheduledRefresh(t *testing.T) {
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	if e.due(p, p.Updated+6*3600-1) || !e.due(p, p.Updated+6*3600) {
		t.Fatal("wrong due time")
	}
	local := p
	local.URL = ""
	local.Hours = 1
	if _, err := e.do(Request{Action: "add", Profile: local}); err == nil {
		t.Fatal("scheduled a local profile")
	}
	bad := p
	bad.Hours = -1
	if _, err := e.do(Request{Action: "save", Profile: bad}); err == nil {
		t.Fatal("invalid interval")
	}
	manual := p
	manual.Hours = 0
	manual.URL = "https://example.org/manual"
	run(Request{Action: "add", Profile: manual})
	run(Request{Action: "start"})
	current := e.active
	count := 0
	content := p.YAML
	var problem error
	e.download = func(_ context.Context, url string) (subscription, error) {
		count++
		if url != p.URL {
			t.Fatal("manual-only profile was fetched")
		}
		return subscription{YAML: content}, problem
	}
	e.updateDue(t.Context())
	e.updateDue(t.Context())
	if count != 1 || e.active != current || e.profiles.active().Updated <= p.Updated {
		t.Fatal("unchanged refresh restarted core or failed to advance schedule")
	}
	state := run(Request{Action: "state"})
	if state.Profiles[0].Hours != 6 || state.Profiles[1].Hours != 0 {
		t.Fatal("lost interval")
	}
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.dir, "profiles.json")
	before, _ := os.ReadFile(path)
	problem = errors.New("unavailable " + p.URL)
	e.updateDue(t.Context())
	e.updateDue(t.Context())
	after, _ := os.ReadFile(path)
	if count != 2 || !bytes.Equal(before, after) || e.active != current || e.updates[p.ID].Retry <= time.Now().Unix() {
		t.Fatal("backoff or rollback failed")
	}
	problem = nil
	content = "rules: [broken"
	if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil || e.active != current {
		t.Fatal("bad yaml applied")
	}
	content = p.YAML + "\n# new"
	delete(e.updates, p.ID)
	e.updateDue(t.Context())
	if count != 4 || e.profiles.active().YAML != content || e.active == current || !e.Switches().Running {
		t.Fatal("updated configuration not applied")
	}
	if _, err := e.do(Request{Action: "save", ID: p.ID, Profile: p, Revision: &p.Revision}); err == nil || e.profiles.active().YAML != content {
		t.Fatal("stale editor overwrote a scheduled update")
	}
	if logs := e.Call(`{"action":"logs"}`); strings.Contains(logs, "private-") || !strings.Contains(logs, "定时更新") {
		t.Fatal("unexpected log data")
	}
	run(Request{Action: "stop"})
	again, err := New(e.dir, false)
	if err != nil || again.profiles.active().Hours != 6 || again.profiles.active().YAML != content {
		t.Fatal("refresh persistence", err)
	}
}

func TestConcurrentSubscriptionChange(t *testing.T) {
	for _, scenario := range []string{"disable", "delete", "edit", "stopApp"} {
		t.Run(scenario, func(t *testing.T) {
			e, _, run := withDesktop(t)
			p := scheduled(t, e)
			if scenario == "delete" {
				s := run(Request{Action: "add", Profile: example()})
				run(Request{Action: "activate", ID: s.Profiles[1].ID})
			}
			pending := make(chan struct{})
			resume := make(chan struct{})
			e.download = func(ctx context.Context, url string) (subscription, error) {
				close(pending)
				select {
				case <-ctx.Done():
					return subscription{}, ctx.Err()
				case <-resume:
					return subscription{YAML: sample + "\n# obsolete"}, nil
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			go func() { defer close(done); e.updateDue(ctx) }()
			select {
			case <-pending:
			case <-time.After(time.Second):
				t.Fatal("worker did not start")
			}
			if !run(Request{Action: "state"}).Profiles[0].Fetching {
				t.Fatal("missing progress flag")
			}
			if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil {
				t.Fatal("overlapping fetch")
			}
			switch scenario {
			case "disable":
				p.Hours = 0
				run(Request{Action: "save", ID: p.ID, Profile: p})
			case "edit":
				p.YAML = sample + "\n# edited"
				run(Request{Action: "save", ID: p.ID, Profile: p})
			case "delete":
				run(Request{Action: "delete", ID: p.ID})
			case "stopApp":
				cancel()
			}
			close(resume)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("worker did not exit")
			}
			if scenario == "delete" {
				if e.profiles.index(p.ID) >= 0 {
					t.Fatal("deleted subscription returned")
				}
			} else if now := e.profiles.active(); now.YAML != p.YAML || now.Hours != p.Hours {
				t.Fatal("stale update won")
			}
			if len(e.updates) != 0 {
				t.Fatal("pending update leaked")
			}
		})
	}
}

type fakeLogin struct {
	*mockSystem
	status  LoginState
	changes int
	deny    bool
}

func (l *fakeLogin) LoginStatus() (LoginState, error) { return l.status, nil }
func (l *fakeLogin) SetLogin(enabled bool) error {
	if l.deny {
		return errors.New("denied")
	}
	l.changes++
	l.status.Enabled = enabled
	return nil
}

func TestPreferences(t *testing.T) {
	e, m, run := withDesktop(t)
	if _, err := e.do(Request{Action: "setLogin", Enabled: true}); err == nil {
		t.Fatal("enabled unavailable service")
	}
	service := &fakeLogin{mockSystem: m, status: LoginState{Supported: true}}
	e.AttachDesktop(service)
	if run(Request{Action: "state"}).Theme != "system" || service.changes != 0 {
		t.Fatal("defaults")
	}
	if s := run(Request{Action: "theme", Value: "dark"}); s.Theme != "dark" {
		t.Fatal(s.Theme)
	}
	if _, err := e.do(Request{Action: "theme", Value: "invalid"}); err == nil {
		t.Fatal("bad preference accepted")
	}
	for _, on := range []bool{true, false} {
		s, err := e.do(Request{Action: "setLogin", Enabled: on})
		if err != nil || s.(LoginState).Enabled != on || e.Switches().Running {
			t.Fatal("setting changed proxy", err)
		}
	}
	service.deny = true
	if _, err := e.do(Request{Action: "setLogin", Enabled: true}); err == nil || service.changes != 2 {
		t.Fatal("OS refusal ignored")
	}
	service.status.Pending = true
	s, err := e.do(Request{Action: "login"})
	if err != nil || !s.(LoginState).Pending || s.(LoginState).Enabled {
		t.Fatal("pending permission")
	}
	again, err := New(e.dir, false)
	if err != nil || again.profiles.Theme != "dark" {
		t.Fatal(err)
	}
}
func TestEventPrivacy(t *testing.T) {
	var history eventLog
	for i := 0; i < eventLimit+5; i++ {
		history.add("info", "test", "row")
	}
	rows := history.list(false)
	if len(rows) != eventLimit || rows[0].ID != eventLimit+5 || rows[eventLimit-1].ID != 6 {
		t.Fatal("ring order")
	}
	history.list(true)
	history.kernel(log.Event{LogLevel: log.DEBUG, Payload: "private"})
	history.kernel(log.Event{LogLevel: log.INFO, Payload: "[TCP] private --> private.example:443 match Rule(private) using private"})
	history.kernel(log.Event{LogLevel: log.WARNING, Payload: "[UDP] dial private --> private.example:53 error: timeout https://private"})
	history.kernel(log.Event{LogLevel: log.ERROR, Payload: "provider https://private.example"})
	rows = history.list(false)
	encoded, _ := json.Marshal(rows)
	if len(rows) != 3 || bytes.Contains(encoded, []byte("private")) || !bytes.Contains(encoded, []byte("443")) || rows[0].Level != "error" || rows[1].Level != "warn" {
		t.Fatal("unexpected log content", string(encoded))
	}
	if len(history.list(true)) != 0 || len(history.list(false)) != 0 {
		t.Fatal("clear failed")
	}
}

func TestBackgroundLifecycle(t *testing.T) {
	e, _, _ := withDesktop(t)
	scheduled(t, e)
	started := make(chan struct{})
	e.download = func(ctx context.Context, _ string) (subscription, error) {
		close(started)
		<-ctx.Done()
		return subscription{}, ctx.Err()
	}
	stop := e.Background(t.Context())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("no initial update")
	}
	log.Warnln("[TCP] dial private --> example.org:443 error: timeout")
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(e.Call(`{"action":"logs"}`), "连接超时") {
		if time.Now().After(deadline) {
			stop()
			t.Fatal("log stream inactive")
		}
		time.Sleep(time.Millisecond)
	}
	stop()
	if len(e.updates) != 0 || e.profiles.active().YAML != sample {
		t.Fatal("shutdown left an update running")
	}
}
