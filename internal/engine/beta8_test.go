package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

func TestQualityDecisionAndCooling(t *testing.T) {
	var s smartState
	now := time.Now()
	w := &monitor{Strategy: "quality"}
	for i, ms := range []int{15, 200, 5, 150, 7} {
		j := &batchJob{remote: true, selected: "erratic", status: batchStatus{
			Times: map[string]int{"erratic": ms, "steady": 53}, Fastest: "erratic"}}
		s.record(&j.status, "erratic", now)
		change, _ := s.decision(w, j, "erratic")
		if change != (i == 2 || i == 4) {
			t.Fatal("bad lead or hysteresis", i, change, j.status)
		}
		if i == 2 && (j.status.Best != "steady" || j.status.Quality["erratic"].Jitter < 100) {
			t.Fatal(j.status)
		}
	}
	b := &batchStatus{Times: map[string]int{"erratic": -1, "steady": 52}, Fastest: "steady"}
	for range 2 {
		s.record(b, "steady", now)
	}
	if !b.Quality["erratic"].Cooling {
		t.Fatal("no cooldown")
	}
	prev := b.Quality["erratic"]
	s.record(&batchStatus{Times: map[string]int{"erratic": -1, "steady": -1}}, "steady", now)
	if next := s.history["erratic"].summary(now); next != prev {
		t.Fatal("outage poisoned history")
	}
	for range 15 {
		s.record(&batchStatus{Times: map[string]int{"erratic": 22}, Fastest: "erratic"}, "steady", now)
	}
	if q := s.history["erratic"].summary(now); q.Count != 12 || q.Cooling || q.Success != 100 || q.Jitter != 0 {
		t.Fatal(q)
	}
}

type namedProxy struct {
	C.Proxy
	name string
}

func (n *namedProxy) Name() string { return n.name }

func TestQualityRotation(t *testing.T) {
	var nodes []C.Proxy
	for i := range 86 {
		nodes = append(nodes, &namedProxy{name: fmt.Sprint(i)})
	}
	now := time.Now()
	s := smartState{candidate: "49", history: map[string]*track{"15": {until: now.Add(time.Minute)}}}
	seen := map[string]bool{}
	for range 5 {
		sample := s.sample(nodes, "72", now)
		if len(sample) != roundLimit || sample[0].Name() != "72" || sample[1].Name() != "49" {
			t.Fatal("missing current, challenger or exceeded budget")
		}
		for _, n := range sample {
			seen[n.Name()] = true
		}
	}
	if len(seen) != 85 || seen["15"] {
		t.Fatal("rotation skipped or revived a node", len(seen))
	}
	if !slices.Contains(s.sample(nodes, "15", now), nodes[15]) {
		t.Fatal("never suppress the current node")
	}
}

func TestQualityTargets(t *testing.T) {
	for _, u := range []string{"http://site.net", "https://user@example.org/", "https://10.0.0.1", "https://foo.local", "https://[::1]", "https://foo.net:443", "https://foo.net?a=token", "https://example.org/#secret", "https://localhost", "not a URL"} {
		if primaryURL(u) != "" {
			t.Fatal("accepted", u)
		}
	}
	for _, u := range []string{"google", "cloudflare", "microsoft", "https://status.example.org/up"} {
		if primaryURL(u) == "" || primaryURL(u) == secondaryURL(primaryURL(u)) {
			t.Fatal(u)
		}
	}
	for _, tc := range []struct {
		u    string
		code int
		body string
		ok   bool
	}{
		{cloudflareURL, 204, "", true}, {C.DefaultTestURL, 200, "login", false}, {microsoftURL, 200, "login", false},
		{microsoftURL, 200, "Microsoft Connect Test", true}, {"https://status.example.org", 302, "", false},
	} {
		if validProbeResponse(tc.u, &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body))}) != tc.ok {
			t.Fatal(tc)
		}
	}
	for _, extra := range [][]string{{"JP"}, {"US", "US"}, {"USA"}, {""}} {
		if (&monitor{Group: "g", Region: "JP", ExtraRegions: extra, Minutes: 5}).valid() {
			t.Fatal(extra)
		}
	}
}

func TestQualityFallbackAndDiagnosis(t *testing.T) {
	e, run, r := smartDesktop(t)
	r.Strategy = "quality"
	r.ExtraRegions = []string{"HK"}
	r.Target = "google"
	r.BackupProbe = true
	var backup atomic.Int32
	e.lookup = func(context.Context) bool { return true }
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		if n.Name() == "HK 01" {
			return 0, errors.New("site down")
		}
		return 87, nil
	}
	e.endpointTest = func(ctx context.Context, n C.Proxy, url string) (uint16, error) {
		if url != cloudflareURL || n.Name() != "HK 01" {
			t.Error(url, n.Name())
		}
		backup.Add(1)
		return 42, nil
	}
	run(r)
	s := waitRound(t, run)
	if s.Batch.Total != 3 || backup.Load() != 1 || s.Batch.Best != "HK 01" || !s.Batch.Backup["HK 01"] {
		t.Fatal(s.Batch)
	}
	v, err := e.do(Request{Action: "diagnose", ID: r.ID, Group: r.Group, Value: "HK 01", Enabled: true, BackupProbe: true})
	if err != nil || !v.(diagnosis).Backup || v.(diagnosis).Node != "ok" || backup.Load() != 2 {
		t.Fatal(v, err)
	}
	e.DesktopOffline(e.DesktopSession())
	if len(e.smart.history) > 0 {
		t.Fatal("mixed networks")
	}
	run(Request{Action: "stop"})
}

