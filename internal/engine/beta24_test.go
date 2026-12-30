package engine

import (
	"testing"
	"time"
)

func TestBeta24Panel(t *testing.T) {
	e, _, _ := withDesktop(t)
	take := func() string {
		v, err := e.do(Request{Action: "takePanel"})
		if err != nil {
			t.Fatal(err)
		}
		return v.(map[string]string)["panel"]
	}
	e.QueuePanel("start")
	if take() != "" {
		t.Fatal("command accepted")
	}
	e.mu.Lock()
	e.QueuePanel("health")
	e.QueuePanel("route")
	e.mu.Unlock()
	original := e.profiles.Current
	v, err := e.do(Request{Action: "state"})
	if err != nil || !v.(State).PanelReady {
		t.Fatal(err)
	}
	if take() != "route" || take() != "" || e.profiles.Current != original || e.active != nil {
		t.Fatal("not one-shot navigation")
	}
	e.panel.Store(&desktopPanel{"health", time.Now().Add(-time.Second)})
	if take() != "" {
		t.Fatal("stale request")
	}
	m := beta20Engine(t)
	m.QueuePanel("route")
	if m.takePanel() != "" {
		t.Fatal("desktop shortcut on mobile")
	}
}
