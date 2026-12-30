//go:build windows || darwin

package device

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/metacubex/mihomo/log"
	tun "github.com/metacubex/sing-tun"
	"io"
	"net"
	"net/netip"
	"os"
	"time"
)

func Open() (io.ReadWriteCloser, error) {
	installed, err := registered()
	if err != nil {
		return nil, errService
	}
	if installed {
		return OpenResident()
	}
	return open(false, func() (net.Conn, error) { return launch("") })
}
func launch(op string) (net.Conn, error) {
	var rnd [16]byte
	rand.Read(rnd[:])
	id := hex.EncodeToString(rnd[:])
	l, clean, err := listen(id)
	if err != nil {
		return nil, failed
	}
	defer clean()
	defer l.Close()
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	failedLaunch := make(chan struct{})
	go func() {
		if elevate(exe, op+id) != nil {
			close(failedLaunch)
		}
	}()
	result := make(chan net.Conn)
	quit := make(chan struct{})
	defer close(quit)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		select {
		case result <- conn:
		case <-quit:
			conn.Close()
		}
	}()
	select {
	case <-failedLaunch:
		return nil, permission
	case <-time.After(90 * time.Second):
		return nil, errors.New("等待 TUN 授权超时")
	case conn := <-result:
		conn.SetDeadline(time.Now().Add(40 * time.Second))
		var response [1]byte
		if !trusted(conn) {
			conn.Close()
			return nil, permission
		}
		if _, err := io.ReadFull(conn, response[:]); err != nil || response[0] != 1 {
			conn.Close()
			if op != "" {
				return nil, errors.New("TUN 服务操作失败，请检查系统权限和服务状态")
			}
			return nil, failed
		}
		conn.SetDeadline(time.Time{})
		return conn, nil
	}
}

func helperConnection(id string) (net.Conn, error) {
	if len(id) != 32 {
		return nil, permission
	}
	if _, err := hex.DecodeString(id); err != nil {
		return nil, permission
	}
	return connect(id)
}

// Each connection owns exactly one interface. Always close it on EOF, even
// when the privileged process itself remains resident.
func serveTun(conn net.Conn) error {
	name := tun.CalculateInterfaceName("Luma")
	d, err := tun.New(tun.Options{
		Name: name, MTU: mtu, AutoRoute: true, DNSMode: tun.DNSModeNative, Logger: log.SingLogger,
		Inet4Address: []netip.Prefix{netip.MustParsePrefix("10.63.0.1/30")},
		Inet6Address: []netip.Prefix{netip.MustParsePrefix("fd63:1::1/126")},
		// Split default routes leave the original /0 visible to the interface monitor.
		Inet4RouteAddress: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")},
		Inet6RouteAddress: []netip.Prefix{netip.MustParsePrefix("::/1"), netip.MustParsePrefix("8000::/1")},
	})
	if err != nil {
		conn.Write([]byte{0})
		return err
	}
	return pump(conn, d)
}
