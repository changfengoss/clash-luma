package mobile

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise the real packet stack and state bridge without a platform VPN,
// network traffic, or a subscription. Long runs are opt-in.
func TestMobileSoak(t *testing.T) {
	raw := os.Getenv("LUMA_SOAK")
	if raw == "" {
		t.Skip("set LUMA_SOAK to a duration, e.g. 10m")
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration < 3*time.Second || duration > 24*time.Hour {
		t.Fatal("LUMA_SOAK must be 3s to 24h")
	}
	runTraffic(t, duration, false)
}

// Replay eight hours of scheduled operations without waiting between packets.
// Only the event schedule is accelerated. Stack I/O, timers and DNS use real time.
func TestEightHourReplay(t *testing.T) {
	if os.Getenv("LUMA_REPLAY") != "1" {
		t.Skip("set LUMA_REPLAY=1 for the full event sequence")
	}
	runTraffic(t, 8*time.Hour, true)
}

func runTraffic(t *testing.T, duration time.Duration, replay bool) {
	t.Helper()
	defer func() { Stop(); instance = nil }()
	if err := ConfigureSecure(t.TempDir(), make([]byte, 32), false); err != nil {
		t.Fatal(err)
	}
	resp := Call(`{"action":"save","profile":{"name":"soak","port":7890,"yaml":"hosts: {box.test: 192.0.2.7}\nrules: [\"MATCH,REJECT\"]"}}`)
	if strings.Contains(resp, "error") {
		t.Fatal(resp)
	}
	start := time.Now()
	var maxHeap uint64
	var count, maxG, starts, refreshes int
	nextRestart, nextRefresh, nextLog := start, start, start
	for {
		now := time.Now()
		if replay {
			now = start.Add(time.Duration(count) * time.Second)
		}
		if now.Sub(start) >= duration {
			break
		}
		if !now.Before(nextRestart) {
			Stop()
			if err := StartPackets(); err != nil {
				t.Fatal(err)
			}
			starts++
			nextRestart = now.Add(45 * time.Second)
		}
		if !now.Before(nextRefresh) {
			NetworkChanged()
			refreshes++
			nextRefresh = now.Add(5 * time.Second)
		}
		packet := query([]byte{10, 63, 0, 2})
		count++
		binary.BigEndian.PutUint16(packet[28:], uint16(count))
		done := make(chan []byte, 1)
		go func() { done <- Output() }()
		Input(packet)
		var state struct {
			Running bool
			Session struct{ Starts, Stops, Refreshes int }
		}
		if err := json.Unmarshal([]byte(Call(`{"action":"state"}`)), &state); err != nil || !state.Running || state.Session.Starts != starts || state.Session.Stops != starts-1 || state.Session.Refreshes != refreshes {
			t.Fatalf("unexpected state after query %d: %+v (%v)", count, state, err)
		}
		select {
		case answer := <-done:
			if len(answer) < 44 || !bytes.Equal(answer[28:30], packet[28:30]) || !bytes.Contains(answer, []byte{192, 0, 2, 7}) {
				t.Fatalf("invalid DNS reply for query %d", count)
			}
		case <-time.After(4 * time.Second):
			t.Fatalf("timeout on query %d", count)
		}
		if !now.Before(nextLog) {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			maxHeap = max(maxHeap, stats.HeapAlloc)
			maxG = max(maxG, runtime.NumGoroutine())
			t.Logf("elapsed=%s queries=%d starts=%d refreshes=%d heapKiB=%d goroutines=%d", time.Since(start).Round(time.Second), count, starts, refreshes, stats.HeapAlloc>>10, runtime.NumGoroutine())
			nextLog = now.Add(15 * time.Second)
			if replay {
				nextLog = now.Add(15 * time.Minute)
			}
		}
		if !replay {
			time.Sleep(100 * time.Millisecond)
		}
	}
	Stop()
	if replay {
		if count != 28800 || starts != 640 || refreshes != 5760 {
			t.Fatal(count, starts, refreshes)
		}
		t.Logf("accelerated event replay wall=%v queries=%d starts=%d refreshes=%d sampledMaxHeapKiB=%d sampledMaxGoroutines=%d", time.Since(start), count, starts, refreshes, maxHeap>>10, maxG)
		return
	}
	t.Logf("completed %s queries=%d starts=%d refreshes=%d sampledMaxHeapKiB=%d sampledMaxGoroutines=%d", duration, count, starts, refreshes, maxHeap>>10, maxG)
}
