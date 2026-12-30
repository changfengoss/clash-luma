package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/common/yaml"
)

const fixtureID = "550e8400-e29b-41d4-a716-446655440000"
const singImport = `{
 "dns":{"servers":["https://example.invalid"]},
 "route":{"final":"DIRECT"},
 "outbounds":[
  {"type":"selector","tag":"Main","outbounds":["Tokyo","DIRECT"]},
  {"type":"vless","tag":"Tokyo","server":"127.0.0.1","server_port":443,"uuid":"` + fixtureID + `","tls":{"enabled":true,"server_name":"v.example","utls":{"enabled":true,"fingerprint":"chrome"}},"transport":{"type":"ws","path":"/example","headers":{"Host":["v.example"]}}},
  {"type":"trojan","tag":"Tokyo","password":"test-only","server":"127.0.0.1","server_port":8443,"tls":{"enabled":true,"server_name":"t.example"},"transport":{"type":"grpc","service_name":"demo"}},
  {"type":"direct","tag":"DIRECT"}
 ]}`
const xrayImport = `{"outbounds":[
 {"protocol":"vless","tag":"West","settings":{"vnext":[{"address":"127.0.0.1","port":"443","users":[{"id":"` + fixtureID + `","encryption":"none"},{"id":"650e8400-e29b-41d4-a716-446655440000"}]}]},"streamSettings":{"security":"tls","network":"grpc","grpcSettings":{"serviceName":"demo"},"tlsSettings":{"serverName":"test.example"}}},
 {"protocol":"trojan","tag":"East","settings":{"servers":[{"address":"127.0.0.1","port":443,"password":"test-only"}]},"streamSettings":{"network":"ws","wsSettings":{"path":"/ws","headers":{"Host":"test.example"}},"security":"tls","tlsSettings":{"serverName":"test.example"}}},
 {"protocol":"blackhole"},{"protocol":"freedom"}
 ]}`

func TestOutboundImports(t *testing.T) {
	e := beta20Engine(t)
	vmess := `{"v":"2","add":"127.0.0.1","port":"443","id":"` + fixtureID + `","aid":"0","scy":"auto","net":"ws","tls":"tls","sni":"demo.example","path":"/test"}`
	vless := "vless://" + fixtureID + "@example.org:443?security=tls&sni=test.example&type=ws&path=%2Fdemo#One"
	trojan := "trojan://demo%40test@example.org:443?sni=t.example#Two"
	for _, tc := range []struct {
		name, source string
		count        int
	}{
		{"sing-box", singImport, 2}, {"V2Ray", xrayImport, 3},
		{"bare", `{"type":"trojan","tag":"DIRECT","password":"test-only","server":"127.0.0.1","server_port":443}`, 1},
		{"array", `[{"type":"shadowsocks","tag":"test","method":"aes-128-gcm","password":"fixture","server":"127.0.0.1","server_port":443}]`, 1},
		{"vmess", `{"protocol":"vmess","settings":{"vnext":[{"address":"127.0.0.1","port":443,"users":[{"id":"` + fixtureID + `","alterId":0,"security":"auto"}]}]},"streamSettings":{"security":"tls"}}`, 1},
		{"raw", vmess, 1}, {"v2rayN", "vmess://" + base64.RawURLEncoding.EncodeToString([]byte(vmess)), 1},
		{"vless", vless, 1}, {"trojan", trojan, 1}, {"list", vless + "\r\n" + trojan, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, s := range []string{tc.source, base64.StdEncoding.EncodeToString([]byte(tc.source)), base64.RawURLEncoding.EncodeToString([]byte(tc.source))} {
				doc, err := parseImport(s, true)
				if err != nil || doc.Count != tc.count || doc.URL != "" || tc.count == 1 && doc.Name == "" {
					t.Fatal(err, doc.Count)
				}
				if strings.Contains(doc.YAML, "example.invalid") || strings.Contains(doc.YAML, "skip-cert-verify") {
					t.Fatal("unrelated options")
				}
				if n, err := e.previewImport(s, ""); err != nil || n != tc.count {
					t.Fatal(err, n)
				}
				var raw struct {
					Proxies []map[string]any `yaml:"proxies"`
				}
				if err := yaml.Unmarshal([]byte(doc.YAML), &raw); err != nil {
					t.Fatal(err)
				}
				p := raw.Proxies
				if tc.name == "sing-box" && (p[0]["servername"] != "v.example" || p[0]["client-fingerprint"] != "chrome" || p[1]["name"] != "Tokyo-2" || p[1]["sni"] != "t.example" || !strings.Contains(doc.YAML, "grpc-service-name: demo") || !strings.Contains(doc.YAML, "Host: v.example")) {
					t.Fatal("sing-box fields lost")
				}
				if tc.name == "V2Ray" && (p[0]["servername"] != "test.example" || p[1]["name"] != "West-2" || p[2]["sni"] != "test.example" || !strings.Contains(doc.YAML, "path: /ws")) {
					t.Fatal("V2Ray fields lost")
				}
				if tc.name == "trojan" && p[0]["password"] != "demo@test" {
					t.Fatal("incorrect password")
				}
			}
		})
	}
}

