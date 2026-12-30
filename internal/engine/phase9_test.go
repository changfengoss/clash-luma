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

func TestProtectedProfiles(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{45}, 32)
	old := example()
	old.URL = "https://example.org/private-subscription-token"
	old.YAML += "# node-password\n"
	if err := writeJSON(dir, "profile.json", old); err != nil {
		t.Fatal(err)
	}
	if _, err := NewProtected(dir, true, []byte("short"), true); err == nil {
		t.Fatal("short key accepted")
	}
	e, err := NewProtected(dir, true, key, false)
	if err != nil {
		t.Fatal(err)
	}
	p := e.profiles.active()
	if p.URL != old.URL || p.YAML != old.YAML {
		t.Fatal("migration lost fields")
	}
	if err := e.save(p); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"profiles.json", "profile.json"} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil || bytes.Contains(data, []byte("node-password")) || bytes.Contains(data, []byte("private-subscription-token")) || !bytes.HasPrefix(data, []byte(sealedHeader)) {
			t.Fatal("plaintext profile", name, err)
		}
	}
	fresh, err := NewProtected(dir, true, key, false)
	if err != nil || fresh.profiles.active().URL != p.URL {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profiles.json")
	before, _ := os.ReadFile(path)
	if _, err = NewProtected(dir, true, make([]byte, 32), false); err == nil {
		t.Fatal("invalid device key accepted")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("wrong key modified catalog")
	}
	if err := fresh.save(p); err != nil {
		t.Fatal(err)
	}
	next, _ := os.ReadFile(path)
	if bytes.Equal(before, next) {
		t.Fatal("reused nonce")
	}
	for _, invalid := range [][]byte{[]byte("invalid"), []byte(sealedHeader), append([]byte{}, next[:len(next)-1]...)} {
		if err := os.WriteFile(path, invalid, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewProtected(dir, true, key, false); err == nil {
			t.Fatal("bad data accepted")
		}
		after, _ := os.ReadFile(path)
		if !bytes.Equal(after, invalid) {
			t.Fatal("damaged file overwritten")
		}
	}
}

func TestStoreRules(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	e, err := NewProtected(t.TempDir(), true, key, true)
	if err != nil {
		t.Fatal(err)
	}
	p := e.profiles.active()
	for _, node := range []string{"type: socks5", "type: socks5, tls: true, udp: true", "type: vmess, tls: false", "type: http", "type: trojan, skip-cert-verify: invalid", "type: trojan, Skip-Cert-Verify: true", "type: ss, cipher: none", "type: ss, cipher: aes-128-cfb"} {
		p.YAML = "proxies:\n  - {name: Test,server: 127.0.0.1, port: 1234, " + node + "}\n"
		if _, err := e.do(Request{Action: "save", Profile: p}); !errors.Is(err, errStoreNode) {
			t.Fatal(node, err)
		}
	}
	p.YAML = "proxy-providers: {test: {type: http, url: 'https://example.org/nodes'}}\nrules: ['MATCH,DIRECT']"
	if _, err := e.do(Request{Action: "save", Profile: p}); !errors.Is(err, errStoreNode) {
		t.Fatal(err)
	}
	p.YAML = "proxies:\n  - {name: Test, type: trojan, server: 127.0.0.1, port: 1234, password: dummy}\n"
	p.URL = "https://example.org/profile"
	if _, err := e.do(Request{Action: "save", Profile: p}); err != nil {
		t.Fatal(err)
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: "socks5://127.0.0.1:1234#bad"}, nil
	}
	if _, err := e.do(Request{Action: "refresh", ID: p.ID}); !errors.Is(err, errStoreNode) {
		t.Fatal(err)
	}
	if !strings.Contains(e.profiles.active().YAML, "trojan") {
		t.Fatal("replaced valid profile")
	}
	i, err := NewProtected(t.TempDir(), false, key, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.do(Request{Action: "save", Profile: Profile{Name: "test", Port: 7890, YAML: "socks5://127.0.0.1:1234#bad"}}); !errors.Is(err, errStoreNode) {
		t.Fatal("single-profile policy missing", err)
	}
}
