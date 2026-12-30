package engine

import (
	"errors"
	"maps"
	"os"
	"time"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

type geoSchedule struct {
	ID    string `json:"id"`
	Group string `json:"group"`
	Value string `json:"value,omitempty"`
}

type geoAsset struct {
	Name     string `json:"name"`
	Format   string `json:"format"`
	Required bool   `json:"required"`
	Ready    bool   `json:"ready"`
	Size     int64  `json:"size,omitempty"`
	Updated  int64  `json:"updated,omitempty"`
	Saved    int64  `json:"saved,omitempty"`
	Total    int64  `json:"total,omitempty"`
}

var errGeoBusy = errors.New("地区库正在下载，请先在地区库管理中暂停或等待完成")

func (j *geoJob) busy() bool {
	if j == nil {
		return false
	}
	switch j.status.Phase {
	case "done", "failed", "paused", "cancelled":
		return false
	}
	return true
}

func allAssets(raw *config.RawConfig) []geoFile {
	u := config.DefaultRawConfig().GeoXUrl
	ip := geoFile{"GeoIP", C.Path.MMDB(), u.Mmdb, false}
	if raw.GeodataMode {
		ip = geoFile{"GeoIP", C.Path.GeoIP(), u.GeoIp, true}
	}
	return []geoFile{ip, {"GeoSite", C.Path.GeoSite(), u.GeoSite, true}, {"ASN", C.Path.ASN(), u.ASN, false}}
}

func describeAsset(f geoFile, required []geoFile) geoAsset {
	a := geoAsset{Name: f.name, Format: "MMDB", Ready: f.valid(f.path)}
	if f.dat {
		a.Format = "DAT"
	}
	for _, req := range required {
		if req.path == f.path {
			a.Required = true
		}
	}
	if info, err := os.Stat(f.path); err == nil && a.Ready {
		a.Size = info.Size()
		a.Updated = info.ModTime().Unix()
	}
	p := f.partial()
	a.Saved, a.Total = p.Size, p.Total
	return a
}

func chooseAssets(files, required []geoFile, choice string, now time.Time) ([]geoFile, error) {
	var result []geoFile
	for _, f := range files {
		switch choice {
		case "due":
			// Automatic updates never fetch an unrelated or absent asset.
			info, err := os.Stat(f.path)
			if err != nil || now.Sub(info.ModTime()) < 7*24*time.Hour {
				continue
			}
			for _, r := range required {
				if r.path == f.path {
					result = append(result, f)
				}
			}
		case "missing":
			for _, r := range required {
				if r.path == f.path && !f.valid(f.path) {
					result = append(result, f)
				}
			}
		case f.name:
			return []geoFile{f}, nil
		}
	}
	if choice != "missing" && choice != "due" {
		return nil, errGeoRoute
	}
	return result, nil
}

func (e *Engine) updateGeoPolicy(p Profile, r Request) (any, error) {
	c := e.profiles
	c.GeoAuto = maps.Clone(c.GeoAuto)
	if r.Enabled {
		if c.GeoAuto == nil {
			c.GeoAuto = make(map[string]*geoSchedule)
		}
		c.GeoAuto[p.ID] = &geoSchedule{ID: p.ID, Group: r.Group, Value: r.Value}
	} else {
		delete(c.GeoAuto, p.ID)
	}
	if err := e.commit(c); err != nil {
		return nil, err
	}
	if e.geo != nil && e.geo.automatic {
		e.clearGeo()
	}
	e.scheduleGeo(30 * time.Second)
	return r.Enabled, nil
}

func (e *Engine) scheduleGeo(delay time.Duration) {
	if e.geoTimer != nil {
		e.geoTimer.Stop()
		e.geoTimer = nil
	}
	if !e.library || e.active == nil || e.linkDown {
		return
	}
	auto := e.profiles.GeoAuto[e.profiles.Current]
	if auto == nil || auto.ID != e.profiles.Current || e.mobile && !e.wifiReady {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.geoTimer != timer {
			return
		}
		e.geoTimer = nil
		if e.profiles.GeoAuto[e.profiles.Current] != auto || e.active == nil || e.linkDown || e.mobile && !e.wifiReady {
			return
		}
		e.scheduleGeo(6 * time.Hour)
		if e.geo.busy() || e.geo != nil && e.geo.status.Phase == "paused" {
			return
		}
		p := e.profiles.active()
		if _, err := e.geoRequest(Request{Action: "geoFetch", ID: p.ID, Revision: &p.Revision, Group: auto.Group, Value: auto.Value, Asset: "due", scheduled: true}, p); err != nil {
			e.events.add("warn", "地区库", "自动更新未完成，请检查下载线路")
		}
	})
	e.geoTimer = timer
}

// The OS decides whether a Wi-Fi path is unmetered. Unknown is ineligible.
func (e *Engine) SetWifiReady(ready bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.mobile || e.wifiReady == ready {
		return
	}
	e.wifiReady = ready
	if !ready && e.geo != nil && e.geo.automatic && e.geo.busy() {
		e.clearGeo()
	}
	e.scheduleGeo(30 * time.Second)
}

func (e *Engine) pauseManagedGeo() {
	if j := e.geo; j != nil && j.managed && j.busy() {
		j.cancel()
		j.status.Phase = "waiting"
	}
}

func (e *Engine) resumeManagedGeo() {
	j := e.geo
	if j == nil || j.status.Phase != "waiting" {
		return
	}
	if j.automatic && e.mobile && !e.wifiReady {
		e.clearGeo()
		return
	}
	if e.geoRetry != nil {
		e.geoRetry.Stop()
	}
	var retry *time.Timer
	retry = time.AfterFunc(2*time.Second, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if retry != e.geoRetry || e.geo != j || e.linkDown || e.active == nil || !j.current(e.profiles) || j.status.Phase != "waiting" {
			return
		}
		e.geoRetry = nil
		j.status.Phase = "paused"
		if result, err := e.geoRequest(j.request, e.profiles.active()); err != nil {
			j.status.Phase = "failed"
			j.status.Message = err.Error()
		} else if status, ok := result.(geoProgress); ok && status.Phase == "done" {
			j.status.Phase = "done"
		}
	})
	e.geoRetry = retry
}