func TestOutboundRejectsPartialOrUnsafe(t *testing.T) {
	e := beta20Engine(t)
	for _, tc := range []struct{ input, code string }{
		{strings.Replace(singImport, `"server_port":8443`, `"server_port":0`, 1), "port"},
		{strings.Replace(singImport, `"type":"trojan"`, `"type":"not-supported"`, 1), "outboundProtocol"},
		{strings.Replace(singImport, `"type":"grpc"`, `"type":"unsupported"`, 1), "outboundTransport"},
		{strings.Replace(singImport, `"password":"test-only"`, `"detour":"test-only"`, 1), "outboundChain"},
		{strings.Replace(xrayImport, `"serverName":"test.example"`, `"certificate_path":"test.pem"`, 1), "outboundCert"},
		{`{"outbounds":[{"type":"direct"},{"type":"selector"}]}`, "emptyNodes"},
		{`{"outbounds":[{"type":"trojan","server":"test-only","server_port":443}]}`, "missing"},
		{`{"outbounds":[{"type":"vless","uuid":"test-only"`, "outboundJSON"},
		{`{"outbounds":[{"type":"trojan","server":"host","password":"test-only","server_port":443}],"proxies":[]}`, "outboundJSON"},
	} {
		req, _ := json.Marshal(Request{Action: "parseImport", Value: tc.input})
		result := e.Call(string(req))
		var response struct {
			Issue editorIssue `json:"issue"`
		}
		if json.Unmarshal([]byte(result), &response) != nil || response.Issue.Code != tc.code || strings.Contains(result, "test-only") || strings.Contains(result, "\"yaml\":") {
			t.Fatal(tc.code, result)
		}
	}
	plain := strings.Replace(singImport, `"enabled":true`, `"enabled":false`, 1)
	if _, err := e.previewImport(plain, ""); !errors.Is(err, errStoreNode) {
		t.Fatal("store policy lost", err)
	}
	if d, err := parseImport(`{"proxies":[{"name":"one","type":"direct"}]}`, true); err != nil || d.Format != "YAML" {
		t.Fatal("lost mihomo JSON")
	}
}

func TestOutboundHTTPSSubscription(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Subscription-Userinfo", "upload=14; download=26; total=4096")
		switch r.URL.Path {
		case "/sing":
			_, _ = w.Write([]byte(singImport))
		case "/v2":
			_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(xrayImport))))
		case "/uri":
			_, _ = w.Write([]byte("trojan://test-only@127.0.0.1:8443#Demo"))
		default:
			http.Error(w, "unexpected endpoint", http.StatusNotFound)
		}
	}))
	defer server.Close()
	e := beta20Engine(t)
	e.download = func(ctx context.Context, address string) (subscription, error) {
		return downloadVia(ctx, address, server.Client().Transport)
	}
	for _, tc := range []struct {
		path, source string
		nodes        int
	}{{"/sing", "sing-box JSON", 2}, {"/v2", "Base64 V2Ray JSON", 3}, {"/uri", "", 1}} {
		address := server.URL + tc.path
		before := calls.Load()
		if _, err := e.do(Request{Action: "matchImport", Value: address}); err != nil || calls.Load() != before {
			t.Fatal("preview should not download", err)
		}
		data, err := e.downloadProfile(context.Background(), address)
		if err != nil || calls.Load() != before+1 || data.NodeSource != tc.source || data.Usage == nil || data.Usage.Total == nil || *data.Usage.Total != 4096 {
			t.Fatal("subscription or usage was not preserved", tc.path, err)
		}
		if count, err := e.previewImport(data.YAML, ""); err != nil || count != tc.nodes {
			t.Fatal("unexpected subscription", tc.path, count, err)
		}
	}
}

func TestOutboundSubscriptionRefresh(t *testing.T) {
	e, _, run := withDesktop(t)
	data := singImport
	calls := 0
	e.download = func(context.Context, string) (subscription, error) { calls++; return subscription{YAML: data}, nil }
	p := e.profiles.active()
	p.YAML, p.URL = "", "https://example.org/luma"
	run(Request{Action: "save", Profile: p})
	if !strings.Contains(e.profiles.active().YAML, "Tokyo-2") {
		t.Fatal("missing node")
	}
	data = base64.RawStdEncoding.EncodeToString([]byte(xrayImport))
	run(Request{Action: "refresh", ID: p.ID})
	before := e.profiles.active().YAML
	if !strings.Contains(before, "West-2") {
		t.Fatal("did not refresh")
	}
	for _, body := range []string{strings.Replace(singImport, `"server_port":8443`, `"server_port":-1`, 1), "https://example.org/other"} {
		data = body
		if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil || e.profiles.active().YAML != before {
			t.Fatal("overwrote valid profile")
		}
	}
	if calls != 4 {
		t.Fatal("followed nested URL", calls)
	}
}

func TestOutboundInstallLinks(t *testing.T) {
	for _, prefix := range []string{"sing-box://import-remote-profile", "v2rayng://install-config", "v2rayn://install-config", "clash://install-config"} {
		value := prefix + "?url=https%3A%2F%2Fexample.org%2Fsub%3Ftoken%3Dx"
		if strings.HasPrefix(prefix, "sing-box:") {
			value += "#Test%20Profile"
		}
		for _, source := range []string{value, base64.RawURLEncoding.EncodeToString([]byte(value))} {
			if d, err := parseImport(source, true); err != nil || d.URL != "https://example.org/sub?token=x" || d.YAML != "" {
				t.Fatal(prefix, err)
			}
			if _, err := parseImport(source, false); err == nil {
				t.Fatal("nested subscription accepted")
			}
		}
		for _, suffix := range []string{"?url=http://example.org", "?url=https://a.test&url=https://b.test", "?url=clash://install-config", "?url=https://user@example.org", "?url=https://test.org/%0a"} {
			if _, err := InstallAddress(prefix + suffix); err == nil {
				t.Fatal("bad installation address", suffix)
			}
		}
	}
	n, err := parseImport("trojan://test-only@127.0.0.1:443?type=ws&host=ws.example&path=%2Ftest#Local", true)
	if err != nil || !strings.Contains(n.YAML, "Host: ws.example") || !strings.Contains(n.YAML, "path: /test") {
		t.Fatal("lost WebSocket parameters", err)
	}
}