// An HTTP proxy records the HTTPS CONNECT destinations. Fail both handshakes
// locally without using a public test endpoint or the system proxy.
func TestProbesStayOnNode(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := calls.Add(1)
		if r.Method != "CONNECT" || index == 1 && r.Host != "www.gstatic.com:443" || index == 2 && r.Host != "cp.cloudflare.com:443" {
			t.Error(r.Method, r.Host)
		}
		w.WriteHeader(502)
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	e, p := geoTestEngine(t, fmt.Sprintf("proxies: [{name: Tokyo, type: http, server: 127.0.0.1, port: %d}]\nrules: [\"MATCH,Tokyo\"]", port))
	raw, _ := p.prepare(true)
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release()
	result := e.measure(context.Background(), geoNodes(b)["Tokyo"], C.DefaultTestURL, true, true, time.Second)
	if result.elapsed > 0 || !result.fallback || calls.Load() != 2 {
		t.Fatal(calls.Load(), result)
	}
}

func TestGeoCheckpointCrashRecovery(t *testing.T) {
	e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
	f := geoFile{"GeoSite", C.Path.GeoSite(), config.DefaultRawConfig().GeoXUrl.GeoSite, true}
	data, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Value: strings.Repeat("x", 1100000)}}}}})
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(filepath.Dir(f.path), ".luma-geo-"+filepath.Base(f.path)+"-*")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	checkpoint := &geoCheckpoint{f: f, part: geoPartial{Source: f.source, Tag: `"v1"`, Total: int64(len(data))}, file: file, hash: h, last: time.Now()}
	cut := 1 << 20
	if _, err = io.MultiWriter(file, h, checkpoint).Write(data[:cut]); err != nil {
		t.Fatal(err)
	}
	// Simulate an abrupt exit after writing an uncommitted suffix.
	if _, err = file.Write([]byte("stale")); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if f.partial().Size != int64(cut) {
		t.Fatalf("checkpoint not visible %+v", f.partial())
	}
	if f.partialPath(geoPartial{Stage: "../../profiles.json"}) != "" {
		t.Fatal("trusted unsafe metadata")
	}
	next, err := newEngine(e.dir, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel}
	next.geo = job
	client := &http.Client{Transport: geoRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Range") != fmt.Sprintf("bytes=%d-", cut) || req.Header.Get("If-Range") != `"v1"` {
			t.Fatal(req.Header)
		}
		headers := make(http.Header)
		headers.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut, len(data)-1, len(data)))
		headers.Set("ETag", `"v1"`)
		return &http.Response{StatusCode: 206, Header: headers, Body: io.NopCloser(bytes.NewReader(data[cut:])), ContentLength: int64(len(data) - cut)}, nil
	})}
	if err = next.fetchGeo(ctx, job, client, f); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(f.path)
	if err != nil || !bytes.Equal(installed, data) {
		t.Fatal("stale suffix was published")
	}
	if _, err = os.Stat(file.Name()); !os.IsNotExist(err) {
		t.Fatal("orphan checkpoint")
	}
}

