package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	D "github.com/miekg/dns"
	"golang.org/x/net/idna"
)

type dnsRow struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Status  string   `json:"status"`
	At      int64    `json:"at"`
	Elapsed int64    `json:"elapsed"`
	Count   int      `json:"count"`
	TTL     uint32   `json:"ttl"`
	Answers []string `json:"answers,omitempty"`
}
type dnsJournal struct {
	mu   sync.Mutex
	rows []dnsRow
}
type inspectedDNS struct {
	resolver.Service
	journal atomic.Pointer[dnsJournal]
}

// A journal belongs to a single capture interval. An old response cannot
// repopulate the list after Clear, Stop, a path change or a new profile.
func (s *inspectedDNS) ServeMsg(ctx context.Context, m *D.Msg) (*D.Msg, error) {
	j := s.journal.Load()
	if j == nil || len(m.Question) != 1 {
		return s.Service.ServeMsg(ctx, m)
	}
	q := m.Question[0]
	started := time.Now()
	a, err := s.Service.ServeMsg(ctx, m)
	if s.journal.Load() == j {
		row := dnsSummary(q, a, err, started, false)
		j.mu.Lock()
		if len(j.rows) == 60 {
			j.rows = slices.Delete(j.rows, 0, 1)
		}
		j.rows = append(j.rows, row)
		j.mu.Unlock()
	}
	return a, err
}
func dnsSummary(q D.Question, a *D.Msg, err error, start time.Time, details bool) dnsRow {
	row := dnsRow{Name: strings.TrimSuffix(q.Name, "."), Kind: D.Type(q.Qtype).String(), Status: "ERROR", At: start.Unix(), Elapsed: time.Since(start).Milliseconds()}
	if len(row.Name) > 255 {
		row.Name = "…"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		row.Status = "TIMEOUT"
	}
	if err != nil || a == nil {
		return row
	}
	row.Status = D.RcodeToString[a.Rcode]
	if row.Status == "" {
		row.Status = fmt.Sprintf("RCODE%d", a.Rcode)
	}
	for _, rr := range a.Answer {
		if rr == nil {
			continue
		}
		h := rr.Header()
		if row.Count == 0 || h.Ttl < row.TTL {
			row.TTL = h.Ttl
		}
		row.Count++
		if !details || len(row.Answers) >= 8 {
			continue
		}
		switch x := rr.(type) {
		case *D.A:
			row.Answers = append(row.Answers, x.A.String())
		case *D.AAAA:
			row.Answers = append(row.Answers, x.AAAA.String())
		case *D.CNAME:
			row.Answers = append(row.Answers, x.Target)
		}
	}
	return row
}

func (e *Engine) installDNS() {
	e.disableDNS()
	if e.library && resolver.DefaultService != nil {
		e.inspector = &inspectedDNS{Service: resolver.DefaultService}
		resolver.DefaultService = e.inspector
	}
}
func (e *Engine) disableDNS() {
	if e.inspector != nil {
		e.inspector.journal.Store(nil)
		e.inspector = nil
	}
}
func (e *Engine) resetDNSRows() {
	if s := e.inspector; s != nil && s.journal.Load() != nil {
		s.journal.Store(&dnsJournal{})
	}
}
func (e *Engine) dnsLog(r Request, p Profile) (any, error) {
	if p.ID != r.ID {
		return nil, errChangedCatalog
	}
	s := e.inspector
	if s == nil || e.active == nil {
		return nil, errors.New("请启动代理并启用内核 DNS")
	}
	switch r.Action {
	case "dnsCapture":
		if r.Enabled {
			s.journal.CompareAndSwap(nil, &dnsJournal{})
		} else {
			s.journal.Store(nil)
		}
	case "dnsFlush":
		if !r.Enabled {
			return nil, errChangedCatalog
		}
		resolver.ClearCache()
	case "dnsClear":
		e.resetDNSRows()
	}
	j := s.journal.Load()
	rows := []dnsRow{}
	if j != nil {
		j.mu.Lock()
		rows = append(rows, j.rows...)
		j.mu.Unlock()
		slices.Reverse(rows)
	}
	return map[string]any{"enabled": j != nil, "rows": rows}, nil
}
func dnsQuestion(value, kind string) (*D.Msg, error) {
	invalid := errors.New("请输入域名并选择 A 或 AAAA，不要输入链接、IP 或端口")
	if len(value) > 1024 {
		return nil, invalid
	}
	name, err := idna.Lookup.ToASCII(strings.TrimSpace(value))
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	if err != nil || len(name) > 253 || !strings.Contains(name, ".") || strings.Contains(name, "..") || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return nil, invalid
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return nil, invalid
	}
	t := D.StringToType[kind]
	if t != D.TypeA && t != D.TypeAAAA {
		return nil, invalid
	}
	return new(D.Msg).SetQuestion(D.Fqdn(name), t), nil
}
func (e *Engine) dnsQuery(r Request) (any, error) {
	m, err := dnsQuestion(r.Value, r.Target)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if r.ID != e.profiles.Current || !r.Enabled {
		return nil, errChangedCatalog
	}
	if e.active == nil || e.inspector == nil {
		return nil, errors.New("请启动代理并启用内核 DNS")
	}
	if e.directBlocked() || e.linkDown {
		return nil, errors.New("直连保护或离线期间不执行主动 DNS 查询")
	}
	if e.diagnostic != nil {
		return nil, errors.New("正在检测，请稍后重试")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	job := &diagnosticRun{cancel: cancel, done: make(chan struct{})}
	e.diagnostic = job
	service := e.inspector.Service
	q := m.Question[0]
	start := time.Now()
	var row dnsRow
	e.mu.Unlock()
	func() {
		defer e.mu.Lock()
		defer close(job.done)
		defer cancel()
		a, err := service.ServeMsg(ctx, m)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		row = dnsSummary(q, a, err, start, true)
	}()
	if e.diagnostic != job {
		return nil, errors.New("网络或配置已变化，请重新查询")
	}
	e.diagnostic = nil
	return row, nil
}
