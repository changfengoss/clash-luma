package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
	"strings"
	"testing"
	"time"
)

type dnsStub func(context.Context, *D.Msg) (*D.Msg, error)

func (f dnsStub) ServeMsg(ctx context.Context, m *D.Msg) (*D.Msg, error) { return f(ctx, m) }
func dnsFixture(_ context.Context, m *D.Msg) (*D.Msg, error) {
	a := new(D.Msg).SetReply(m)
	x, _ := D.NewRR("fixture.example. 123 IN A 192.0.2.10")
	a.Answer = []D.RR{x}
	return a, nil
}
func TestBeta14Scenes(t *testing.T) {
	e, run, m := smartDesktop(t)
	id := m.ID
	ver := e.DesktopSession()
	s := scene{Name: "办公", Mode: "rule", Group: "Private", Node: "Tokyo 02", Trigger: "wifi"}
	save := Request{Action: "sceneSave", ID: id, Scene: s, Enabled: true}
	list := run(save).Scenes
	if len(list) != 1 || list[0].ID == "" {
		t.Fatal(list)
	}
	if _, err := e.do(save); err == nil {
		t.Fatal("duplicate event")
	}
	for _, bad := range []scene{{Name: "A", Mode: "direct", Trigger: "wired"}, {Name: "B", Mode: "rule", Group: "Private", Node: "DIRECT", Trigger: "manual"}, {Name: "C", Mode: "rule", Trigger: "malformed"}} {
		save.Scene = bad
		if _, err := e.do(save); err == nil {
			t.Fatal("invalid scene")
		}
	}
	e.SetTransport(ver+1, "wifi")
	if e.sceneState.Kind != "" {
		t.Fatal("stale session")
	}
	e.SetTransport(ver, "wifi")
	if e.profiles.active().Selected["Private"] != "Tokyo 02" || e.sceneState.Last != list[0].ID {
		t.Fatal("wifi")
	}
	run(Request{Action: "select", Group: "Private", Value: "HK 01"})
	e.SetTransport(ver, "wifi")
	if e.profiles.active().Selected["Private"] != "HK 01" {
		t.Fatal("manual override lost")
	}
	run(Request{Action: "scenePause", ID: id, Enabled: true})
	e.SetTransport(ver, "wired")
	e.SetTransport(ver, "wifi")
	if e.profiles.active().Selected["Private"] != "HK 01" {
		t.Fatal("paused")
	}
	run(Request{Action: "scenePause", ID: id})
	e.DesktopOffline(ver)
	apply := Request{Action: "sceneApply", ID: id, Enabled: true, Scene: list[0]}
	if _, err := e.do(apply); err == nil {
		t.Fatal("offline")
	}
	e.ObserveDesktopNetwork(ver, true, false)
	e.SetTransport(ver, "wifi")
	if e.profiles.active().Selected["Private"] != "Tokyo 02" {
		t.Fatal("recovery")
	}
	run(Request{Action: "sceneDelete", ID: id, Scene: list[0]})
	if _, err := e.do(apply); err == nil {
		t.Fatal("stale scene")
	}
	run(Request{Action: "sceneSave", ID: id, Enabled: true, Scene: scene{Name: "开机", Mode: "global", Trigger: "startup"}})
	run(Request{Action: "stop"})
	got := run(Request{Action: "start"})
	if got.Mode != "global" || got.Automation.Last == "" {
		t.Fatal("startup")
	}
}
func TestBeta14DNS(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML += "\ndns:\n  enable: true\n  nameserver: [https://1.1.1.1/dns-query]\n"
	run(Request{Action: "save", ID: p.ID, Profile: p})
	if !run(Request{Action: "start"}).HasDNS || resolver.DefaultService != e.inspector {
		t.Fatal("missing DNS")
	}
	s := e.inspector
	s.Service = dnsStub(dnsFixture)
	q := Request{Action: "dnsQuery", ID: p.ID, Value: "fixture.example", Target: "A", Enabled: true}
	v, err := e.do(q)
	if err != nil || v.(dnsRow).TTL != 123 || v.(dnsRow).Answers[0] != "192.0.2.10" || s.journal.Load() != nil {
		t.Fatal("manual", err)
	}
	for _, n := range []string{"https://x.example/path?q=token", "192.0.2.1", "localhost", "bad..test", "example.org:80", "a.ex\nample"} {
		if _, err := dnsQuestion(n, "A"); err == nil {
			t.Fatal(n)
		}
	}
	if _, err := dnsQuestion("例子.测试", "AAAA"); err != nil {
		t.Fatal(err)
	}
	e.profiles.Guard = true
	if _, err := e.do(q); err == nil {
		t.Fatal("guard")
	}
	e.profiles.Guard = false
	log := func(action string, on bool) []dnsRow {
		v, err := e.do(Request{Action: action, Enabled: on, ID: p.ID})
		if err != nil {
			t.Fatal(err)
		}
		return v.(map[string]any)["rows"].([]dnsRow)
	}
	log("dnsCapture", true)
	for i := 0; i < 64; i++ {
		m, _ := dnsQuestion(fmt.Sprintf("private%d.test", i), "A")
		if _, err := resolver.ServeMsg(context.Background(), m); err != nil {
			t.Fatal(err)
		}
	}
	rows := log("dnsLog", false)
	if len(rows) != 60 || rows[0].Name != "private63.test" || len(rows[0].Answers) > 0 {
		t.Fatal("bounded")
	}
	b, _ := json.Marshal(run(Request{Action: "state"}))
	if strings.Contains(string(b), "private63.test") {
		t.Fatal("history leaked")
	}
	start, finish := make(chan struct{}), make(chan struct{})
	s.Service = dnsStub(func(ctx context.Context, m *D.Msg) (*D.Msg, error) { close(start); <-finish; return dnsFixture(ctx, m) })
	done := make(chan struct{})
	go func() {
		defer close(done)
		m, _ := dnsQuestion("old.test", "A")
		_, _ = s.ServeMsg(context.Background(), m)
	}()
	<-start
	log("dnsClear", false)
	close(finish)
	<-done
	if len(log("dnsLog", false)) != 0 {
		t.Fatal("late result")
	}
	log("dnsCapture", false)
	if s.journal.Load() != nil {
		t.Fatal("capture still enabled")
	}
	start = make(chan struct{})
	s.Service = dnsStub(func(ctx context.Context, m *D.Msg) (*D.Msg, error) {
		close(start)
		<-ctx.Done()
		return nil, errors.New("private-dns-error")
	})
	result := make(chan error, 1)
	go func() { _, err := e.do(q); result <- err }()
	<-start
	run(Request{Action: "stop"})
	select {
	case err := <-result:
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("query not cancelled")
	}
}
