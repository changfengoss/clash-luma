package engine

import (
	"sync"
	"testing"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/tunnel"
)

func TestConcurrentRoutingSelection(t *testing.T) {
	e, _, run := withDesktop(t)
	run(Request{Action: "start"})
	group := e.active.Proxies["默认线路"].Adapter().(outboundgroup.ProxyGroup)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 2000 {
			if n := group.Now(); n != "DIRECT" && n != "REJECT" {
				t.Errorf("invalid selection %q", n)
				return
			}
			_ = tunnel.Mode()
		}
	}()
	for i := range 12 {
		run(Request{Action: "select", Group: "默认线路", Value: []string{"REJECT", "DIRECT"}[i%2]})
		run(Request{Action: "mode", Value: []string{"direct", "rule"}[i%2]})
	}
	wg.Wait()
}
