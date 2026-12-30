package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func beta20Engine(t *testing.T) *Engine {
	t.Helper()
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Stop() })
	return e
}

func TestBeta20Forms(t *testing.T) {
	e := beta20Engine(t)
	calls := 0
	e.probe = func(_ context.Context, n C.Proxy) (uint16, error) {
		calls++
		if n.Name() != "A" {
			t.Fatal(n.Name())
		}
		return 42, nil
	}
	edit := func(source, op string, i int, fields map[string]string) string {
		t.Helper()
		result, err := e.do(Request{Action: "editNodes", Value: source, Node: nodeEdit{op, i, fields}})
		if err != nil {
			t.Fatal(err)
		}
		return result.(map[string]string)["yaml"]
	}
	for _, typ := range []string{"trojan", "http", "socks5", "ss", "vmess", "vless", "tuic", "anytls", "hysteria2"} {
		t.Run(typ, func(t *testing.T) {
			fields := map[string]string{"name": "A", "server": "127.0.0.1", "port": "443", "type": typ}
			switch typ {
			case "http", "socks5":
				fields["tls"] = "true"
			case "ss":
				fields["password"] = "a secret"
				fields["cipher"] = "aes-256-gcm"
			case "vmess", "vless", "tuic":
				fields["uuid"] = "3752aa2a-b24e-48be-bc83-919e153a17a1"
				if typ == "tuic" {
					fields["password"] = "a secret"
				} else {
					fields["tls"] = "true"
				}
				if typ == "vmess" {
					fields["cipher"] = "auto"
				}
			default:
				fields["password"] = "a secret"
			}
			source := edit("", "apply", -1, fields)
			if !strings.Contains(source, "127.0.0.1") {
				t.Fatal(source)
			}
		})
	}
	source := strings.Replace(protectedFixture().YAML, "password:", "network: ws, ws-opts: {path: /custom}, password:", 1)
	changed := edit(source, "apply", 0, map[string]string{"name": "A", "port": "4567"})
	if !strings.Contains(changed, "[A, DIRECT]") || !strings.Contains(changed, "/custom") || !strings.Contains(changed, "4567") {
		t.Fatal(changed)
	}
	both := edit(changed, "copy", 0, map[string]string{"name": "B"})
	if strings.Count(both, "/custom") != 2 {
		t.Fatal(both)
	}
	if s := edit(both, "remove", 1, nil); s != changed {
		t.Fatal(s)
	}
	for _, n := range []nodeEdit{{"remove", 0, nil}, {"apply", 0, map[string]string{"port": "65536"}}, {"copy", 0, nil}, {"apply", 0, map[string]string{"password": ""}}, {"apply", -1, map[string]string{"name": "x", "server": "a", "type": "http", "port": "80"}}} {
		if _, err := e.editNodeSource(changed, n); err == nil {
			t.Fatal(n)
		}
	}
	if _, err := readNodes("proxies: &x []"); err == nil {
		t.Fatal("anchor accepted")
	}
	if calls != 0 {
		t.Fatal("implicit probe")
	}
	data, err := e.editNodeSource(changed, nodeEdit{"test", 0, nil})
	if err != nil || calls != 1 || data.(map[string]int)["delay"] != 42 {
		t.Fatal(data, err, calls)
	}
}

func TestBeta20Links(t *testing.T) {
	e := beta20Engine(t)
	link := "trojan://private@127.0.0.1:443#One"
	src := "broken\n" + link + "\nss://!\ncustom://private\n" + link + "2\nsocks5://127.0.0.1:1080#Local\n" + strings.Replace(link, "private", "other", 1)
	for _, s := range []string{src, base64.StdEncoding.EncodeToString([]byte(src))} {
		review, err := e.reviewLinks(s, false)
		if err != nil || review.Total != 7 || review.Passed != 2 || review.Duplicates != 1 || len(review.Issues) != 5 || review.Issues[2].Code != "scheme" || review.Issues[3].Line != 5 || review.Decoded != (s != src) {
			t.Fatal(review, err)
		}
		data, _ := json.Marshal(review)
		if strings.Contains(string(data), "private") || review.YAML != "" {
			t.Fatal("review disclosed credentials")
		}
		accepted, err := e.reviewLinks(s, true)
		if err != nil || strings.Count(accepted.YAML, "password") != 2 || strings.Contains(accepted.YAML, "socks") {
			t.Fatal(accepted, err)
		}
		if _, err := e.previewImport(s, ""); err == nil {
			t.Fatal("implicit partial import")
		}
	}
	for _, s := range []string{link + "\nrules: []", link + "\nhttps://invalid.example", protectedFixture().YAML} {
		if _, err := e.reviewLinks(s, true); err == nil {
			t.Fatal("mixed content allowed")
		}
	}
	bad := strings.Replace(protectedFixture().YAML, "  -", "\t-", 1)
	fixed, err := e.repairIndent(bad)
	if err != nil || fixed.(map[string]any)["yaml"] != protectedFixture().YAML {
		t.Fatal(fixed, err)
	}
	if _, err := e.repairIndent(bad + "description: |\n\tprivate\n"); err == nil {
		t.Fatal("unsafe edit")
	}
}

