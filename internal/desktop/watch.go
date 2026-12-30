package desktop

import (
	"context"
	"net"
	"runtime"
	"slices"
	"strings"
	"time"
)

type networkObserver interface {
	DesktopSession() uint64
	ObserveDesktopNetwork(session uint64, changed, wake bool)
}

// Only the last valid local address set is kept in memory. No probes, SSIDs,
// interface names or addresses go to the application log or the UI.
func addresses(addrs []net.Addr) string {
	var keys []string
	for _, addr := range addrs {
		if a, ok := addr.(*net.IPNet); ok && a.IP.IsGlobalUnicast() {
			// Luma's own TUN stays up when the physical uplink disappears.
			if a.IP.String() == "10.63.0.1" || a.IP.String() == "fd63:1::1" {
				continue
			}
			keys = append(keys, a.String())
		}
	}
	slices.Sort(keys)
	return strings.Join(slices.Compact(keys), ",")
}

type watch struct {
	session  uint64
	previous string
	valid    bool
}

func (w *watch) inspect(e networkObserver, read func() (networkSnapshot, error), wakeSession uint64) {
	current := e.DesktopSession()
	if w.session != current {
		*w = watch{session: current}
	}
	if current == 0 {
		return
	}
	next, err := read()
	changed := err == nil && w.valid && w.previous != next.key
	if err == nil {
		w.previous, w.valid = next.key, true
	}
	if observer, ok := e.(interface{ DesktopOffline(uint64) }); ok {
		if err != nil {
			return
		}
		if next.key == "" {
			observer.DesktopOffline(current)
			return
		}
	}
	e.ObserveDesktopNetwork(current, changed, current == wakeSession)
	if reporter, ok := e.(interface{ SetTransport(uint64, string) }); ok && err == nil && next.key != "" {
		reporter.SetTransport(current, next.kind)
	}
}

// The Linux browser client has no native window to own a network watcher.
func WatchLocal(ctx context.Context, e networkObserver) func() {
	_, stop := monitorNetwork(ctx, e)
	return stop
}

// Keep the worker independent of WebView visibility. Do not block the native
// message loop on network or engine operations. Multiple resume notifications
// (e.g. Windows automatic + interactive) share one settling interval.
func monitorNetwork(parent context.Context, e networkObserver) (func(), func()) {
	ctx, cancel := context.WithCancel(parent)
	wake := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runMonitor(ctx, e, wake, localNetwork)
	}()
	return func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}, func() { cancel(); <-done }
}

func runMonitor(ctx context.Context, e networkObserver, wake <-chan struct{}, read func() (networkSnapshot, error)) {
	var state watch
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var pending <-chan time.Time
	var session uint64
	last := time.Now().Unix()
	state.inspect(e, read, 0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
			if pending == nil {
				session = e.DesktopSession()
				if session != 0 {
					if observer, ok := e.(interface{ DesktopOffline(uint64) }); ok {
						observer.DesktopOffline(session)
					}
					pending = time.After(1500 * time.Millisecond)
				}
			}
		case <-pending:
			pending = nil
			if ctx.Err() == nil {
				state.inspect(e, read, session)
			}
		case <-tick.C:
			now := time.Now().Unix()
			resumed := runtime.GOOS == "linux" && now-last > 15
			last = now
			if pending == nil && ctx.Err() == nil {
				var resumedSession uint64
				if resumed {
					resumedSession = state.session
				}
				state.inspect(e, read, resumedSession)
			}
		}
	}
}
