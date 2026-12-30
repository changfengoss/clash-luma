package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/metacubex/mihomo/log"
)

func allowedInterval(hours int) bool {
	switch hours {
	case 0, 1, 6, 12, 24, 72, 168:
		return true
	}
	return false
}

func (e *Engine) due(p Profile, now int64) bool {
	status := e.updates[p.ID]
	return !status.Fetching && p.Hours > 0 && allowedInterval(p.Hours) && validURL(p.URL) && status.Retry <= now && now >= p.Updated+int64(p.Hours)*3600
}

// Download without holding the engine mutex. A concurrent edit or deletion
// invalidates this response, while a change to the selected node is retained.
func (e *Engine) refresh(ctx context.Context, id string, auto bool) (any, error) {
	return e.refreshInFolder(ctx, id, auto, "")
}
func (e *Engine) refreshInFolder(ctx context.Context, id string, auto bool, folder string) (any, error) {
	e.mu.Lock()
	idx := e.profiles.index(id)
	if idx < 0 {
		e.mu.Unlock()
		return nil, errors.New("找不到该配置")
	}
	old := e.profiles.Entries[idx]
	if folder != "" && old.Folder != folder {
		e.mu.Unlock()
		return nil, errFolder
	}
	if !validURL(old.URL) {
		e.mu.Unlock()
		return nil, errors.New("该配置没有 HTTPS 订阅地址")
	}
	if auto && !e.due(old, time.Now().Unix()) {
		e.mu.Unlock()
		return nil, nil
	}
	if e.updates[old.ID].Fetching {
		e.mu.Unlock()
		return nil, errors.New("订阅正在更新")
	}
	current := e.updates[old.ID]
	current.Fetching = true
	e.updates[old.ID] = current
	e.mu.Unlock()
	data, err := e.downloadProfile(ctx, old.URL)
	e.mu.Lock()
	defer e.mu.Unlock()
	current = e.updates[old.ID]
	delete(e.updates, old.ID)
	idx = e.profiles.index(old.ID)
	if idx < 0 {
		return nil, errors.New("配置已删除，未应用下载内容")
	}
	p := e.profiles.Entries[idx]
	if folder != "" && p.Folder != folder || p.Revision != old.Revision || p.URL != old.URL || p.YAML != old.YAML || p.Hours != old.Hours || p.Updated != old.Updated {
		return nil, errors.New("配置已更改，未应用下载内容")
	}
	if ctx.Err() != nil {
		if current.Failure != "" {
			current.Fetching = false
			e.updates[old.ID] = current
		}
		return nil, ctx.Err()
	}
	label := "手动更新"
	if auto {
		label = "定时更新"
	}
	// Refer to a subscription by position in logs, never by URL or user-supplied name.
	label = fmt.Sprintf("%s · 配置 %d", label, idx+1)
	var result any
	if err == nil {
		data.YAML, err = e.keepLocalNodes(p, data.YAML)
	}
	applying := err == nil
	if err == nil {
		result, err = e.changeProfile(Request{Action: "refresh", ID: p.ID, Value: data.YAML, Profile: Profile{Usage: data.Usage}})
	}
	if errors.Is(err, errChangedCatalog) {
		// A tunnel took over while the app was refreshing. Discard stale status too.
		return nil, err
	}
	if err != nil {
		e.updates[old.ID] = current.failed(failureCategory(err, applying), auto, time.Now().Unix())
		e.persistFailures()
		e.events.add("warn", "订阅", label+"失败，已保留原配置")
		return nil, err
	}
	if current.Failure != "" {
		e.persistFailures()
	}
	changed := data.YAML != p.YAML
	if !changed {
		label += " · 内容未变"
	} else {
		label += " · 已更新"
	}
	e.events.add("info", "订阅", label)
	if s, ok := result.(State); ok && !auto {
		s.RefreshChanged = &changed
		return s, nil
	}
	return result, nil
}
func (e *Engine) updateDue(ctx context.Context) {
	e.mu.Lock()
	var ids []string
	now := time.Now().Unix()
	for _, p := range e.profiles.Entries {
		if e.due(p, now) {
			ids = append(ids, p.ID)
		}
	}
	e.mu.Unlock()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		_, _ = e.refresh(ctx, id, true)
	}
}

// SetScheduleOnline only affects scheduled downloads. Packet processing,
// traffic counters and manual operations remain independent of the scheduler.
func (e *Engine) SetScheduleOnline(online bool) {
	e.scheduleMu.Lock()
	defer e.scheduleMu.Unlock()
	if e.scheduleOffline == !online {
		return
	}
	e.scheduleOffline = !online
	if !online {
		if e.scheduleCancel != nil {
			e.scheduleCancel()
		}
		return
	}
	select {
	case e.scheduleWake <- struct{}{}:
	default:
	}
}

func (e *Engine) schedulePass(parent context.Context) {
	e.scheduleMu.Lock()
	if e.scheduleOffline || parent.Err() != nil {
		e.scheduleMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	e.scheduleCancel = cancel
	e.scheduleMu.Unlock()
	defer func() {
		cancel()
		e.scheduleMu.Lock()
		e.scheduleCancel = nil
		e.scheduleMu.Unlock()
	}()
	e.updateDue(ctx)
	if ctx.Err() == nil {
		e.updateSets(ctx)
	}
}

// Background follows the desktop or Android application lifetime. Keep draining the mihomo subscription until UnSubscribe closes it.
func (e *Engine) Background(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	trafficDone := make(chan struct{})
	go func() { defer close(trafficDone); e.collectTraffic(ctx) }()
	sub := log.Subscribe()
	logsDone := make(chan struct{})
	go func() {
		defer close(logsDone)
		for ev := range sub {
			e.events.kernel(ev)
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			e.schedulePass(ctx)
			select {
			case <-e.scheduleWake:
			case <-ticker.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() { cancel(); <-done; <-trafficDone; log.UnSubscribe(sub); <-logsDone }
}
