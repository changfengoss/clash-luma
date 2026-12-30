package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

func geoTestEngine(t *testing.T, yaml string) (*Engine, Profile) {
	t.Helper()
	e, err := newEngine(t.TempDir(), true, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Stop() })
	p := Profile{Name: "local", Port: 7890, YAML: yaml, URL: "https://example.org/secret-url"}
	if _, err = e.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err != nil {
		t.Fatal(err)
	}
	return e, e.profiles.active()
}

func geoTestPlan(t *testing.T, e *Engine, id string) geoPlan {
	t.Helper()
	result, err := e.do(Request{Action: "geoPlan", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return result.(geoPlan)
}

func TestGeoPlanNoNetwork(t *testing.T) {
	e, p := geoTestEngine(t, geoProfile+`
proxies:
  - {name: Tokyo, type: socks5, server: 127.0.0.1, port: 9000, username: test, password: secret-password}
  - {name: Chained, type: http, server: 127.0.0.1, port: 9001, dialer-proxy: Tokyo}
  - {name: NoProxy, type: direct}
proxy-groups:
  - {name: Group, type: select, proxies: [Tokyo]}
proxy-providers:
  inline1:
    type: inline
    payload:
      - {name: Inline, type: socks5, server: 127.0.0.1, port: 9002}
  remote:
    type: http
    url: https://example.org/secret-remote
    interval: 3600
`)
	p.Selected = map[string]string{"Group": "Tokyo"}
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	plan := geoTestPlan(t, e, p.ID)
	if !slices.Equal(plan.Files, []string{"GeoIP", "GeoSite", "ASN"}) || !slices.Equal(plan.Nodes, []string{"Inline", "Tokyo"}) || !plan.Direct || plan.Preferred != "Tokyo" {
		t.Fatalf("%+v", plan)
	}
	b, _ := json.Marshal(plan)
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "127.0.0.1") {
		t.Fatal("credentials or endpoint exposed")
	}
	if _, err := e.do(Request{Action: "guard", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if geoTestPlan(t, e, p.ID).Direct {
		t.Fatal("guard permits direct")
	}
	old := p.Revision - 1
	for _, r := range []Request{
		{Action: "geoBegin", Group: "direct", ID: p.ID, Revision: &p.Revision},
		{Action: "geoBegin", Group: "node", ID: p.ID, Revision: &old, Value: "Tokyo"},
		{Action: "geoBegin", Group: "node", ID: p.ID, Revision: &p.Revision, Value: "DIRECT"},
		{Action: "geoBegin", Group: "node", ID: p.ID, Revision: &p.Revision, Value: "Chained"},
		{Action: "geoBegin", Group: "node", ID: p.ID, Revision: &p.Revision, Value: "https://example.org/ignored"},
		{Action: "geoBegin", Group: "node", ID: "wrong", Revision: &p.Revision, Value: "Tokyo"},
	} {
		if _, err := e.do(r); err == nil || e.geo != nil {
			t.Fatal("accepted unsafe or stale route")
		}
	}
	for _, item := range []struct{ yaml, need string }{
		{`rules: ["GEOIP,LAN,DIRECT","MATCH,DIRECT"]`, ""},
		{`rules: ["AND,((GEOSITE,cn),(GEOIP,LAN)),DIRECT"]`, "GeoSite"},
		{`rules: ["SRC-IP-ASN,1234,DIRECT"]`, "ASN"},
		{"rules: [\"MATCH,DIRECT\"]\ndns: {enable: true, fallback: [8.8.8.8]}", "GeoIP"},
		{"rules: [\"MATCH,DIRECT\"]\nsniffer: {enable: true, skip-domain: ['geosite:cn']}", "GeoSite"},
	} {
		p.YAML = item.yaml
		if _, err := e.do(Request{Action: "save", ID: p.ID, Profile: p}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(geoTestPlan(t, e, p.ID).Files, ","); got != item.need {
			t.Errorf("expected %s, got %s for %s", item.need, got, item.yaml)
		}
	}
}

func TestGeoNodeDownloadWithRedirect(t *testing.T) {
	// Local HTTPS origin and a CONNECT proxy. No public network or real account.
	slow := os.Getenv("LUMA_SLOW_GEO_TEST") == "1"
	data, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Value: "test.invalid"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "github.com":
			http.Redirect(w, r, "https://release-assets.githubusercontent.com/test", 302)
		case "release-assets.githubusercontent.com":
			if slow {
				// Optional wall-clock integration test through the real node.
				w.Header().Set("Content-Length", fmt.Sprint(len(data)))
				w.(http.Flusher).Flush()
				for i := 0; i < 5; i++ {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(11 * time.Second):
					}
					if _, err := w.Write(data[i*len(data)/5 : (i+1)*len(data)/5]); err != nil {
						return
					}
					w.(http.Flusher).Flush()
				}
				return
			}
			_, _ = w.Write(data)
		default:
			w.WriteHeader(500)
		}
	}))
	defer origin.Close()
	connects := make(chan string, 4)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			w.WriteHeader(405)
			return
		}
		connects <- r.Host
		upstream, err := net.Dial("tcp", origin.Listener.Addr().String())
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer upstream.Close()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go io.Copy(upstream, conn)
		_, _ = io.Copy(conn, upstream)
	}))
	defer proxy.Close()
	port := proxy.Listener.Addr().(*net.TCPAddr).Port
	e, p := geoTestEngine(t, fmt.Sprintf("proxies: [{name: Local, type: http, server: 127.0.0.1, port: %d}]\nrules: [\"GEOSITE,cn,Local\"]", port))
	raw, err := p.prepare(true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release()
	node := geoNodes(b)["Local"]
	if node == nil {
		t.Fatal("missing node")
	}
	files := geoFiles(raw, b)
	if len(files) != 1 {
		t.Fatal(files)
	}
	timeout := 5 * time.Second
	if slow {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client := geoClient(ctx, node)
	defer client.CloseIdleConnections()
	tr := client.Transport.(*http.Transport)
	if tr.Proxy != nil || tr.DialContext == nil {
		t.Fatal("node transport unavailable")
	}
	tr.TLSClientConfig = origin.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	tr.TLSClientConfig.ServerName = "127.0.0.1"
	j := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel}
	e.geo = j
	e.runGeo(ctx, j, files, client)
	if j.status.Phase != "done" {
		t.Fatal(j.status)
	}
	if len(connects) != 2 || <-connects != "github.com:443" || <-connects != "release-assets.githubusercontent.com:443" {
		t.Fatal("request or redirect did not use selected node")
	}
	if j.status.Received != int64(len(data)) {
		t.Fatal("progress")
	}
	if len(geoTestPlan(t, e, p.ID).Files) != 0 {
		t.Fatal("did not reuse verified file")
	}
	if len(e.profiles.active().Selected) != 0 || e.active != nil {
		t.Fatal("download changed live connection or selection")
	}
}

