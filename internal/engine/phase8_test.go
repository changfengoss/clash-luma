package engine

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/sing_tun"
)

func TestImportLinksAndRefresh(t *testing.T) {
	const node = "socks5://127.0.0.1:31090#QR-local"
	const addr = "https://example.org/fixture"
	links := node + "\r\n" + node + "\n" + "trojan://fixture@127.0.0.1:443?allowInsecure=1#DIRECT"
	for _, input := range []string{links, base64.StdEncoding.EncodeToString([]byte(links)), base64.RawURLEncoding.EncodeToString([]byte(links))} {
		data, err := parseImport(input, true)
		if err != nil || data.Count != 3 || strings.Count(data.YAML, "skip-cert-verify: true") != 1 {
			t.Fatal(err, data.Count)
		}
		p := example()
		p.YAML = data.YAML
		cfg, err := compile(p, false, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Proxies["Luma"] == nil || cfg.Proxies["DIRECT-2"] == nil || cfg.Proxies["QR-local"] == nil {
			t.Error("invalid group or reserved names")
		}
		release(cfg)
	}
	preview, err := parseImport(addr, true)
	if err != nil || preview.URL != addr || preview.YAML != "" {
		t.Fatal(preview, err)
	}
	for _, input := range []string{node + "\ninvalid", node + "\nss://", node + "\nfile:///tmp/x", addr, "http://example.org", strings.Repeat(node+"\n", 4097)} {
		if _, err := parseImport(input, false); err == nil {
			t.Error("expected import error")
		}
	}
	e, _, run := withDesktop(t)
	data := base64.RawStdEncoding.EncodeToString([]byte(node))
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: data}, nil }
	p := e.profiles.active()
	p.YAML = ""
	p.URL = addr
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	if e.active.Proxies["QR-local"] == nil {
		t.Fatal("missing imported node")
	}
	data = "socks5://127.0.0.1:31091#Changed"
	run(Request{Action: "refresh", ID: p.ID})
	if e.active.Proxies["Changed"] == nil || e.active.Proxies["QR-local"] != nil {
		t.Fatal("refresh failed")
	}
	data += "\ninvalid"
	if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil || e.active.Proxies["Changed"] == nil {
		t.Fatal("did not preserve config")
	}
}

func TestProtectedResolvers(t *testing.T) {
	p := example()
	p.YAML += "\ndns:\n  nameserver: [system]\n  fallback: [9.9.9.9]\n  nameserver-policy: {example.org: [system]}\n"
	p.Policy = localPolicy{DNS: []string{"https://1.1.1.1/dns-query"}, StrictDNS: true, Fallback: []string{"tls://1.0.0.1"}}
	for _, mode := range []string{"normal", "fake-ip", "redir-host"} {
		p.Policy.DNSMode = mode
		raw, err := p.prepare(true)
		if err != nil {
			t.Fatal(err)
		}
		d := raw.DNS
		if !d.Enable || d.EnhancedMode.String() != mode || d.NameServerPolicy != nil || !slices.Equal(d.NameServer, p.Policy.DNS) || !slices.Equal(d.Fallback, p.Policy.Fallback) || !slices.Equal(d.DefaultNameserver, p.Policy.DNS) || !slices.Equal(d.ProxyServerNameserver, p.Policy.DNS) || !slices.Equal(d.DirectNameServer, p.Policy.DNS) {
			t.Fatal("inherited insecure resolver")
		}
		cfg, err := compile(p, true, false)
		if err != nil {
			t.Fatal(mode, err)
		}
		release(cfg)
	}
	for _, address := range []string{"system", "8.8.8.8", "https://example.org/query", "tls://1.1.1.1#skip-cert-verify", "https://1.1.1.1/dns-query?foo", "tls://0.0.0.0", "tls://1.0.0.1:65536"} {
		p.Policy.Fallback = []string{address}
		if _, err := p.prepare(false); err == nil {
			t.Error("accepted", address)
		}
	}
	var use atomic.Bool
	h := dnsRouting{&sing_tun.ListenerHandler{}, &sing_tun.ListenerHandler{DnsAddrPorts: []netip.AddrPort{netip.MustParseAddrPort("0.0.0.0:53")}}, &use}
	for _, addr := range []string{"192.0.2.1:53", "[2001:db8::1]:53"} {
		a := netip.MustParseAddrPort(addr)
		use.Store(false)
		if h.current().ShouldHijackDns(a) {
			t.Error("unexpected interception")
		}
		use.Store(true)
		if !h.current().ShouldHijackDns(a) || h.current().ShouldHijackDns(netip.AddrPortFrom(a.Addr(), 853)) {
			t.Error("wrong interception scope")
		}
	}
}

