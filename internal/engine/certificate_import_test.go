package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCertificateImport(t *testing.T) {
	e := beta20Engine(t)
	const trojan = "trojan://test-only@127.0.0.1:443"
	const vmess = `{"v":"2","ps":"test","add":"127.0.0.1","port":"443","id":"` + fixtureID + `","net":"ws","tls":"tls","allowInsecure":true}`
	for _, tc := range []struct {
		name, source      string
		total, unverified int
	}{
		{"default", trojan + "#test?insecure=1", 1, 0},
		{"verified", trojan + "?allowInsecure=0#test", 1, 0},
		{"trojan", trojan + "?allowInsecure=1#test", 1, 1},
		{"hy2", "hysteria2://test-only@127.0.0.1:443?insecure=1#test", 1, 1},
		{"hy1", "hysteria://127.0.0.1:443?upmbps=10&downmbps=30&auth=test-only&insecure=true#test", 1, 1},
		{"vless", "vless://" + fixtureID + "@127.0.0.1:443?security=tls&skip-cert-verify=true#test", 1, 1},
		{"vmess", "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmess)), 1, 1},
		{"vmess-json", vmess, 1, 1},
		{"sing-box", strings.Replace(singImport, `"enabled":true`, `"enabled":true,"insecure":true`, 1), 2, 1},
		{"v2ray", strings.Replace(xrayImport, `"serverName":"test.example"`, `"allowInsecure":true`, 1), 3, 2},
		{"yaml", strings.Replace(protectedFixture().YAML, "password:", "skip-cert-verify: true, password:", 1), 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, src := range []string{tc.source, base64.StdEncoding.EncodeToString([]byte(tc.source))} {
				v, err := e.do(Request{Action: "parseImport", Value: src})
				if err != nil {
					t.Fatal(err)
				}
				doc := v.(importPreview)
				if strings.Count(doc.YAML, "skip-cert-verify: true") != tc.unverified {
					t.Fatal("wrong converted certificate flags")
				}
				req, _ := json.Marshal(Request{Action: "previewImport", Value: doc.YAML})
				var preview map[string]int
				if json.Unmarshal([]byte(e.Call(string(req))), &preview) != nil || preview["count"] != tc.total || preview["unverified"] != tc.unverified || len(preview) > 2 {
					t.Fatal("bad preview", preview)
				}
			}
		})
	}
	for _, flags := range []string{"allowInsecure=0&insecure=1", "skip-cert-verify=maybe", "allowInsecure=1&allowInsecure=0"} {
		if _, err := parseImport(trojan+"?"+flags, false); err == nil {
			t.Fatal("invalid or ambiguous flag accepted")
		}
	}
	if _, err := e.previewImport("vless://"+fixtureID+"@127.0.0.1:443?security=none&allowInsecure=1#plain", ""); !errors.Is(err, errStoreNode) {
		t.Fatal("TLS requirement was lost", err)
	}
}

func TestCertificateAppendAndRefresh(t *testing.T) {
	e := beta20Engine(t)
	const base = "trojan://test-only@127.0.0.1:443"
	const extra = base + "?insecure=true#alternate"
	const source = base + "#normal\n" + extra + "\n" + extra
	review, err := e.reviewLinks(source, true)
	if err != nil || review.Passed != 2 || review.Unverified != 1 || review.Duplicates != 1 {
		t.Fatal("invalid certificate-aware deduplication", err)
	}
	p := protectedFixture()
	p.URL = "https://example.invalid/profile"
	if _, err = e.do(Request{Action: "add", Profile: p, UseAfterSave: true}); err != nil {
		t.Fatal(err)
	}
	p = e.profiles.active()
	req := Request{Action: "previewAppend", ID: p.ID, Value: review.YAML}
	result, err := e.do(req)
	if err != nil {
		t.Fatal(err)
	}
	plan := result.(nodeAddition)
	if plan.Added != 2 || plan.Unverified != 1 {
		t.Fatal("wrong append preview", plan)
	}
	req.Action = "appendNodes"
	req.Revision = &plan.Revision
	if _, err = e.do(req); err != nil {
		t.Fatal(err)
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: base + "?allowInsecure=1#remote"}, nil
	}
	if _, err = e.do(Request{Action: "refresh", ID: p.ID}); err != nil {
		t.Fatal(err)
	}
	current := e.profiles.active()
	if strings.Count(current.YAML, "skip-cert-verify: true") != 2 || current.URL != p.URL || e.checkVPN(current) != nil || e.active != nil {
		t.Fatal("certificate setting lost on subscription refresh")
	}
}
