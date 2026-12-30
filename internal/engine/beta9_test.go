package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func reviewFixture(t *testing.T, e *Engine) Profile {
	t.Helper()
	p := scheduled(t, e)
	p.YAML = smartFixture
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVersionSafetyAndRollback(t *testing.T) {
	e, _, run := withDesktop(t)
	p := reviewFixture(t, e)
	run(Request{Action: "start"})
	before := e.active
	content := strings.NewReplacer("HK 01", "HK New", "41002", "41102").Replace(p.YAML)
	quota := parseUsage("total=600;download=20")
	calls := 0
	e.download = func(context.Context, string) (subscription, error) {
		calls++
		return subscription{YAML: content, Usage: quota}, nil
	}
	preview := func(r Request) versionPreview {
		t.Helper()
		data, err := e.do(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(data)
		if bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("127.0.0.1")) {
			t.Fatal("credentials in diff")
		}
		return data.(versionPreview)
	}
	d := preview(Request{Action: "previewRefresh", ID: p.ID})
	if d.Added.Count != 1 || d.Removed.Count != 1 || d.Changed.Count != 1 || d.Changed.Names[0] != "Tokyo 02" || e.active != before || len(e.profiles.Versions) != 0 {
		t.Fatal(d)
	}
	apply := Request{Action: "applyVersion", ID: p.ID, Value: d.Token}
	run(apply)
	if _, err := e.do(apply); err == nil {
		t.Fatal("token replay")
	}
	if calls != 1 || e.profiles.active().YAML != content || e.active == before {
		t.Fatal("preview not applied exactly once")
	}
	reloaded := e.active
	run(Request{Action: "refresh", ID: p.ID})
	if e.active != reloaded {
		t.Fatal("unchanged profile interrupted connections")
	}
	info, err := e.do(Request{Action: "versions", ID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	list := info.([]versionInfo)
	if len(list) != 1 || list[0].Nodes != 3 {
		t.Fatal(list)
	}
	for _, invalid := range []string{sample, "rules: ['MATCH,unknown']", "bad: ["} {
		content = invalid
		if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil {
			t.Fatal("invalid accepted")
		}
		if _, err := e.do(Request{Action: "previewRefresh", ID: p.ID}); err == nil {
			t.Fatal("bad preview")
		}
		if e.active != reloaded || len(e.profiles.Versions[p.ID]) != 1 {
			t.Fatal("failed update changed live state")
		}
	}
	d = preview(Request{Action: "previewRollback", ID: p.ID, Value: list[0].Key})
	apply.Value = d.Token
	result := run(apply)
	if e.profiles.active().YAML != p.YAML || e.profiles.active().Usage != quota || len(e.profiles.Versions[p.ID]) != 2 || result.Profiles[0].Failure != "" {
		t.Fatal("rollback lost metadata")
	}
	if _, err := e.do(Request{Action: "previewRefresh", ID: p.ID, Enabled: true, Target: p.ID, Group: "Private", Value: "DIRECT"}); err == nil {
		t.Fatal("direct fallback allowed")
	}
}
func TestVersionPersistenceAndStaleness(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{72}, 32)
	open := func() *Engine {
		e, err := NewProtected(dir, true, key, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Stop() })
		return e
	}
	e := open()
	p := reviewFixture(t, e)
	n := 0
	e.download = func(context.Context, string) (subscription, error) {
		n++
		return subscription{YAML: p.YAML + fmt.Sprintf("\n# %d", n)}, nil
	}
	for range 7 {
		if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "profiles.json"))
	if err != nil || !bytes.HasPrefix(b, []byte(sealedHeader)) || bytes.Contains(b, []byte("private-fixture")) {
		t.Fatal("unsealed")
	}
	e = open()
	versions := e.profiles.Versions[p.ID]
	if len(versions) != 5 {
		t.Fatal("retention")
	}
	for i, v := range versions {
		source, err := v.source()
		if err != nil || !strings.HasSuffix(source, fmt.Sprintf("# %d", 6-i)) {
			t.Fatal(i, err)
		}
	}
	corrupted := versions[0]
	corrupted.Data = corrupted.Data[:len(corrupted.Data)-3]
	if _, err := corrupted.source(); err == nil {
		t.Fatal("truncated accepted")
	}
	back := Request{Action: "previewRollback", ID: p.ID, Value: versions[0].Key}
	v, err := e.do(back)
	if err != nil {
		t.Fatal(err)
	}
	apply := Request{Action: "applyVersion", ID: p.ID, Value: v.(versionPreview).Token}
	e.review.until = time.Now().Add(-time.Minute)
	if _, err = e.do(apply); err == nil {
		t.Fatal("expired accepted")
	}
	v, err = e.do(back)
	if err != nil {
		t.Fatal(err)
	}
	apply.Value = v.(versionPreview).Token
	edit := e.profiles.active()
	edit.Name = "new"
	if _, err = e.do(Request{Action: "save", ID: p.ID, Profile: edit}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(apply); err == nil {
		t.Fatal("applied after edit")
	}
	edit.URL = ""
	edit.Hours = 0
	if _, err = e.do(Request{Action: "save", ID: p.ID, Profile: edit}); err != nil || len(e.profiles.Versions) != 0 {
		t.Fatal("orphaned history", err)
	}
}
func TestVersionConcurrentPreview(t *testing.T) {
	e, _, run := withDesktop(t)
	p := reviewFixture(t, e)
	entered, done := make(chan struct{}), make(chan struct{})
	e.download = func(context.Context, string) (subscription, error) {
		close(entered)
		<-done
		return subscription{YAML: p.YAML}, nil
	}
	result := make(chan error, 1)
	go func() { _, err := e.do(Request{Action: "previewRefresh", ID: p.ID}); result <- err }()
	<-entered
	p.Name = "edited during download"
	run(Request{Action: "save", ID: p.ID, Profile: p})
	close(done)
	if err := <-result; !errors.Is(err, errChangedCatalog) {
		t.Fatal(err)
	}
}

type traceTransport func(*http.Request) (*http.Response, error)

func (t traceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
func TestPrivacyTrace(t *testing.T) {
	for _, test := range []struct {
		body   string
		status int
		v6, ok bool
	}{
		{"ip=192.0.2.5\nloc=JP\nother=secret", 200, false, true},
		{"ip=2001:db8::9\nloc=JP", 200, true, true},
		{"ip=192.0.2.5", 200, true, false},
		{"ip=192.0.2.5", 302, false, false},
		{"ip=192.0.2.5\nip=192.0.2.6", 200, false, false},
		{"ip=10.0.1.1", 200, false, false},
		{"ip=127.0.0.1", 200, false, false},
		{"ip=malformed", 200, false, false},
		{"ip=192.0.2.5\n" + strings.Repeat("x", 4096), 200, false, false},
	} {
		got := traceExit(context.Background(), traceTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme != "https" || r.URL.Path != "/cdn-cgi/trace" || r.Header.Get("Cache-Control") != "no-store" {
				t.Fatal("invalid endpoint")
			}
			return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body))}, nil
		}), test.v6)
		if (got != nil) != test.ok || got != nil && (got.Country != "JP" || got.Millis <= 0) {
			t.Fatal(got)
		}
	}
}
func TestPrivacyAudit(t *testing.T) {
	e, run, r := smartDesktop(t)
	p := e.profiles.active()
	p.Policy.DNS = []string{"https://1.1.1.1/dns-query"}
	p.Policy.StrictDNS = true
	d, err := e.privacyCheck(p)
	if err != nil || d.DNS != "strict" {
		t.Fatal(d, err)
	}
	p.Policy.StrictDNS = false
	p.Policy.Fallback = []string{"1.1.1.1"}
	d, err = e.privacyCheck(p)
	if err != nil || d.DNS != "mixed" {
		t.Fatal(d, err)
	}
	if _, err = e.do(Request{Action: "exitCheck", ID: r.ID, Group: r.Group, Value: "HK 01"}); err == nil {
		t.Fatal("probe without consent")
	}
	if _, err = e.do(Request{Action: "exitCheck", ID: r.ID, Enabled: true, Group: r.Group, Value: "DIRECT"}); err == nil {
		t.Fatal("direct probe allowed")
	}
	if _, err = e.do(Request{Action: "exitCheck", ID: r.ID, Enabled: true, Group: r.Group, Value: "Tokyo 02"}); err == nil {
		t.Fatal("inactive node accepted")
	}
	s := run(Request{Action: "state"})
	if s.Today == nil || s.Today.Date != time.Now().Format(time.DateOnly) {
		t.Fatal("daily metric missing")
	}
	b, _ := json.Marshal([]any{s, d, e.events.list(false)})
	for _, bad := range []string{"private-fixture", "1.1.1.1", "192.0.2.5", "dns-query"} {
		if bytes.Contains(b, []byte(bad)) {
			t.Fatal("sensitive output")
		}
	}
}

