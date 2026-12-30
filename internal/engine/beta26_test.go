package engine

import (
	"errors"
	"net"
	"strings"
	"testing"
)

const defaultRouteFixture = `proxies:
  - {name: North, type: trojan, server: 127.0.0.1, port: 443, password: test}
  - {name: South, type: trojan, server: 127.0.0.1, port: 444, password: test}
proxy-groups:
  - {name: A-Special, type: select, proxies: [North, South]}
  - {name: Z-Default, type: select, proxies: [South, North, DIRECT]}
  - {name: Main, type: select, proxies: [Z-Default]}
rules:
  - DST-PORT,28382,A-Special
`

func TestDefaultExit(t *testing.T) {
	for _, tc := range []struct{ name, rules, root string }{
		{"nested", "  - MATCH,Main\n  - MATCH,A-Special", "Main"},
		{"single target", "  - MATCH,South", "South"},
		{"missing", "", ""},
		{"direct", "  - MATCH,DIRECT", "DIRECT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := New(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Stop()
			run := func(r Request) State {
				t.Helper()
				out, err := e.do(r)
				if err != nil {
					t.Fatal(r.Action, err)
				}
				return out.(State)
			}
			port := listenTestTCPWithUDPPort(t)
			p := example()
			p.Port = port.Addr().(*net.TCPAddr).Port
			port.Close()
			p.YAML = defaultRouteFixture + tc.rules
			run(Request{Action: "save", Profile: p})
			global := Request{Action: "mode", Value: "global"}
			ambiguous := tc.root == "" || tc.root == "DIRECT"
			if ambiguous {
				if _, err := e.do(global); !errors.Is(err, errGlobalExit) {
					t.Fatal("offline", err)
				}
			}
			s := run(Request{Action: "start"})
			if s.Mode != "rule" || s.VPNRoute != tc.root {
				t.Fatal(s.Mode, s.VPNRoute)
			}
			if ambiguous {
				if _, err := e.do(global); !errors.Is(err, errGlobalExit) {
					t.Fatal(err)
				}
				if run(Request{Action: "state"}).Mode != "rule" {
					t.Fatal("mode changed without an exit")
				}
			} else {
				s = run(global)
				if s.VPNRoute != "GLOBAL" || s.Groups[0].Current != "South" {
					t.Fatal("wrong default", s.Groups)
				}
				if _, err := e.do(Request{Action: "select", Group: "GLOBAL", Value: "DIRECT"}); !errors.Is(err, errGlobalExit) {
					t.Fatal(err)
				}
				if run(Request{Action: "state"}).Groups[0].Current != "South" {
					t.Fatal("unsafe selection retained")
				}
			}
			if tc.root == "Main" {
				run(Request{Action: "mode", Value: "rule"})
				run(Request{Action: "select", Group: "Z-Default", Value: "North"})
				if run(global).Groups[0].Current != "North" {
					t.Fatal("inherited exit ignored changed rule selection")
				}
				run(Request{Action: "select", Group: "GLOBAL", Value: "Main"})
				if _, err := e.do(Request{Action: "select", Group: "Z-Default", Value: "DIRECT"}); !errors.Is(err, errGlobalExit) {
					t.Fatal("nested bypass", err)
				}
			}
			run(Request{Action: "select", Group: "GLOBAL", Value: "North"})
			run(global)
			run(Request{Action: "stop"})
			s = run(Request{Action: "start"})
			if s.Mode != "global" || s.Groups[0].Current != "North" {
				t.Fatal("explicit exit lost", s.Mode, s.Groups)
			}
		})
	}
}

func TestImportNames(t *testing.T) {
	name := strings.Repeat("界", 60)
	got := uniqueProfileName([]Profile{{Name: name}}, name)
	if len([]rune(got)) != 60 || !strings.HasSuffix(got, " (2)") {
		t.Fatal(got)
	}
	if got := uniqueProfileName([]Profile{{Name: "Home"}, {Name: "home (2)"}}, "home"); got != "home (3)" {
		t.Fatal(got)
	}
}
