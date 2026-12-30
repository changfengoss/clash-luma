package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func standalone(t *testing.T, e *Engine, s string) importPreview {
	t.Helper()
	v, err := e.do(Request{Action: "parseImport", Value: s})
	if err != nil || !v.(importPreview).NodesOnly {
		t.Fatalf("not standalone: %v", err)
	}
	return v.(importPreview)
}

func TestAppendToSubscription(t *testing.T) {
	e, _, run := withDesktop(t)
	current := e.profiles.Current
	p := protectedFixture()
	p.URL = "https://example.invalid/private"
	p.Hours = 24
	quota := uint64(2048)
	p.Usage = &usage{Total: &quota}
	run(Request{Action: "add", Profile: p})
	p = e.profiles.Entries[1]
	old := p
	const original = "trojan://fixture-only@127.0.0.1:1234#Alias"
	const sameName = "trojan://other@127.0.0.1:1234#Test"
	const groupName = "trojan://other@127.0.0.1:1235#TestGroup"
	input := strings.Join([]string{original, sameName, groupName, sameName + "-alias"}, "\n")
	doc := standalone(t, e, base64.RawURLEncoding.EncodeToString([]byte(input)))
	if doc.Duplicates != 1 || doc.Count != 3 {
		t.Fatal(doc.Duplicates, doc.Count)
	}
	r := Request{Action: "previewAppend", ID: p.ID, Value: doc.YAML}
	out, err := e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	info := out.(nodeAddition)
	b, _ := json.Marshal(info)
	if info.Added != 2 || info.Duplicates != 1 || info.Renamed != 2 || strings.Contains(string(b), "other") || !reflect.DeepEqual(e.profiles.Entries[1], old) {
		t.Fatal(info)
	}
	r.Action = "appendNodes"
	if _, err = e.do(r); !errors.Is(err, errChangedCatalog) {
		t.Fatal(err)
	}
	r.Revision = &info.Revision
	run(r)
	p = e.profiles.Entries[1]
	if e.profiles.Current != current || len(e.profiles.Entries) != 2 || p.Revision != old.Revision+1 || p.URL != old.URL || p.Hours != old.Hours || p.Port != old.Port || !reflect.DeepEqual(p.Usage, old.Usage) || !slices.Equal(p.LocalNodes, []string{"Test-2", "TestGroup-2"}) {
		t.Fatal("lost metadata or selection")
	}
	check := func() {
		t.Helper()
		raw, problem := p.prepare(false)
		if problem != nil || len(raw.Proxy) != 3 || !slices.Equal(stringList(raw.ProxyGroup[0]["proxies"]), []string{"Test", "DIRECT", "Test-2", "TestGroup-2"}) || raw.Rule[0] != "MATCH,TestGroup" {
			t.Fatal("group or rule lost", problem)
		}
	}
	check()
	if _, err = e.do(r); !errors.Is(err, errChangedCatalog) {
		t.Fatal("stale write", err)
	}
	r.Revision = &p.Revision
	run(r)
	if !reflect.DeepEqual(e.profiles.Entries[1], p) || len(e.profiles.Versions[p.ID]) != 1 {
		t.Fatal("duplicate mutated profile")
	}
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{YAML: strings.Replace(old.YAML, "fixture-only", "upstream", 1)}, nil
	}
	run(Request{Action: "refresh", ID: p.ID})
	p = e.profiles.Entries[1]
	check()
	if !strings.Contains(p.YAML, "upstream") || !strings.Contains(p.YAML, "other") {
		t.Fatal("refresh lost local or upstream")
	}
}

func TestAppendIdentityAndIsolation(t *testing.T) {
	e := beta20Engine(t)
	const link = "vless://550e8400-e29b-41d4-a716-446655440000@example.org:443?security=tls&type=ws&path=%2Fa&host=example.org#One"
	a := standalone(t, e, link)
	for _, tc := range []struct {
		src string
		dup bool
	}{
		{strings.Replace(link, "One", "Two", 1), true},
		{strings.Replace(link, "example.org:443", "EXAMPLE.ORG:443", 1), true},
		{strings.Replace(link, "2Fa", "2Fb", 1), false},
		{strings.Replace(link, "550e8400", "550e8401", 1), false},
		{strings.Replace(link, "host=example.org", "host=cdn.example.org", 1), false},
		{strings.Replace(link, "security=tls", "security=tls&sni=cdn.example.org", 1), false},
	} {
		d := standalone(t, e, tc.src)
		_, info, err := e.combineNodes(Profile{YAML: a.YAML, Port: 7890}, d.YAML)
		if err != nil || (info.Duplicates == 1) != tc.dup {
			t.Fatal(info, err)
		}
	}
	doc := standalone(t, e, `{"type":"trojan","tag":"other","server":"127.0.0.1","server_port":1234,"password":"fixture-only","tls":{"enabled":true}}`)
	if _, info, err := e.combineNodes(protectedFixture(), doc.YAML); err != nil || info.Added != 0 {
		t.Fatal("JSON alias", err, info)
	}
	active := e.profiles.active()
	if _, err := e.do(Request{Action: "previewAppend", ID: active.ID, Value: a.YAML}); err == nil {
		t.Fatal("sample destination")
	}
	p := protectedFixture()
	p.Port = active.Port
	if _, err := e.do(Request{Action: "save", ID: active.ID, Profile: p}); err != nil {
		t.Fatal(err)
	}
	active = e.profiles.active()
	for _, src := range []string{protectedFixture().YAML, "proxies: []", "proxies: [{name: unsafe, type: socks5, server: example.org, port: 1080}]", a.YAML + "rules: [MATCH,DIRECT]", strings.Replace(a.YAML, "443", "99999", 1)} {
		if _, err := e.do(Request{Action: "appendNodes", Value: src, ID: active.ID, Revision: &active.Revision}); err == nil || !reflect.DeepEqual(active, e.profiles.active()) {
			t.Fatal("invalid mutation")
		}
	}
	if _, err := e.do(Request{Action: "mergeDraft", Value: a.YAML, Profile: p}); err != nil || !reflect.DeepEqual(active, e.profiles.active()) {
		t.Fatal("draft changed saved profile", err)
	}
	if _, err := e.do(Request{Action: "appendNodes", Value: a.YAML, ID: active.ID, Revision: &active.Revision}); err != nil {
		t.Fatal(err)
	}
	if len(e.profiles.active().LocalNodes) != 0 || !strings.Contains(e.profiles.active().YAML, "vless") {
		t.Fatal("local save")
	}
}

func TestAppendWhileRunning(t *testing.T) {
	e, _, run := withDesktop(t)
	p := protectedFixture()
	p.Port = e.profiles.active().Port
	run(Request{Action: "save", ID: e.profiles.Current, Profile: p})
	run(Request{Action: "start"})
	const node = "trojan://key@127.0.0.1:443#Backup"
	doc := standalone(t, e, node)
	old := e.profiles.active()
	r := Request{Action: "appendNodes", ID: old.ID, Value: doc.YAML, Revision: &old.Revision}
	run(r)
	if e.active.Proxies["Backup"] == nil || e.active.Proxies["TestGroup"].Adapter().(interface{ Now() string }).Now() != "Test" {
		t.Fatal("choice was changed")
	}
	cfg := e.active
	live := e.profiles.active()
	r.Revision = &live.Revision
	run(r)
	if cfg != e.active || !reflect.DeepEqual(e.profiles.active(), live) {
		t.Fatal("duplicate reloaded running config")
	}
}
