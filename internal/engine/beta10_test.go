package engine

import (
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestBeta10Usage(t *testing.T) {
	e, _, run := withDesktop(t)
	id := e.profiles.Current
	run(Request{Action: "budget", ID: id, Day: 31, Limit: 8192})
	if _, err := e.do(Request{Action: "budget", ID: id, Day: 32}); err == nil {
		t.Fatal("accepted invalid date")
	}
	report, err := e.do(Request{Action: "usageReport", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	r := report.(map[string]any)
	if len(r["days"].([]trafficDay)) != 31 || r["budget"] != (usageBudget{31, 8192}) {
		t.Fatal("expected 31 local days and unchanged budget")
	}
	data, err := e.do(Request{Action: "exportUsage", ID: id, Day: 7})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(data.(map[string]string)["path"])
	if err != nil || strings.Count(string(b), "\r\n") != 8 || strings.Contains(string(b), id) || strings.Contains(string(b), e.profiles.active().Name) {
		t.Fatal("CSV shape or privacy")
	}
	if _, err = e.do(Request{Action: "exportUsage", ID: id, Day: 32}); err == nil {
		t.Fatal("bad reporting period")
	}
	if _, err = e.do(Request{Action: "appMeter", Enabled: true}); err == nil {
		t.Fatal("meter without provider")
	}
}
func TestBeta10Flow(t *testing.T) {
	ti := &statistic.TrackerInfo{Chain: C.Chain{"Japan", "Private"}, Metadata: &C.Metadata{Type: C.TUN, SrcIP: netip.MustParseAddr("192.0.2.10"), SrcPort: 5432, RawDstAddr: &net.TCPAddr{IP: net.ParseIP("192.0.2.11"), Port: 443}}}
	ti.UploadTotal.Store(100)
	ti.DownloadTotal.Store(77)
	b := newFlowBook(nil)
	done := b.join(ti)
	nodes, apps := b.snapshot()
	if len(apps) != 0 || len(nodes) != 1 || nodes[0].Name != "Japan" || nodes[0].Down != 77 {
		t.Fatalf("live: %v %v", nodes, apps)
	}
	ti.DownloadTotal.Add(23)
	done()
	done()
	nodes, _ = b.snapshot()
	if len(nodes) != 1 || nodes[0].Up != 100 || nodes[0].Down != 100 {
		t.Fatal("double counted", nodes)
	}
	gate := make(chan struct{})
	x := newFlowBook(func(proto int, src string, sp int, dst string, dp int) string {
		<-gate
		if proto != 6 || sp != 5432 || dp != 443 {
			return ""
		}
		return "Browser"
	})
	defer close(x.done)
	leave := x.join(ti)
	leave()
	close(gate)
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		_, rows := x.snapshot()
		if len(rows) == 1 && rows[0].Name == "Browser" && rows[0].Up == 100 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("owner lookup raced close")
}
func TestBeta10Organize(t *testing.T) {
	e, run, r := smartDesktop(t)
	r.Action = "nodeLabel"
	r.Value = "HK 01"
	r.Labels = nodeLabel{"Work", "VPN"}
	s := run(r)
	if s.Labels[r.Value].Alias != "Work" {
		t.Fatal(s.Labels)
	}
	r.Action = "bulkFavorite"
	r.Names = []string{"HK 01", "Tokyo 02"}
	s = run(r)
	if !slices.Equal(s.Favorites, r.Names) {
		t.Fatal("bulk favorite", s.Favorites)
	}
	r.Names = []string{"HK 01", "DIRECT"}
	if _, err := e.do(r); err == nil {
		t.Fatal("accepted ineligible node")
	}
	e.mu.Lock()
	for i := 0; i < 17; i++ {
		e.observeDelay("HK 01", i+1)
	}
	for i := 0; i < 3; i++ {
		e.observeDelay("HK 01", -1)
	}
	e.mu.Unlock()
	r.Action = "nodeInfo"
	v, err := e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	info := v.(map[string]any)
	if len(info["samples"].([]int)) != sampleWindow || info["metric"].(nodeMeasure).Failures != 3 {
		t.Fatal(info)
	}
	r.Action = "nodeSummary"
	v, err = e.do(r)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "127.0.0.1") || strings.Contains(string(b), "private-fixture") {
		t.Fatal("exposed server")
	}
	layout := layoutPrefs{Compact: true, Accent: "jade", Hidden: []string{"charts"}, Pin: true, Sort: "delay"}
	s = run(Request{Action: "layout", Layout: layout, Value: "dark"})
	if !s.Layout.Compact || s.Theme != "dark" || s.Layout.Sort != "delay" {
		t.Fatal("layout not persisted")
	}
	layout.Hidden = []string{"charts", "charts"}
	if _, err = e.do(Request{Action: "layout", Layout: layout}); err == nil {
		t.Fatal("duplicate key")
	}
	r.Action = "subsetBatch"
	r.Names = []string{"Tokyo 02"}
	s = run(r)
	if s.Batch.Total != 1 || s.Batch.Auto {
		t.Fatal("batch scope", s.Batch)
	}
	run(Request{Action: "cancelBatch"})
}
func TestBeta10PortableComparison(t *testing.T) {
	local := example()
	local.Policy.Fallback = []string{}
	local.Policy.Muted = []string{}
	local.Favorites = []string{}
	local.ID = "local"
	remote := example()
	remote.ID = "foreign"
	if !sameSettings(local, remote) {
		t.Fatal("empty settings changed in preview")
	}
	remote.Budget = usageBudget{Day: 15, Limit: 10}
	if sameSettings(local, remote) {
		t.Fatal("missed budget change")
	}
	remote.Budget = usageBudget{}
	remote.Selected = map[string]string{"A": "node"}
	if sameSettings(local, remote) {
		t.Fatal("missed selection change")
	}
}

func TestBeta10Restore(t *testing.T) {
	e, _, run := withDesktop(t)
	local := e.profiles.active()
	local.Labels = map[string]nodeLabel{"A": {Note: "keep"}}
	if err := e.save(local); err != nil {
		t.Fatal(err)
	}
	other := local
	other.Name = "Imported"
	other.Labels = map[string]nodeLabel{"A": {Note: "replace"}, "B": {Alias: "two"}}
	other.Favorites = []string{"B"}
	const pwd = "local-test-only"
	encoded, err := encodeBackup(portable{Current: other.ID, Entries: []Profile{other}}, pwd)
	if err != nil {
		t.Fatal(err)
	}
	preview := func(mode string) Request {
		req := Request{Action: "previewBackup", Password: pwd, Value: encoded}
		v, err := e.do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp := v.(map[string]any)
		if resp["rows"].([]conflict)[0].Matches != 1 {
			t.Fatal("missing identity")
		}
		req.Action = "restore"
		req.Enabled = true
		req.Token = resp["token"].(string)
		req.Strategy = mode
		return req
	}
	stale := preview("replace")
	run(Request{Action: "budget", ID: local.ID, Day: 3})
	if _, err = e.do(stale); err == nil {
		t.Fatal("stale preview allowed")
	}
	run(preview("skip"))
	if e.profiles.active().Name != local.Name || len(e.profiles.Entries) != 1 {
		t.Fatal("skip")
	}
	run(preview("merge"))
	merged := e.profiles.active()
	if merged.Labels["A"].Note != "keep" || merged.Labels["B"].Alias != "two" || !slices.Contains(merged.Favorites, "B") {
		t.Fatal("local precedence")
	}
	run(preview("replace"))
	if e.profiles.active().Name != "Imported" || e.profiles.Current != local.ID {
		t.Fatal("replace identity")
	}
	run(preview("append"))
	if e.profiles.Current == local.ID || len(e.profiles.Entries) != 2 {
		t.Fatal("append")
	}
	req := Request{Action: "previewBackup", Value: encoded, Password: pwd}
	v, err := e.do(req)
	if err != nil {
		t.Fatal(err)
	}
	req.Token = v.(map[string]any)["token"].(string)
	req.Enabled = true
	req.Action = "restore"
	req.Strategy = "replace"
	if _, err = e.do(req); err == nil {
		t.Fatal("ambiguous overwrite")
	}
}
func TestBeta10Rotation(t *testing.T) {
	e, _, run := withDesktop(t)
	const pwd = "local-secret-password"
	if !run(Request{Action: "autoArchive", Password: pwd, Enabled: true}).ArchiveActive {
		t.Fatal("not armed")
	}
	defer run(Request{Action: "autoArchive"})
	for range 3 {
		if err := e.rotateArchive(pwd); err != nil {
			t.Fatal(err)
		}
	}
	list := e.archives()
	if len(list) != 3 {
		t.Fatal(list)
	}
	if _, err := e.readArchive("../daily-1.luma"); err == nil {
		t.Fatal("bad slot")
	}
	raw, err := e.readArchive(list[0].Key)
	if err != nil || strings.Contains(raw, pwd) || !strings.HasPrefix(raw, backupHeader) {
		t.Fatal("archive must be encrypted")
	}
	if _, err = e.do(Request{Action: "previewBackup", Password: pwd, Archive: list[0].Key}); err != nil {
		t.Fatal(err)
	}
	s := e.autoArchive
	run(Request{Action: "autoArchive"})
	if e.autoArchive != nil || strings.Trim(string(s.password), "\x00") != "" {
		t.Fatal("password retained after disabling")
	}
}
