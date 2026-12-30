package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
)

type speedStatus struct {
	Group    string `json:"group"`
	Node     string `json:"node"`
	Running  bool   `json:"running"`
	Limit    int64  `json:"limit"`
	Received int64  `json:"received"`
	Rate     int64  `json:"rate"`
	Message  string `json:"message"`
}

type speedJob struct {
	mu     sync.Mutex
	status speedStatus
	cancel context.CancelFunc
	done   chan struct{}
}

func (j *speedJob) snapshot() *speedStatus {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.status
	return &s
}

// net/http can finish a canceled request before its dial goroutine returns.
// The resolver and hosts used by a node are process-wide in mihomo. Serialize
// configuration replacement against those handshakes, not the response body.
var nodeResolverMu sync.RWMutex

// The client never supplies an endpoint. All sockets, including retries,
// are opened by the selected node; redirects and HTTP proxy env are disabled.
func nodeTransport(job context.Context, node C.Proxy) *http.Transport {
	return &http.Transport{
		DisableCompression: true, DisableKeepAlives: true,
		DialContext: func(_ context.Context, network, addr string) (net.Conn, error) {
			// net/http can detach a dial from its request. The transport is
			// exclusive to one job, so bind the node handshake to that job.
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil {
				return nil, err
			}
			m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstPort: uint16(n)}
			if ip, err := netip.ParseAddr(host); err == nil {
				m.DstIP = ip
			} else {
				m.Host = host
			}
			nodeResolverMu.RLock()
			defer nodeResolverMu.RUnlock()
			if err := job.Err(); err != nil {
				return nil, err
			}
			return node.DialContext(job, m)
		},
	}
}

func (j *speedJob) measure(ctx context.Context, tr *http.Transport, endpoint string) error {
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" {
		return errors.New("unexpected response")
	}
	start := time.Now()
	var count int64
	limit := j.status.Limit
	reader := io.LimitReader(resp.Body, limit)
	buf := make([]byte, 64<<10)
	for count < limit {
		n, err := reader.Read(buf)
		count += int64(n)
		j.mu.Lock()
		j.status.Received = count
		j.status.Message = "下载中"
		j.status.Rate = int64(float64(count) / max(time.Since(start).Seconds(), 0.001))
		j.mu.Unlock()
		if count == limit {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return io.ErrUnexpectedEOF
}
func (e *Engine) cancelSpeed() {
	if j := e.speed; j != nil {
		j.cancel()
		<-j.done
		e.speed = nil
	}
}
func (e *Engine) beginSpeed(p Profile, r Request) error {
	if e.linkDown {
		return errors.New("等待网络恢复")
	}
	if e.active == nil || p.ID != r.ID || e.active.Proxies[r.Group] == nil {
		return errors.New("请启动代理并重新选择节点")
	}
	if !r.Enabled {
		return errors.New("请先确认下载流量")
	}
	if r.MiB != 2 && r.MiB != 5 && r.MiB != 10 && r.MiB != 20 {
		return errors.New("请选择有效的测试流量")
	}
	if s := e.speed.snapshot(); s != nil && s.Running {
		return errors.New("已有下载测试正在进行")
	}
	g, ok := e.active.Proxies[r.Group].Adapter().(outboundgroup.ProxyGroup)
	if !ok {
		return errors.New("策略组不可用")
	}
	var selected C.Proxy
	for _, n := range g.Proxies() {
		if n.Name() == r.Value && eligible(n) {
			selected = n
			break
		}
	}
	if selected == nil {
		return errors.New("请选择远程节点")
	}
	e.cancelSpeed()
	limit := int64(r.MiB) << 20
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	j := &speedJob{status: speedStatus{Group: r.Group, Node: r.Value, Limit: limit, Running: true, Message: "正在连接测速站点"}, cancel: cancel, done: make(chan struct{})}
	e.speed = j
	go func() {
		defer func() {
			close(j.done)
			defer cancel()
			if err := ctx.Err(); err == nil {
				e.mu.Lock()
				defer e.mu.Unlock()
				if e.speed == j && j.status.Rate > 0 {
					if e.rates == nil {
						e.rates = map[string]int64{}
					}
					e.rates[r.Value] = j.status.Rate
					e.measureSerial++
				}
			}
		}()
		err := j.measure(ctx, nodeTransport(ctx, selected), fmt.Sprintf("https://speed.cloudflare.com/__down?bytes=%d", limit))
		j.mu.Lock()
		defer j.mu.Unlock()
		j.status.Running = false
		j.status.Message = "下载完成"
		if err != nil {
			j.status.Message = "测试失败或超时，未取得完整样本"
			j.status.Rate = 0
		}
	}()
	return nil
}
