package engine

import (
	"context"
	"encoding/json"
	"errors"
	C "github.com/metacubex/mihomo/constant"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func mixSetup(t *testing.T) (*Engine, func(Request) State, mixPlan) {
	t.Helper()
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = smartFixture
	run(Request{Action: "save", ID: p.ID, Profile: p})
	p.Name = "Backup"
	p.YAML = strings.ReplaceAll(smartFixture, "private-fixture", "other-fixture")
	run(Request{Action: "add", Profile: p})
	a, b := e.profiles.Entries[0], e.profiles.Entries[1]
	plan := mixPlan{Name: "Combined", Inputs: []mixInput{{a.ID, 1, a.Revision}, {b.ID, 2, b.Revision}}, Default: "Work", Groups: []mixGroup{{"Work", "select", []string{a.ID}, nil}, {"Video", "select", []string{b.ID}, nil}, {"Fixed", "select", nil, []string{"S2 · HK 01", "Tokyo 02"}}}}
	return e, run, plan
}

func TestBeta13MixReviewHistory(t *testing.T) {
	e, run, plan := mixSetup(t)
	orig := slices.Clone(e.profiles.Entries)
	preview := func(id string) versionPreview {
		t.Helper()
		result, err := e.do(Request{Action: "previewMix", ID: id, Mix: plan})
		if err != nil {
			t.Fatal(err)
		}
		doc := result.(versionPreview)
		if doc.Token == "" || doc.Blocked {
			t.Fatal(doc)
		}
		return doc
	}
	for _, cmd := range []string{"mixMembers", "compareProfiles"} {
		data, err := e.do(Request{Action: cmd, ID: orig[0].ID, Value: orig[1].ID})
		body, _ := json.Marshal(data)
		if err != nil || strings.Contains(string(body), "fixture") {
			t.Fatal(cmd, err)
		}
	}
	doc := preview("")
	if doc.After != 6 || doc.Impact.Added.Count != 3 || doc.Impact.NewRules != 1 || len(e.profiles.Entries) != 2 {
		t.Fatal(doc, doc.Impact)
	}
	apply := Request{Action: "applyMix", Token: doc.Token, Enabled: true}
	run(apply)
	if _, err := e.do(apply); err == nil {
		t.Fatal("replayed ticket")
	}
	if !reflect.DeepEqual(e.profiles.Entries[:2], orig) || e.profiles.Current != orig[0].ID {
		t.Fatal("original modified")
	}
	mix := e.profiles.Entries[2]
	if mix.URL != "" || !strings.Contains(mix.YAML, "S2 · Tokyo 02") || !strings.Contains(mix.YAML, "MATCH,Work") {
		t.Fatal("missing generated fields")
	}
	plan.Groups = plan.Groups[:2]
	doc = preview(mix.ID)
	if doc.Impact.Removed.Count != 1 {
		t.Fatal("missing removed group")
	}
	run(Request{Action: "applyMix", ID: mix.ID, Token: doc.Token, Enabled: true})
	items := e.profiles.Versions[mix.ID]
	if len(items) != 1 || len(items[0].Mix.Groups) != 3 {
		t.Fatal("recipe not saved")
	}
	v, err := e.do(Request{Action: "previewRollback", ID: mix.ID, Value: items[0].Key})
	if err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "applyVersion", ID: mix.ID, Value: v.(versionPreview).Token})
	if e.profiles.Entries[2].YAML != mix.YAML || len(e.profiles.Mixes[mix.ID].Groups) != 3 {
		t.Fatal("rollback mismatch")
	}
	previewID := preview(mix.ID).Token
	other := orig[1]
	other.Name = "Version 2"
	run(Request{Action: "save", ID: other.ID, Profile: other})
	if _, err = e.do(Request{Action: "applyMix", ID: mix.ID, Token: previewID, Enabled: true}); !errors.Is(err, errChangedCatalog) {
		t.Fatal(err)
	}
	if !run(Request{Action: "state"}).Profiles[2].MixStale {
		t.Fatal("missing update badge")
	}
	run(Request{Action: "delete", ID: other.ID})
	if _, err = e.do(Request{Action: "previewMix", ID: mix.ID, Mix: plan}); err == nil {
		t.Fatal("missing source")
	}
	run(Request{Action: "activate", ID: mix.ID})
	run(Request{Action: "start"})
	if !run(Request{Action: "state"}).Running {
		t.Fatal("deleted source broke snapshot")
	}
}

