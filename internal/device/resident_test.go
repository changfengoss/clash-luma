package device

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestResidentReconnect(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var opens, closes atomic.Int32
	b := broker{serve: func(c net.Conn) error {
		opens.Add(1)
		defer closes.Add(1)
		if _, err := c.Write([]byte{ready}); err != nil {
			return err
		}
		_, err := io.Copy(io.Discard, c)
		return err
	}}
	var allow atomic.Bool
	done := make(chan error, 1)
	go func() { done <- b.run(ctx, l, func(net.Conn) bool { return allow.Load() }) }()
	dial := func() net.Conn {
		c, err := net.DialTimeout("tcp4", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	denied := dial()
	if _, err := requestService(denied, attachTun); err == nil {
		t.Fatal("unauthorized client")
	}
	allow.Store(true)
	for _, msg := range []string{"LT\x01X", "LT\x02T", "ZZ\x01T"} {
		c := dial()
		c.SetDeadline(time.Now().Add(time.Second))
		c.Write([]byte(msg))
		var b [1]byte
		if n, _ := c.Read(b[:]); n != 0 {
			t.Fatal("illegal operation accepted")
		}
		c.Close()
	}
	req := func(op byte, wantBusy bool) net.Conn {
		t.Helper()
		c := dial()
		busy, err := requestService(c, op)
		if err != nil || busy != wantBusy {
			t.Fatalf("op=%q busy=%v err=%v", op, busy, err)
		}
		return c
	}
	req(probeService, false).Close()
	if opens.Load() != 0 {
		t.Fatal("probe allocated a device")
	}
	first := req(attachTun, false)
	req(probeService, true).Close()
	req(attachTun, true).Close()
	first.Close()
	deadline := time.Now().Add(2 * time.Second)
	for b.active.Load() {
		if time.Now().After(deadline) {
			t.Fatal("orphaned lease")
		}
		time.Sleep(time.Millisecond)
	}
	req(attachTun, false)
	idle := dial()
	defer idle.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("service hung on shutdown")
	}
	if opens.Load() != 2 || closes.Load() != 2 {
		t.Fatal("unexpected device lifetime", opens.Load(), closes.Load())
	}
}

// Hold a status response mid-write and attach from another connection.
// A status query used to briefly claim the exclusive network interface.
type pausedReply struct {
	net.Conn
	writing chan struct{}
	resume  chan struct{}
}

func (p pausedReply) Write(b []byte) (int, error) {
	close(p.writing)
	<-p.resume
	return p.Conn.Write(b)
}
func TestStatusDoesNotOccupyTunnel(t *testing.T) {
	b := broker{serve: func(c net.Conn) error { _, err := c.Write([]byte{ready}); return err }}
	client, server := net.Pipe()
	defer client.Close()
	held := pausedReply{server, make(chan struct{}), make(chan struct{})}
	defer close(held.resume)
	go b.handle(held)
	if _, err := client.Write([]byte{'L', 'T', 1, probeService}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.writing:
	case <-time.After(time.Second):
		t.Fatal("no status reply")
	}
	other, stream := net.Pipe()
	defer other.Close()
	go b.handle(stream)
	busy, err := requestService(other, attachTun)
	if err != nil || busy {
		t.Fatal("blocked by status request", busy, err)
	}
}
