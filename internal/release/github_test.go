package release

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeGitHub func(*http.Request) (*http.Response, error)

func (f fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCommunityReleases(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	for platform, suffix := range map[string]string{"android": "Android-universal.apk", "darwin": "macOS-universal.dmg", "windows": "Windows-x64-Setup.exe", "linux": "Linux-x64.deb"} {
		t.Run(platform, func(t *testing.T) {
			s := service{root: t.TempDir(), platform: platform, key: pub}
			const newest = "9.0.0"
			name := "Luma-" + newest + "-" + suffix
			raw := "test file"
			files := map[string]string{name: fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))}
			ver := newest
			var hits int
			const release = `{"tag_name":"v9.0.0","assets":[{"name":"latest.json","state":"uploaded","browser_download_url":"https://example.invalid/stolen"}]}`
			index := `[{"tag_name":"v9.0.4","draft":true,"assets":[{"name":"latest.json","state":"uploaded"}]},{"tag_name":"v9.0.2"},{"tag_name":"v9.0.3-beta.1","prerelease":false,"assets":[{"name":"latest.json","state":"uploaded"}]},` + release + `]`
			s.client = &http.Client{Transport: fakeGitHub(func(req *http.Request) (*http.Response, error) {
				hits++
				body := ""
				switch req.URL.String() {
				case GitHub + "?per_page=100":
					body = index
				case downloadBase + "v" + newest + "/latest.json":
					v, _ := json.Marshal(manifest{Version: ver, Files: files})
					b, _ := json.Marshal(map[string][]byte{"payload": v, "signature": ed25519.Sign(priv, v)})
					body = string(b)
				case downloadBase + "v" + newest + "/" + name:
					body = raw
				default:
					t.Fatalf("unexpected request %s", req.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			info, _ := s.run("updateInfo", "", "")
			if info.(result).URL != GitHub || info.(result).Auto || hits != 0 {
				t.Fatal("network or opt-in on first launch")
			}
			got, err := s.run("checkUpdate", GitHub, "")
			if err != nil || !got.(result).Available || got.(result).Version != newest {
				t.Fatal(got, err)
			}
			got, err = s.run("downloadUpdate", GitHub, newest)
			if err != nil || got.(result).Digest != files[name] || !strings.HasSuffix(got.(result).Path, name) || got.(result).Installer == (platform == "android") {
				t.Fatal(got, err)
			}
			raw += "!"
			if _, err = s.run("downloadUpdate", GitHub, newest); err == nil {
				t.Fatal("modified download accepted")
			}
			ver = "9.0.1"
			if _, err = s.run("checkUpdate", GitHub, ""); err == nil {
				t.Fatal("tag mismatch")
			}
			index = "[]"
			if _, err = s.run("checkUpdate", GitHub, ""); err == nil || !strings.Contains(err.Error(), "GitHub") {
				t.Fatal("empty release index")
			}
			if platform == "android" {
				if _, err = s.run("checkUpdate", "https://unexpected.invalid/", ""); err == nil {
					t.Fatal("custom channel on Android")
				}
			}
		})
	}
}
func TestGitHubOptInBeforeFirstRelease(t *testing.T) {
	run := New(t.TempDir())
	if _, err := run("autoEnable", GitHub, ""); err != nil {
		t.Fatal(err)
	}
	if r, err := run("autoCheck", "", ""); err != nil || r.(result).Checked || !r.(result).Auto {
		t.Fatal("missing cooldown", err)
	}
	if _, err := run("autoDisable", "", ""); err != nil {
		t.Fatal(err)
	}
	if r, _ := run("updateInfo", "", ""); r.(result).Auto {
		t.Fatal("opt-out did not persist")
	}
}
