package engine

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/sing"
	"github.com/metacubex/mihomo/listener/sing_tun"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	tun "github.com/metacubex/sing-tun"
	"github.com/metacubex/sing/common/buf"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
)

// Use unframed IP datagrams on both platforms. Only the system VPN owns routes.
func (e *Engine) newStack(device io.ReadWriteCloser) (io.Closer, error) {
	handler, err := sing.NewListenerHandler(sing.ListenerConfig{Tunnel: tunnel.Tunnel, Type: C.TUN})
	if err != nil {
		return nil, err
	}
	opts := tun.Options{MTU: 1400, Inet4Address: []netip.Prefix{netip.MustParsePrefix("10.63.0.1/30")},
		Inet6Address: []netip.Prefix{netip.MustParsePrefix("fd63:1::1/126")}}
	regular := &sing_tun.ListenerHandler{ListenerHandler: handler,
		Inet4Address: opts.Inet4Address, Inet6Address: opts.Inet6Address, DisableICMPForwarding: true,
		DnsAddrPorts: []netip.AddrPort{netip.MustParseAddrPort("10.63.0.2:53"), netip.MustParseAddrPort("[fd63:1::2]:53")}}
	protected := *regular
	protected.DnsAddrPorts = []netip.AddrPort{netip.MustParseAddrPort("0.0.0.0:53")}
	flow, err := tun.NewMipstack(tun.StackOptions{
		Context: context.Background(), Tun: device, TunOptions: opts, UDPTimeout: 60 * time.Second, ICMPTimeout: 10 * time.Second,
		Handler: &dnsRouting{regular, &protected, &e.strictDNS},
		Logger:  log.SingLogger,
	})
	if err != nil {
		return nil, err
	}
	if err := flow.Start(); err != nil {
		_ = flow.Close()
		return nil, err
	}
	return flow, nil
}

// Switching profiles does not rebuild the virtual NIC. Keep both handler
// configurations immutable and choose at packet/connection admission.
type dnsRouting struct {
	*sing_tun.ListenerHandler
	protected *sing_tun.ListenerHandler
	enabled   *atomic.Bool
}

func (h *dnsRouting) current() *sing_tun.ListenerHandler {
	if h.enabled.Load() {
		return h.protected
	}
	return h.ListenerHandler
}
func (h *dnsRouting) NewConnection(ctx context.Context, c net.Conn, m M.Metadata) error {
	return h.current().NewConnection(ctx, c, m)
}
func (h *dnsRouting) NewPacket(ctx context.Context, k netip.AddrPort, b *buf.Buffer, m M.Metadata, init func(N.PacketConn) N.PacketWriter) {
	h.current().NewPacket(ctx, k, b, m, init)
}
func (h *dnsRouting) NewPacketConnection(ctx context.Context, c N.PacketConn, m M.Metadata) error {
	return h.current().NewPacketConnection(ctx, c, m)
}
