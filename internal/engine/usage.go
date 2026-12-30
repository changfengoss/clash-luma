package engine

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type usageBudget struct {
	Day   int `json:"day,omitempty"`
	Limit int `json:"limit,omitempty"` // MiB
}

func (b usageBudget) valid() bool {
	return b.Day >= 0 && b.Day <= 31 && b.Limit >= 0 && b.Limit <= 100000000
}

type transfer struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}
type transferRow struct {
	Name string `json:"name"`
	transfer
}
type counters map[string]transfer

func (m counters) add(name string, x transfer) {
	if x.Up == 0 && x.Down == 0 {
		return
	}
	if _, ok := m[name]; !ok && len(m) >= 1024 {
		name = ""
	}
	v := m[name]
	v.Up += x.Up
	v.Down += x.Down
	m[name] = v
}
func (m counters) top() []transferRow {
	rows := make([]transferRow, 0, len(m))
	for key, v := range m {
		rows = append(rows, transferRow{key, v})
	}
	slices.SortFunc(rows, func(a, b transferRow) int {
		if a.Up+a.Down > b.Up+b.Down {
			return -1
		}
		if a.Up+a.Down < b.Up+b.Down {
			return 1
		}
		return 0
	})
	return rows[:min(12, len(rows))]
}

// Only opt-in Android sessions look up socket owners. Use a bounded queue,
// never block forwarding on a system call and never store tuples on disk.
type AppOwner func(protocol int, src string, sp int, dst string, dp int) string

func (e *Engine) SetAppOwner(owner AppOwner) { e.mu.Lock(); defer e.mu.Unlock(); e.appOwner = owner }

type flowEntry struct {
	node, app       string
	pending, closed bool
	final           transfer
}
type ownerQuery struct {
	src, dst netip.AddrPort
	protocol int
	flow     *flowEntry
}
type flowBook struct {
	mu          sync.Mutex
	active      map[*statistic.TrackerInfo]*flowEntry
	nodes, apps counters
	queue       chan ownerQuery
	done        chan struct{}
}

func newFlowBook(owner AppOwner) *flowBook {
	b := &flowBook{active: make(map[*statistic.TrackerInfo]*flowEntry), nodes: counters{}, apps: counters{}, done: make(chan struct{})}
	if owner != nil {
		b.queue = make(chan ownerQuery, 48)
		go func() {
			for {
				select {
				case <-b.done:
					return
				case q := <-b.queue:
					name := owner(q.protocol, q.src.Addr().String(), int(q.src.Port()), q.dst.Addr().String(), int(q.dst.Port()))
					b.mu.Lock()
					f := q.flow
					if len(name) <= 256 {
						f.app = name
					}
					f.pending = false
					if f.closed {
						b.apps.add(f.app, f.final)
					}
					b.mu.Unlock()
				}
			}
		}()
	}
	return b
}
func readTransfer(t *statistic.TrackerInfo) transfer {
	return transfer{t.UploadTotal.Load(), t.DownloadTotal.Load()}
}
func (b *flowBook) join(t *statistic.TrackerInfo) func() {
	f := &flowEntry{node: t.Chain.Last()}
	b.mu.Lock()
	b.active[t] = f
	if md := t.Metadata; b.queue != nil && md != nil && md.Type == C.TUN {
		q := ownerQuery{src: md.SourceAddrPort(), protocol: 6, flow: f}
		switch a := md.RawDstAddr.(type) {
		case *net.TCPAddr:
			if a != nil {
				q.dst = a.AddrPort()
			}
		case *net.UDPAddr:
			if a != nil {
				q.dst = a.AddrPort()
				q.protocol = 17
			}
		}
		if q.src.IsValid() && q.dst.IsValid() {
			select {
			case b.queue <- q:
				f.pending = true
			default:
			}
		}
	}
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if f.closed {
			return
		}
		f.closed = true
		f.final = readTransfer(t)
		delete(b.active, t)
		b.nodes.add(f.node, f.final)
		if b.queue != nil && !f.pending {
			b.apps.add(f.app, f.final)
		}
	}
}
func (b *flowBook) snapshot() ([]transferRow, []transferRow) {
	b.mu.Lock()
	nodes, apps := maps.Clone(b.nodes), maps.Clone(b.apps)
	for t, f := range b.active {
		v := readTransfer(t)
		nodes.add(f.node, v)
		if b.queue != nil {
			apps.add(f.app, v)
		}
	}
	b.mu.Unlock()
	return nodes.top(), apps.top()
}
func (e *Engine) stopFlows() {
	if e.flows != nil {
		statistic.DefaultManager.SetFlowObserver(nil)
		close(e.flows.done)
		e.flows = nil
	}
}
func (e *Engine) startFlows() {
	e.stopFlows()
	var owner AppOwner
	if e.profiles.AppMeter {
		owner = e.appOwner
	}
	e.flows = newFlowBook(owner)
	statistic.DefaultManager.SetFlowObserver(e.flows.join)
}
func (e *Engine) usageAction(r Request, p Profile) (any, error) {
	if r.Action == "appMeter" {
		if e.appOwner == nil || e.active != nil {
			return nil, errors.New("请先断开 VPN，分应用统计需要 Android 10 或更高版本")
		}
		c := e.profiles
		c.AppMeter = r.Enabled
		if err := e.commit(c); err != nil {
			return nil, err
		}
		return e.state(p), nil
	}
	idx := e.profiles.index(r.ID)
	if idx < 0 || r.ID == "" {
		return nil, errChangedCatalog
	}
	if r.Action == "budget" {
		c := e.profiles
		c.Entries = slices.Clone(c.Entries)
		budget := usageBudget{r.Day, r.Limit}
		if !budget.valid() {
			return nil, errors.New("请检查重置日期和流量上限")
		}
		c.Entries[idx].Budget = budget
		if err := e.commit(c); err != nil {
			return nil, err
		}
		return e.state(c.active()), nil
	}
	days, err := e.rangeDays(r.ID, 31)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"days": days, "budget": e.profiles.Entries[idx].Budget}
	if r.ID == p.ID && e.flows != nil && e.active != nil {
		nodes, apps := e.flows.snapshot()
		out["nodes"] = nodes
		out["apps"] = apps
	}
	return out, nil
}

// CSV contains dates and integer byte counts only. Never include user strings.
func (e *Engine) exportUsage(r Request) (any, error) {
	days, err := e.rangeDays(r.ID, 31)
	if err != nil {
		return nil, err
	}
	if r.Day < 1 || r.Day > len(days) {
		return nil, errChangedCatalog
	}
	var csv strings.Builder
	csv.WriteString("date,upload_bytes,download_bytes,total_bytes\r\n")
	for _, d := range days[len(days)-r.Day:] {
		fmt.Fprintf(&csv, "%s,%d,%d,%d\r\n", d.Date, d.Up, d.Down, d.Up+d.Down)
	}
	if e.mobile {
		return map[string]string{"data": csv.String()}, nil
	}
	dir := filepath.Join(e.dir, "reports")
	if os.MkdirAll(dir, 0700) != nil {
		return nil, errors.New("无法创建统计目录")
	}
	name := "Luma-" + newID() + ".csv"
	if err = writeData(dir, name, []byte(csv.String())); err != nil {
		return nil, err
	}
	return map[string]string{"path": filepath.Join(dir, name)}, nil
}
