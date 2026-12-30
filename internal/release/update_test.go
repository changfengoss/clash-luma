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
	"testing"
)

func TestVerifiedDownload(t *testing.T) {
	key, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	zip := []byte("test package")
	name := "Luma-9.9.9-Windows-x64.zip"
	hash := fmt.Sprintf("%x", sha256.Sum256(zip))
	data, _ := json.Marshal(manifest{Version: "9.9.9", Files: map[string]string{name: hash}})
	envelope, _ := json.Marshal(map[string][]byte{"payload": data, "signature": ed25519.Sign(priv, data)})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stable/latest.json", "/broken/latest.json":
			w.Write(envelope)
		case "/stable/" + name:
			w.Write(zip)
		case "/broken/" + name:
			w.Write([]byte("incomplete"))
		default:
			w.Write([]byte(`{"payload":"invalid"}`))
		}
	}))
	defer server.Close()
	s := &service{root: t.TempDir(), platform: "windows", key: key, client: server.Client()}
	source := server.URL + "/stable/latest.json"
	for _, bad := range []string{"http://example.org/latest.json", "file:///tmp/bad", server.URL + "/other"} {
		if _, err := s.run("checkUpdate", bad, ""); err == nil {
			t.Fatal("accepted invalid feed")
		}
	}
	if _, err := os.Stat(filepath.Join(s.root, "update-url")); !os.IsNotExist(err) {
		t.Fatal("stored invalid source")
	}
	checked, err := s.run("checkUpdate", source, "")
	if err != nil || !checked.(result).Available {
		t.Fatal(checked, err)
	}
	if _, err = s.run("downloadUpdate", source, "0.4.1"); err == nil {
		t.Fatal("version drift")
	}
	if _, err = s.run("downloadUpdate", server.URL+"/broken/latest.json", "9.9.9"); err == nil {
		t.Fatal("accepted incomplete package")
	}
	files, err := os.ReadDir(filepath.Join(s.root, "updates"))
	if err != nil || len(files) > 0 {
		t.Fatal("incomplete download left behind")
	}
	got, err := s.run("downloadUpdate", source, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got.(result).Path)
	if err != nil || string(b) != string(zip) {
		t.Fatal("bad output")
	}
	if info, err := s.run("updateInfo", "", ""); err != nil || info.(result).URL != source {
		t.Fatal("source persistence")
	}
}
func TestChannels(t *testing.T) {
	for _, pair := range []struct {
		current, next string
		offer         bool
	}{
		{"1.0.0-rc.3", "1.0.0", true},
		{"1.0.0-rc.3", "1.0.0-rc.4", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.0.1", true},
		{"1.0.0", "1.0.1-rc.1", false},
		{"1.0.0", "2.0.0-beta.1", false},
		{"1.0.0", "0.9.0", false},
	} {
		current, err := version(pair.current)
		next, problem := version(pair.next)
		if err != nil || problem != nil || current.offers(next) != pair.offer {
			t.Fatal(pair)
		}
	}
}

func TestVersionOrder(t *testing.T) {
	var previous releaseVersion
	for _, v := range []string{"0.0.1", "0.1.10", "0.2.0", "0.10.0", "1.0.0-beta.1", "1.0.0-beta.2", "1.0.0-beta.3", "1.0.0-beta.11", "1.0.0-beta.65534", "1.0.0-rc.1", "1.0.0-rc.2", "1.0.0-rc.3", "1.0.0-rc.11", "1.0.0-rc.65534", "1.0.0", "1.0.1-beta.1"} {
		n, err := version(v)
		if err != nil || !n.newer(previous) || previous.newer(n) || n.newer(n) {
			t.Fatal(v)
		}
		previous = n
	}
	for _, v := range []string{"0.1", "v1.0.0", "../1.0.0", "0.1.-1", "1.0.0-beta.01", "1.0.0-beta.0", "1.0.0-beta.65535", "1.0.0-beta.1/..", "1.0.0-beta.", "1.0.0-rc.01", "1.0.0-rc.0", "1.0.0-rc.65535", "1.0.0-rc.1-extra", "1.0.0-rc.", "1.0.0-preview.1", "1.0.0-RC.1"} {
		if _, err := version(v); err == nil {
			t.Fatal(v)
		}
	}
	if _, err := New(t.TempDir())("updateInfo", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestNativeInstallConfirmation(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"windows", "darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			const next = "9.9.9"
			filename := "Luma-" + next + "-" + map[string]string{"windows": "Windows-x64-Setup.exe", "darwin": "macOS-universal.dmg", "linux": "Linux-x64.deb"}[platform]
			installer := []byte("fixture for installer verification only")
			hash := fmt.Sprintf("%x", sha256.Sum256(installer))
			payload, _ := json.Marshal(manifest{Version: next, Files: map[string]string{filename: hash}})
			signed, _ := json.Marshal(map[string][]byte{"payload": payload, "signature": ed25519.Sign(private, payload)})
			host := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/latest.json":
					w.Write(signed)
				case "/" + filename:
					w.Write(installer)
				default:
					http.NotFound(w, r)
				}
			}))
			defer host.Close()
			source := host.URL + "/latest.json"
			count := 0
			s := &service{root: t.TempDir(), platform: platform, key: public, client: host.Client(), launch: func(path string) error {
				if filepath.Base(path) != filename {
					t.Fatal("wrong installer")
				}
				count++
				return nil
			}}
			check, err := s.run("checkUpdate", source, "")
			if err != nil || !check.(result).Installer {
				t.Fatal(check, err)
			}
			if _, err = s.run("installUpdate", source, next); err == nil {
				t.Fatal("opened before download")
			}
			downloaded, err := s.run("downloadUpdate", source, next)
			if err != nil || !downloaded.(result).Installer || count != 0 {
				t.Fatal(downloaded, err)
			}
			if _, err = s.run("installUpdate", source, "1.0.1"); err == nil {
				t.Fatal("version changed")
			}
			if err = os.WriteFile(downloaded.(result).Path, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err = s.run("installUpdate", source, next); err == nil || count != 0 {
				t.Fatal("opened changed file")
			}
			if _, err = s.run("downloadUpdate", source, next); err != nil {
				t.Fatal(err)
			}
			if _, err = s.run("installUpdate", source, next); err != nil || count != 1 {
				t.Fatal(err)
			}
			if _, err = s.run("installUpdate", source, next); err == nil || count != 1 {
				t.Fatal("reused confirmation")
			}
		})
	}
}
