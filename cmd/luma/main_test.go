package main

import (
	"luma.local/client/internal/engine"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalAPI(t *testing.T) {
	e, err := engine.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	h := handler(e, "127.0.0.1:1111", "private")
	for _, tc := range []struct {
		host, origin, auth string
		status             int
	}{
		{"127.0.0.1:1111", "http://127.0.0.1:1111", "Bearer private", 200},
		{"127.0.0.1:1111", "http://127.0.0.1:1111", "", 403},
		{"127.0.0.1:1111", "https://other.invalid", "Bearer private", 403},
		{"other.invalid", "http://127.0.0.1:1111", "Bearer private", 403},
	} {
		r := httptest.NewRequest("POST", "http://"+tc.host+"/api", strings.NewReader(`{"action":"state"}`))
		r.Header.Set("Authorization", tc.auth)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Error(w.Code, tc.status)
		}
	}
}
