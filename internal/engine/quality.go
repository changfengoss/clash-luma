package engine

import (
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// Network-specific measurements live only for this policy and uplink.
// Keep a bounded rolling window and never save node names to a history file.
const sampleWindow = 12
const roundLimit = 24

type quality struct {
	Score   int  `json:"score"`
	Success int  `json:"success"`
	Jitter  int  `json:"jitter"`
	Count   int  `json:"count"`
	Cooling bool `json:"cooling,omitempty"`
}
type track struct {
	measuredAt int64
	samples    []int
	until      time.Time
}

func (t *track) add(ms int, now time.Time) quality {
	t.measuredAt = now.Unix()
	if len(t.samples) == sampleWindow {
		t.samples = t.samples[1:]
	}
	if ms <= 0 && len(t.samples) > 0 && t.samples[len(t.samples)-1] <= 0 {
		t.until = now.Add(2 * time.Minute)
	}
	if ms > 0 {
		t.until = time.Time{}
	}
	t.samples = append(t.samples, ms)
	return t.summary(now)
}
func (t *track) summary(now time.Time) quality {
	q := quality{Count: len(t.samples), Cooling: now.Before(t.until)}
	total, good, prev, jitter := 0, 0, 0, 0
	for _, ms := range t.samples {
		if ms <= 0 {
			continue
		}
		if prev > 0 {
			jitter += max(ms, prev) - min(ms, prev)
		}
		total += ms
		good++
		prev = ms
	}
	if good == 0 {
		return q
	}
	q.Jitter = jitter / max(1, good-1)
	q.Success = good * 100 / q.Count
	// Availability carries half the score. Average delay contributes up to
	// 30 points (300 ms), mean consecutive variation up to 20 (80 ms).
	q.Score = (q.Success+1)/2 + max(0, 30-total/good/10) + max(0, 20-q.Jitter/4)
	return q
}

func (w *monitor) matches(name string) bool {
	if w == nil || w.Region == "" {
		return true
	}
	code := nodeRegion(name)
	return code == w.Region || slices.Contains(w.ExtraRegions, code)
}
func (w *monitor) validTargets() bool {
	if primaryURL(w.Target) == "" || len(w.ExtraRegions) > 7 || w.Region == "" && len(w.ExtraRegions) > 0 {
		return false
	}
	for i, code := range w.ExtraRegions {
		if code == "" || !validRegion(code) || code == w.Region || slices.Contains(w.ExtraRegions[:i], code) {
			return false
		}
	}
	return true
}

// Prioritize the current node and the previous round's challenger, then
// rotate through the rest. A dead group can retry without being locked out.
func (s *smartState) sample(nodes []C.Proxy, current string, now time.Time) []C.Proxy {
	return s.sampleLimit(nodes, current, now, roundLimit)
}
func (s *smartState) sampleLimit(nodes []C.Proxy, current string, now time.Time, limit int) []C.Proxy {
	pool := make(map[string]C.Proxy, len(nodes))
	for _, n := range nodes {
		pool[n.Name()] = n
	}
	for name := range s.history {
		if pool[name] == nil {
			delete(s.history, name)
		}
	}
	out := make([]C.Proxy, 0, min(len(nodes), limit))
	take := func(name string) {
		if n := pool[name]; n != nil {
			if t := s.history[name]; t != nil && now.Before(t.until) && name != current && s.retries == 0 {
				return
			}
			out = append(out, n)
			delete(pool, name)
		}
	}
	take(current)
	take(s.candidate)
	for i := 0; i < len(nodes) && len(out) < limit; i++ {
		idx := s.cursor % len(nodes)
		s.cursor = (idx + 1) % len(nodes)
		take(nodes[idx].Name())
	}
	if len(out) == 0 {
		return nodes[:min(len(nodes), limit)]
	}
	return out
}

func (s *smartState) record(b *batchStatus, current string, now time.Time) {
	if s.history == nil {
		s.history = map[string]*track{}
	}
	b.Quality = make(map[string]quality, len(b.Times))
	// An outage shared by all candidates says nothing about their relative
	// quality. Do not penalize an entire subscription for the access network.
	for name, ms := range b.Times {
		t := s.history[name]
		if t == nil {
			t = &track{}
			s.history[name] = t
		}
		if b.Fastest != "" {
			t.add(ms, now)
		}
	}
	for name, t := range s.history {
		if len(t.samples) > 0 {
			b.Quality[name] = t.summary(now)
		}
	}
	for name, ms := range b.Times {
		if ms <= 0 {
			continue
		}
		best := b.Best
		diff := b.Quality[name].Score - b.Quality[best].Score
		if best == "" || diff > 0 || diff == 0 && (name == current || best != current && (ms < b.Times[best] || ms == b.Times[best] && name < best)) {
			b.Best = name
		}
	}
}
