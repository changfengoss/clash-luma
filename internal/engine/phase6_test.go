package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFavoritesFollowProfile(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = `proxies:
 - {name: Tokyo, type: socks5, server: 127.0.0.1, port: 10777}
proxy-groups:
 - {name: Region, type: select, proxies: [Tokyo, DIRECT]}
rules: ["MATCH,Region"]`
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	req := Request{Action: "favorite", ID: p.ID, Group: "Region", Value: "Tokyo", Enabled: true}
	run(req)
	if got := run(req); !slices.Equal(got.Favorites, []string{"Tokyo"}) {
		t.Fatal("favorite toggle not idempotent")
	}
	for _, bad := range []string{"DIRECT", "missing"} {
		r := req
		r.Value = bad
		if _, err := e.do(r); err == nil {
			t.Fatal("accepted invalid node")
		}
	}
	next := run(Request{Action: "add", Profile: p}).Profiles[1]
	if s := run(Request{Action: "activate", ID: next.ID}); len(s.Favorites) != 0 {
		t.Fatal("favorites leaked across profiles")
	}
	if _, err := e.do(req); err == nil {
		t.Fatal("stale profile accepted")
	}
	run(Request{Action: "activate", ID: p.ID})
	if err := e.openCatalog(); err != nil || len(e.profiles.active().Favorites) != 1 {
		t.Fatal("favorite not persisted", err)
	}
	req.Enabled = false
	if len(run(req).Favorites) != 0 {
		t.Fatal("removal failed")
	}
}

type residentStartup struct {
	*testResident
	fail bool
}

func (s *residentStartup) OpenResidentTun() (io.ReadWriteCloser, error) {
	if s.fail {
		return nil, errors.New("service stopped")
	}
	return s.mockSystem.OpenTun()
}

func TestStartupModes(t *testing.T) {
	for _, mode := range []string{"off", "local", "system", "tun", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			e, m, run := withDesktop(t)
			svc := &residentStartup{testResident: &testResident{mockSystem: m, status: TunServiceStatus{Supported: true}}}
			e.AttachDesktop(svc)
			if _, err := e.do(Request{Action: "startupMode", Value: "tun"}); err == nil {
				t.Fatal("allowed tun without service")
			}
			svc.status.Running = true
			choice := mode
			if mode == "unavailable" {
				choice = "tun"
				svc.fail = true
			}
			if s := run(Request{Action: "startupMode", Value: choice}); s.Running {
				t.Fatal("preference started network")
			}
			if err := e.openCatalog(); err != nil {
				t.Fatal(err)
			}
			e.StartPreferred()
			s := run(Request{Action: "state"})
			if s.Running != (mode != "off" && mode != "unavailable") || s.SystemProxy != (mode == "system") || s.Tun != (mode == "tun") || (s.Warning != "") != (mode == "unavailable") {
				t.Fatal("unexpected startup state", s)
			}
			run(Request{Action: "stop"})
			if m.device != nil {
				close(m.device.done)
			}
			e.StartPreferred()
			if e.Switches().Running || m.port != 0 {
				t.Fatal("reopened after explicit stop")
			}
		})
	}
}

