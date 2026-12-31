package release

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUpdateConsentAndDailyLimit(t *testing.T) {
	key, private, _ := ed25519.GenerateKey(rand.Reader)
	payload, _ := json.Marshal(manifest{Version: "9.9.9", Files: map[string]string{"Luma-9.9.9-Linux-x64.tar.gz": fmt.Sprintf("%x", sha256.Sum256([]byte("portable")))}})
	envelope, _ := json.Marshal(map[string][]byte{"payload": payload, "signature": ed25519.Sign(private, payload)})
	var hits atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if strings.HasSuffix(r.URL.Path, ".gz") {
			w.Write([]byte("portable"))
			return
		}
		w.Write(envelope)
	}))
	defer server.Close()
	s := &service{root: t.TempDir(), platform: "linux", key: key, client: server.Client()}
	url := server.URL + "/latest.json"
	run := func(action, channel string) result {
		t.Helper()
		a, err := s.run(action, channel, "9.9.9")
		if err != nil {
			t.Fatal(action, err)
		}
		return a.(result)
	}
	if _, err := s.run("autoEnable", url, ""); err == nil {
		t.Fatal("unverified opt-in")
	}
	if run("autoCheck", url).Checked || hits.Load() != 0 {
		t.Fatal("network before opt-in")
	}
	if !run("checkUpdate", url).Checked || !run("autoEnable", url).Auto {
		t.Fatal("manual verification")
	}
	if run("autoCheck", "").Checked || hits.Load() != 1 {
		t.Fatal("no cooldown")
	}
	file := filepath.Join(s.root, "update-check.json")
	b, _ := json.Marshal(checkPolicy{Channel: channelKey(url), Attempt: 1})
	if err := os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	if r := run("autoCheck", "https://unused.invalid/"); !r.Checked || !r.Available || !r.Auto || r.Installer || hits.Load() != 2 {
		t.Fatal(r)
	}
	if run("autoCheck", "").Checked || hits.Load() != 2 {
		t.Fatal("duplicate request")
	}
	if r := run("downloadUpdate", url); r.Installer || !strings.HasSuffix(r.Path, ".tar.gz") {
		t.Fatal("portable staging")
	}
	if run("checkUpdate", url+"?next").Auto || run("updateInfo", "").Auto {
		t.Fatal("source inherited permission")
	}
	run("autoEnable", url+"?next")
	run("autoDisable", "")
	if run("autoCheck", "").Auto {
		t.Fatal("disable not persisted")
	}
	run("autoEnable", url+"?next")
	run("resetUpdateURL", "")
	restarted := New(s.root)
	info, err := restarted("updateInfo", "", "")
	if err != nil || info.(result).Auto || info.(result).Verified || info.(result).URL != GitHub {
		t.Fatal("reset did not clear the saved channel and opt-in", info, err)
	}
}
