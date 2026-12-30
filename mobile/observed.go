package mobile

import (
	"errors"
	"io"
	"net"
	"os"
	"sync/atomic"
	"syscall"
)

// observedTunnel reports a terminal I/O error once per descriptor. Do not
// close the descriptor here. The service owns handover and orderly shutdown.
type observedTunnel struct {
	io.ReadWriteCloser
	failed func()
	done   atomic.Bool
}

func (t *observedTunnel) Close() error {
	t.done.Store(true)
	return t.ReadWriteCloser.Close()
}

func (t *observedTunnel) fail() error {
	if t.done.CompareAndSwap(false, true) && t.failed != nil {
		t.failed()
	}
	// Tell the packet loops to exit instead of repeatedly reading a broken FD.
	return net.ErrClosed
}

func (t *observedTunnel) Read(b []byte) (int, error) {
	if t.done.Load() {
		return 0, net.ErrClosed
	}
	n, err := t.ReadWriteCloser.Read(b)
	// os.File handles EINTR and parks nonblocking descriptors on EAGAIN.
	if err != nil {
		return n, t.fail()
	}
	return n, nil
}
func (t *observedTunnel) Write(b []byte) (int, error) {
	if t.done.Load() {
		return 0, net.ErrClosed
	}
	n, err := t.ReadWriteCloser.Write(b)
	// A rejected packet (e.g. MTU or queue pressure) isn't a failed tunnel.
	if err != nil && (errors.Is(err, os.ErrClosed) || errors.Is(err, syscall.EBADF) || errors.Is(err, syscall.ENODEV) || errors.Is(err, syscall.EIO) || errors.Is(err, io.ErrClosedPipe)) {
		return n, t.fail()
	}
	return n, err
}