// Refuse the TLS handshakes locally and assert the fixed exit checks plus
// subscription retrieval all reached the requested proxy, with no fallback.
func TestPrivacyNodeOnly(t *testing.T) {
	hosts := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			t.Error("unexpected method", r.Method)
		}
		hosts <- r.Host
		w.WriteHeader(502)
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	p.YAML = fmt.Sprintf("proxies: [{name: Tokyo, type: http, server: 127.0.0.1, port: %d}]\nproxy-groups: [{name: Route, type: select, proxies: [Tokyo]}]\nrules: ['MATCH,Route']", port)
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "start"})
	e.download = func(context.Context, string) (subscription, error) {
		t.Fatal("default transport used")
		return subscription{}, nil
	}
	r := Request{Action: "exitCheck", ID: p.ID, Target: p.ID, Group: "Route", Value: "Tokyo", Enabled: true}
	result, err := e.do(r)
	if err != nil || result.(exitReport) != (exitReport{}) {
		t.Fatal(err, result)
	}
	r.Action = "previewRefresh"
	if _, err = e.do(r); err == nil {
		t.Fatal("failed proxy accepted")
	}
	if len(hosts) != 3 {
		t.Fatal("unexpected number of requests", len(hosts))
	}
	got := []string{<-hosts, <-hosts, <-hosts}
	slices.Sort(got)
	if !slices.Equal(got, []string{"1.1.1.1:443", "[2606:4700:4700::1111]:443", "example.org:443"}) {
		t.Fatal(got)
	}
}
