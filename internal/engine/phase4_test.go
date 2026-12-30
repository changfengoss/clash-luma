package engine

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestUsageRefreshAndOverrides(t *testing.T) {
	if parseUsage("total=-4; expire=tomorrow;unknown=6") != nil {
		t.Fatal("bogus usage")
	}
	u := parseUsage(" upload=10; DOWNLOAD = 20; total=120; expire=1924992000 ")
	if u == nil || *u.Upload != 10 || *u.Download != 20 || *u.Total != 120 || *u.Expire != 1924992000 {
		t.Fatal(u)
	}
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	p.YAML = "rules:\n - DOMAIN,first.test,REJECT\n - MATCH,DIRECT\n"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "start"})
	response, err := e.do(Request{Action: "policy"})
	if err != nil {
		t.Fatal(err)
	}
	view := response.(policyView)
	if len(view.Rules) != 2 || len(view.Targets) < 2 {
		t.Fatal(view)
	}
	off, on := false, true
	o := localPolicy{IPv6: &off, Concurrent: &on, DNS: []string{"1.1.1.1"}, Muted: view.Rules[:1],
		Extra: []customRule{{"DOMAIN,second.test,REJECT", false}, {"MATCH,REJECT", true}}}
	change := Request{Action: "applyPolicy", ID: p.ID, Revision: &view.Revision, Profile: Profile{Policy: o}}
	s := run(change)
	if !s.Running || s.Rules != 2 {
		t.Fatal(s)
	}
	if _, err := e.do(change); err == nil {
		t.Fatal("stale change accepted")
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: p.YAML + "# new", Usage: u}, nil
	}
	s = run(Request{Action: "refresh", ID: p.ID})
	updated := e.profiles.active()
	raw, err := updated.prepare(false)
	if err != nil || raw.IPv6 || !raw.TCPConcurrent || !raw.DNS.Enable || raw.DNS.NameServer[0] != "1.1.1.1" || !slices.Equal(raw.Rule, []string{"DOMAIN,second.test,REJECT", "MATCH,DIRECT"}) || s.Profiles[0].Usage != u {
		t.Fatal("overrides or usage missing", err)
	}
	if !strings.Contains(updated.YAML, "first.test") || strings.Contains(updated.YAML, "second.test") {
		t.Fatal("modified source")
	}
	bad := change
	bad.Revision = &updated.Revision
	bad.Profile.Policy.Extra = []customRule{{"DOMAIN,example.org,NONEXISTENT", false}}
	if _, err = e.do(bad); err == nil || updated.Revision != e.profiles.active().Revision {
		t.Fatal("invalid policy applied")
	}
}

func TestAndroidLibraryWithVPN(t *testing.T) {
	e, err := newEngine(t.TempDir(), true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	p := example()
	p.Name = "Android fixture"
	result, err := e.do(Request{Action: "add", Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	id := result.(State).Profiles[1].ID
	if _, err = e.do(Request{Action: "start"}); err == nil {
		t.Fatal("VPN device required")
	}
	a, b := net.Pipe()
	defer b.Close()
	if err = e.StartVPN(a); err != nil {
		t.Fatal(err)
	}
	e.NetworkChanged()
	if !e.Switches().Running || len(e.events.list(false)) == 0 || !strings.Contains(e.events.list(false)[0].Text, "DNS") {
		t.Fatal("handover interrupted VPN or failed to reset DNS")
	}
	result, err = e.do(Request{Action: "activate", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	s := result.(State)
	if !s.VPN || !s.Running || s.Desktop || s.Current != id || s.Name != p.Name {
		t.Fatal(s)
	}
	if _, err = e.do(Request{Action: "connections"}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "theme", Value: "dark"}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "system", Enabled: true}); err == nil {
		t.Fatal("unexpected desktop access")
	}
}

func TestProbeSelectionAndCancel(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = `proxies:
 - {name: Slow, type: socks5, server: 127.0.0.1, port: 12345}
 - {name: Offline, type: socks5, server: 127.0.0.1, port: 12346}
 - {name: Fast, type: socks5, server: 127.0.0.1, port: 12347}
proxy-groups:
 - {name: Region, type: select, proxies: [Slow, DIRECT, REJECT, Offline, Fast]}
rules: ["MATCH,Region"]`
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	var probes atomic.Int32
	e.probe = func(ctx context.Context, node C.Proxy) (uint16, error) {
		probes.Add(1)
		switch node.Name() {
		case "Slow":
			return 135, nil
		case "Fast":
			return 23, nil
		default:
			return 0, errors.New("timeout")
		}
	}
	request := Request{Action: "batch", Group: "Region", Enabled: true}
	run(request)
	wait := func() *batchStatus {
		t.Helper()
		end := time.Now().Add(3 * time.Second)
		for time.Now().Before(end) {
			s := run(Request{Action: "state"})
			if s.Batch != nil && !s.Batch.Running {
				return s.Batch
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("did not finish")
		return nil
	}
	j := wait()
	if probes.Load() != 3 || j.Fastest != "Fast" || j.Times["Offline"] != -1 || e.profiles.active().Selected["Region"] != "Fast" {
		t.Fatal(j)
	}
	run(Request{Action: "select", Group: "Region", Value: "Slow"})
	if e.batch != nil {
		t.Fatal("manual selection must stop automatic probes")
	}
	e.probe = func(ctx context.Context, node C.Proxy) (uint16, error) { return 0, errors.New("timeout") }
	run(request)
	if wait().Fastest != "" || e.profiles.active().Selected["Region"] != "Slow" {
		t.Fatal("failed batch changed node")
	}
	e.probe = func(ctx context.Context, node C.Proxy) (uint16, error) { <-ctx.Done(); return 0, ctx.Err() }
	run(request)
	if run(Request{Action: "cancelBatch"}).Batch != nil {
		t.Fatal("job not cancelled")
	}
	run(request)
	if run(Request{Action: "stop"}).Running {
		t.Fatal("failed stop")
	}
}
