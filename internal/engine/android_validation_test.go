package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

const geoProfile = `mixed-port: 7890
mode: rule
dns:
  enable: true
  nameserver: [1.1.1.1]
  fallback: [8.8.8.8]
  fallback-filter:
    geoip: true
    geoip-code: CN
  nameserver-policy:
    'geosite:cn': 1.0.0.1
sniffer:
  enable: true
  skip-domain: ["geosite:cn"]
  skip-src-address: ["geoip:cn"]
rule-providers:
  local:
    type: inline
    behavior: classical
    payload: ['GEOSITE,cn']
sub-rules:
  test:
    - GEOIP,CN,DIRECT
rules:
  - RULE-SET,local,REJECT
  - AND,((GEOSITE,cn),(GEOIP,CN)),DIRECT
  - IP-ASN,1234,REJECT
  - GEOSITE,cn,DIRECT
  - GEOIP,CN,DIRECT,no-resolve
  - MATCH,DIRECT
`

func TestAndroidLocalValidation(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, 32)
	e, err := NewProtected(dir, true, key, false)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	e.download = func(context.Context, string) (subscription, error) {
		t.Fatal("unexpected second fetch")
		return subscription{}, nil
	}
	p := Profile{Name: "offline", Port: 7890, URL: "https://example.org/sub", YAML: geoProfile}
	initial := e.profiles.Current
	before := time.Now()
	v, err := e.do(Request{Action: "add", Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("local validation and encrypted save: %s", time.Since(before))
	s := v.(State)
	if s.Current != initial || s.Running || len(s.Profiles) != 2 {
		t.Fatal("ordinary save switched the profile")
	}
	id := s.Profiles[1].ID
	if _, err = e.do(Request{Action: "activate", ID: id}); err != nil {
		t.Fatal(err)
	}
	if e.profiles.active().Mode != "rule" || !strings.Contains(e.profiles.active().YAML, "GEOIP,CN,DIRECT,no-resolve") {
		t.Fatal("offline save lost the original routing rules")
	}
	for _, f := range []string{C.Path.MMDB(), C.Path.GeoIP(), C.Path.GeoSite(), C.Path.ASN()} {
		if _, err = os.Stat(f); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("unexpected database", f)
		}
	}
	p.Name = "switch"
	v, err = e.do(Request{Action: "add", Profile: p, UseAfterSave: true})
	if err != nil {
		t.Fatal(err)
	}
	s = v.(State)
	if s.Current != s.Profiles[2].ID || s.Running || s.Name != "switch" {
		t.Fatal("selection and save must be atomic, permission is separate")
	}
	for _, bad := range []string{"rules: [", "rules: [\"NOT-A-RULE,a,DIRECT\"]", "rules: [\"GEOSITE,cn,MISSING\"]", "rules: [\"RULE-SET,missing,DIRECT\"]", "rules: [\"IP-CIDR,invalid,DIRECT\"]", "proxies: [{name: broken, type: bad}]", "proxy-groups: [{name: pick, type: select, proxies: [missing]}]", geoProfile + "  - DOMAIN,example.org,INVALID\n"} {
		p.YAML = bad
		if _, err = e.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err == nil {
			t.Fatal("accepted invalid profile", bad)
		}
		if len(e.profiles.Entries) != 3 || e.profiles.Current != s.Current {
			t.Fatal("invalid save changed catalog")
		}
	}
	fresh, err := NewProtected(dir, true, key, false)
	if err != nil || fresh.profiles.Current != s.Current || fresh.profiles.active().YAML != geoProfile {
		t.Fatal("saved profile did not survive reopening", err)
	}
}

func TestGeoDataDeferredUntilFullParse(t *testing.T) {
	// Exercise mihomo's own downloader against the loopback fixture only.
	geodata.SetExternalDownloads(false)
	t.Cleanup(func() { geodata.SetExternalDownloads(true) })
	if _, err := newEngine(t.TempDir(), true, true); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/cut" {
			w.Header().Set("Content-Length", "128")
			_, _ = w.Write([]byte("partial"))
			return
		}
		http.Error(w, "unavailable", 503)
	}))
	defer server.Close()
	for _, path := range []string{"/bad", "/cut"} {
		raw, err := (Profile{Port: 7890, YAML: "rules: [\"GEOIP,CN,DIRECT\"]"}).prepare(true)
		if err != nil {
			t.Fatal(err)
		}
		raw.GeoXUrl.Mmdb = server.URL + path
		raw.GeodataMode = false
		n := requests.Load()
		if _, err = config.ValidateRawConfig(raw); err != nil || requests.Load() != n {
			t.Fatalf("validation fetched geodata: %v", err)
		}
		if _, err = config.ParseRawConfig(raw); !errors.Is(err, geodata.ErrDownload) || requests.Load() != n+1 {
			t.Fatalf("expected a classified download failure on full parse: %v, count %d", err, requests.Load())
		}
		if _, err = os.Stat(C.Path.MMDB()); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("left a partial database on disk")
		}
	}
}

func TestAndroidOpensTunnelAfterValidation(t *testing.T) {
	e, err := newEngine(t.TempDir(), true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	valid := e.profiles.active()
	invalid := valid
	invalid.YAML = "rules: [\"GEOSITE,cn,MISSING\"]"
	e.profiles.Entries[0] = invalid
	err = e.StartAndroidVPN(func() (io.ReadWriteCloser, error) { t.Fatal("invalid profile opened tunnel"); return nil, nil })
	if !errors.Is(err, errCoreConfig) || e.active != nil {
		t.Fatal(err)
	}
	e.profiles.Entries[0] = valid
	err = e.StartAndroidVPN(func() (io.ReadWriteCloser, error) {
		if e.active == nil {
			t.Fatal("opened routes before ready")
		}
		return nil, errors.New("cancelled")
	})
	if err == nil || e.active != nil {
		t.Fatal("failed establishment kept the VPN running")
	}
	a, b := net.Pipe()
	defer b.Close()
	if err = e.StartAndroidVPN(func() (io.ReadWriteCloser, error) { return a, nil }); err != nil {
		t.Fatal(err)
	}
	if !e.Switches().Running {
		t.Fatal("did not start after retry")
	}
	if _, err = e.do(Request{Action: "add", Profile: valid, UseAfterSave: true}); err == nil {
		t.Fatal("save and start replaced a running tunnel")
	}
}
