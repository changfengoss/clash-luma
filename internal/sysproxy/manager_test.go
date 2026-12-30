package sysproxy

import (
	"errors"
	"maps"
	"os"
	"strconv"
	"testing"
)

type fakeSettings struct {
	current              values
	deny, failAfterWrite bool
}

func (b *fakeSettings) target() (string, error)     { return "wireless", nil }
func (b *fakeSettings) read(string) (values, error) { return maps.Clone(b.current), nil }
func (b *fakeSettings) desired(_ values, port int) values {
	return values{"server": "127.0.0.1:" + strconv.Itoa(port), "flags": "3"}
}
func (b *fakeSettings) write(target string, expected, next values) error {
	if target != "wireless" || !maps.Equal(expected, b.current) {
		return errChanged
	}
	if b.deny {
		return errors.New("denied")
	}
	b.current = maps.Clone(next)
	if b.failAfterWrite {
		b.failAfterWrite = false
		return errors.New("apply failed")
	}
	return nil
}
func TestRecovery(t *testing.T) {
	for _, action := range []string{"normal", "restart", "external", "retry", "applyFailure", "denied"} {
		t.Run(action, func(t *testing.T) {
			dir := t.TempDir()
			before := values{"flags": "13", "server": "another", "bypass": "*.example.org", "PAC": "https://example.org/pac"}
			b := &fakeSettings{current: maps.Clone(before), deny: action == "denied", failAfterWrite: action == "applyFailure"}
			m, err := open(dir, b)
			if err != nil {
				t.Fatal(err)
			}
			err = m.SetProxy(7890)
			if action == "denied" || action == "applyFailure" {
				if err == nil {
					t.Fatal("expected failure")
				}
			} else {
				if err != nil || !m.ProxyEnabled() || !maps.Equal(b.current, b.desired(nil, 7890)) {
					t.Fatal(err, b.current)
				}
				switch action {
				case "restart":
					m, err = open(dir, b)
				case "external":
					before = values{"server": "new-proxy"}
					b.current = maps.Clone(before)
					err = m.SetProxy(0)
				case "retry":
					b.deny = true
					if !errors.Is(m.SetProxy(0), errRestore) || !m.ProxyEnabled() {
						t.Fatal("failed restore must retain snapshot")
					}
					if _, err := os.Stat(m.path); err != nil {
						t.Fatal(err)
					}
					b.deny = false
					err = m.SetProxy(0)
				default:
					err = m.SetProxy(0)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if !maps.Equal(b.current, before) || m.ProxyEnabled() {
				t.Fatal("unexpected final state", b.current)
			}
			if _, err := os.Stat(m.path); !os.IsNotExist(err) {
				t.Fatal("snapshot still exists")
			}
		})
	}
}

type movingSettings struct {
	fakeSettings
	primary  string
	readFail bool
	writes   int
}

func (m *movingSettings) target() (string, error) {
	if m.primary == "" {
		return "", errors.New("offline")
	}
	return m.primary, nil
}
func (m *movingSettings) read(target string) (values, error) {
	if m.readFail {
		return nil, errors.New("temporary failure")
	}
	return m.fakeSettings.read(target)
}
func (m *movingSettings) write(target string, expected, next values) error {
	m.writes++
	return m.fakeSettings.write(target, expected, next)
}

func TestReadOnlyProxyCheck(t *testing.T) {
	b := &movingSettings{primary: "wireless"}
	original := values{"flags": "13", "server": "old"}
	b.current = maps.Clone(original)
	m, err := open(t.TempDir(), b)
	if err != nil || m.CheckProxy() != "" {
		t.Fatal(err)
	}
	if err = m.SetProxy(7890); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		if got := m.CheckProxy(); got != want || b.writes != 1 || !m.ProxyEnabled() {
			t.Fatalf("got %q, expected %q, writes %d", got, want, b.writes)
		}
		if _, err := os.Stat(m.path); err != nil {
			t.Fatal(err)
		}
	}
	check("matched")
	b.primary = "ethernet"
	check("network")
	b.primary = ""
	check("unknown")
	b.primary = "wireless"
	b.readFail = true
	check("unknown")
	b.readFail = false
	b.current["server"] = "changed externally"
	check("changed")
	b.current["server"] = "127.0.0.1:7890"
	check("matched")
	b.primary = "ethernet"
	if err = m.SetProxy(0); err != nil || b.writes != 2 || !maps.Equal(original, b.current) || m.CheckProxy() != "" {
		t.Fatal("failed to restore original target", err)
	}
}
