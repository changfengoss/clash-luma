package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestFolderMigrationAndIsolation(t *testing.T) {
	e, _, run := withDesktop(t)
	s := run(Request{Action: "start"})
	current, live := s.Current, e.active
	if len(s.Folders) > 0 || s.Profiles[0].Folder != "" {
		t.Fatal("old catalog should be flat")
	}
	f := run(Request{Action: "folder", Strategy: "create", Value: " Home ", Names: []string{current}}).Folders[0]
	if f.Name != "Home" || e.profiles.active().Folder != f.ID {
		t.Fatal("create and move")
	}
	for _, name := range []string{"", " home ", "未分组", "a\nb", strings.Repeat("字", 41)} {
		if _, err := e.do(Request{Action: "folder", Strategy: "create", Value: name}); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	g := run(Request{Action: "folder", Strategy: "create", Value: "Other"}).Folders[1]
	if _, err := e.do(Request{Action: "folder", Strategy: "move", Folder: g.ID, Names: []string{current, "missing"}}); err == nil || e.profiles.active().Folder != f.ID {
		t.Fatal("partial move")
	}
	run(Request{Action: "folder", Strategy: "rename", Folder: f.ID, Value: "Office"})
	run(Request{Action: "folder", Strategy: "up", Folder: g.ID})
	run(Request{Action: "folder", Strategy: "pin", Folder: f.ID, Enabled: true})
	run(Request{Action: "folder", Strategy: "collapse", Folder: f.ID, Enabled: true})
	if e.active != live || e.profiles.Current != current {
		t.Fatal("metadata reloaded the core")
	}
	run(Request{Action: "stop"})
	if err := e.openCatalog(); err != nil {
		t.Fatal(err)
	}
	if got := e.profiles.Folders[1]; got.ID != f.ID || !got.Pinned || !got.Collapsed || got.Name != "Office" {
		t.Fatal("layout not persisted")
	}
	before := e.profiles.active()
	s = run(Request{Action: "folder", Strategy: "delete", Folder: f.ID})
	if len(s.Profiles) != 1 || s.Current != current || s.Profiles[0].Folder != "" || e.profiles.active().YAML != before.YAML || e.profiles.active().Revision != before.Revision {
		t.Fatal("deleted folder contents")
	}
	if _, err := e.do(Request{Action: "add", Folder: f.ID, Profile: example()}); !errors.Is(err, errFolder) {
		t.Fatal("stale import destination")
	}
}

func TestFolderImportAndBatch(t *testing.T) {
	e, _, run := withDesktop(t)
	id := e.profiles.Current
	f := run(Request{Action: "folder", Strategy: "create", Value: "Travel"}).Folders[0]
	one := standalone(t, e, "trojan://fixture@127.0.0.1:443#Tokyo")
	r := Request{Action: "createInbox", Folder: f.ID, Value: one.YAML}
	s := run(r)
	dst := s.Profiles[1]
	if dst.Folder != f.ID || !dst.Inbox || s.Current != id || dst.Remote {
		t.Fatal("inbox ownership")
	}
	if _, err := e.do(r); !errors.Is(err, errFolder) {
		t.Fatal("second default inbox")
	}
	two := standalone(t, e, "trojan://fixture@127.0.0.1:443#Alias\ntrojan://fixture@127.0.0.1:444#Seoul")
	r = Request{Action: "previewAppend", Folder: f.ID, ID: dst.ID, Value: two.YAML}
	v, err := e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	plan := v.(nodeAddition)
	if plan.Duplicates != 1 || plan.Added != 1 {
		t.Fatal(plan)
	}
	r.Action = "appendNodes"
	r.Revision = &plan.Revision
	run(Request{Action: "folder", Strategy: "collapse", Folder: f.ID, Enabled: true})
	if run(r).Folders[0].Collapsed {
		t.Fatal("append left folder collapsed")
	}
	if got := e.searchProfiles("SEOUL"); !slices.Equal(got, []string{dst.ID}) {
		t.Fatal("node search failed")
	}
	if len(e.searchProfiles("fixture")) != 0 {
		t.Fatal("matched secret")
	}
	s = run(Request{Action: "add", Folder: f.ID, Profile: Profile{Name: "Backup", Port: 7890, YAML: one.YAML}})
	e.probe = func(context.Context, C.Proxy) (uint16, error) { return 30, nil }
	s = run(Request{Action: "batch", Target: "folder", Folder: f.ID, ID: id})
	for until := time.Now().Add(3 * time.Second); s.Batch.Running && time.Now().Before(until); {
		time.Sleep(time.Millisecond)
		s = run(Request{Action: "state"})
	}
	if s.Batch.Running || s.Batch.Total != 2 || s.Batch.Folder != f.ID || s.Current != id || s.Running || len(s.Batch.Times) != 2 {
		t.Fatal("folder test changed active profile or failed to deduplicate")
	}
	run(Request{Action: "folder", Strategy: "pin", Folder: f.ID, Enabled: true})
	if e.batch == nil {
		t.Fatal("pin cleared results")
	}
	run(Request{Action: "folder", Strategy: "move", Names: []string{dst.ID}})
	if e.batch != nil {
		t.Fatal("stale folder test results")
	}
	if _, err := e.do(r); !errors.Is(err, errFolder) {
		t.Fatal("appended after moving out of folder")
	}
	if e.profiles.Entries[1].Inbox {
		t.Fatal("dangling inbox")
	}
}

func TestFolderBackupAndDAV(t *testing.T) {
	e, _, run := withDesktop(t)
	id := e.profiles.Current
	f := run(Request{Action: "folder", Strategy: "create", Value: "Home", Names: []string{id}}).Folders[0]
	run(Request{Action: "folder", Strategy: "pin", Folder: f.ID, Enabled: true})
	run(Request{Action: "folder", Strategy: "create", Value: "Empty"})
	data := e.profiles.portable()
	encoded, err := encodeBackup(data, "fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeBackup(encoded, "fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	run(Request{Action: "folder", Strategy: "delete", Folder: f.ID})
	if _, err = e.restoreData(Request{Action: "restore", Enabled: true}, decoded); err != nil {
		t.Fatal(err)
	}
	p := e.profiles.active()
	if p.ID == id || p.Folder == f.ID || folderName(e.profiles.Folders, p.Folder) != "Home" || len(e.profiles.Folders) != 2 || !e.profiles.Folders[1].Pinned {
		t.Fatal("restore failed to remap folder")
	}
	run(Request{Action: "delete", ID: id})
	rows, _ := davRows(e.profiles, portable{}, "fixture")
	push, err := e.planDAV(portable{}, rows, []string{"push"}, "fixture")
	if err != nil || !validPortable(push.cloud) {
		t.Fatal("push", err)
	}
	if err = e.commit(push.c); err != nil {
		t.Fatal(err)
	}
	rows, _ = davRows(e.profiles, push.cloud, "fixture")
	if rows[0].Status != "same" || rows[0].RemoteFolder != "Home" {
		t.Fatal(rows)
	}
	push.cloud.Folders[0].Name = "New"
	rows, _ = davRows(e.profiles, push.cloud, "fixture")
	if rows[0].Status != "remoteChanged" {
		t.Fatal(rows)
	}
	pull, err := e.planDAV(push.cloud, rows, []string{"pull"}, "fixture")
	if err != nil || folderName(pull.c.Folders, pull.c.active().Folder) != "New" || !validFolders(pull.c.Folders, pull.c.Entries) {
		t.Fatal("pull", err)
	}
	if folderName(e.profiles.Folders, p.Folder) != "Home" {
		t.Fatal("preview mutated local folders")
	}
}

func TestFolderMixDedup(t *testing.T) {
	e, run, plan := mixSetup(t)
	a, b := e.profiles.Entries[0], e.profiles.Entries[1]
	b.YAML = a.YAML
	run(Request{Action: "save", ID: b.ID, Profile: b})
	plan.Inputs[1].Revision = e.profiles.Entries[1].Revision
	plan.Dedup = true
	plan.Groups = plan.Groups[:1]
	plan.Groups[0].Sources = append(plan.Groups[0].Sources, b.ID)
	f := run(Request{Action: "folder", Strategy: "create", Value: "Home", Names: []string{a.ID, b.ID}}).Folders[0]
	v, err := e.do(Request{Action: "previewMix", Mix: plan})
	if err != nil {
		t.Fatal(err)
	}
	s := run(Request{Action: "applyMix", Token: v.(versionPreview).Token, Enabled: true, Folder: f.ID})
	if s.Profiles[2].Folder != f.ID || strings.Contains(e.profiles.Entries[2].YAML, "S2 ·") {
		t.Fatal("duplicate endpoints retained")
	}
}

func TestFolderDraft(t *testing.T) {
	e := beta20Engine(t)
	v, err := e.do(Request{Action: "folder", Strategy: "create", Value: "Inbox"})
	if err != nil {
		t.Fatal(err)
	}
	id := v.(State).Folders[0].ID
	p := protectedFixture()
	p.Folder = id
	if _, err = e.do(Request{Action: "draftWrite", Draft: &editorDraft{Profile: p}}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.do(Request{Action: "folder", Folder: id, Strategy: "rename", Value: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	v, err = e.do(Request{Action: "draftRead"})
	if err != nil || v.(editorDraft).Profile.Folder != id {
		t.Fatal("lost folder in draft", err)
	}
}

func TestFolderRefreshBoundary(t *testing.T) {
	e, _, run := withDesktop(t)
	current := e.profiles.Current
	f := run(Request{Action: "folder", Strategy: "create", Value: "Work"}).Folders[0]
	g := run(Request{Action: "folder", Strategy: "create", Value: "Backup"}).Folders[1]
	data := sample + "\n# original"
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: data}, nil }
	p := Profile{Name: "Fixture", Port: 7890, URL: "https://example.invalid/subscription"}
	id := run(Request{Action: "add", Folder: f.ID, Profile: p}).Profiles[1].ID
	data = sample + "\n# updated"
	s := run(Request{Action: "refresh", ID: id, Folder: f.ID})
	if s.Current != current || s.Profiles[1].Folder != f.ID || s.RefreshChanged == nil || !*s.RefreshChanged {
		t.Fatal("failed to refresh in place")
	}
	before := e.profiles.Entries[1]
	e.download = func(context.Context, string) (subscription, error) {
		run(Request{Action: "folder", Strategy: "move", Names: []string{id}, Folder: g.ID})
		return subscription{YAML: sample + "\n# stale"}, nil
	}
	if _, err := e.do(Request{Action: "refresh", ID: id, Folder: f.ID}); err == nil {
		t.Fatal("stale response committed")
	}
	if _, err := e.do(Request{Action: "refresh", ID: id, Folder: f.ID}); !errors.Is(err, errFolder) {
		t.Fatal("refresh accessed former member", err)
	}
	e.download = func(context.Context, string) (subscription, error) { return subscription{}, context.DeadlineExceeded }
	if _, err := e.do(Request{Action: "refresh", ID: id, Folder: g.ID}); err == nil {
		t.Fatal("expected failure")
	}
	now := e.profiles.Entries[1]
	if now.Folder != g.ID || now.Revision != before.Revision || now.YAML != before.YAML || e.profiles.Current != current {
		t.Fatal("unexpected changes after failed refresh")
	}
}
