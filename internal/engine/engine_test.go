package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func protectedFixture() Profile {
	p := example()
	p.Name = "Shared example"
	p.YAML = "proxies:\n  - {name: Test, type: trojan, server: 127.0.0.1, port: 1234, password: fixture-only}\nproxy-groups:\n  - {name: TestGroup, type: select, proxies: [Test, DIRECT]}\nrules: ['MATCH,TestGroup']\n"
	return p
}

func TestImportPolicy(t *testing.T) {
	p := example()
	p.YAML += "\nmixed-port: 1080\nallow-lan: true\nexternal-controller: 0.0.0.0:7891\nlisteners: [{name: foo}]\ntun: {enable: true}\ndns: {listen: 0.0.0.0:53}\n"
	r, err := p.prepare(false)
	if err != nil || r.AllowLan || r.MixedPort != 0 || r.ExternalController != "" || len(r.Listeners) > 0 || r.Tun.Enable || r.DNS.Listen != "" {
		t.Fatal("import must not control listeners", err)
	}
	r, err = p.prepare(true)
	if err != nil || !r.DNS.Enable {
		t.Fatal("mobile DNS", err)
	}
	for _, data := range []string{"", "bad: [", "mode: rule", "proxy-providers: {x: {type: file, path: ../../other}}", "proxy-providers: {x: {type: http, url: 'http://example.org/p'}}"} {
		p.YAML = data
		if _, err := p.prepare(false); err == nil {
			t.Error("accepted", data)
		}
	}
	for _, s := range []string{"file:///tmp/a", "http://example.org", "https://user:pass@example.org", "https://"} {
		if validURL(s) {
			t.Error("accepted", s)
		}
	}
}

func TestDesktopProxy(t *testing.T) {
	e, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	occupied := listenTestTCPWithUDPPort(t)
	defer occupied.Close()
	p := example()
	p.Port = occupied.Addr().(*net.TCPAddr).Port
	run := func(req Request) State {
		t.Helper()
		b, _ := json.Marshal(req)
		result := e.Call(string(b))
		var s State
		if strings.Contains(result, `"error":`) || json.Unmarshal([]byte(result), &s) != nil {
			t.Fatal(req.Action, result)
		}
		return s
	}
	run(Request{Action: "save", Profile: p})
	if !strings.Contains(e.Call(`{"action":"start"}`), "TCP") {
		t.Fatal("unexpected port conflict result")
	}
	if run(Request{Action: "state"}).Running {
		t.Fatal("running after failed start")
	}
	occupied.Close()
	if !run(Request{Action: "start"}).Running {
		t.Fatal("expected running")
	}
	if !strings.Contains(e.Call(`{"action":"save"}`), "error") {
		t.Fatal("allowed a live edit")
	}

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "via-luma") }))
	defer target.Close()
	through := func(scheme string) error {
		addr, _ := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, p.Port))
		tr := &http.Transport{Proxy: http.ProxyURL(addr), DisableKeepAlives: true}
		defer tr.CloseIdleConnections()
		client := &http.Client{Transport: tr, Timeout: 3 * time.Second}
		resp, err := client.Get(target.URL)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || string(b) != "via-luma" {
			return fmt.Errorf("unexpected response %d %s", resp.StatusCode, b)
		}
		return nil
	}
	for _, scheme := range []string{"http", "socks5"} {
		if err := through(scheme); err != nil {
			t.Fatal(scheme, err)
		}
	}
	s := run(Request{Action: "select", Group: "默认线路", Value: "REJECT"})
	if s.Downloaded == 0 || s.Uploaded == 0 {
		t.Error("missing traffic data")
	}
	if through("http") == nil {
		t.Fatal("REJECT did not block")
	}
	run(Request{Action: "mode", Value: "direct"})
	if err := through("http"); err != nil {
		t.Fatal("direct mode", err)
	}
	run(Request{Action: "select", Group: "默认线路", Value: "DIRECT"})
	run(Request{Action: "stop"})
	if through("http") == nil {
		t.Fatal("listener remained open")
	}
	bad := p
	bad.YAML = "rules: [MATCH,garbage]"
	if _, err := e.do(Request{Action: "save", Profile: bad}); err == nil {
		t.Fatal("accepted bad rule")
	}
	if s := run(Request{Action: "start"}); s.Mode != "direct" {
		t.Fatal("lost settings")
	}
	run(Request{Action: "stop"})
	p.YAML = "proxies:\n  - {name: local, type: socks5, server: 127.0.0.1, port: 12345}"
	run(Request{Action: "save", Profile: p})
	s = run(Request{Action: "start"})
	if len(s.Groups) == 0 || s.Groups[0].Current != "local" {
		t.Fatalf("proxies-only: %+v", s.Groups)
	}
	run(Request{Action: "stop"})
	// Exercise a configured outbound as well as the built-in DIRECT path.
	// The fixture forwards only to this test's in-process loopback server.
	var forwarded atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != target.Listener.Addr().String() {
			http.Error(w, "unexpected destination", 400)
			return
		}
		remote, err := net.DialTimeout("tcp", target.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Error(err)
			return
		}
		defer remote.Close()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		forwarded.Store(true)
		io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
		go io.Copy(remote, conn)
		io.Copy(conn, remote)
	}))
	defer upstream.Close()
	p.YAML = fmt.Sprintf("proxies:\n  - {name: upstream, type: http, server: 127.0.0.1, port: %d}\nrules:\n  - MATCH,upstream", upstream.Listener.Addr().(*net.TCPAddr).Port)
	run(Request{Action: "save", Profile: p})
	run(Request{Action: "start"})
	if err := through("socks5"); err != nil || !forwarded.Load() {
		t.Fatalf("expected configured HTTP CONNECT outbound, got %v", err)
	}
}
