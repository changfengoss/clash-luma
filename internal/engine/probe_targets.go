package engine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

const cloudflareURL = "https://cp.cloudflare.com/generate_204"
const microsoftURL = "https://www.msftconnecttest.com/connecttest.txt"

var publicHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func primaryURL(target string) string {
	switch target {
	case "", "google":
		return C.DefaultTestURL
	case "cloudflare":
		return cloudflareURL
	case "microsoft":
		return microsoftURL
	}
	// Only user-specified HTTPS endpoints. No credentials, query tokens,
	// IP literals, alternative ports, single-label or local hostnames.
	u, err := url.Parse(target)
	if err != nil || len(target) > 384 || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(target, "#\\") {
		return ""
	}
	host := strings.ToLower(u.Host)
	if len(host) > 253 || !publicHost.MatchString(host) {
		return ""
	}
	for _, suffix := range []string{".internal", ".localhost", ".local", ".home.arpa", ".lan", ".arpa", ".onion"} {
		if strings.HasSuffix(host, suffix) {
			return ""
		}
	}
	return u.String()
}

func secondaryURL(primary string) string {
	u, _ := url.Parse(primary)
	if u != nil && strings.EqualFold(u.Hostname(), "cp.cloudflare.com") {
		return C.DefaultTestURL
	}
	return cloudflareURL
}

func validProbeResponse(endpoint string, resp *http.Response) bool {
	switch endpoint {
	case C.DefaultTestURL, cloudflareURL:
		return resp.StatusCode == 204
	case microsoftURL:
		if resp.StatusCode != 200 {
			return false
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		return err == nil && strings.TrimSpace(string(data)) == "Microsoft Connect Test"
	}
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// Isolate probes from the system proxy. RoundTrip never follows redirects
// and a captive portal's HTML page cannot satisfy a generate_204 probe.
func testEndpoint(ctx context.Context, n C.Proxy, endpoint string) (uint16, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Cache-Control", "no-store")
	tr := nodeTransport(ctx, n)
	defer tr.CloseIdleConnections()
	start := time.Now()
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if !validProbeResponse(endpoint, resp) {
		return 0, errors.New("测试站点响应异常")
	}
	return uint16(min(65534, max(1, time.Since(start).Milliseconds()))), nil
}

type endpointTest func(context.Context, C.Proxy, string) (uint16, error)

type probeResult struct {
	elapsed  int
	fallback bool
}

func (e *Engine) measure(ctx context.Context, n C.Proxy, primary string, fallback, confirm bool, timeout time.Duration) probeResult {
	attempt := func(url string) int {
		one, stop := context.WithTimeout(ctx, timeout)
		defer stop()
		var ms uint16
		var err error
		if url == C.DefaultTestURL {
			ms, err = e.probe(one, n)
		} else {
			ms, err = e.endpointTest(one, n, url)
		}
		if err != nil || one.Err() != nil || ms == 65535 {
			return -1
		}
		return max(1, int(ms))
	}
	result := probeResult{elapsed: attempt(primary)}
	if result.elapsed < 0 && ctx.Err() == nil {
		if fallback {
			result.fallback = true
			result.elapsed = attempt(secondaryURL(primary))
		} else if confirm {
			result.elapsed = attempt(primary)
		}
	}
	return result
}
