package engine

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/component/geodata/router"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

// The fake transport obeys cancellation like net/http. Use the Go test
// clock so these regressions exercise the production thresholds exactly.
type geoSlowBody struct {
	ctx     context.Context
	data    []byte
	chunk   int
	delay   time.Duration
	stallAt int
}

func (b *geoSlowBody) Read(p []byte) (int, error) {
	if len(b.data) == 0 {
		return 0, io.EOF
	}
	if len(b.data) <= b.stallAt {
		<-b.ctx.Done()
		return 0, b.ctx.Err()
	}
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-time.After(b.delay):
		size := b.chunk
		if len(b.data) < 2*size {
			size = len(b.data)
		}
		n := copy(p, b.data[:size])
		b.data = b.data[n:]
		return n, nil
	}
}

func TestGeoTimeouts(t *testing.T) {
	data, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Value: strings.Repeat("a", 48) + ".example"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		headers, interval time.Duration
		stall             bool
		elapsed           time.Duration
		message           string
	}{
		{"slow-progress", 0, 11 * time.Second, false, 55 * time.Second, ""},
		{"slow-progress-over-90s", 30 * time.Second, 20 * time.Second, false, 130 * time.Second, ""},
		{"slow-connection", 60 * time.Second, 0, false, 45 * time.Second, "连接地区数据源超时，请更换线路后重试"},
		{"stall-near-end", 0, 11 * time.Second, true, 89 * time.Second, "连续 45 秒未收到地区数据，请重试或更换线路"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
			f := geoFile{"GeoSite", C.Path.GeoSite(), "https://github.com/test", true}
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				j := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel}
				e.geo = j
				defer func() { e.geo = nil }()
				client := &http.Client{Transport: geoRoundTrip(func(req *http.Request) (*http.Response, error) {
					select {
					case <-time.After(tc.headers):
					case <-req.Context().Done():
						return nil, req.Context().Err()
					}
					b := &geoSlowBody{ctx: req.Context(), data: data, chunk: len(data) / 5, delay: tc.interval}
					if tc.stall {
						b.stallAt = len(data) - 4*b.chunk
					}
					return &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Body: io.NopCloser(b)}, nil
				})}
				start := time.Now()
				e.runGeo(ctx, j, []geoFile{f}, client)
				elapsed := time.Since(start)
				t.Logf("elapsed %v, %d/%d bytes, %s %s", elapsed, j.status.Received, len(data), j.status.Phase, j.status.Message)
				if elapsed != tc.elapsed || j.status.Message != tc.message {
					t.Fail()
				}
				if tc.message == "" {
					if j.status.Phase != "done" || !f.valid(f.path) || j.status.Received != int64(len(data)) {
						t.Error("slow file not installed")
					}
				} else {
					if j.status.Phase != "failed" {
						t.Error("expected a stalled download to fail")
					}
					if _, err := os.Stat(f.path); !os.IsNotExist(err) {
						t.Error("partial database published")
					}
				}
				if tmp, _ := filepath.Glob(filepath.Join(filepath.Dir(f.path), ".luma-geo-*")); len(tmp) > 0 {
					t.Error("staging file leaked")
				}
			})
		})
	}
}
