package mobile

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type badLink struct{ werr error }

func (b badLink) Read([]byte) (int, error)  { return 0, io.EOF }
func (b badLink) Write([]byte) (int, error) { return 0, b.werr }
func (b badLink) Close() error              { return nil }

func TestFailedDescriptor(t *testing.T) {
	var count atomic.Int32
	f := func() { count.Add(1) }
	d := &observedTunnel{ReadWriteCloser: badLink{syscall.EMSGSIZE}, failed: f}
	if _, err := d.Write(nil); !errors.Is(err, syscall.EMSGSIZE) || count.Load() != 0 {
		t.Fatal("packet drop disconnected tunnel")
	}
	d.ReadWriteCloser = badLink{syscall.EIO}
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			var err error
			if i%2 == 0 {
				_, err = d.Read(nil)
			} else {
				_, err = d.Write(nil)
			}
			if !errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
}
func TestStopDoesNotReconnect(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	var count atomic.Int32
	d := &observedTunnel{ReadWriteCloser: a, failed: func() { count.Add(1) }}
	done := make(chan struct{})
	go func() { defer close(done); _, _ = d.Read(make([]byte, 1400)) }()
	_ = d.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reader stuck")
	}
	if count.Load() != 0 {
		t.Fatal("manual disconnect reported as an error")
	}
}
