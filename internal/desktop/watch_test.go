package desktop

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type observer struct {
	session                uint64
	probes, changes, wakes int
}

func (o *observer) DesktopSession() uint64 { return o.session }
func (o *observer) ObserveDesktopNetwork(session uint64, changed, wake bool) {
	if session == 0 || session != o.session {
		panic("stale session")
	}
	o.probes++
	if changed {
		o.changes++
	}
	if wake {
		o.wakes++
	}
}

func TestAddressSnapshot(t *testing.T) {
	ip := func(s string) net.Addr {
		v, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = v
		return n
	}
	a, b := ip("192.0.2.11/24"), ip("2001:db8::7/64")
	if addresses([]net.Addr{ip("10.63.0.1/30"), ip("fd63:1::1/126")}) != "" {
		t.Fatal("TUN counted as a physical uplink")
	}
	initial := addresses([]net.Addr{a, b})
	if initial == "" || initial != addresses([]net.Addr{ip("::1/128"), b, a, a, ip("127.0.0.1/8"), ip("fe80::5/64")}) {
		t.Fatal("ordering, loopback or link-local affected snapshot")
	}
	if initial == addresses([]net.Addr{ip("192.0.2.12/24"), b}) {
		t.Fatal("address renewal missed")
	}
}

func TestSessionSnapshots(t *testing.T) {
	var w watch
	var o observer
	addr := "a"
	var err error
	read := func() (networkSnapshot, error) { return networkSnapshot{key: addr}, err }
	w.inspect(&o, func() (networkSnapshot, error) { t.Fatal("polled after stop"); return networkSnapshot{}, nil }, 0)
	o.session = 1
	w.inspect(&o, read, 0)
	addr = "b"
	err = errors.New("temporary read failure")
	w.inspect(&o, read, 0)
	if o.changes != 0 {
		t.Fatal("error treated as offline")
	}
	err = nil
	w.inspect(&o, read, 0)
	w.inspect(&o, read, 0)
	if o.changes != 1 {
		t.Fatalf("missed or repeated change %+v", o)
	}
	addr = ""
	w.inspect(&o, read, 0)
	addr = "b"
	w.inspect(&o, read, 0)
	if o.changes != 3 {
		t.Fatal("missed offline or return")
	}
	o.session = 2
	addr = "c"
	w.inspect(&o, read, 1)
	if o.changes != 3 || o.wakes != 0 {
		t.Fatal("previous session crossed restart")
	}
}

// The worker and the test driver read and update the fixture concurrently.
type synchronizedObserver struct {
	mu    sync.Mutex
	state observer
}

func (o *synchronizedObserver) snapshot() observer {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.state
}
func (o *synchronizedObserver) DesktopSession() uint64 { return o.snapshot().session }
func (o *synchronizedObserver) restart(session uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.state.session = session
}
func (o *synchronizedObserver) ObserveDesktopNetwork(session uint64, changed, wake bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.state.ObserveDesktopNetwork(session, changed, wake)
}

func TestWakeBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		o := &synchronizedObserver{state: observer{session: 1}}
		wake := make(chan struct{})
		go runMonitor(ctx, o, wake, func() (networkSnapshot, error) { return networkSnapshot{key: "a"}, nil })
		synctest.Wait()
		time.Sleep(4 * time.Second)
		for range 10 {
			wake <- struct{}{}
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if o.snapshot().probes != 1 {
			t.Fatal("regular tick during pending refresh")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if o.snapshot().wakes != 1 || o.snapshot().probes != 2 {
			t.Fatalf("missed wake coalescing %+v", o.snapshot())
		}
		wake <- struct{}{}
		synctest.Wait()
		o.restart(2)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if o.snapshot().wakes != 1 {
			t.Fatal("late wake touched new session")
		}
		wake <- struct{}{}
		synctest.Wait()
		o.restart(0)
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if o.snapshot().wakes != 1 {
			t.Fatal("late wake after stop")
		}
		o.restart(3)
		wake <- struct{}{}
		synctest.Wait()
		cancel()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if o.snapshot().wakes != 1 {
			t.Fatal("wake after shutdown")
		}
	})
}
