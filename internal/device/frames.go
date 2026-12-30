// Package device passes bounded raw IP packets between an unprivileged mihomo
// instance and a short-lived, user-authorized virtual interface owner.
package device

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"sync"
)

const mtu = 1400

var errFrame = errors.New("invalid IP packet")

type framed struct {
	net.Conn
	once sync.Once
	done chan struct{}
	send sync.Mutex
}

func wrap(c net.Conn) *framed           { return &framed{Conn: c, done: make(chan struct{})} }
func (f *framed) Done() <-chan struct{} { return f.done }
func (f *framed) Close() error {
	f.once.Do(func() { _ = f.Conn.Close(); close(f.done) })
	return nil
}
func valid(p []byte) bool {
	if len(p) < 20 || len(p) > mtu {
		return false
	}
	switch p[0] >> 4 {
	case 4:
		return int(binary.BigEndian.Uint16(p[2:])) == len(p)
	case 6:
		return len(p) >= 40 && int(binary.BigEndian.Uint16(p[4:]))+40 == len(p)
	}
	return false
}
func (f *framed) Read(p []byte) (int, error) {
	var h [2]byte
	if _, err := io.ReadFull(f.Conn, h[:]); err != nil {
		f.Close()
		return 0, os.ErrClosed
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n > len(p) || n > mtu {
		f.Close()
		return 0, os.ErrClosed
	}
	if _, err := io.ReadFull(f.Conn, p[:n]); err != nil || !valid(p[:n]) {
		f.Close()
		return 0, os.ErrClosed
	}
	return n, nil
}
func (f *framed) Write(p []byte) (int, error) {
	if !valid(p) {
		return 0, errFrame
	}
	f.send.Lock()
	defer f.send.Unlock()
	var b [mtu + 2]byte
	binary.BigEndian.PutUint16(b[:], uint16(len(p)))
	copy(b[2:], p)
	if n, err := f.Conn.Write(b[:2+len(p)]); err != nil || n != 2+len(p) {
		f.Close()
		return 0, os.ErrClosed
	}
	return len(p), nil
}

// Both utun and Wintun may supply packets with unfinished checksums.
// Providing the packet interface lets mipstack use its native TUN RX path.
var packets = sync.Pool{New: func() any { return new([mtu]byte) }}

func (f *framed) ReadPacket() ([]byte, func(), error) {
	p := packets.Get().(*[mtu]byte)
	n, err := f.Read(p[:])
	if err != nil {
		packets.Put(p)
		return nil, nil, err
	}
	return p[:n], func() { packets.Put(p) }, nil
}
