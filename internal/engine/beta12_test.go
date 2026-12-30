package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	P "github.com/metacubex/mihomo/constant/provider"
)

type testLocker struct {
	key   []byte
	wrong bool
}

func (k *testLocker) Seal(id string, key []byte) ([]byte, error) {
	k.key = bytes.Clone(key)
	return nil, nil
}
func (k *testLocker) Open(id string, wrapped []byte) ([]byte, error) {
	if k.wrong {
		return make([]byte, 32), nil
	}
	return bytes.Clone(k.key), nil
}
func TestBeta12DesktopMigration(t *testing.T) {
	dir := t.TempDir()
	k := &testLocker{wrong: true}
	p := example()
	p.URL = "https://example.org/sub?token=private-address"
	if err := writeJSON(dir, "profile.json", p); err != nil {
		t.Fatal(err)
	}
	e, err := OpenDesktop(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	id := e.profiles.Current
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	old := read("profiles.json")
	r := Request{Action: "enableVault"}
	if _, err := e.do(r); err == nil {
		t.Fatal("missing agreement")
	}
	r.Enabled = true
	if _, err := e.do(r); !errors.Is(err, errDeviceKey) || !bytes.Equal(old, read("profiles.json")) {
		t.Fatal("failed key check modified original", err)
	}
	k.wrong = false
	if _, err := e.do(r); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"profiles.json", "profile.json", updateFile} {
		b := read(name)
		if !bytes.HasPrefix(b, []byte(sealedHeader)) || bytes.Contains(b, []byte("private-address")) {
			t.Fatal(name)
		}
	}
	if bytes.Contains(read(vaultFile), k.key) {
		t.Fatal("plaintext key")
	}
	if other, err := OpenDesktop(dir, k); err != nil || other.profiles.Current != id || other.profiles.active().URL != p.URL {
		t.Fatal("reopen", err)
	}
	sealed := read("profiles.json")
	k.wrong = true
	if _, err := OpenDesktop(dir, k); !errors.Is(err, errDeviceKey) || !bytes.Equal(read("profiles.json"), sealed) {
		t.Fatal("locked", err)
	}
	k.wrong = false
	if err := os.WriteFile(filepath.Join(dir, "profiles.json"), old, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDesktop(dir, k); err == nil {
		t.Fatal("accepted plaintext downgrade")
	}
	var m deviceEnvelope
	if err := json.Unmarshal(read(vaultFile), &m); err != nil {
		t.Fatal(err)
	}
	m.Migrating = true
	if err := writeJSON(dir, vaultFile, m); err != nil {
		t.Fatal(err)
	}
	if resumed, err := OpenDesktop(dir, k); err != nil || resumed.profiles.Current != id || !bytes.HasPrefix(read("profiles.json"), []byte(sealedHeader)) {
		t.Fatal("resume", err)
	}
	sealed = read("profiles.json")
	sealed[len(sealed)-1] ^= 1
	if err := os.WriteFile(filepath.Join(dir, "profiles.json"), sealed, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDesktop(dir, k); err == nil || !bytes.Equal(read("profiles.json"), sealed) {
		t.Fatal("corruption")
	}
	if err := os.Rename(filepath.Join(dir, vaultFile), filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDesktop(dir, k); !errors.Is(err, errDeviceKey) {
		t.Fatal("missing record", err)
	}
}

func TestBeta12Links(t *testing.T) {
	e, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	p := e.profiles.active()
	p.URL = "https://example.org/feed?token=a%2Bb&v=private-address"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	escaped := url.QueryEscape(p.URL)
	for _, s := range []string{p.URL, "clash://install-config?url=" + escaped + "&name=test", "luma://install-config/?url=" + escaped} {
		doc, err := e.do(Request{Action: "matchImport", Value: s})
		if err != nil {
			t.Fatal(err)
		}
		v := doc.(map[string]any)
		if v["duplicates"] != 1 || v["url"] != p.URL || v["host"] != "example.org" {
			t.Fatal(v)
		}
	}
	for _, s := range []string{"", "clash://install-config?url=" + escaped + "&url=" + escaped, "http://example.org", "https://user@example.org", "clash://install-config?url=luma://install-config", "luma://other?url=" + escaped, p.URL + "\n" + p.URL, "https://example.org/#secret", "clash://install-config?url=https://user:pass@example.org"} {
		if _, err := InstallAddress(s); err == nil {
			t.Fatal("accepted", s)
		}
	}
	if err := e.OfferLink(p.URL); err != nil {
		t.Fatal(err)
	}
	if err := e.OfferLink("https://another.example.org"); err == nil {
		t.Fatal("pending replaced")
	}
	if v := e.Call(`{"action":"state"}`); strings.Contains(v, "private-address") || !strings.Contains(v, "importReady") {
		t.Fatal("leak or missing pending flag")
	}
	for _, want := range []string{p.URL, ""} {
		v, err := e.do(Request{Action: "takeImport"})
		if err != nil || v.(map[string]string)["value"] != want {
			t.Fatal(err)
		}
	}
}

type betaProvider struct {
	P.RuleProvider
	calls int
}

func (p *betaProvider) Count() int                          { return 24 }
func (p *betaProvider) VehicleType() P.VehicleType          { return P.HTTP }
func (p *betaProvider) ResourceStatus() (time.Time, string) { return time.Unix(42, 0), "network" }
func (p *betaProvider) Update() error                       { p.calls++; return errors.New("private-source") }
func TestBeta12Resources(t *testing.T) {
	e, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	p := e.profiles.active()
	p.Policy.Sets = []localSet{{Name: "Filter", URL: "https://example.org/private-source", Behavior: "domain", Target: "REJECT", Entries: []string{"old.test"}}}
	p.YAML += "\nrule-providers:\n  Remote: {type: http, url: https://example.org/private-source, behavior: domain, interval: 600}\n"
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	list := func() resourceReport {
		t.Helper()
		doc, err := e.do(Request{Action: "resourceList"})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(doc)
		if bytes.Contains(b, []byte("private-source")) {
			t.Fatal("source leak")
		}
		return doc.(resourceReport)
	}
	doc := list()
	if len(doc.Items) != 3 || doc.Items[1].Phase != "standby" || !doc.Items[2].Refresh {
		t.Fatal(doc)
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{}, errors.New("private-source")
	}
	r := Request{Action: "resourceUpdate", ID: p.ID, Revision: &p.Revision, Group: "set", Value: "Filter", Enabled: true}
	if _, err := e.do(r); err == nil || strings.Contains(err.Error(), "private-source") || list().Items[2].Phase != "failed" || e.profiles.active().Policy.Sets[0].Entries[0] != "old.test" {
		t.Fatal("failed refresh", err)
	}
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: "new.test"}, nil }
	if _, err := e.do(r); err != nil || list().Items[2].Phase != "ready" || e.profiles.active().Policy.Sets[0].Entries[0] != "new.test" {
		t.Fatal("retry", err)
	}
	if _, err := e.do(r); err == nil {
		t.Fatal("accepted stale revision")
	}
	provider := &betaProvider{}
	e.active = &config.Config{RuleProviders: map[string]P.RuleProvider{"Remote": provider}}
	defer func() { e.active = nil }()
	doc = list()
	if row := doc.Items[1]; row.Count != 24 || row.Updated != 42 || row.Phase != "network" || !row.Refresh {
		t.Fatal(row)
	}
	r.Group = "rule"
	r.Value = "Remote"
	r.Revision = &doc.Revision
	if _, err := e.do(r); err == nil || strings.Contains(err.Error(), "private-source") || provider.calls != 1 {
		t.Fatal("provider", err)
	}
	r.Value = "unknown"
	if _, err := e.do(r); err == nil || provider.calls != 1 {
		t.Fatal("unknown provider")
	}
}
