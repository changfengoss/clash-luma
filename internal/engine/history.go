package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Keep daily byte counts separate from the subscription quota reported by the provider.
// All access is serialized by the engine mutex, including profile changes.
type trafficDay struct {
	Date string `json:"date"`
	Up   int64  `json:"up"`
	Down int64  `json:"down"`
}
type trafficHistory struct {
	days          map[string]map[string]trafficDay
	owner         string
	up, down      int64
	dirty, broken bool
}

func (e *Engine) loadHistory() {
	h := &e.traffic
	h.days = nil
	h.broken = false
	b, err := os.ReadFile(filepath.Join(e.dir, "traffic.json"))
	if err == nil {
		err = json.Unmarshal(b, &h.days)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		h.broken = true
		e.events.add("warn", "流量", "无法读取历史统计，保留原文件")
	}
	if h.days == nil {
		h.days = make(map[string]map[string]trafficDay)
	}
	e.pruneDays(time.Now())
}
func (e *Engine) pruneDays(now time.Time) {
	h := &e.traffic
	first := now.AddDate(0, 0, -30).Format(time.DateOnly)
	for id, days := range h.days {
		for d := range days {
			if d < first {
				delete(days, d)
				h.dirty = true
			}
		}
		if len(days) == 0 || e.profiles.index(id) < 0 {
			delete(h.days, id)
			h.dirty = true
		}
	}
}
func (h *trafficHistory) sample(now time.Time, up, down int64) {
	if h.owner != "" {
		deltaUp, deltaDown := max(0, up-h.up), max(0, down-h.down)
		if deltaUp != 0 || deltaDown != 0 {
			days := h.days[h.owner]
			if days == nil {
				days = make(map[string]trafficDay)
				h.days[h.owner] = days
			}
			date := now.Format(time.DateOnly)
			d := days[date]
			d.Date = date
			d.Up += deltaUp
			d.Down += deltaDown
			days[date] = d
			h.dirty = true
		}
	}
	h.up, h.down = up, down
}
func (e *Engine) recordTraffic(flush bool) {
	// The iOS app is a reader. Only its running tunnel samples and flushes.
	if !e.library || (e.shared != nil && e.traffic.owner == "") {
		return
	}
	h := &e.traffic
	now := time.Now()
	up, down := statistic.DefaultManager.Total()
	h.sample(now, up, down)
	if !flush || h.broken {
		return
	}
	e.pruneDays(now)
	if h.dirty {
		if writeJSON(e.dir, "traffic.json", h.days) == nil {
			h.dirty = false
		} else {
			e.events.add("warn", "流量", "写入历史统计失败，稍后重试")
		}
	}
}
func (e *Engine) history(id string) ([]trafficDay, error) { return e.rangeDays(id, 30) }
func (e *Engine) rangeDays(id string, count int) ([]trafficDay, error) {
	if e.shared != nil && e.active == nil {
		e.loadHistory()
	}
	if id == "" || e.profiles.index(id) < 0 {
		return nil, errors.New("配置不存在")
	}
	if e.traffic.broken {
		return nil, errors.New("无法读取 traffic.json，已保留原文件")
	}
	e.recordTraffic(false)
	days := e.traffic.days[id]
	result := make([]trafficDay, count)
	now := time.Now()
	for i := range result {
		date := now.AddDate(0, 0, i-count+1).Format(time.DateOnly)
		result[i] = days[date]
		result[i].Date = date
	}
	return result, nil
}
func (e *Engine) collectTraffic(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			e.mu.Lock()
			e.recordTraffic(true)
			e.mu.Unlock()
		case <-ctx.Done():
			return
		}
	}
}
