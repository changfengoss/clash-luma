package desktop

import (
	"strings"
	"testing"
	"unicode"

	"luma.local/client/internal/engine"
)

func TestTrayLanguages(t *testing.T) {
	for _, state := range []engine.Switches{
		{}, {Busy: true}, {TunPending: true}, {Running: true}, {Running: true, Offline: true},
		{Running: true, Tun: true}, {Running: true, System: true}, {Running: true, System: true, Tun: true},
		{System: true, ProxyWarning: true},
	} {
		for _, title := range []func(engine.Switches) string{statusTitle, powerTitle, tunTitle} {
			state.English = false
			zh := title(state)
			state.English = true
			en := title(state)
			if zh == en || en == "" || strings.ContainsFunc(en, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				t.Errorf("tray label %q has no English translation: %q", zh, en)
			}
		}
	}
	if Text(true, "用户名称") != "用户名称" {
		t.Fatal("unrecognized text must remain unchanged")
	}
}
