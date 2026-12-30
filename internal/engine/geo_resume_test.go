package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/geodata/router"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"google.golang.org/protobuf/proto"
)

// A real GeoSite protobuf goes through the production loader and publisher.
// An already installed (but invalid) database must survive every partial.
func TestGeoResume(t *testing.T) {
	for _, kind := range []string{"resume", "ignored", "replaced", "bad-range", "416", "corrupt", "weak", "no-total", "automatic", "stale", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			e, p := geoTestEngine(t, `rules: ["GEOSITE,cn,DIRECT"]`)
			data, err := proto.Marshal(&router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: "CN", Domain: []*router.Domain{{Value: "region-test.example"}}}}})
			if err != nil {
				t.Fatal(err)
			}
			cut := len(data) * 4 / 5
			f := geoFile{"GeoSite", C.Path.GeoSite(), config.DefaultRawConfig().GeoXUrl.GeoSite, true}
			if err = os.WriteFile(f.path, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			j := &geoJob{profile: p.ID, revision: p.Revision, cancel: cancel}
			e.geo = j
			tag := `"v1"`
			calls := 0
			client := &http.Client{Transport: geoRoundTrip(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Header.Get("Accept-Encoding") != "identity" {
					t.Fatal("unexpected compression")
				}
				expectedRange := calls == 2 && kind != "weak" && kind != "no-total" && kind != "stale"
				gotRange := req.Header.Get("Range")
				if expectedRange {
					if gotRange != fmt.Sprintf("bytes=%d-", cut) || req.Header.Get("If-Range") != tag {
						t.Fatal("wrong request", req.Header)
					}
				} else if gotRange != "" || req.Header.Get("If-Range") != "" {
					t.Fatal("unsafe range", req.Header)
				}
				resp := &http.Response{StatusCode: 200, ContentLength: int64(len(data)), Header: make(http.Header)}
				resp.Header.Set("ETag", tag)
				body := data
				if calls == 1 {
					body = body[:cut]
					if kind == "weak" {
						resp.Header.Set("ETag", "W/"+tag)
					}
					if kind == "no-total" {
						resp.ContentLength = -1
						body = []byte("invalid")
					}
				} else if expectedRange && kind != "ignored" {
					resp.StatusCode = 206
					resp.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", cut, len(data)-1, len(data)))
					body = body[cut:]
					resp.ContentLength = int64(len(body))
					switch kind {
					case "replaced":
						resp.Header.Set("ETag", `"v2"`)
					case "416":
						resp.StatusCode = 416
					case "bad-range":
						resp.Header.Set("Content-Range", "bytes 1-20/21")
					}
				}
				resp.Body = io.NopCloser(bytes.NewReader(body))
				if calls == 1 && kind == "cancelled" {
					resp.Body = io.NopCloser(&cancelAfterPrefix{Reader: bytes.NewReader(body), cancel: cancel})
				}
				return resp, nil
			})}
			if kind == "automatic" {
				e.runGeo(ctx, j, []geoFile{f}, client)
				if j.status.Phase != "done" || calls != 2 {
					t.Fatal(j.status, calls)
				}
			} else {
				err = e.fetchGeo(ctx, j, client, f)
				if kind == "no-total" && !errors.Is(err, errGeoInvalid) || kind == "cancelled" && !errors.Is(err, errGeoChanged) ||
					kind != "no-total" && kind != "cancelled" && !errors.Is(err, errGeoInterrupted) {
					t.Fatal("first transfer", err)
				}
				if got, _ := os.ReadFile(f.path); string(got) != "old" {
					t.Fatal("partial became live")
				}
				if kind == "stale" {
					stamp := time.Now().Add(-8 * 24 * time.Hour)
					if err = os.Chtimes(f.path+".part", stamp, stamp); err != nil {
						t.Fatal(err)
					}
				}
				wantCache := kind != "weak" && kind != "no-total" && kind != "stale"
				if cached := geoTestPlan(t, e, p.ID).Partial[f.name]; (cached == int64(cut)) != wantCache {
					t.Fatal("plan did not match cached size", cached)
				}
				if kind == "corrupt" {
					if err = os.WriteFile(f.path+".part", make([]byte, cut), 0600); err != nil {
						t.Fatal(err)
					}
				}
				// A new engine, with no prior job in memory, reuses the same directory.
				next, err := newEngine(e.dir, true, true)
				if err != nil {
					t.Fatal(err)
				}
				defer next.Stop()
				retry, stop := context.WithCancel(context.Background())
				defer stop()
				j = &geoJob{profile: p.ID, revision: p.Revision, cancel: stop}
				next.geo = j
				if err = next.fetchGeo(retry, j, client, f); err != nil {
					t.Fatal(err)
				}
				fallback := kind == "replaced" || kind == "bad-range" || kind == "416" || kind == "corrupt"
				if (calls == 3) != fallback {
					t.Fatal("unexpected fallback", calls)
				}
			}
			if (kind == "resume" || kind == "automatic" || kind == "cancelled") && j.status.Offset != int64(cut) {
				t.Fatal("did not resume", j.status)
			}
			got, err := os.ReadFile(f.path)
			if err != nil || !bytes.Equal(data, got) || j.status.Received != int64(len(data)) {
				t.Fatal("invalid publication", err, j.status)
			}
			for _, suffix := range []string{".part", ".part.json"} {
				if _, err = os.Stat(f.path + suffix); !os.IsNotExist(err) {
					t.Fatal("left partial")
				}
			}
		})
	}
}

type cancelAfterPrefix struct {
	io.Reader
	cancel func()
}

func (r *cancelAfterPrefix) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.cancel()
		return 0, context.Canceled
	}
	return n, err
}
