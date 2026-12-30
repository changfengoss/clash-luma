package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestStoreNodeDraft(t *testing.T) {
	const mixed = `proxies:
  - {name: CustomTLS, type: trojan, server: example.invalid, port: 443, password: test-only, skip-cert-verify: true}
  - {name: Valid, type: trojan, server: example.invalid, port: 443, password: test-only} # excluded
  - {name: Duplicate, type: trojan, server: example.invalid, port: 443, password: test-only}
  - {name: VM, type: vmess, server: example.invalid, port: 443, uuid: 550e8400-e29b-41d4-a716-446655440000, alterId: 0, tls: true, cipher: auto}
  - {name: Conflict, type: vmess, server: example.invalid, port: 443, uuid: 550e8400-e29b-41d4-a716-446655440000, alterId: 1, alterid: 0, tls: true, cipher: auto}
  - {name: Dependency, type: trojan, server: example.invalid, port: 443, password: excluded, dialer-proxy: Valid}
  - {name: Plain, type: vless, server: example.invalid, port: 443, tls: false}
  - {name: WG, type: wireguard, server: example.invalid, port: 443}
rules: ["MATCH,DIRECT"]
dns: {enable: true}
`
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	e.download = func(context.Context, string) (subscription, error) {
		t.Fatal("unexpected subscription request")
		return subscription{}, nil
	}
	if _, err := e.previewImport(mixed, ""); !errors.Is(err, errStoreNode) {
		t.Fatal("normal store policy changed", err)
	}
	before := len(e.profiles.Entries)
	result, err := e.do(Request{Action: "previewStoreNodes", Value: mixed})
	if err != nil {
		t.Fatal(err)
	}
	draft := result.(storeNodeDraft)
	if draft.Count != 3 || draft.Skipped != 5 || draft.Unverified != 1 || len(e.profiles.Entries) != before || e.active != nil {
		t.Fatal("unexpected preview result or side effect", draft.Count, draft.Skipped)
	}
	for _, field := range []string{"excluded", "rules:", "dns:", "alterId", "Duplicate", "Conflict", "Dependency"} {
		if strings.Contains(draft.YAML, field) {
			t.Fatal("unexpected field", field)
		}
	}
	if !strings.Contains(draft.YAML, "skip-cert-verify: true") {
		t.Fatal("certificate option lost")
	}
	if !strings.Contains(draft.YAML, "alterid: 0") {
		t.Fatal("VMess alias not normalized")
	}
	if _, err = e.do(Request{Action: "add", Profile: Profile{Name: "Local", Port: 7890, YAML: draft.YAML}}); err != nil {
		t.Fatal(err)
	}
	if p := e.profiles.Entries[before]; p.URL != "" || p.Hours != 0 || p.YAML != draft.YAML {
		t.Fatal("expected a local copy")
	}
}

func TestStoreNodeDraftRefusesUnsafeInput(t *testing.T) {
	e := &Engine{store: true, mobile: true}
	for _, source := range []string{
		"https://example.invalid/private",
		"proxies: [{type: trojan, name: Bad, server: example.invalid, port: 443, password: test, skip-cert-verify: invalid}]",
		"proxies: [{type: trojan, name: Bad, server: example.invalid, port: 443, password: test, Skip-Cert-Verify: false}]",
		"proxies: [{type: trojan, name: Bad, server: example.invalid, port: 0, password: test}]",
		"proxies: []\n---\nproxies: []",
		"proxies: [*alias]",
		"proxy-providers: {remote: {type: http, url: 'https://example.invalid'}}",
	} {
		if got, err := e.previewStoreNodes(source); err == nil || got != (storeNodeDraft{}) {
			t.Fatal("unexpected draft")
		}
	}
	if _, err := (&Engine{}).previewStoreNodes(protectedFixture().YAML); err == nil {
		t.Fatal("unexpected recovery outside store builds")
	}
}
