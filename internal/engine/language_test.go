package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopLanguage(t *testing.T) {
	dir := t.TempDir()
	e := &Engine{dir: dir}
	if DesktopLanguage(dir) != "" || e.English() {
		t.Fatal("new installations should have no explicit preference")
	}
	for _, language := range []string{"en", "zh"} {
		if _, err := e.do(Request{Action: "language", Value: language}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.do(Request{Action: "language", Value: "unsupported"}); err == nil {
			t.Fatal("invalid preference accepted")
		}
		other := &Engine{dir: dir}
		if _, err := other.do(Request{Action: "language"}); err != nil {
			t.Fatal(err)
		}
		if DesktopLanguage(dir) != language || other.English() != (language == "en") || e.English() != other.English() {
			t.Fatalf("lost language choice %q", language)
		}
		e.mu.Lock()
		state := e.Switches()
		e.mu.Unlock()
		if !state.Busy || state.English != other.English() {
			t.Fatal("busy tray lost language preference")
		}
	}
	e.mobile = true
	if _, err := e.do(Request{Action: "language", Value: "en"}); err == nil || DesktopLanguage(dir) != "zh" {
		t.Fatal("mobile bridge must own its own preference")
	}
}

func TestDesktopLanguageInvalidFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ui-language")
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if DesktopLanguage(dir) != "" {
		t.Fatal("invalid preference should be ignored")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	e := &Engine{dir: dir}
	if _, err := e.desktopLanguage("en"); err == nil || e.English() {
		t.Fatal("unsaved language became active")
	}
}
