package engine

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
)

const Version = "v1.19.35"
const MaxProfile = 2 << 20

//go:embed sample.yaml
var sample string

type Profile struct {
	Folder     string               `json:"folder,omitempty"`
	Inbox      bool                 `json:"inbox,omitempty"`
	LocalNodes []string             `json:"localNodes,omitempty"`
	Watches    []*monitor           `json:"watches,omitempty"`
	Labels     map[string]nodeLabel `json:"labels,omitempty"`
	Budget     usageBudget          `json:"budget,omitempty"`
	Monitor    *monitor             `json:"monitor,omitempty"`
	Favorites  []string             `json:"favorites,omitempty"`
	Usage      *usage               `json:"usage,omitempty"`
	Policy     localPolicy          `json:"policy,omitempty"`
	Revision   uint64               `json:"revision,omitempty"`
	Hours      int                  `json:"hours,omitempty"`
	ID         string               `json:"id,omitempty"`
	URL        string               `json:"url,omitempty"`
	Updated    int64                `json:"updated,omitempty"`
	Selected   map[string]string    `json:"selected,omitempty"`
	Name       string               `json:"name"`
	YAML       string               `json:"yaml"`
	Port       int                  `json:"port"`
	Mode       string               `json:"mode"`
}

func example() Profile {
	return Profile{Name: "直连示例", YAML: sample, Port: 7890, Mode: "rule"}
}

func (e *Engine) loadLegacy() (Profile, error) {
	var p Profile
	b, err := e.readProfile("profile.json")
	if errors.Is(err, os.ErrNotExist) {
		return example(), nil
	}
	if err != nil || json.Unmarshal(b, &p) != nil {
		return p, errors.New("无法读取本地配置")
	}
	return p, nil
}

func writeJSON(dir, name string, p any) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeData(dir, name, b)
}
func writeData(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, ".profile-*")
	if err != nil {
		return errors.New("无法创建配置文件")
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), filepath.Join(dir, name)) != nil {
		return errors.New("保存配置失败")
	}
	return nil
}

// Only copy routing inputs. The app owns listeners, the OS VPN, controller,
// profile cache and update policy, regardless of what a subscription requests.
func (p Profile) prepare(vpn bool) (*config.RawConfig, error) {
	if len(p.YAML) > MaxProfile || strings.TrimSpace(p.YAML) == "" {
		return nil, errors.New("请输入 2 MiB 以内的 YAML 配置")
	}
	if p.Port < 1024 || p.Port > 65535 {
		return nil, errors.New("本地端口范围为 1024–65535")
	}
	in, err := config.UnmarshalRawConfig([]byte(p.YAML))
	if err != nil {
		return nil, yamlFailure(p.YAML, err)
	}
	if len(in.Rule)+len(in.Proxy)+len(in.ProxyProvider)+len(in.ProxyGroup) == 0 {
		return nil, errors.New("未找到节点、策略组或规则。请使用 mihomo YAML 配置")
	}
	for _, providers := range []map[string]map[string]any{in.ProxyProvider, in.RuleProvider} {
		for _, source := range providers {
			switch source["type"] {
			case "inline":
			case "http":
				uri, _ := source["url"].(string)
				if !validURL(uri) {
					return nil, errors.New("远程 provider 必须使用 HTTPS")
				}
				delete(source, "path")
			default:
				return nil, errors.New("本版仅支持 inline 和 HTTPS provider")
			}
		}
	}
	r := config.DefaultRawConfig()
	r.LogLevel = log.SILENT
	r.Proxy, r.ProxyGroup, r.ProxyProvider = in.Proxy, in.ProxyGroup, in.ProxyProvider
	r.Rule, r.SubRules, r.RuleProvider = in.Rule, in.SubRules, in.RuleProvider
	r.Hosts, r.DNS, r.Sniffer = in.Hosts, in.DNS, in.Sniffer
	r.IPv6, r.TCPConcurrent, r.UnifiedDelay = in.IPv6, in.TCPConcurrent, in.UnifiedDelay
	r.DNS.Listen = ""
	r.Mode = in.Mode
	if p.Mode != "" {
		m, ok := tunnel.ModeMapping[p.Mode]
		if !ok {
			return nil, errors.New("无效的代理模式")
		}
		r.Mode = m
	}
	if len(r.Rule) == 0 {
		// A proxies-only subscription must not silently send all traffic DIRECT.
		if len(r.ProxyGroup) == 0 {
			r.ProxyGroup = []map[string]any{{"name": "Luma", "type": "select", "include-all": true}}
		}
		name, _ := r.ProxyGroup[0]["name"].(string)
		r.Rule = []string{"MATCH," + name}
	}
	if err := p.Policy.apply(r); err != nil {
		return nil, err
	}
	if vpn {
		r.DNS.Enable = true
		r.DNS.IPv6 = r.IPv6
	}
	return r, nil
}

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func download(ctx context.Context, s string) (subscription, error) {
	return downloadVia(ctx, s, nil)
}
func downloadVia(ctx context.Context, s string, transport http.RoundTripper) (subscription, error) {
	if !validURL(s) {
		return subscription{}, errors.New("请输入有效的 HTTPS 订阅地址")
	}
	client := http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || !validURL(r.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
	if err != nil {
		return subscription{}, errors.New("订阅地址无效")
	}
	req.Header.Set("User-Agent", "clash.meta/"+Version)
	res, err := client.Do(req)
	if err != nil {
		return subscription{}, connectionError(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return subscription{}, responseError(res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, MaxProfile+1))
	if err != nil {
		return subscription{}, connectionError(err)
	}
	if len(b) > MaxProfile {
		return subscription{}, &fetchError{"format", "读取失败或订阅超过 2 MiB"}
	}
	return subscription{YAML: string(b), Usage: parseUsage(strings.Join(res.Header.Values("Subscription-Userinfo"), ";"))}, nil
}
