package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Simulate upgrading the same encrypted Android catalog from the store-policy
// beta to a direct APK. No real subscription or external requests are needed.
func TestDirectAPKUpgradeAndSubscription(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{17}, 32)
	old, err := NewProtected(dir, true, key, true)
	if err != nil {
		t.Fatal(err)
	}
	original := old.profiles.active()
	original.Name = "Existing profile"
	if _, err = old.do(Request{Action: "save", Profile: original}); err != nil {
		t.Fatal(err)
	}
	const plain = "proxies:\n  - {name: Plain, type: socks5, server: 127.0.0.1, port: 1080}\n"
	const tlsOption = "proxies:\n  - {name: TLS, type: trojan, server: 127.0.0.1, port: 4443, password: fixture, skip-cert-verify: true}\n"
	const provider = "proxy-providers:\n  remote: {type: http, url: 'https://example.org/nodes', interval: 3600}\nproxy-groups:\n  - {name: Test, type: select, use: [remote]}\nrules: ['MATCH,Test']\n"
	p := Profile{Name: "QR subscription", URL: "https://example.org/private-fixture", Port: 7890}
	for _, y := range []string{plain, provider} {
		p.YAML = y
		if _, err = old.do(Request{Action: "add", Profile: p}); !errors.Is(err, errStoreNode) {
			t.Fatalf("store variant should still enforce its policy: %v", err)
		}
	}
	old.Stop()
	e, err := NewProtected(dir, true, key, false)
	if err != nil {
		t.Fatal(err)
	}
	if e.profiles.Current != original.ID || e.profiles.active().Name != original.Name {
		t.Fatal("lost previous profile")
	}
	activeData := plain
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: activeData}, nil }
	p.YAML = ""
	result, err := e.do(Request{Action: "add", Profile: p})
	if err != nil {
		t.Fatal(err)
	}
	state := result.(State)
	if state.Store || !state.Protected || len(state.Profiles) != 2 {
		t.Fatal("unexpected app state")
	}
	id := state.Profiles[1].ID
	if _, err = e.do(Request{Action: "activate", ID: id}); err != nil {
		t.Fatal(err)
	}
	p.YAML = tlsOption
	if _, err = e.do(Request{Action: "save", ID: id, Profile: p}); err != nil {
		t.Fatal(err)
	}
	activeData = provider
	if _, err = e.do(Request{Action: "refresh", ID: id}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"proxies: [", strings.Replace(provider, "https://", "http://", 1)} {
		activeData = bad
		if _, err = e.do(Request{Action: "refresh", ID: id}); err == nil {
			t.Fatal("invalid refresh was accepted")
		}
	}
	e.Stop()
	again, err := NewProtected(dir, true, key, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Stop()
	if again.profiles.Current != id || again.profiles.active().YAML != provider || len(again.profiles.Entries) != 2 {
		t.Fatal("catalog did not survive relaunch")
	}
	data, err := os.ReadFile(filepath.Join(dir, "profiles.json"))
	if err != nil || !bytes.HasPrefix(data, []byte(sealedHeader)) || bytes.Contains(data, []byte("private-fixture")) {
		t.Fatal("catalog is not protected", err)
	}
}
