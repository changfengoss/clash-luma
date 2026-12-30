package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type davFixture struct {
	mu                            sync.Mutex
	remote                        string
	version                       int
	race, weak, redirect, corrupt bool
	writes                        int
}

const davTestPass = "fixture-safe-password"

func serverDAV(t *testing.T, engines ...*Engine) (*davFixture, Request) {
	t.Helper()
	f := &davFixture{}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		name, key, ok := r.BasicAuth()
		if !ok || name != "device" || key != "app-password" {
			w.WriteHeader(401)
			return
		}
		if f.redirect {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(307)
			return
		}
		if r.Method == "PROPFIND" && r.URL.Path == "/test/" && r.Header.Get("Depth") == "0" {
			w.WriteHeader(207)
			return
		}
		if r.URL.Path != "/test/"+davFile {
			w.WriteHeader(400)
			return
		}
		tag := fmt.Sprintf("%q", fmt.Sprint(f.version))
		if r.Method == "GET" {
			if f.remote == "" {
				w.WriteHeader(404)
				return
			}
			if f.weak {
				tag = "W/" + tag
			}
			w.Header().Set("ETag", tag)
			io.WriteString(w, f.remote)
			return
		}
		if r.Method == "PUT" {
			if f.race || (f.remote == "" && r.Header.Get("If-None-Match") != "*") || (f.remote != "" && r.Header.Get("If-Match") != tag) {
				w.WriteHeader(412)
				return
			}
			data, _ := io.ReadAll(r.Body)
			if !strings.HasPrefix(string(data), backupHeader) || strings.Contains(string(data), davTestPass) || strings.Contains(string(data), "fixture-secret") {
				t.Error("expected ciphertext")
			}
			f.remote = string(data)
			if f.corrupt {
				f.remote += "x"
			}
			f.writes++
			f.version++
			w.WriteHeader(201)
			return
		}
		w.WriteHeader(405)
	}))
	t.Cleanup(s.Close)
	for _, e := range engines {
		e.davTransport = s.Client().Transport
	}
	return f, Request{Action: "davCompare", DAV: davInput{s.URL + "/test", "device", "app-password"}, Password: davTestPass}
}
func davOK(t *testing.T, e *Engine, r Request) map[string]any {
	t.Helper()
	v, err := e.do(r)
	if err != nil {
		t.Fatal(r.Action, err)
	}
	return v.(map[string]any)
}
func compareDAV(t *testing.T, e *Engine, r Request, statuses ...string) Request {
	t.Helper()
	v := davOK(t, e, r)
	rows := v["rows"].([]davRow)
	got := []string{}
	for _, row := range rows {
		got = append(got, row.Status)
	}
	if !slices.Equal(got, statuses) {
		t.Fatalf("got %v want %v", got, statuses)
	}
	r.Action = "davApply"
	r.Enabled = true
	r.Token = v["token"].(string)
	return r
}
func TestBeta11Devices(t *testing.T) {
	a, _, _ := withDesktop(t)
	b, _, _ := withDesktop(t)
	f, r := serverDAV(t, a, b)
	p := a.profiles.active()
	p.URL = "https://example.org/fixture-secret"
	p.Hours = 6
	p.Labels = map[string]nodeLabel{"Tokyo": {Note: "meeting"}}
	p.Favorites = []string{"Tokyo"}
	p.Policy.Extra = []customRule{{Text: "DOMAIN,example.com,REJECT"}}
	if err := a.save(p); err != nil {
		t.Fatal(err)
	}
	check := r
	check.Action = "davTest"
	if _, err := a.do(check); err != nil {
		t.Fatal(err)
	}
	start := compareDAV(t, a, r, "localOnly")
	start.Choices = []string{"push"}
	davOK(t, a, start)
	if _, err := a.do(start); !errors.Is(err, errDavStale) {
		t.Fatal("replayed ticket")
	}
	f.mu.Lock()
	raw := f.remote
	f.mu.Unlock()
	cloud, err := decodeBackup(raw, r.Password)
	if err != nil || cloud.Entries[0].Hours != 0 || cloud.Entries[0].Port != 7890 || cloud.Entries[0].ID == p.ID {
		t.Fatal("snapshot", err)
	}
	q := b.profiles.active()
	q.YAML = "rules: [\"MATCH,REJECT\"]"
	if err = b.save(q); err != nil {
		t.Fatal(err)
	}
	init := compareDAV(t, b, r, "localOnly", "remoteOnly")
	init.Choices = []string{"push", "pull"}
	davOK(t, b, init)
	if len(b.profiles.Entries) != 2 || b.profiles.Current != q.ID || b.profiles.Entries[1].Labels["Tokyo"].Note != "meeting" {
		t.Fatal("selective import")
	}
	next := compareDAV(t, a, r, "same", "remoteOnly")
	next.Choices = []string{"skip", "pull"}
	davOK(t, a, next)
	update := b.profiles.Entries[1]
	update.Name = "Changed elsewhere"
	c := b.profiles
	c.Entries = slices.Clone(c.Entries)
	c.Entries[1] = update
	if err = b.commit(c); err != nil {
		t.Fatal(err)
	}
	modify := compareDAV(t, b, r, "same", "localChanged")
	modify.Choices = []string{"skip", "push"}
	davOK(t, b, modify)
	status := r
	status.Action = "davStatus"
	status.Password = ""
	response, err := a.do(status)
	if err != nil || !response.(map[string]bool)["changed"] {
		t.Fatal("foreground check", err)
	}
	compareDAV(t, a, r, "remoteChanged", "same")
	p.Favorites = append(p.Favorites, "Osaka")
	if err = a.save(p); err != nil {
		t.Fatal(err)
	}
	both := compareDAV(t, a, r, "conflict", "same")
	both.Choices = []string{"merge", "skip"}
	davOK(t, a, both)
	if a.profiles.active().Name != p.Name || a.profiles.active().Hours != 6 || a.profiles.active().Port != p.Port {
		t.Fatal("device settings clobbered")
	}
	compareDAV(t, b, r, "same", "remoteChanged")
	for _, e := range []*Engine{a, b} {
		raw, _ := os.ReadFile(filepath.Join(e.dir, "profiles.json"))
		public, _ := json.Marshal(e.state(e.profiles.active()))
		for _, secret := range []string{r.Password, r.DAV.Secret, r.DAV.Directory} {
			if strings.Contains(string(raw)+string(public), secret) {
				t.Fatal("credentials persisted or in status")
			}
		}
	}
}
func TestBeta11ConditionalWrites(t *testing.T) {
	e, _, _ := withDesktop(t)
	f, r := serverDAV(t, e)
	wrong := r
	wrong.DAV.Secret = "bad"
	if _, err := e.do(wrong); err == nil {
		t.Fatal("accepted bad auth")
	}
	for _, bad := range []string{"http://example.org", "https://user:pass`example.org", "https://example.org/?token=secret", "https://example.org/#test"} {
		invalid := r
		invalid.DAV.Directory = bad
		if _, err := e.remoteDAV(invalid.DAV); err == nil {
			t.Fatal("invalid URL")
		}
	}
	f.mu.Lock()
	f.redirect = true
	f.mu.Unlock()
	if _, err := e.do(r); err == nil {
		t.Fatal("redirect accepted")
	}
	f.mu.Lock()
	f.redirect = false
	f.mu.Unlock()
	first := compareDAV(t, e, r, "localOnly")
	first.Choices = []string{"push"}
	davOK(t, e, first)
	wrong = r
	wrong.Password = "other-password"
	if _, err := e.do(wrong); err == nil {
		t.Fatal("bad decryption")
	}
	p := e.profiles.active()
	p.Name = "Edit"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	stale := compareDAV(t, e, r, "localChanged")
	stale.Choices = []string{"push"}
	e.davPreview.until = time.Now().Add(-time.Minute)
	if _, err := e.do(stale); !errors.Is(err, errDavStale) {
		t.Fatal(err)
	}
	stale = compareDAV(t, e, r, "localChanged")
	stale.Choices = []string{"push"}
	f.mu.Lock()
	f.version++
	f.mu.Unlock()
	if _, err := e.do(stale); !errors.Is(err, errDavChanged) {
		t.Fatal(err)
	}
	stale = compareDAV(t, e, r, "localChanged")
	stale.Choices = []string{"push"}
	f.mu.Lock()
	f.race = true
	f.mu.Unlock()
	if _, err := e.do(stale); !errors.Is(err, errDavChanged) {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.race = false
	f.weak = true
	f.mu.Unlock()
	stale = compareDAV(t, e, r, "localChanged")
	stale.Choices = []string{"push"}
	if _, err := e.do(stale); !errors.Is(err, errDavReadOnly) {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.weak = false
	f.corrupt = true
	f.mu.Unlock()
	stale = compareDAV(t, e, r, "localChanged")
	stale.Choices = []string{"push"}
	before := e.davSerial
	if _, err := e.do(stale); !errors.Is(err, errDavWrite) || e.davSerial != before {
		t.Fatal("unverified upload committed", err)
	}
}
func TestBeta11RuleReview(t *testing.T) {
	e, _, _ := withDesktop(t)
	p := e.profiles.active()
	p.YAML = "rules: [\"MATCH,DIRECT\"]"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	rev := p.Revision
	r := Request{Action: "importRules", ID: p.ID, Revision: &rev, Value: "rules:\n - DOMAIN-SUFFIX,site.test,REJECT\n - DOMAIN,sub.site.test,DIRECT\n - DOMAIN-SUFFIX,site.test,REJECT\n - DOMAIN-SUFFIX,site.test,DIRECT\n - DST-PORT,8080,REJECT"}
	val, err := e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	stats := val.(ruleReport)
	if stats.Added != 4 || stats.Repeated != 1 || len(stats.Notices) != 2 || stats.Notices[0].Kind != "shadow" || stats.Notices[1].Kind != "conflict" {
		t.Fatal(stats)
	}
	r.Profile.Policy.Extra = stats.Extra
	r.Action = "traceRules"
	r.Target = "tcp"
	r.Profile.Port = 443
	r.Value = "sub.site.test"
	val, err = e.do(r)
	if err != nil || val.(traceReport).Target != "REJECT" || val.(traceReport).Matched != 1 {
		t.Fatal(val, err)
	}
	r.Profile.Policy.Extra[0].Disabled = true
	val, err = e.do(r)
	if err != nil || val.(traceReport).Target != "DIRECT" {
		t.Fatal(val, err)
	}
	r.Profile.Policy.Extra = []customRule{{Text: "IP-CIDR,192.0.2.0/24,REJECT"}}
	r.Profile.Policy.Sets = []localSet{{Name: "Local", Behavior: "domain", Entries: []string{"+.site.test"}, Target: "REJECT"}}
	val, err = e.do(r)
	if err != nil || val.(traceReport).Unknown != 1 || val.(traceReport).Matched != 2 {
		t.Fatal(val, err)
	}
	r.Value = "192.0.2.19"
	val, err = e.do(r)
	if err != nil || val.(traceReport).Matched != 1 {
		t.Fatal(val, err)
	}
	r.Action = "importRules"
	r.Value = "INVALID-RULE,fixture,REJECT"
	if _, err := e.do(r); err == nil {
		t.Fatal("invalid draft")
	}
	r.Action = "inspectRules"
	rev++
	if _, err := e.do(r); err == nil {
		t.Fatal("stale draft")
	}
	if len(e.profiles.active().Policy.Extra) != 0 {
		t.Fatal("draft persisted")
	}
}