type geoRoundTrip func(*http.Request) (*http.Response, error)

func (f geoRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGeoTransportAndAtomicCache(t *testing.T) {
	e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
	for _, bad := range []string{"http://github.com/", "https://github.com.attacker.invalid/", "https://user@github.com/", "https://github.com:444/", "https://127.0.0.1/"} {
		u, _ := url.Parse(bad)
		if validGeoURL(u) {
			t.Fatal("accepted unsafe redirect", bad)
		}
	}
	path := C.Path.GeoSite()
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	plan := geoTestPlan(t, e, p.ID)
	if len(plan.Files) != 1 || !plan.Direct || len(plan.Nodes) != 0 {
		t.Fatal(plan)
	}
	file := geoFile{"GeoSite", path, "https://github.com/mock", true}
	for _, kind := range []string{"timeout", "bad", "tooLarge", "cut", "cancel", "html"} {
		ctx, cancel := context.WithCancel(context.Background())
		j := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel}
		e.geo = j
		c := &http.Client{Transport: geoRoundTrip(func(req *http.Request) (*http.Response, error) {
			resp := &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("bad")), ContentLength: 3}
			switch kind {
			case "timeout":
				return nil, errors.New("sensitive details")
			case "tooLarge":
				resp.ContentLength = maxGeoSize + 1
			case "cut":
				resp.ContentLength = 50
			case "cancel":
				cancel()
			case "html":
				resp.StatusCode = 503
			}
			return resp, nil
		})}
		err := e.fetchGeo(ctx, j, c, file)
		cancel()
		if err == nil || strings.Contains(err.Error(), "sensitive") {
			t.Fatal(kind, err)
		}
		got, _ := os.ReadFile(path)
		tmp, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".luma-geo-*"))
		if string(got) != "old" || len(tmp) > 0 {
			t.Fatal("partial file published", kind)
		}
	}
	if err := geodata.InitASN(); !errors.Is(err, geodata.ErrDownload) {
		t.Fatal("implicit fetch not blocked", err)
	}
}

func TestGeoCancellation(t *testing.T) {
	connected := make(chan struct{}, 1)
	gate := make(chan struct{})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connected <- struct{}{}
		<-gate
		w.WriteHeader(502)
	}))
	defer proxy.Close()
	defer close(gate)
	port := proxy.Listener.Addr().(*net.TCPAddr).Port
	e, p := geoTestEngine(t, fmt.Sprintf("proxies: [{name: Local, type: http, server: 127.0.0.1, port: %d}]\nrules: [\"GEOSITE,cn,Local\"]", port))
	v, err := e.do(Request{Action: "geoBegin", ID: p.ID, Revision: &p.Revision, Group: "node", Value: "Local"})
	if err != nil {
		t.Fatal(err)
	}
	job := v.(geoProgress)
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("did not dial selected proxy")
	}
	if _, err = e.do(Request{Action: "geoStatus", ID: job.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "geoCancel", ID: job.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "geoStatus", ID: job.ID}); err == nil {
		t.Fatal("cancelled job still active")
	}
}

func TestGeoProfileChangeStopsJob(t *testing.T) {
	e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel, status: geoProgress{ID: "pending", Phase: "downloading"}}
	e.geo = j
	p.Name = "edited"
	if _, err := e.do(Request{Action: "save", Profile: p, ID: p.ID}); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil || e.geo != nil {
		t.Fatal("download remained active after editing profile")
	}
	if _, err := e.do(Request{Action: "geoStatus", ID: "pending"}); !errors.Is(err, errGeoChanged) {
		t.Fatal(err)
	}
}
