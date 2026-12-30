//go:build darwin || linux

package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestGeoSharedLibrary(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{57}, 32)
	open := func() *Engine {
		e, err := NewSharedProtected(dir, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.Stop() })
		return e
	}
	app, ext := open(), open()
	p := protectedFixture()
	p.YAML = strings.Replace(p.YAML, "'MATCH,TestGroup'", "'GEOSITE,cn,TestGroup','GEOIP,CN,DIRECT','IP-ASN,123,DIRECT','MATCH,TestGroup'", 1)
	if _, err := app.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err != nil {
		t.Fatal(err)
	}
	p = app.profiles.active()
	plan := geoTestPlan(t, app, p.ID)
	if !slices.Equal(plan.Files, []string{"GeoIP", "GeoSite", "ASN"}) || !slices.Equal(plan.Nodes, []string{"Test"}) {
		t.Fatal(plan)
	}
	// A second process must see the same selected profile without a VPN
	// launch. The iOS node policy still applies during a local save.
	if other := geoTestPlan(t, ext, p.ID); other.Revision != p.Revision {
		t.Fatal(other)
	}
	plain := p
	plain.YAML = strings.Replace(p.YAML, "type: trojan", "type: http", 1)
	if _, err := app.do(Request{Action: "add", Profile: plain, UseAfterSave: true}); !errors.Is(err, errStoreNode) || app.profiles.Current != p.ID {
		t.Fatal("store policy or atomic selection lost", err)
	}
	begin := Request{Action: "geoBegin", ID: p.ID, Revision: &p.Revision, Group: "node", Value: "Test"}
	// The test endpoint is loopback. No call goes to the public origin.
	job, err := app.do(begin)
	if err != nil {
		t.Fatal(err)
	}
	id := job.(geoProgress).ID
	if _, err := app.do(Request{Action: "geoStatus", ID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.do(Request{Action: "geoCancel", ID: id}); err != nil {
		t.Fatal(err)
	}
	job, err = app.do(begin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ext.do(Request{Action: "save", Profile: p, ID: p.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.do(Request{Action: "geoStatus", ID: job.(geoProgress).ID}); !errors.Is(err, errGeoChanged) {
		t.Fatal("did not discard previous revision", err)
	}
	if _, err := app.do(begin); !errors.Is(err, errGeoChanged) {
		t.Fatal("allowed a stale download", err)
	}
}

func TestMobileManualRefresh(t *testing.T) {
	for _, platform := range []string{"ios", "android"} {
		t.Run(platform, func(t *testing.T) {
			var calls atomic.Int32
			original := protectedFixture()
			updated := strings.Replace(original.YAML, "1234", "8443", 1)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 3 {
					_, _ = w.Write([]byte("proxies: ["))
					return
				}
				w.Header().Set("Subscription-Userinfo", "download=100; total=1024")
				_, _ = w.Write([]byte(updated))
			}))
			defer server.Close()
			key := make([]byte, 32)
			var e *Engine
			var err error
			if platform == "ios" {
				e, err = NewSharedProtected(t.TempDir(), key)
			} else {
				e, err = NewProtected(t.TempDir(), true, key, true)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer e.Stop()
			e.download = func(ctx context.Context, url string) (subscription, error) {
				return downloadVia(ctx, url, server.Client().Transport)
			}
			original.URL = server.URL + "/fixture-token"
			id := e.profiles.Current
			if _, err := e.do(Request{Action: "save", ID: id, Profile: original}); err != nil {
				t.Fatal(err)
			}
			req, _ := json.Marshal(Request{Action: "refresh", ID: id})
			for i, want := range []string{`"refreshChanged":true`, `"refreshChanged":false`, `"error":`} {
				body := e.Call(string(req))
				if !strings.Contains(body, want) || strings.Contains(body, "fixture-token") || strings.Contains(body, "fixture-only") {
					t.Fatalf("refresh %d: unexpected bridge response", i+1)
				}
				p := e.profiles.active()
				if calls.Load() != int32(i+1) || p.ID != id || p.YAML != updated ||
					p.Usage == nil || p.Usage.Download == nil || *p.Usage.Download != 100 {
					t.Fatalf("refresh %d: subscription content or usage mismatch", i+1)
				}
			}
		})
	}
}

func TestSharedProfiles(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{45}, 32)
	legacy, err := NewProtected(dir, false, key, true)
	if err != nil {
		t.Fatal(err)
	}
	first := protectedFixture()
	if err = legacy.save(first); err != nil {
		t.Fatal(err)
	}
	open := func() *Engine {
		e, err := NewSharedProtected(dir, key)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	app, ext := open(), open()
	defer ext.Stop()
	old := app.profiles.active()
	if old.Name != first.Name || old.ID == "" || old.YAML != first.YAML {
		t.Fatal("lost legacy profile")
	}
	second := first
	second.Name = "Second"
	second.URL = "https://example.org/fixture-only"
	second.Hours = 1
	if _, err = app.do(Request{Action: "add", Profile: second}); err == nil {
		t.Fatal("schedule allowed on iOS")
	}
	second.Hours = 0
	result, err := app.do(Request{Action: "add", Profile: second})
	if err != nil {
		t.Fatal(err)
	}
	id := result.(State).Profiles[1].ID
	if _, err = app.do(Request{Action: "activate", ID: id}); err != nil {
		t.Fatal(err)
	}
	// The extension existed before the edit. It must read the new selection.
	a, b := net.Pipe()
	defer b.Close()
	if err = ext.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	if ext.profiles.Current != id {
		t.Fatal("tunnel used stale selection")
	}
	for _, op := range []string{"activate", "edit", "delete", "save", "add", "refresh", "backup", "history", "monitor", "folder", "createInbox", "searchProfiles"} {
		if _, err = ext.do(Request{Action: op, ID: old.ID}); err == nil {
			t.Fatal("unexpected operation", op)
		}
	}
	if _, err = ext.do(Request{Action: "mode", Value: "global"}); err != nil {
		t.Fatal(err)
	}
	if _, err = ext.do(Request{Action: "favorite", Group: "TestGroup", Value: "Test", ID: id, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = ext.do(Request{Action: "select", Group: "TestGroup", Value: "Test"}); err != nil {
		t.Fatal(err)
	}
	if err = app.commit(app.profiles); !errors.Is(err, errChangedCatalog) {
		t.Fatal("stale commit", err)
	}
	if err = ext.Stop(); err != nil {
		t.Fatal(err)
	}
	result, err = app.do(Request{Action: "edit", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	p := result.(Profile)
	if p.Mode != "global" || p.Selected["TestGroup"] != "Test" || len(p.Favorites) != 1 {
		t.Fatal("app did not reload tunnel preferences")
	}
	if _, err = app.do(Request{Action: "delete", ID: id}); err == nil {
		t.Fatal("deleted active profile")
	}
	if _, err = app.do(Request{Action: "delete", ID: old.ID}); err != nil {
		t.Fatal(err)
	}
	if len(open().profiles.Entries) != 1 {
		t.Fatal("deletion did not persist")
	}
	data, err := os.ReadFile(filepath.Join(dir, "profiles.json"))
	if err != nil || bytes.Contains(data, []byte("fixture-only")) || !bytes.HasPrefix(data, []byte(sealedHeader)) {
		t.Fatal("unencrypted catalog")
	}
	if err = writeData(dir, "profiles.json", []byte("broken")); err != nil {
		t.Fatal(err)
	}
	if _, err = app.do(Request{Action: "mode", Value: "rule"}); err == nil {
		t.Fatal("overwrote unreadable catalog")
	}
	if app.profiles.Current != id {
		t.Fatal("in-memory state corrupted")
	}
}

func TestStoreLiveSwitch(t *testing.T) {
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	before := e.profiles.Current
	next := protectedFixture()
	next.URL = "https://example.org/fixture"
	if _, err = e.do(Request{Action: "save", Profile: next, ID: before}); err != nil {
		t.Fatal(err)
	}
	result, err := e.do(Request{Action: "add", Profile: example()})
	if err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	if err = e.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "activate", ID: result.(State).Profiles[1].ID}); !errors.Is(err, errMissingEndpoint) {
		t.Fatal(err)
	}
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: sample}, nil }
	if _, err = e.do(Request{Action: "refresh", ID: before}); !errors.Is(err, errMissingEndpoint) {
		t.Fatal(err)
	}
	if !e.Switches().Running || e.profiles.Current != before || e.profiles.active().YAML == sample || e.updates[before].Failure != "policy" {
		t.Fatal("invalid switch changed active connection")
	}
}

func TestSessionCounts(t *testing.T) {
	dir := t.TempDir()
	open := func() *Engine {
		e, err := NewProtected(dir, true, make([]byte, 32), false)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := open()
	defer e.Stop()
	check := func(want sessionStats) {
		t.Helper()
		r, err := e.do(Request{Action: "state"})
		if err != nil {
			t.Fatal(err)
		}
		if got := r.(State).Session; got != want {
			t.Fatalf("session %+v, want %+v", got, want)
		}
	}
	e.NetworkChanged()
	check(sessionStats{})
	next, err := e.do(Request{Action: "add", Profile: protectedFixture()})
	if err != nil {
		t.Fatal(err)
	}
	id := next.(State).Profiles[1].ID
	a, b := net.Pipe()
	defer b.Close()
	if err := e.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	e.NetworkChanged()
	for i := 0; i < 2; i++ {
		if _, err = e.do(Request{Action: "activate", ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	check(sessionStats{Starts: 1, Refreshes: 1, Reloads: 1})
	for i := 0; i < 2; i++ {
		if err := e.Stop(); err != nil {
			t.Fatal(err)
		}
		e.NetworkChanged()
	}
	check(sessionStats{Starts: 1, Stops: 1, Refreshes: 1, Reloads: 1})
	e = open()
	defer e.Stop()
	check(sessionStats{})
}

func TestSmartSharedMobile(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{31}, 32)
	app, err := NewSharedProtected(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	p := protectedFixture()
	p.YAML = smartFixture
	state, err := app.do(Request{Action: "add", Profile: p, UseAfterSave: true})
	if err != nil {
		t.Fatal(err)
	}
	id := state.(State).Current
	ext, err := NewSharedProtected(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	defer ext.Stop()
	a, b := net.Pipe()
	defer b.Close()
	if err = ext.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	ext.probe = func(_ context.Context, n C.Proxy) (uint16, error) {
		if n.Name() == "大阪 03" {
			return 10, nil
		}
		return 50, nil
	}
	run := func(r Request) State {
		v, err := ext.do(r)
		if err != nil {
			t.Fatal(err)
		}
		return v.(State)
	}
	run(Request{Action: "monitor", ID: id, Group: "Private", Region: "JP", Strategy: "stable", Minutes: 10, Enabled: true})
	waitRound(t, run)
	ext.NetworkUnavailable()
	if s := run(Request{Action: "state"}); !s.Running || !s.LinkDown || s.Batch != nil {
		t.Fatal("VPN not preserved on loss")
	}
	ext.NetworkChanged()
	if s := run(Request{Action: "state"}); s.Recheck != 2 || s.LinkDown {
		t.Fatal("no recovery on mobile")
	}
	ext.lookup = func(context.Context) bool { return true }
	result, err := ext.do(Request{Action: "diagnose", ID: id, Group: "Private", Value: "大阪 03", Enabled: true})
	if err != nil || result.(diagnosis).Delay != 10 || result.(diagnosis).Port != "skip" {
		t.Fatal(result, err)
	}
	if err = ext.Stop(); err != nil {
		t.Fatal(err)
	}
	offline, err := app.do(Request{Action: "edit", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	saved := offline.(Profile)
	if saved.Monitor == nil || saved.Monitor.Region != "JP" || saved.Selected["Private"] != "大阪 03" {
		t.Fatal("shared selections not persisted")
	}
}

func TestPrivacySharedControls(t *testing.T) {
	e, err := NewSharedProtected(t.TempDir(), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	id := e.profiles.Current
	if _, err = e.do(Request{Action: "save", ID: id, Profile: protectedFixture()}); err != nil {
		t.Fatal(err)
	}
	for _, enable := range []bool{true, false} {
		v, err := e.do(Request{Action: "privacyCheck", ID: id})
		if err != nil {
			t.Fatal(err)
		}
		rev := v.(privacyAudit).Revision
		r := Request{Action: "privacyDNS", ID: id, Revision: &rev, Enabled: enable}
		s, err := e.do(r)
		if err != nil || s.(State).StrictDNS != enable {
			t.Fatal(err)
		}
		if _, err = e.do(r); err == nil {
			t.Fatal("stale DNS settings accepted")
		}
		s, err = e.do(Request{Action: "guard", Enabled: enable})
		if !enable {
			if !errors.Is(err, errStoreGuard) || !e.Switches().Guard {
				t.Fatal("store guard can be disabled", err)
			}
		} else if err != nil || !s.(State).Guard {
			t.Fatal(err)
		}
	}
	a, b := net.Pipe()
	defer b.Close()
	if err = e.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "privacyCheck", ID: id}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"privacyDNS", "guard", "versions", "previewRefresh", "previewRollback", "applyVersion"} {
		if _, err = e.do(Request{Action: action, ID: id}); err == nil {
			t.Fatal("offline-only action accepted", action)
		}
	}
}

func TestAppendSharedCatalog(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, 32)
	open := func() *Engine {
		e, err := NewSharedProtected(dir, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Stop() })
		return e
	}
	app := open()
	p := protectedFixture()
	id := app.profiles.Current
	if _, err := app.do(Request{Action: "save", ID: id, Profile: p}); err != nil {
		t.Fatal(err)
	}
	other := open()
	doc := standalone(t, app, "trojan://test@127.0.0.1:443#Work")
	r := Request{Action: "previewAppend", ID: id, Value: doc.YAML}
	v, err := app.do(r)
	if err != nil {
		t.Fatal(err)
	}
	info := v.(nodeAddition)
	r.Action = "appendNodes"
	r.Revision = &info.Revision
	if _, err = other.do(r); err != nil {
		t.Fatal(err)
	}
	if _, err = app.do(r); !errors.Is(err, errChangedCatalog) {
		t.Fatal("lost concurrent shared edit", err)
	}
	if !strings.Contains(app.profiles.active().YAML, "Work") {
		t.Fatal("shared catalog failed to sync")
	}
}

func TestAllLatencyShared(t *testing.T) {
	e, err := NewSharedProtected(t.TempDir(), bytes.Repeat([]byte{57}, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	if _, err = e.do(Request{Action: "add", Profile: protectedFixture(), UseAfterSave: true}); err != nil {
		t.Fatal(err)
	}
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) { <-ctx.Done(); return 0, ctx.Err() }
	id := e.profiles.Current
	v, err := e.do(Request{Action: "batch", Target: "inline", ID: id})
	if err != nil || v.(State).Running || !slices.Equal(v.(State).Batch.Inline, []string{"Test"}) {
		t.Fatal("offline iOS probe", err)
	}
	if _, err = e.do(Request{Action: "cancelBatch", Target: "all", ID: id}); err != nil || e.batch != nil {
		t.Fatal("offline cancel", err)
	}
}

func TestFolderMobileStorage(t *testing.T) {
	for _, osName := range []string{"ios", "android"} {
		t.Run(osName, func(t *testing.T) {
			dir, key := t.TempDir(), bytes.Repeat([]byte{13}, 32)
			open := func() *Engine {
				var e *Engine
				var err error
				if osName == "ios" {
					e, err = NewSharedProtected(dir, key)
				} else {
					e, err = NewProtected(dir, true, key, true)
				}
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = e.Stop() })
				return e
			}
			e := open()
			v, err := e.do(Request{Action: "folder", Strategy: "create", Value: "Private fixture"})
			if err != nil {
				t.Fatal(err)
			}
			id := v.(State).Folders[0].ID
			one := standalone(t, e, "trojan://fixture@127.0.0.1:443#Tokyo")
			if _, err = e.do(Request{Action: "createInbox", Folder: id, Value: one.YAML}); err != nil {
				t.Fatal(err)
			}
			blob, err := os.ReadFile(filepath.Join(dir, "profiles.json"))
			if err != nil || bytes.Contains(blob, []byte("Private fixture")) {
				t.Fatal("unencrypted or missing library", err)
			}
			saved := open().profiles
			if folderName(saved.Folders, id) != "Private fixture" || !hasInbox(saved.Entries, id, "") {
				t.Fatal("missing folder after relaunch")
			}
		})
	}
}
