package main

import (
	"luma.local/client/internal/engine"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBeta12Forward(t *testing.T) {
	dir := t.TempDir()
	e, err := engine.New(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	host := srv.Listener.Addr().String()
	h, cleanup, err := linkHandler(dir, host, e, http.NotFoundHandler(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	srv.Config.Handler = h
	srv.Start()
	defer srv.Close()
	link := "luma://install-config?url=https%3A%2F%2Fexample.org%2Fprivate"
	info, err := os.ReadFile(filepath.Join(dir, "import.session"))
	if err != nil || strings.Contains(string(info), "private") {
		t.Fatal("session")
	}
	for _, withOrigin := range []bool{false, true} {
		req := httptest.NewRequest("POST", srv.URL+"/import", strings.NewReader(link))
		if withOrigin {
			req.Header.Set("X-Luma-Import", strings.Fields(string(info))[1])
			req.Header.Set("Origin", srv.URL)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 403 {
			t.Fatal(rr.Code)
		}
	}
	if err := forwardLink(dir, ""); err == nil {
		t.Fatal("headless instance must not claim to show a window")
	}
	if err := forwardLink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := forwardLink(dir, "https://other.example.org/"); err == nil {
		t.Fatal("changed pending URL")
	}
	if !strings.Contains(e.Call(`{"action":"takeImport"}`), "example.org/private") {
		t.Fatal("lost URL")
	}
}
