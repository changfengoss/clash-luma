package engine

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

// Only fixed status codes and a latency cross the bridge. Never return the
// resolver response, endpoint, subscription, local interface or error text.
type diagnosis struct {
	Backup bool              `json:"backup,omitempty"`
	Link   string            `json:"link"`
	Core   string            `json:"core"`
	Port   string            `json:"port"`
	DNS    string            `json:"dns"`
	Node   string            `json:"node"`
	Delay  int               `json:"delay,omitempty"`
	Geo    map[string]string `json:"geo"`
}

type diagnosticRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Called under e.mu before retiring a resolver, node or network session.
// The worker closes done before attempting to reacquire e.mu.
func (e *Engine) cancelDiagnosis() {
	if job := e.diagnostic; job != nil {
		e.diagnostic = nil
		job.cancel()
		<-job.done
	}
}

func checkDNS(ctx context.Context) bool {
	ips, err := resolver.LookupIP(ctx, "www.gstatic.com")
	return err == nil && len(ips) > 0
}

func interfaceCheck() string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "unknown"
	}
	for _, a := range addresses {
		if addr, ok := a.(*net.IPNet); ok && addr.IP.IsGlobalUnicast() {
			return "ok"
		}
	}
	return "offline"
}

func (e *Engine) diagnose(r Request) (any, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.profiles.active()
	if p.ID != r.ID {
		return nil, errChangedCatalog
	}
	if e.diagnostic != nil {
		return nil, errors.New("诊断正在进行中")
	}
	d := diagnosis{Link: interfaceCheck(), Core: "stopped", Port: "skip", DNS: "skip", Node: "skip", Geo: map[string]string{}}
	if e.linkDown {
		d.Link = "offline"
	}
	raw, err := p.prepare(e.mobile || e.device != nil)
	if err != nil {
		return nil, err
	}
	if e.store {
		if err := validateStoreNodes(raw); err != nil {
			return nil, err
		}
	}
	b, err := config.InspectRawConfig(raw)
	if err != nil {
		return nil, errCoreConfig
	}
	for _, f := range requiredGeoFiles(raw, b) {
		status := "ok"
		if !f.valid(f.path) {
			status = "missing"
			if f.partial().Size > 0 {
				status = "partial"
			}
		}
		d.Geo[f.name] = status
	}
	b.Release()
	if e.active == nil {
		return d, nil
	}
	d.Core = "ok"
	if !e.mobile {
		d.Port = "failed"
		conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(p.Port), 500*time.Millisecond)
		if err == nil {
			conn.Close()
			d.Port = "ok"
		}
	}
	if !r.Enabled || e.linkDown || d.Link == "offline" {
		return d, nil
	}
	var node C.Proxy
	if proxy := e.active.Proxies[r.Group]; proxy != nil {
		if g, ok := proxy.Adapter().(outboundgroup.ProxyGroup); ok && g.Now() == r.Value {
			for _, n := range g.Proxies() {
				if n.Name() == r.Value && eligible(n) {
					node = n
					break
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	job := &diagnosticRun{cancel: cancel, done: make(chan struct{})}
	e.diagnostic = job
	lookup, guard := e.lookup, e.directBlocked()
	e.mu.Unlock()
	func() {
		defer e.mu.Lock()
		defer close(job.done)
		defer cancel()
		if guard {
			d.DNS = "guard"
		} else {
			one, stop := context.WithTimeout(ctx, 2*time.Second)
			d.DNS = "failed"
			if lookup(one) && one.Err() == nil {
				d.DNS = "ok"
			}
			stop()
		}
		if node != nil && ctx.Err() == nil {
			d.Node = "failed"
			result := e.measure(ctx, node, C.DefaultTestURL, r.BackupProbe, false, 2800*time.Millisecond)
			d.Backup = result.fallback
			if result.elapsed > 0 && ctx.Err() == nil {
				d.Node = "ok"
				d.Delay = result.elapsed
			}
		}
	}()
	if e.diagnostic != job {
		return nil, errors.New("连接已变化，请重新诊断")
	}
	e.diagnostic = nil
	return d, nil
}
