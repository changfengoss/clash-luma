package engine

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type connection struct {
	Host      string   `json:"host,omitempty"`
	IP        string   `json:"ip,omitempty"`
	Port      uint16   `json:"port,omitempty"`
	Condition string   `json:"condition,omitempty"`
	Chain     []string `json:"chain,omitempty"`
	Owner     string   `json:"owner,omitempty"`
	ID        string   `json:"id"`
	Target    string   `json:"target"`
	Network   string   `json:"network"`
	Inbound   string   `json:"inbound"`
	Route     string   `json:"route"`
	Rule      string   `json:"rule"`
	Started   int64    `json:"started"`
	Up        int64    `json:"up"`
	Down      int64    `json:"down"`
}

// Only the connections view requests destinations. Never serialize the core's
// full metadata (which can also contain credentials or local process paths).
func (e *Engine) connections(r Request) (any, error) {
	m := statistic.DefaultManager
	rows := []connection{}
	if e.active == nil {
		return rows, nil
	}
	switch r.Action {
	case "disconnect":
		if r.ID == "" {
			return nil, errors.New("缺少连接标识")
		}
		if c := m.Get(r.ID); c != nil {
			_ = c.Close()
		}
	case "disconnectAll":
		if !r.Enabled {
			return nil, errors.New("请确认断开全部连接")
		}
		m.Range(func(c statistic.Tracker) bool { _ = c.Close(); return true })
	}
	m.Range(func(c statistic.Tracker) bool {
		t := c.Info()
		md := t.Metadata
		if md != nil {
			chain := slices.Clone([]string(t.Chain))
			slices.Reverse(chain)
			ip, owner, condition := "", "", ""
			if md.DstIP.IsValid() {
				ip = md.DstIP.Unmap().String()
			}
			if e.flows != nil {
				e.flows.mu.Lock()
				if f := e.flows.active[t]; f != nil {
					owner = f.app
				}
				e.flows.mu.Unlock()
			}
			switch strings.ToUpper(strings.ReplaceAll(t.Rule, "-", "")) {
			case "DOMAIN", "DOMAINSUFFIX", "DOMAINKEYWORD", "IPCIDR", "IPCIDR6", "DSTPORT", "GEOIP", "GEOSITE", "RULESET", "NETWORK":
				if len(t.RulePayload) <= 256 && !strings.ContainsAny(t.RulePayload, "\r\n/@?#") {
					condition = t.RulePayload
				}
				if strings.HasPrefix(strings.ToUpper(t.Rule), "IP") {
					if _, err := netip.ParsePrefix(t.RulePayload); err == nil {
						condition = t.RulePayload
					}
				}
			}
			rows = append(rows, connection{Host: md.Host, IP: ip, Port: md.DstPort, Chain: chain, Owner: owner, Condition: condition, ID: c.ID(), Target: md.RemoteAddress(), Network: strings.ToUpper(md.NetWork.String()), Inbound: md.Type.String(), Route: t.Chain.String(), Rule: t.Rule, Started: t.Start.UnixMilli(), Up: t.UploadTotal.Load(), Down: t.DownloadTotal.Load()})
		}
		return true
	})
	slices.SortFunc(rows, func(a, b connection) int {
		if a.Started > b.Started {
			return -1
		}
		if a.Started < b.Started {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if e.shared != nil && len(rows) > 80 {
		rows = rows[:80]
	}
	return rows, nil
}

type event struct {
	ID     uint64 `json:"id"`
	When   int64  `json:"when"`
	Level  string `json:"level"`
	Source string `json:"source"`
	Text   string `json:"text"`
}

const eventLimit = 300

type eventLog struct {
	mu      sync.Mutex
	next    uint64
	entries []event
	start   int
}

func (l *eventLog) add(level, source, text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	entry := event{l.next, time.Now().UnixMilli(), level, source, text}
	if len(l.entries) < eventLimit {
		l.entries = append(l.entries, entry)
		return
	}
	l.entries[l.start] = entry
	l.start = (l.start + 1) % eventLimit
}
func (l *eventLog) list(clearLog bool) []event {
	l.mu.Lock()
	defer l.mu.Unlock()
	if clearLog {
		l.entries = nil
		l.start = 0
	}
	rows := make([]event, len(l.entries))
	for i := range rows {
		rows[i] = l.entries[(l.start+len(rows)-1-i)%len(rows)]
	}
	return rows
}

var labels = map[string]string{
	"guard": "直连保护", "speed": "启动下载测速",
	"favorite": "更新节点收藏", "startupMode": "设置自动连接", "tunRecovery": "设置 TUN 自动恢复",
	"installService": "安装 TUN 常驻服务", "removeService": "移除 TUN 常驻服务",
	"start": "启动本地代理", "stop": "停止代理", "system": "系统代理", "tun": "TUN 模式", "setLogin": "登录自启",
	"appendNodes": "添加节点", "add": "添加配置", "save": "保存配置", "activate": "切换配置", "delete": "删除配置",
	"mode": "切换代理模式", "select": "切换节点", "disconnect": "断开连接", "disconnectAll": "断开全部连接",
}

func (l *eventLog) action(r Request, problem error) {
	label, ok := labels[r.Action]
	if !ok {
		return
	}
	if r.Action == "system" || r.Action == "tun" || r.Action == "setLogin" || r.Action == "guard" {
		if r.Enabled {
			label = "开启" + label
		} else {
			label = "关闭" + label
		}
	}
	if problem != nil {
		l.add("error", "客户端", label+"失败")
		return
	}
	l.add("info", "客户端", label+"成功")
}

// Reconstruct diagnostics from known fields. Raw log lines can include
// provider URLs, credentials, rule payloads, and paths, so never retain them.
func (l *eventLog) kernel(ev log.Event) {
	if ev.LogLevel == log.DEBUG {
		return
	}
	line := ev.Payload
	level := "info"
	if ev.LogLevel == log.WARNING {
		level = "warn"
	} else if ev.LogLevel == log.ERROR {
		level = "error"
	}
	if strings.HasPrefix(line, "[TCP] ") || strings.HasPrefix(line, "[UDP] ") {
		proto := line[1:4]
		var port string
		if _, dst, found := strings.Cut(line, " --> "); found {
			address, _, _ := strings.Cut(dst, " ")
			if _, val, err := net.SplitHostPort(address); err == nil {
				if n, err := strconv.ParseUint(val, 10, 16); err == nil {
					port = fmt.Sprintf(" · 目标端口 %d", n)
				}
			}
		}
		text := "已建立连接"
		if level != "info" {
			text = "连接异常"
			switch {
			case strings.Contains(line, "timeout"):
				text = "连接超时"
			case strings.Contains(line, "refused"):
				text = "连接被拒绝"
			case strings.Contains(line, "resolve"):
				text = "域名解析失败"
			case strings.Contains(line, "unreachable"):
				text = "网络不可达"
			}
		} else if strings.HasSuffix(line, " using DIRECT") {
			text = "已建立直连"
		} else if strings.Contains(line, " match ") {
			text = "已匹配分流规则"
		}
		l.add(level, "mihomo", proto+" · "+text+port)
		return
	}
	if level == "info" {
		return
	}
	message := "内核运行警告"
	if level == "error" {
		message = "内核运行错误"
	}
	for _, source := range []string{"DNS", "Rule", "Provider", "TUN", "Metadata", "Sniffer", "Listener"} {
		if strings.HasPrefix(line, "["+source+"]") {
			message = source + " · " + message
			break
		}
	}
	l.add(level, "mihomo", message)
}