func TestBeta20Local(t *testing.T) {
	e, _, run := withDesktop(t)
	p := protectedFixture()
	p.URL = "https://example.invalid/profile"
	p.LocalNodes = []string{"Test"}
	run(Request{Action: "add", Profile: p})
	p = e.profiles.Entries[len(e.profiles.Entries)-1]
	if len(p.LocalNodes) != 1 {
		t.Fatal(p.Name)
	}
	updated := strings.NewReplacer("127.0.0.1", "remote.invalid", "fixture-only", "remote", "TestGroup", "NewGroup").Replace(p.YAML)
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: updated}, nil }
	run(Request{Action: "refresh", ID: p.ID})
	got := e.profiles.Entries[e.profiles.index(p.ID)].YAML
	if !strings.Contains(got, "NewGroup") || !strings.Contains(got, "fixture-only") || strings.Contains(got, "remote.invalid") {
		t.Fatal(got)
	}
	for _, invalid := range []string{"proxies: []", "rules: ['MATCH,DIRECT']", strings.Replace(updated, "1234", "70000", 1)} {
		if _, err := e.keepLocalNodes(p, invalid); err == nil {
			t.Fatal("invalid upstream masked by a local node")
		}
	}
	updated = strings.Replace(updated, "trojan", "http", 1)
	if _, err := e.do(Request{Action: "refresh", ID: p.ID}); err == nil {
		t.Fatal("type conflict")
	}
	if e.profiles.Entries[e.profiles.index(p.ID)].YAML != got {
		t.Fatal("bad refresh committed")
	}
}
func TestBeta20Draft(t *testing.T) {
	e := beta20Engine(t)
	original := e.profiles.active()
	d := editorDraft{ID: original.ID, Revision: original.Revision, Profile: protectedFixture(), Form: &nodeEdit{"apply", -1, map[string]string{"password": "private-form"}}}
	r := Request{Action: "draftWrite", Draft: &d}
	res, err := e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(e.dir, draftFile)
	data, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(data), "fixture-only") || strings.Contains(string(data), "private-form") {
		t.Fatal("invalid draft storage", err)
	}
	if _, err = e.do(r); err == nil {
		t.Fatal("draft clobbered")
	}
	old, err := e.do(Request{Action: "draftRead"})
	if err != nil || old.(editorDraft).Form.Fields["password"] != "private-form" {
		t.Fatal(err)
	}
	r.Token = res.(map[string]string)["token"]
	d.Revision++
	if _, err = e.do(r); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "draftDrop", Token: r.Token}); err == nil {
		t.Fatal("stale token")
	}
	old, err = e.do(Request{Action: "draftRead"})
	if err != nil || !old.(editorDraft).Detached || old.(editorDraft).ID != "" {
		t.Fatal("did not detach", err)
	}
	expired := time.Now().Add(-25 * time.Hour)
	if os.Chtimes(file, expired, expired) != nil || e.draftStatus().Pending {
		t.Fatal("expired")
	}
	k := new(testLocker)
	desk, err := OpenDesktop(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer desk.Stop()
	r = Request{Action: "draftWrite", Draft: &editorDraft{Profile: protectedFixture()}}
	if _, err = desk.do(r); err == nil || k.key != nil {
		t.Fatal("no opt-in")
	}
	if _, err = desk.do(Request{Action: "draftEnable", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = desk.do(r); err != nil {
		t.Fatal(err)
	}
	desk.draftKey = nil
	k.wrong = true
	if _, err = desk.do(Request{Action: "draftRead"}); err == nil {
		t.Fatal("bad key")
	}
	if _, err = desk.do(Request{Action: "draftDrop", Enabled: true}); err != nil || desk.draftStatus().Pending {
		t.Fatal(err)
	}
}