func TestGuardSession(t *testing.T) {
	e, _, run := withDesktop(t)
	s := run(Request{Action: "guard", Enabled: true})
	if !s.Guard || !e.Switches().Guard {
		t.Fatal("guard not set")
	}
	e2, err := New(e.dir, false)
	if err != nil || !e2.Switches().Guard {
		t.Fatal("guard not persisted", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer server.Close()
	addr, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", s.Port))
	tr := &http.Transport{Proxy: http.ProxyURL(addr), DisableKeepAlives: true}
	client := http.Client{Transport: tr, Timeout: 2 * time.Second}
	reaches := func() bool {
		r, err := client.Get(server.URL)
		if err != nil {
			return false
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b) == "ok"
	}
	run(Request{Action: "start"})
	oldDirect := outbound.NewDirect()
	started := time.Now()
	if reaches() {
		t.Fatal("DIRECT selected through a group was not blocked")
	}
	if time.Since(started) >= client.Timeout {
		t.Error("blocked connection waited for retry")
	}
	for _, r := range []Request{{Action: "guard"}, {Action: "mode", Value: "direct"}} {
		if _, err := e.do(r); err == nil {
			t.Error("allowed", r.Action)
		}
	}
	for _, n := range []*outbound.Direct{outbound.NewCompatible(), outbound.NewDirect()} {
		m := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: 53}
		if c, err := n.ListenPacketContext(context.Background(), m); err == nil {
			c.Close()
			t.Error("UDP direct allowed")
		}
		if err := n.ResolveUDP(context.Background(), m); err == nil {
			t.Error("UDP direct resolution allowed")
		}
	}
	run(Request{Action: "stop"})
	run(Request{Action: "guard"})
	run(Request{Action: "start"})
	if err := oldDirect.ResolveUDP(context.Background(), &C.Metadata{}); err != C.ErrDirectBlocked {
		t.Error("previous session lost its policy")
	}
	if !reaches() {
		t.Error("DIRECT still blocked")
	}
}

func TestSpeedLimitAndCancellation(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write(make([]byte, 1<<18))
		case "/redirect":
			http.Redirect(w, r, "/ok", 302)
		case "/wait":
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			w.Write([]byte("partial"))
		}
	}))
	defer s.Close()
	node := adapter.NewProxy(outbound.NewDirect())
	for _, path := range []string{"/ok", "/redirect", "/partial", "/wait"} {
		job := speedJob{status: speedStatus{Limit: 128 << 10}}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if path == "/wait" {
			time.AfterFunc(50*time.Millisecond, cancel)
		}
		err := job.measure(ctx, nodeTransport(ctx, node), s.URL+path)
		cancel()
		got := job.snapshot()
		if path == "/ok" {
			if err != nil || got.Received != got.Limit || got.Rate <= 0 {
				t.Fatal(got, err)
			}
		} else if err == nil {
			t.Error("accepted", path)
		}
	}
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	p.YAML = "socks5://" + ln.Addr().String() + "#Local"
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	r := Request{Action: "speed", Group: "Luma", Value: "Local", ID: p.ID, MiB: 2}
	if _, err := e.do(r); err == nil {
		t.Fatal("missing consent accepted")
	}
	r.Enabled = true
	r.MiB = 100
	if _, err := e.do(r); err == nil {
		t.Fatal("unbounded size accepted")
	}
	r.MiB = 2
	r.Value = "DIRECT"
	if _, err := e.do(r); err == nil {
		t.Fatal("DIRECT as remote")
	}
	r.Value = "Local"
	for _, stop := range []string{"cancelSpeed", "stop"} {
		if s := run(r); s.Speed == nil || !s.Speed.Running {
			t.Fatal("job failed to start")
		}
		ln.SetDeadline(time.Now().Add(3 * time.Second))
		peer, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		peer.SetDeadline(time.Now().Add(3 * time.Second))
		hello := make([]byte, 3)
		if _, err := io.ReadFull(peer, hello); err != nil || hello[0] != 5 {
			peer.Close()
			t.Fatal("did not use selected local SOCKS node", err)
		}
		if _, err := e.do(r); err == nil {
			t.Error("started parallel job")
		}
		if s := run(Request{Action: stop}); s.Speed != nil {
			t.Error("stale job after", stop)
		}
		_, err = peer.Read(hello)
		peer.Close()
		if err != io.EOF {
			t.Error("node handshake still active after", stop, err)
		}
	}
}
