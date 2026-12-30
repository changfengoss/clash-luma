package device

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxBrokerIdentity(t *testing.T) {
	for _, s := range []string{"", "0", "00", "01000", "../1", "1.service", "-1", "4294967295", "1\n"} {
		if _, err := ownerID(s); err == nil {
			t.Fatal("bad uid", s)
		}
	}
	if uid, err := ownerID("1000"); err != nil || unitName(uid) != "luma-tun@1000.socket" || socketPath(uid) != "/run/luma-tun-1000.sock" {
		t.Fatal(uid, err)
	}
	path := filepath.Join(t.TempDir(), "test.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	uid := uint32(os.Getuid())
	if !peerIs(peer, uid) || peerIs(peer, uid+1) {
		t.Fatal("wrong unix peer")
	}
}
func TestLinuxBrokerPumpRelease(t *testing.T) {
	app, service := net.Pipe()
	device, host := net.Pipe()
	defer host.Close()
	done := make(chan error, 1)
	go func() { done <- pump(service, device); service.Close() }()
	if _, err := app.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("TUN retained on EOF")
	}
	if _, err := host.Read(make([]byte, 1)); err == nil {
		t.Fatal("device retained")
	}
}
