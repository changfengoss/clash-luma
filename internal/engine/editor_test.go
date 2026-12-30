package engine

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestEditorIssues(t *testing.T) {
	e, err := NewProtected(t.TempDir(), true, make([]byte, 32), true)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	original := e.profiles.Current
	p := protectedFixture()
	row := strings.Split(p.YAML, "\n")[1]
	badLinks := "\n# comment\nsocks5://127.0.0.1:8080#Local\n\ncustom://fixture-only"
	for _, tc := range []struct {
		action, value, code string
		item, line          int
		field               string
		decoded             bool
	}{
		{"previewImport", "proxies:\n\t- name: fixture-only", "tab", 0, 2, "", false},
		{"add", "rules: [fixture-only", "bracket", 0, 1, "", false},
		{"previewImport", "proxies: fixture-only", "shape", 0, 1, "", false},
		{"previewImport", "<!DOCTYPE html><body>fixture-only</body>", "html", 0, 0, "", false},
		{"previewImport", base64.StdEncoding.EncodeToString([]byte("rules: [fixture-only")), "bracket", 0, 1, "", true},
		{"previewImport", "fixture-only", "encoding", 0, 0, "", false},
		{"previewImport", strings.Replace(p.YAML, row, row+"\n"+row, 1), "duplicate", 2, 3, "name", false},
		{"previewImport", strings.Replace(p.YAML, "name: Test, ", "", 1), "missing", 1, 2, "name", false},
		{"previewImport", strings.Replace(p.YAML, "server: 127.0.0.1, ", "", 1), "missing", 1, 2, "server", false},
		{"previewImport", strings.Replace(p.YAML, "port: 1234, ", "", 1), "missing", 1, 2, "port", false},
		{"previewImport", strings.Replace(p.YAML, "password: fixture-only", "other: fixture-only", 1), "missing", 1, 2, "password", false},
		{"previewImport", strings.Replace(p.YAML, "MATCH,TestGroup", "MATCH,fixture-only", 1), "reference", 1, 5, "", false},
		{"add", strings.Replace(p.YAML, "1234", "65536", 1), "port", 1, 2, "port", false},
		{"previewImport", strings.Replace(p.YAML, "1234", "0", 1), "port", 1, 2, "port", false},
		{"previewImport", strings.Replace(p.YAML, "1234", "fixture-only", 1), "port", 1, 2, "port", false},
		{"add", strings.Replace(p.YAML, "Test, DIRECT", "fixture-only, DIRECT", 1), "group", 1, 4, "", false},
		{"previewImport", strings.Replace(p.YAML, "MATCH,TestGroup", "MATCH,DIRECT", 1), "route", 1, 5, "", false},
		{"previewImport", strings.Replace(p.YAML, "password:", "skip-cert-verify: invalid, password:", 1), "certificate", 1, 2, "skip-cert-verify", false},
		{"parseImport", badLinks, "scheme", 2, 5, "", false},
		{"parseImport", base64.StdEncoding.EncodeToString([]byte(badLinks)), "scheme", 2, 4, "", true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			req := Request{Action: tc.action, Value: tc.value}
			if tc.action == "add" {
				req.Profile = p
				req.Profile.YAML = tc.value
				req.Value = ""
			}
			b, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			reply := e.Call(string(b))
			if strings.Contains(reply, "fixture-only") || strings.Contains(reply, "://") {
				t.Fatal("response included confidential data")
			}
			var r struct {
				Error string
				Issue editorIssue
			}
			if err := json.Unmarshal([]byte(reply), &r); err != nil {
				t.Fatal(err)
			}
			d := r.Issue
			if r.Error == "" || d.Code != tc.code || d.Item != tc.item || d.Line != tc.line || d.Field != tc.field || d.Decoded != tc.decoded {
				t.Errorf("unexpected issue %s", reply)
			}
		})
	}
	if original != e.profiles.Current || len(e.profiles.Entries) != 1 || e.active != nil {
		t.Fatal("invalid draft modified the catalog or started a connection")
	}
}
