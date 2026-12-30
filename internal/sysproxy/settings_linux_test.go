package sysproxy

import (
	"maps"
	"testing"
)

func TestGnomeIsolation(t *testing.T) {
	g := gnome{}
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	if _, err := g.target(); err == nil {
		t.Fatal("unexpected desktop")
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	if target, err := g.target(); err != nil || target != "gnome" {
		t.Fatal(target, err)
	}
	v := g.desired(nil, 7890)
	want := values{"mode": "'manual'", "http/use-authentication": "false"}
	for _, scheme := range []string{"http", "https", "socks"} {
		want[scheme+"/host"] = "'127.0.0.1'"
		want[scheme+"/port"] = "7890"
	}
	if !maps.Equal(v, want) {
		t.Fatal(v)
	}
	if _, err := g.read("other"); err == nil {
		t.Fatal("foreign settings target accepted")
	}
}