func TestGeoManager(t *testing.T) {
	e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
	list := Request{Action: "geoList", ID: p.ID}
	v, err := e.do(list)
	if err != nil {
		t.Fatal(err)
	}
	plan := v.(geoPlan)
	if len(plan.Assets) != 3 || !plan.Assets[1].Required || plan.Job != nil || plan.Policy != nil || e.geo != nil {
		t.Fatal(plan)
	}
	r := Request{Action: "geoPolicy", ID: p.ID, Revision: &p.Revision, Group: "direct", Enabled: true}
	if _, err = e.do(r); err != nil || e.geoTimer != nil {
		t.Fatal(err, "offline scheduler")
	}
	e.active = &config.Config{}
	e.SetWifiReady(true)
	if e.geoTimer == nil {
		t.Fatal("no eligible Wi-Fi timer")
	}
	e.SetWifiReady(false)
	e.active = nil
	if e.geoTimer != nil {
		t.Fatal("cellular scheduler")
	}
	r.Enabled = false
	if _, err = e.do(r); err != nil {
		t.Fatal(err)
	}
	r.Action = "geoFetch"
	r.Asset = "../config"
	if _, err = e.do(r); !errors.Is(err, errGeoRoute) {
		t.Fatal("unknown asset", err)
	}
	if _, err = e.do(Request{Action: "guard", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	r.Asset = "GeoSite"
	if _, err = e.do(r); !errors.Is(err, errGeoRoute) {
		t.Fatal("bypassed direct guard", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.geo = &geoJob{profile: p.ID, revision: p.Revision, guard: true, cancel: cancel, managed: true, status: geoProgress{ID: "managed", Phase: "downloading"}}
	if _, err = e.do(Request{Action: "geoPlan", ID: p.ID}); !errors.Is(err, errGeoBusy) || ctx.Err() != nil {
		t.Fatal("lost managed task")
	}
	if _, err = e.do(Request{Action: "geoPause", ID: "managed"}); err != nil || ctx.Err() == nil || e.geo.busy() {
		t.Fatal(err)
	}
	v, err = e.do(list)
	b, _ := json.Marshal(v)
	if err != nil || v.(geoPlan).Job.Phase != "paused" || bytes.Contains(b, []byte("secret-url")) {
		t.Fatal(err, string(b))
	}
}

func TestGeoDue(t *testing.T) {
	dir := t.TempDir()
	files := []geoFile{{name: "GeoIP", path: filepath.Join(dir, "ip")}, {name: "GeoSite", path: filepath.Join(dir, "site")}, {name: "ASN", path: filepath.Join(dir, "asn")}}
	for _, f := range files[:2] {
		if err := os.WriteFile(f.path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	required := []geoFile{files[1], files[2]}
	for _, days := range []int{5, 8} {
		got, err := chooseAssets(files, required, "due", time.Now().Add(time.Duration(days)*24*time.Hour))
		if err != nil || days == 5 && len(got) != 0 || days == 8 && !slices.Equal(got, files[1:2]) {
			t.Fatal(days, got, err)
		}
	}
}

func TestGeoRecoveryKeepsRoute(t *testing.T) {
	// Stall at CONNECT, switch uplinks and accept only a single new request
	// through the same local proxy. No outbound traffic or VPN permissions.
	entered := make(chan string, 4)
	unblock := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- r.Host
		<-unblock
		w.WriteHeader(502)
	}))
	defer server.Close()
	defer close(unblock)
	port := server.Listener.Addr().(*net.TCPAddr).Port
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = fmt.Sprintf("proxies: [{name: Tokyo, type: http, server: 127.0.0.1, port: %d}]\nrules: [\"MATCH,Tokyo\"]", port)
	run(Request{Action: "save", ID: p.ID, Profile: p})
	run(Request{Action: "start"})
	p = e.profiles.active()
	got, err := e.do(Request{Action: "geoFetch", ID: p.ID, Revision: &p.Revision, Group: "node", Value: "Tokyo", Asset: "GeoSite"})
	if err != nil {
		t.Fatal(err)
	}
	wait := func() {
		t.Helper()
		select {
		case host := <-entered:
			if host != "github.com:443" {
				t.Fatal(host)
			}
		case <-time.After(7 * time.Second):
			t.Fatal("lost route")
		}
	}
	wait()
	token := e.DesktopSession()
	e.DesktopOffline(token)
	if j := run(Request{Action: "state"}).GeoJob; j == nil || j.Phase != "waiting" {
		t.Fatal("transfer not suspended")
	}
	e.ObserveDesktopNetwork(token, true, false)
	e.ObserveDesktopNetwork(token, true, true)
	wait()
	s := run(Request{Action: "state"})
	if !s.Running || s.GeoJob == nil || s.GeoJob.ID == got.(geoProgress).ID {
		t.Fatal("reused stale transfer")
	}
	v, err := e.do(Request{Action: "geoList", ID: p.ID})
	if err != nil || v.(geoPlan).Route.Value != "Tokyo" {
		t.Fatal("changed route", err)
	}
	if _, err = e.do(Request{Action: "geoPause", ID: s.GeoJob.ID}); err != nil {
		t.Fatal(err)
	}
	e.DesktopOffline(token)
	e.ObserveDesktopNetwork(token, true, false)
	if j := run(Request{Action: "state"}).GeoJob; j == nil || j.Phase != "paused" {
		t.Fatal("user pause ignored")
	}
	run(Request{Action: "stop"})
	if e.geoRetry != nil || e.geo != nil {
		t.Fatal("stale pending recovery")
	}
}

func TestQualityCancelOldNetwork(t *testing.T) {
	e, run, r := smartDesktop(t)
	r.Strategy = "quality"
	r.BackupProbe = true
	entered := make(chan struct{}, 3)
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		entered <- struct{}{}
		<-ctx.Done()
		return 5, nil
	}
	e.endpointTest = func(context.Context, C.Proxy, string) (uint16, error) {
		t.Error("fallback after cancellation")
		return 1, nil
	}
	run(r)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no measurement")
	}
	e.DesktopOffline(e.DesktopSession())
	s := run(Request{Action: "state"})
	if s.Batch != nil || !s.LinkDown || e.profiles.active().Selected[r.Group] != "" {
		t.Fatal("applied stale result")
	}
	run(Request{Action: "stop"})
}
