package engine

import (
	"context"
	"errors"
	"slices"
	"time"
)

type setKey struct{ profile, name, url string }

func (e *Engine) setDue(s localSet, key setKey, now time.Time) bool {
	return !s.Disabled && s.Hours > 0 && allowedInterval(s.Hours) && validURL(s.URL) &&
		now.Unix() >= s.Updated+int64(s.Hours)*3600 && !now.Before(e.setRetry[key])
}

// The background worker runs sequentially. Recheck the revision on return
// from every download so a draft applied during a fetch always wins.
func (e *Engine) updateSets(ctx context.Context) {
	e.mu.Lock()
	now := time.Now()
	var due []setKey
	for k, t := range e.setRetry {
		if !now.Before(t) {
			delete(e.setRetry, k)
		}
	}
	for _, p := range e.profiles.Entries {
		for _, s := range p.Policy.Sets {
			k := setKey{p.ID, s.Name, s.URL}
			if e.setDue(s, k, now) {
				due = append(due, k)
			}
		}
	}
	e.mu.Unlock()
	for _, k := range due {
		if ctx.Err() != nil {
			return
		}
		e.refreshSet(ctx, k)
	}
}

func (e *Engine) refreshSet(ctx context.Context, k setKey) {
	_, _ = e.syncSet(ctx, k, nil)
}

func (e *Engine) syncSet(ctx context.Context, k setKey, manual *uint64) (any, error) {
	stale := errChangedCatalog
	e.mu.Lock()
	idx := e.profiles.index(k.profile)
	if idx < 0 {
		e.mu.Unlock()
		return nil, stale
	}
	p := e.profiles.Entries[idx]
	i := slices.IndexFunc(p.Policy.Sets, func(s localSet) bool { return s.Name == k.name && s.URL == k.url })
	if i < 0 || manual == nil && !e.setDue(p.Policy.Sets[i], k, time.Now()) || manual != nil && (*manual != p.Revision || p.ID != e.profiles.Current) {
		e.mu.Unlock()
		return nil, stale
	}
	revision := p.Revision
	e.mu.Unlock()

	data, err := e.download(ctx, k.url)
	var entries []string
	if err == nil {
		entries, err = setEntries(data.YAML)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	idx = e.profiles.index(k.profile)
	if idx < 0 || manual == nil && ctx.Err() != nil || manual != nil && e.profiles.Current != k.profile {
		return nil, stale
	}
	p = e.profiles.Entries[idx]
	if p.Revision != revision || i >= len(p.Policy.Sets) {
		return nil, stale
	}
	current := p.Policy.Sets[i]
	if current.Name != k.name || current.URL != k.url || manual == nil && !e.setDue(current, k, time.Now()) {
		return nil, stale
	}
	changed := !slices.Equal(current.Entries, entries)
	if err == nil {
		current.Updated = time.Now().Unix()
		current.Entries = entries
		p.Policy.Sets = slices.Clone(p.Policy.Sets)
		p.Policy.Sets[i] = current
		c := e.profiles
		c.Entries = slices.Clone(c.Entries)
		active := p.ID == c.Current && e.active != nil
		if changed {
			cfg, problem := e.prepareChange(&p, active)
			err = problem
			if err == nil {
				p.Revision++
				c.Entries[idx] = p
				err = e.commit(c)
				if err == nil && active {
					e.apply(cfg, p)
				} else {
					release(cfg)
				}
			}
		} else {
			c.Entries[idx] = p
			err = e.commit(c)
		}
	}
	if err != nil {
		e.setRetry[k] = time.Now().Add(15 * time.Minute)
		if manual != nil {
			return nil, errors.New("规则集更新失败，已保留上次内容")
		}
		e.events.add("warn", "规则集", "定时更新失败，保留上次内容，15 分钟后重试")
		return nil, err
	}
	delete(e.setRetry, k)
	if manual != nil {
		return map[string]any{"ok": true, "revision": p.Revision}, nil
	}
	if changed {
		e.events.add("info", "规则集", "已更新本地规则集")
	} else {
		e.events.add("info", "规则集", "定时检查完成，内容未变")
	}
	return nil, nil
}
