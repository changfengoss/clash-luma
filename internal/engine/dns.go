package engine

import (
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

// Literal upstream addresses avoid a first plaintext lookup of the DNS server.
func strictResolver(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(v, "?#") {
		return false
	}
	if strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || ip.Zone() != "" || ip.IsUnspecified() {
		return false
	}
	return (u.Scheme == "https" && u.Path != "") || (u.Scheme == "tls" && u.Path == "")
}

func (o localPolicy) dnsOptions(r *config.RawConfig) error {
	if o.DNSMode != "" {
		m, ok := C.DNSModeMapping[o.DNSMode]
		if !ok {
			return errors.New("请选择有效的 DNS 模式")
		}
		r.DNS.EnhancedMode = m
		r.DNS.Enable = true
	}
	if len(o.Fallback) > 8 {
		return errors.New("备用 DNS 最多 8 个")
	}
	for _, addr := range o.Fallback {
		if addr == "" || strings.ContainsAny(addr, " \r\n\t") || len(addr) > 512 {
			return errors.New("请检查备用 DNS 地址")
		}
	}
	if len(o.Fallback) > 0 {
		r.DNS.Fallback = slices.Clone(o.Fallback)
		r.DNS.Enable = true
	}
	if !o.StrictDNS {
		return nil
	}
	if len(o.DNS) == 0 {
		return errors.New("请为 DNS 保护指定加密服务器")
	}
	for _, list := range [][]string{o.DNS, o.Fallback} {
		for _, s := range list {
			if !strictResolver(s) {
				return errors.New("保护模式仅接受 IP 地址形式的 HTTPS 或 TLS 加密 DNS，不支持额外参数")
			}
		}
	}
	r.DNS.DefaultNameserver = slices.Clone(o.DNS)
	r.DNS.ProxyServerNameserver = slices.Clone(o.DNS)
	r.DNS.DirectNameServer = slices.Clone(o.DNS)
	r.DNS.Fallback = slices.Clone(o.Fallback)
	r.DNS.NameServerPolicy = nil
	r.DNS.ProxyServerNameserverPolicy = nil
	r.DNS.RespectRules = false
	r.DNS.DirectNameServerFollowPolicy = false
	r.DNS.UseSystemHosts = false
	r.DNS.PreferH3 = false
	// Avoid implicit geo database downloads or inherited fallback routing.
	r.DNS.FallbackFilter = config.RawFallbackFilter{}
	return nil
}
