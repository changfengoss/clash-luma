package device

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func TestFraming(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	deadline := time.Now().Add(2 * time.Second)
	a.SetDeadline(deadline)
	b.SetDeadline(deadline)
	src, dst := wrap(a), wrap(b)
	ipv4 := make([]byte, mtu)
	ipv4[0] = 0x45
	ipv4[2] = byte(mtu >> 8)
	ipv4[3] = mtu & 255
	ipv6 := make([]byte, 43)
	ipv6[0] = 0x60
	ipv6[5] = 3
	if _, err := src.Write(ipv4[:50]); err == nil {
		t.Fatal("truncated source accepted")
	}
	for _, data := range [][]byte{ipv4, ipv6} {
		sent := make(chan error, 1)
		go func() { _, err := src.Write(data); sent <- err }()
		packet, release, err := dst.ReadPacket()
		if err != nil || !bytes.Equal(data, packet) {
			t.Fatal(err)
		}
		release()
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
	}
	src.Close()
	if _, err := dst.Read(ipv4); err == nil {
		t.Fatal("EOF expected")
	}
	select {
	case <-dst.Done():
	default:
		t.Fatal("missing close signal")
	}
}
func TestInvalidFrameClosesSession(t *testing.T) {
	for _, data := range [][]byte{{0, 4, 1, 2, 3, 4}, {0, 20, 1}, {255, 255}, {0}} {
		a, b := net.Pipe()
		go func() { defer a.Close(); a.Write(data) }()
		s := wrap(b)
		if _, err := s.Read(make([]byte, mtu)); err == nil {
			t.Fatal("bad frame accepted")
		}
		select {
		case <-s.Done():
		default:
			t.Fatal("missing close signal")
		}
	}
}
