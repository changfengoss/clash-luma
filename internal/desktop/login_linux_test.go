package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxLoginOwnership(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	c := linuxControls{}
	path, entry, err := loginFile()
	if err != nil || path != filepath.Join(dir, "autostart", "app.luma.client.desktop") || !strings.Contains(entry, "Exec=\"") {
		t.Fatal(path, err)
	}
	for _, enabled := range []bool{true, true, false, false, true} {
		if err := c.SetLogin(enabled); err != nil {
			t.Fatal(err)
		}
		state, err := c.LoginStatus()
		if err != nil || !state.Supported || state.Enabled != enabled {
			t.Fatal(state, err)
		}
	}
	if err := os.WriteFile(path, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		if c.SetLogin(enabled) == nil {
			t.Fatal("overwrote foreign launcher")
		}
	}
	contents, _ := os.ReadFile(path)
	if string(contents) != "custom" {
		t.Fatal("lost foreign launcher")
	}
}
