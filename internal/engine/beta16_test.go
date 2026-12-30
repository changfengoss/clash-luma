package engine

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type canceledDialProbe struct {
	C.Proxy
	entered chan struct{}
	finish  chan struct{}
}

func (p *canceledDialProbe) DialContext(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
	close(p.entered)
	<-p.finish
	return nil, ctx.Err()
}

func TestCanceledNodeDialDuringReload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	node := &canceledDialProbe{entered: make(chan struct{}), finish: make(chan struct{})}
	dial := nodeTransport(ctx, node).DialContext
	done := make(chan error, 1)
	go func() {
		_, err := dial(context.Background(), "tcp", "localhost:443")
		done <- err
	}()
	<-node.entered
	cancel()
	if nodeResolverMu.TryLock() {
		nodeResolverMu.Unlock()
		t.Error("configuration change crossed a detached handshake")
	}
	close(node.finish)
	if !errors.Is(<-done, context.Canceled) {
		t.Fatal("cancellation lost")
	}
	if !nodeResolverMu.TryLock() {
		t.Fatal("handshake still blocks resolver")
	}
	nodeResolverMu.Unlock()
	// A detached dial starting after cancellation must not enter the node.
	if _, err := dial(context.Background(), "tcp", "localhost:443"); !errors.Is(err, context.Canceled) {
		t.Fatal("late dial was not canceled")
	}
}

func TestIncrementalSnapshot(t *testing.T) {
	e, run, _ := smartDesktop(t)
	first := run(Request{Action: "state"})
	if first.NodeVersion == "" || first.NodesUnchanged || len(first.Groups) == 0 {
		t.Fatal("empty first snapshot")
	}
	poll := Request{Action: "state", NodeVersion: first.NodeVersion}
	next := run(poll)
	if !next.NodesUnchanged || next.NodeVersion != first.NodeVersion {
		t.Fatal("no reuse")
	}
	for _, g := range next.Groups {
		if len(g.Nodes) != 0 {
			t.Fatal("duplicate nodes")
		}
	}
	run(Request{Action: "select", Group: "Private", Value: "Tokyo 02"})
	found := false
	for _, g := range run(poll).Groups {
		if g.Name == "Private" && g.Current == "Tokyo 02" {
			found = true
		}
	}
	if !found {
		t.Fatal("lost current selection")
	}
	if full := run(Request{Action: "state", NodeVersion: "stale"}); full.NodesUnchanged || len(full.Groups[0].Nodes) == 0 {
		t.Fatal("no fallback")
	}
	if err := e.Stop(); err != nil {
		t.Fatal(err)
	}
	if state := run(poll); state.NodesUnchanged || len(state.Groups) != 0 || state.NodeVersion != "" {
		t.Fatal("stale nodes on stop")
	}
}

func TestNodeFingerprint(t *testing.T) {
	e, run, _ := smartDesktop(t)
	before := run(Request{Action: "state"})
	p := e.profiles.active()
	p.ID = "different"
	e.mu.Lock()
	other := e.snapshot(p, before.NodeVersion)
	e.mu.Unlock()
	if other.NodesUnchanged || other.NodeVersion == before.NodeVersion {
		t.Fatal("cross-profile reuse")
	}
	b, _ := json.Marshal(run(Request{Action: "state", NodeVersion: before.NodeVersion}))
	var got State
	if json.Unmarshal(b, &got) != nil || !got.NodesUnchanged {
		t.Fatal("delta not serializable")
	}
}
