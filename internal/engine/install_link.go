package engine

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

var errInstall = errors.New("请提供单个 HTTPS 订阅地址或有效的 Luma / Clash 安装链接")

// Install links carry a single URL, never an instruction to fetch or activate it.
func InstallAddress(value string) (string, error) {
	s := strings.TrimSpace(value)
	// Some shared sing-box profiles carry a display label after the URL.
	// Never propagate that label to a request or an imported profile.
	if strings.HasPrefix(strings.ToLower(s), "sing-box://") && len(s) <= 32768 {
		s, _, _ = strings.Cut(s, "#")
	}
	if len(s) > 32768 || strings.ContainsAny(s, "\\#") || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return "", errInstall
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil {
		return "", errInstall
	}
	switch u.Scheme {
	case "luma", "clash", "sing-box", "v2rayng", "v2rayn":
		host := "install-config"
		if u.Scheme == "sing-box" {
			host = "import-remote-profile"
		}
		if !strings.EqualFold(u.Host, host) || (u.Path != "" && u.Path != "/") {
			return "", errInstall
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(q["url"]) != 1 {
			return "", errInstall
		}
		s = q.Get("url")
	}
	if len(s) > 8192 || !validURL(s) || strings.ContainsAny(s, "\\#") || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return "", errInstall
	}
	return s, nil
}

func (e *Engine) OfferLink(value string) error {
	address, err := InstallAddress(value)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.inbound != "" && e.inbound != address {
		return errors.New("请先处理上一条订阅链接")
	}
	e.inbound = address
	if e.wakeImport != nil {
		e.wakeImport()
	}
	return nil
}
func (e *Engine) OnImport(wake func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.wakeImport = wake
}
func (e *Engine) matchImport(value string) (any, error) {
	address, err := InstallAddress(value)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(address)
	matches := 0
	for _, p := range e.profiles.Entries {
		if p.URL == address {
			matches++
		}
	}
	return map[string]any{"url": address, "host": u.Host, "duplicates": matches}, nil
}
