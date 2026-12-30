package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inner"
)

func TestAllLatency(t *testing.T) {
	// ApplyConfig installs the process-wide dialer used by the GeoIP tests.
	previous := inner.GetTunnel()
	t.Cleanup(func() { inner.New(previous) })
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = `proxies:
 - {name: Slow, type: socks5, server: 127.0.0.1, port: 12345}
 - {name: Fast, type: socks5, server: 127.0.0.1, port: 12346}
 - {name: Offline, type: socks5, server: 127.0.0.1, port: 12347}
 - {name: Other, type: socks5, server: 127.0.0.1, port: 12348}
proxy-groups:
 - {name: First, type: select, proxies: [Slow, Fast, DIRECT, REJECT]}
 - {name: Second, type: select, proxies: [First, Fast, Offline]}
rules: ["MATCH,Second"]`
	run(Request{Action: "save", Profile: p})
	var count atomic.Int32
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		count.Add(1)
		switch n.Name() {
		case "Slow", "Other":
			return 170, nil
		case "Fast":
			return 43, nil
		case "Offline":
			return 0, context.DeadlineExceeded
		default:
			t.Errorf("unexpected target %s", n.Name())
			return 0, context.Canceled
		}
	}
	for _, target := range []string{"inline", "all"} {
		if target == "all" {
			run(Request{Action: "start"})
			run(Request{Action: "select", Group: "First", Value: "Slow"})
		}
		for _, bad := range []Request{
			{Action: "batch", Target: target, ID: "stale"},
			{Action: "batch", Target: target, ID: p.ID, Enabled: true},
			{Action: "batch", Target: map[string]string{"inline": "all", "all": "inline"}[target], ID: p.ID},
		} {
			if _, err := e.do(bad); !errors.Is(err, errChangedCatalog) {
				t.Fatal("invalid request", err)
			}
		}
		s := run(Request{Action: "batch", Target: target, ID: p.ID})
		end := time.Now().Add(3 * time.Second)
		for s.Batch != nil && s.Batch.Running && time.Now().Before(end) {
			time.Sleep(time.Millisecond)
			s = run(Request{Action: "state"})
		}
		b := s.Batch
		if b == nil || b.Running || !b.All || b.Auto || b.Total != 4 || count.Swap(0) != 4 || b.Fastest != "Fast" || b.Times["Offline"] != -1 || b.Times["Other"] != 170 {
			t.Fatalf("%s: %+v", target, b)
		}
		if target == "inline" {
			if s.Running || !slices.Equal(b.Inline, []string{"Slow", "Fast", "Offline", "Other"}) || s.MeasureSerial != 0 {
				t.Fatal("unexpected offline state", b)
			}
		} else if !s.Running || len(b.Inline) != 0 || e.profiles.active().Selected["First"] != "Slow" || s.MeasureSerial == 0 {
			t.Fatal("selection or delay history changed unexpectedly", b)
		}
	}
	run(Request{Action: "stop"})
}

func TestAllLatencyCancellation(t *testing.T) {
	e, _, run := withDesktop(t)
	p := e.profiles.active()
	p.YAML = "proxies:\n"
	for i := range 110 {
		p.YAML += fmt.Sprintf(" - {name: Node%d, type: socks5, server: 127.0.0.1, port: %d}\n", i, 12000+i)
	}
	p.YAML += "proxy-groups: [{name: Main, type: select, proxies: [Node1]}]\nrules: ['MATCH,Main']"
	run(Request{Action: "save", Profile: p})
	var live atomic.Int32
	started := make(chan struct{}, 110)
	e.probe = func(ctx context.Context, n C.Proxy) (uint16, error) {
		live.Add(1)
		defer live.Add(-1)
		started <- struct{}{}
		<-ctx.Done()
		return 0, ctx.Err()
	}
	request := Request{Action: "batch", Target: "inline", ID: p.ID}
	for i := range 2 {
		s := run(request)
		if s.Batch.Total != 110 {
			t.Fatal("unexpected limit", s.Batch.Total)
		}
		for range 4 {
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("probes did not start")
			}
		}
		if _, err := e.do(request); err == nil || live.Load() != 4 {
			t.Fatal("overlapping batches")
		}
		if i == 0 {
			s = run(Request{Action: "cancelBatch", Target: "all", ID: p.ID})
		} else {
			p.YAML = strings.ReplaceAll(p.YAML, "Node", "New")
			s = run(Request{Action: "save", Profile: p})
		}
		if s.Batch != nil || live.Load() != 0 {
			t.Fatal("leaked previous profile's job")
		}
	}
}
