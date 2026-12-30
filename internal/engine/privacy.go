package engine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
)

// A local audit of effective configuration, never an assertion about the OS,
// browser DNS or packets outside Luma's routes.
type privacyAudit struct {
	Revision uint64 `json:"revision"`
	DNS      string `json:"dns"`
	Mode     string `json:"mode"`
	IPv6     bool   `json:"ipv6"`
	DNS6     bool   `json:"dns6"`
	Policy   bool   `json:"policy"`
}

func (e *Engine) privacyCheck(p Profile) (privacyAudit, error) {
	raw, err := p.prepare(e.mobile || e.device != nil)
	if err != nil {
		return privacyAudit{}, err
	}
	d := raw.DNS
	a := privacyAudit{Revision: p.Revision, DNS: "system", Mode: d.EnhancedMode.String(), IPv6: raw.IPv6, DNS6: d.Enable && d.IPv6, Policy: d.NameServerPolicy != nil || d.ProxyServerNameserverPolicy != nil}
	if !d.Enable {
		return a, nil
	}
	a.DNS = "encrypted"
	if len(d.NameServer) == 0 || len(d.DefaultNameserver) == 0 || a.Policy {
		a.DNS = "mixed"
	}
	for _, list := range [][]string{d.NameServer, d.Fallback, d.DefaultNameserver, d.ProxyServerNameserver, d.DirectNameServer} {
		for _, s := range list {
			if !strictResolver(s) {
				a.DNS = "mixed"
			}
		}
	}
	if p.Policy.StrictDNS && a.DNS == "encrypted" {
		a.DNS = "strict"
	}
	return a, nil
}

var errNodeChanged = errors.New("请确认连接状态，选择可用的远程节点后重试")

// Accept only a real leaf of the named live group. A caller cannot dial by
// arbitrary name, override an endpoint, or silently use a direct fallback.
func (e *Engine) selectedRemote(r Request) C.Proxy {
	if e.active == nil || e.linkDown || e.profiles.active().Mode == "direct" {
		return nil
	}
	proxy := e.active.Proxies[r.Group]
	if proxy == nil {
		return nil
	}
	g, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
	if !ok || g.Now() != r.Value {
		return nil
	}
	for _, n := range g.Proxies() {
		if n.Name() == r.Value && eligible(n) && n.ProxyInfo().DialerProxy == "" {
			return n
		}
	}
	return nil
}

type exitAddress struct {
	IP      string `json:"ip"`
	Country string `json:"country,omitempty"`
	Millis  int64  `json:"ms"`
}
type exitReport struct {
	V4 *exitAddress `json:"v4,omitempty"`
	V6 *exitAddress `json:"v6,omitempty"`
}

func traceExit(ctx context.Context, tr http.RoundTripper, v6 bool) *exitAddress {
	host := "1.1.1.1"
	if v6 {
		host = "[2606:4700:4700::1111]"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/cdn-cgi/trace", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Cache-Control", "no-store")
	start := time.Now()
	res, err := tr.RoundTrip(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	buf, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	if err != nil || len(buf) > 4096 {
		return nil
	}
	out := exitAddress{Millis: max(1, time.Since(start).Milliseconds())}
	for line := range strings.SplitSeq(string(buf), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "ip":
			ip, err := netip.ParseAddr(value)
			if err != nil || ip.Zone() != "" || ip.Is4In6() || ip.Is6() != v6 || !ip.IsGlobalUnicast() || ip.IsPrivate() || out.IP != "" {
				return nil
			}
			out.IP = ip.String()
		case "loc":
			if len(value) == 2 && value[0] >= 'A' && value[0] <= 'Z' && value[1] >= 'A' && value[1] <= 'Z' {
				out.Country = value
			}
		}
	}
	if out.IP == "" {
		return nil
	}
	return &out
}

// This result goes only to the initiating caller, never polling, logs or disk.
func (e *Engine) exitCheck(r Request) (any, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !r.Enabled || r.ID != e.profiles.Current || e.diagnostic != nil {
		return nil, errNodeChanged
	}
	n := e.selectedRemote(r)
	if n == nil {
		return nil, errNodeChanged
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	job := &diagnosticRun{cancel, make(chan struct{})}
	e.diagnostic = job
	var data exitReport
	e.mu.Unlock()
	func() {
		defer e.mu.Lock()
		defer close(job.done)
		tr := nodeTransport(ctx, n)
		defer tr.CloseIdleConnections()
		var wg sync.WaitGroup
		wg.Go(func() { data.V4 = traceExit(ctx, tr, false) })
		data.V6 = traceExit(ctx, tr, true)
		wg.Wait()
	}()
	if e.diagnostic != job {
		return nil, errNodeChanged
	}
	e.diagnostic = nil
	if e.selectedRemote(r) == nil {
		return nil, errNodeChanged
	}
	return data, nil
}
