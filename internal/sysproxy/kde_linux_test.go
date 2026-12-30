package sysproxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKDELease(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	path := filepath.Join(dir, "kioslaverc")
	const orig = "[Other]\nhttpProxy=keep\n[Proxy Settings]\nProxyType=2\nNoProxyFor=private.invalid\nhttpProxy=http://previous.invalid 3128\n[Next]\nKey=still\n"
	write := func(s string) {
		t.Helper()
		if os.WriteFile(path, []byte(s), 0600) != nil {
			t.Fatal("write")
		}
	}
	read := func() string { b, _ := os.ReadFile(path); return string(b) }
	write(orig)
	m, err := Open(dir)
	if err != nil || m.SetProxy(7890) != nil || m.CheckProxy() != "matched" {
		t.Fatal("lease", err)
	}
	for _, line := range []string{"ProxyType=1", "socksProxy=socks://127.0.0.1 7890", "httpProxy=keep", "NoProxyFor=private.invalid", "[Next]\nKey=still"} {
		if !strings.Contains(read(), line) {
			t.Fatal(read())
		}
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	if m.CheckProxy() != "network" {
		t.Fatal("switched desktops")
	}
	if _, err := Open(dir); err != nil || read() != orig {
		t.Fatal("restart restore", err, read())
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	m, _ = Open(dir)
	if err = m.SetProxy(7888); err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(read(), "ProxyType=1", "ProxyType=0", 1)
	write(changed)
	if m.CheckProxy() != "changed" || m.SetProxy(0) != nil || read() != changed {
		t.Fatal("external edit lost")
	}
	for _, bad := range []string{"ProxyType[$i]=0", "httpProxy=http://u:p@proxy.invalid", "ProxyType=1\nProxyType=2", "[Proxy Settings][$i]"} {
		write(groupHeader + "\n" + bad + "\n")
		if m.SetProxy(7890) == nil {
			t.Fatal("unsafe settings accepted")
		}
	}
}