func TestAndroidColdLaunch(t *testing.T) {
	dir := t.TempDir()
	e, err := newEngine(dir, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if e.TakeVPNStartup() {
		t.Fatal("default should be off")
	}
	if _, err = e.do(Request{Action: "startupMode", Value: "system"}); err == nil {
		t.Fatal("enabled desktop mode")
	}
	if _, err = e.do(Request{Action: "startupMode", Value: "vpn"}); err != nil {
		t.Fatal(err)
	}
	if e.TakeVPNStartup() {
		t.Fatal("unexpected in-process reconnect")
	}
	next, err := newEngine(dir, true, true)
	if err != nil || !next.TakeVPNStartup() || next.TakeVPNStartup() {
		t.Fatal("cold launch should request exactly once", err)
	}
}

func TestRuleSetOverlay(t *testing.T) {
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	p.YAML = "rule-providers:\n  original:\n    type: inline\n    behavior: domain\n    payload: ['+.from.test']\nrules: ['RULE-SET,original,REJECT','MATCH,DIRECT']"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "start"})
	get := func() policyView {
		v, err := e.do(Request{Action: "policy"})
		if err != nil {
			t.Fatal(err)
		}
		return v.(policyView)
	}
	v := get()
	if len(v.Providers) != 1 || v.Providers[0].Name != "original" {
		t.Fatal(v)
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: "payload:\n  - '+.abc.test'\n  - www.example.org\n"}, nil
	}
	remote, err := e.fetchSet("https://example.org/set")
	if err != nil || len(remote.Entries) != 2 {
		t.Fatal(remote, err)
	}
	remote.Name = "sites"
	remote.Behavior = "domain"
	remote.Target = "REJECT"
	sets := []localSet{remote, {Name: "local", Behavior: "ipcidr", Target: "DIRECT", Entries: []string{"192.0.2.0/24", "2001:db8::/32"}}, {Name: "mix", Behavior: "classical", Target: "DIRECT", Entries: []string{"DOMAIN-SUFFIX,example.net", "DST-PORT,443"}}}
	change := func(sets []localSet) Request {
		v := get()
		return Request{Action: "applyPolicy", ID: v.ID, Revision: &v.Revision, Profile: Profile{Policy: localPolicy{Sets: sets}}}
	}
	if s := run(change(sets)); s.Rules != 5 || !s.Running || e.active.RuleProviders["sites"].Count() != 2 {
		t.Fatal("sets not applied", s)
	}
	rev := get().Revision
	for _, bad := range []localSet{
		{Name: "original", Behavior: "domain", Target: "DIRECT", Entries: []string{"test.org"}},
		{Name: "bad", Behavior: "ipcidr", Target: "DIRECT", Entries: []string{"invalid"}},
		{Name: "bad", Behavior: "classical", Target: "DIRECT", Entries: []string{"BOGUS,unknown"}},
		{Name: "bad", Behavior: "domain", Target: "gone", Entries: []string{"example.org"}},
	} {
		if _, err = e.do(change([]localSet{bad})); err == nil || get().Revision != rev || e.active.RuleProviders["sites"] == nil {
			t.Fatal("accepted invalid set", bad)
		}
	}
	e.download = func(context.Context, string) (subscription, error) { return subscription{}, errors.New("offline") }
	if _, err = e.fetchSet(remote.URL); err == nil || get().Revision != rev {
		t.Fatal("failed download touched profile")
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: p.YAML + "\n# new"}, nil
	}
	if s := run(Request{Action: "refresh", ID: p.ID}); s.Rules != 5 || strings.Contains(e.profiles.active().YAML, "abc.test") {
		t.Fatal("refresh changed overlays")
	}
	sets[1].Disabled = true
	if s := run(change(sets[:2])); s.Rules != 3 {
		t.Fatal(s)
	}
	if s := run(change(nil)); s.Rules != 2 || e.active.RuleProviders["sites"] != nil {
		t.Fatal("remove did not apply")
	}
	if lines, err := setEntries("# comment\r\n+.test.org\r\n\n"); err != nil || len(lines) != 1 {
		t.Fatal(lines, err)
	}
}

// Reload real providers while the same mixed listener continues accepting
// requests. All traffic stays on the loopback interface.
func TestRuleSetRoutingAfterReload(t *testing.T) {
	e, _, run := withDesktop(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "loopback")
	}))
	defer server.Close()
	s := run(Request{Action: "start"})
	proxy, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", s.Port))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true},
		Timeout:   3 * time.Second,
	}
	defer client.CloseIdleConnections()
	check := func(name string, allowed bool) {
		t.Helper()
		resp, err := client.Get(server.URL)
		ok := false
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			ok = readErr == nil && string(body) == "loopback"
		}
		if ok != allowed {
			t.Fatalf("%s: allowed=%t, want %t, err=%v", name, ok, allowed, err)
		}
	}
	apply := func(sets []localSet, extra ...customRule) {
		t.Helper()
		p := e.profiles.active()
		p.Policy = localPolicy{Sets: sets, Extra: extra}
		run(Request{Action: "applyPolicy", ID: p.ID, Revision: &p.Revision, Profile: p})
	}
	deny := localSet{Name: "deny", Behavior: "ipcidr", Target: "REJECT", Entries: []string{"127.0.0.0/8"}}
	port := server.Listener.Addr().(*net.TCPAddr).Port
	allow := localSet{Name: "allow", Behavior: "classical", Target: "DIRECT", Entries: []string{fmt.Sprintf("DST-PORT,%d", port)}}
	check("base", true)
	apply([]localSet{deny, allow})
	check("deny first", false)
	apply([]localSet{allow, deny})
	check("allow first", true)
	apply([]localSet{deny}, customRule{Text: "IP-CIDR,127.0.0.1/32,DIRECT"})
	check("local override", true)
	apply([]localSet{deny})
	check("deny", false)
	deny.Disabled = true
	apply([]localSet{deny})
	check("disabled", true)
	apply(nil)
	check("removed", true)
}
