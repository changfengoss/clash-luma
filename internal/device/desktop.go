//go:build windows || darwin || linux

package device

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/iface"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/log"
	tun "github.com/metacubex/sing-tun"
	"github.com/metacubex/sing/common/control"
)

var permission = errors.New("未能获得 TUN 系统授权，请重试")
var failed = errors.New("创建 TUN 失败，请检查其他 VPN、虚拟网卡或系统权限")

const dns4 = "10.63.0.2"
const dns6 = "fd63:1::2"

type session struct {
	*framed
	resident bool
	network  tun.NetworkUpdateMonitor
	primary  tun.DefaultInterfaceMonitor
	once     sync.Once
}

var v4 = netip.MustParseAddr("10.63.0.1")
var v6 = netip.MustParseAddr("fd63:1::1")

func usable(nic *control.Interface) bool {
	if nic == nil || nic.Name == "" {
		return false
	}
	// Never route an outbound socket back to our own tunnel.
	for _, addr := range nic.Addresses {
		if addr.Addr() == v4 || addr.Addr() == v6 {
			return false
		}
	}
	return true
}
func (s *session) FindInterfaceName(dest netip.Addr) string {
	if dest.IsValid() && !dest.IsUnspecified() {
		if nic, _ := sing_tun.DefaultInterfaceFinder.ByAddr(dest); usable(nic) {
			return nic.Name
		}
	}
	if nic := s.primary.DefaultInterface(); usable(nic) {
		return nic.Name
	}
	// Fail closed during a change of physical network instead of looping into TUN.
	return "<invalid>"
}
func (s *session) Close() error {
	s.once.Do(func() {
		if s.framed != nil {
			_ = s.framed.Close()
		}
		if dialer.DefaultInterfaceFinder.CompareAndSwap(s, nil) {
			resolver.RemoveSystemDnsBlacklist(dns4, dns6)
			resolver.ResetConnection()
		}
		if s.primary != nil {
			_ = s.primary.Close()
		}
		if s.network != nil {
			_ = s.network.Close()
		}
	})
	return nil
}
func (s *session) Resident() bool { return s.resident }

func OpenResident() (io.ReadWriteCloser, error) { return RecoverResident(context.Background()) }

// RecoverResident cannot launch a helper or request administrator access.
func RecoverResident(ctx context.Context) (io.ReadWriteCloser, error) {
	return open(true, func() (net.Conn, error) { return attachResident(ctx) })
}
func open(resident bool, start func() (net.Conn, error)) (io.ReadWriteCloser, error) {
	s := &session{resident: resident}
	ready := false
	defer func() {
		if !ready {
			_ = s.Close()
		}
	}()
	var err error
	s.network, err = tun.NewNetworkUpdateMonitor(log.SingLogger)
	if err != nil || s.network.Start() != nil {
		return nil, failed
	}
	s.primary, err = tun.NewDefaultInterfaceMonitor(s.network, log.SingLogger, tun.DefaultInterfaceMonitorOptions{InterfaceFinder: sing_tun.DefaultInterfaceFinder})
	if err != nil {
		return nil, failed
	}
	s.primary.RegisterCallback(func(_ *control.Interface, _ int) { iface.FlushCache(); resolver.ResetConnection() })
	if s.primary.Start() != nil || s.primary.DefaultInterface() == nil {
		return nil, errors.New("请先连接可用的网络，再开启 TUN")
	}
	if !dialer.DefaultInterfaceFinder.CompareAndSwap(nil, s) {
		return nil, errors.New("已有接口监视器正在运行")
	}
	resolver.AddSystemDnsBlacklist(dns4, dns6)
	conn, err := start()
	if err != nil {
		return nil, err
	}
	s.framed = wrap(conn)
	ready = true
	return s, nil
}

// The TUN lease and the local client connection have the same lifetime.
func pump(conn net.Conn, d io.ReadWriteCloser) error {
	defer d.Close()
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}
	stream := wrap(conn)
	go func() {
		defer stream.Close()
		var buf [mtu + head]byte
		for {
			n, err := d.Read(buf[:])
			if err != nil {
				return
			}
			if n <= head || !valid(buf[head:n]) {
				continue
			}
			if _, err := stream.Write(buf[head:n]); err != nil {
				return
			}
		}
	}()
	var buf [mtu + head]byte
	for {
		n, err := stream.Read(buf[head:])
		if err != nil {
			return nil
		}
		prefix(buf[:])
		if _, err = d.Write(buf[:n+head]); err != nil {
			return err
		}
	}
}
