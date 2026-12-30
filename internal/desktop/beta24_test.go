package desktop

import (
	"errors"
	"net"
	"testing"

	"luma.local/client/internal/engine"
)

func TestBeta24NetworkIdentity(t *testing.T) {
	wifi := net.Interface{Index: 2, Name: "wifi", Flags: net.FlagUp}
	wired := net.Interface{Index: 5, Name: "wired", Flags: net.FlagUp}
	inactive := net.Interface{Index: 8}
	classify := func(i net.Interface) string { return i.Name }
	read := func(i net.Interface) ([]net.Addr, error) {
		if i.Index == 8 {
			t.Fatal("read down interface")
		}
		return []net.Addr{&net.IPNet{IP: net.IPv4(192, 0, 2, 11), Mask: net.CIDRMask(24, 32)}}, nil
	}
	get := func(ifs ...net.Interface) networkSnapshot {
		v, err := snapshotOf(ifs, read, classify)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	a, b := get(wifi, inactive), get(wired)
	if a.key == b.key || a.kind != "wifi" || b.kind != "wired" {
		t.Fatal("missed handover on same subnet")
	}
	if both := get(wired, wifi); both.kind != "" || both != get(wifi, wired) {
		t.Fatal("ambiguous or reordered adapters")
	}
	if _, err := snapshotOf([]net.Interface{wifi}, func(net.Interface) ([]net.Addr, error) { return nil, errors.New("temporary") }, classify); err == nil {
		t.Fatal("failed enumeration treated as offline")
	}
}

func TestBeta24Menu(t *testing.T) {
	for _, tc := range []struct {
		s      engine.Switches
		status string
		pick   bool
	}{
		{engine.Switches{}, "代理未启动", false},
		{engine.Switches{Running: true}, "仅本地代理运行中", true},
		{engine.Switches{Running: true, Offline: true}, "等待网络恢复", false},
		{engine.Switches{Running: true, System: true, ProxyWarning: true}, "请检查系统代理", true},
		{engine.Switches{Running: true, TunPending: true}, "正在恢复 TUN", false},
		{engine.Switches{Busy: true}, "正在处理…", false},
	} {
		if statusTitle(tc.s) != tc.status || canPick(tc.s) != tc.pick {
			t.Fatal(tc)
		}
	}
}
