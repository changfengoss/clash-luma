package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"luma.local/client/internal/desktop"
	"luma.local/client/internal/engine"
)

// The forwarding token grants permission only to queue one confirmation.
// Never store the control-page secret or the incoming URL in the rendezvous file.
func linkHandler(path, host string, e *engine.Engine, next http.Handler, interactive bool) (http.Handler, func(), error) {
	var b [32]byte
	rand.Read(b[:])
	token := hex.EncodeToString(b[:])
	file := filepath.Join(path, "import.session")
	tmp, err := os.CreateTemp(path, ".incoming-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(host + " " + token)
	if closeErr := tmp.Close(); err != nil || closeErr != nil || os.Rename(tmp.Name(), file) != nil {
		return nil, nil, errors.New("无法准备订阅导入")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/import" && !(interactive && runtime.GOOS == "linux" && r.URL.Path == "/present") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "POST" || r.Host != host || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Luma-Import")), []byte(token)) != 1 {
			w.WriteHeader(403)
			return
		}
		if r.URL.Path == "/present" {
			if r.ContentLength != 0 {
				w.WriteHeader(400)
				return
			}
			desktop.Present()
			w.WriteHeader(204)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
		if err != nil || e.OfferLink(string(data)) != nil {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(204)
	}), func() { _ = os.Remove(file) }, nil
}
func forwardLink(path, value string) error {
	failure := errors.New("请打开已运行的 Luma，在订阅管理中导入链接")
	data, err := os.ReadFile(filepath.Join(path, "import.session"))
	if err != nil {
		return failure
	}
	addr, token, ok := strings.Cut(string(data), " ")
	ip, port, err := net.SplitHostPort(addr)
	if !ok || err != nil || ip != "127.0.0.1" || port == "" || len(token) != 64 {
		return failure
	}
	route := "/import"
	if value == "" {
		route = "/present"
		failure = errors.New("无法唤起已运行的客户端")
	}
	req, err := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(value))
	if err != nil {
		return failure
	}
	req.Header.Set("X-Luma-Import", token)
	client := http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return failure
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 {
		return failure
	}
	return nil
}