func TestBeta13ProviderAndLimits(t *testing.T) {
	e, run, plan := mixSetup(t)
	b := e.profiles.Entries[1]
	b.YAML = "proxy-providers:\n  Feed: {type: http, url: 'https://example.org/private-fixture', interval: 600}\nproxy-groups:\n - {name: Private, type: select, use: [Feed]}\nrules: [\"MATCH,Private\"]"
	run(Request{Action: "save", ID: b.ID, Profile: b})
	plan.Inputs[1].Revision = e.profiles.Entries[1].Revision
	plan.Groups = plan.Groups[:2]
	for _, kind := range []string{"select", "url-test", "fallback", "load-balance"} {
		plan.Groups[0].Kind = kind
		result, err := e.do(Request{Action: "previewMix", Mix: plan})
		if err != nil {
			t.Fatal(kind, err)
		}
		body, _ := json.Marshal(result)
		if strings.Contains(string(body), "fixture") {
			t.Fatal("provider secret")
		}
	}
	e.store = true
	if _, err := e.do(Request{Action: "previewMix", Mix: plan}); err == nil {
		t.Fatal("store bypass")
	}
	e.store = false
	plan.Groups[1].Name = plan.Groups[0].Name
	if _, err := e.do(Request{Action: "previewMix", Mix: plan}); err == nil {
		t.Fatal("duplicate group")
	}
	plan.Groups[1].Name = "Next"
	plan.Groups[1].Members = []string{"missing"}
	if _, err := e.do(Request{Action: "previewMix", Mix: plan}); err == nil {
		t.Fatal("missing node")
	}
	plan.Inputs[1] = plan.Inputs[0]
	if _, err := e.do(Request{Action: "previewMix", Mix: plan}); err == nil {
		t.Fatal("duplicate source")
	}
}

func TestBeta13IndependentWatches(t *testing.T) {
	e, run, plan := mixSetup(t)
	res, err := e.do(Request{Action: "previewMix", Mix: plan})
	if err != nil {
		t.Fatal(err)
	}
	s := run(Request{Action: "applyMix", Token: res.(versionPreview).Token, Enabled: true})
	id := s.Profiles[2].ID
	run(Request{Action: "activate", ID: id})
	var running, overlap atomic.Int32
	gate := make(chan struct{})
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		if running.Add(1) > 2 {
			overlap.Add(1)
		}
		defer running.Add(-1)
		select {
		case <-gate:
		case <-ctx.Done():
			return 0, ctx.Err()
		}
		if strings.Contains(n.Name(), "Tokyo") {
			return 30, nil
		}
		return 240, nil
	}
	run(Request{Action: "start"})
	watch := Request{Action: "monitor", Enabled: true, ID: id, Group: "Work", Strategy: "stable", Minutes: 5, ProbeLimit: 2}
	run(watch)
	watch.Group = "Video"
	watch.Strategy = "fastest"
	s = run(watch)
	if len(s.Monitors) != 2 || !s.Monitors[1].Queued || s.Batch.Total != 2 {
		t.Fatal(s.Monitors, s.Batch)
	}
	close(gate)
	s = waitRound(t, run)
	if s.Batch.Group != "Video" || s.Monitors[0].Probed != 2 || s.Monitors[1].Probed != 2 || overlap.Load() != 0 {
		t.Fatal(s.Monitors, s.Batch)
	}
	body, _ := json.Marshal(s.Monitors)
	if !strings.Contains(string(body), "Work") {
		t.Fatal(string(body))
	}
	s = run(Request{Action: "select", Group: "Work", Value: "Tokyo 02"})
	if len(s.Monitors) != 1 || s.Monitor.Group != "Video" || s.Monitors[0].Probed != 2 {
		t.Fatal("unrelated policy removed", s.Monitors)
	}
	run(Request{Action: "stop"})
	run(Request{Action: "start"})
	if s = waitRound(t, run); s.Batch.Group != "Video" {
		t.Fatal("resume")
	}
	s = run(Request{Action: "monitor", ID: id, Group: "Video"})
	if len(s.Monitors) != 0 || s.Batch != nil {
		t.Fatal("not stopped")
	}
}

func TestBeta13Impact(t *testing.T) {
	p := example()
	p.YAML = smartFixture
	p.Policy.Extra = []customRule{{Text: "DOMAIN,private.test,Private"}}
	p.Selected = map[string]string{"Private": "HK 01"}
	p.Monitor = &monitor{Group: "Private", Minutes: 5}
	p.Favorites = []string{"HK 01"}
	q := p
	q.YAML = strings.ReplaceAll(strings.ReplaceAll(p.YAML, "Private", "Renamed"), "HK 01", "NY 01") + "\ndns: {enable: true, nameserver: [1.1.1.1]}\n"
	d := calculateImpact(p, q, false)
	if d == nil || d.Removed.Count != 1 || d.Orphans != 1 || d.Choices != 1 || d.Watches != 1 || d.Stars != 1 || !d.DNS {
		t.Fatal(d)
	}
	data, _ := json.Marshal(d)
	if strings.Contains(string(data), "private.test") || strings.Contains(string(data), "1.1.1.1") {
		t.Fatal("leaked rule or DNS data")
	}
}
