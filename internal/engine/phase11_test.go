package engine

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFailureJournal(t *testing.T) {
	key := bytes.Repeat([]byte{12}, 32)
	dir := t.TempDir()
	open := func() *Engine {
		e, err := NewProtected(dir, true, key, false)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := open()
	p := scheduled(t, e)
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{}, responseError(403)
	}
	e.updateDue(t.Context())
	if e.ScheduledFailures() != 1 {
		t.Fatal(e.updates)
	}
	for i, m := range []int64{15, 30, 60, 60} {
		s := e.updates[p.ID]
		if s.Failure != "access" || s.Failures != i+1 || s.Retry-s.FailedAt != m*60 || !s.Scheduled {
			t.Fatal(s)
		}
		if i < 3 {
			_, _ = e.refresh(t.Context(), p.ID, false)
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, updateFile))
	if err != nil || bytes.Contains(b, []byte("access")) || bytes.Contains(b, []byte(p.ID)) || bytes.Contains(b, []byte("private-")) {
		t.Fatal("leaked update history", err)
	}
	e = open()
	if e.ScheduledFailures() != 1 || e.due(p, time.Now().Unix()) {
		t.Fatal("lost cooldown", e.updates)
	}
	if s := e.Call(`{"action":"state"}`); strings.Contains(s, "private-address") || !strings.Contains(s, `"failure":"access"`) {
		t.Fatal("bad summary")
	}
	e.download = func(context.Context, string) (subscription, error) { return subscription{YAML: p.YAML}, nil }
	if _, err = e.refresh(t.Context(), p.ID, false); err != nil {
		t.Fatal(err)
	}
	if e.ScheduledFailures() != 0 || len(open().updates) != 0 {
		t.Fatal("stale alert after success")
	}
}

func TestScheduleConnectivity(t *testing.T) {
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	var count atomic.Int32
	began := make(chan struct{})
	e.download = func(ctx context.Context, _ string) (subscription, error) {
		if count.Add(1) == 1 {
			close(began)
			<-ctx.Done()
			return subscription{}, ctx.Err()
		}
		return subscription{YAML: p.YAML}, nil
	}
	e.SetScheduleOnline(false)
	e.schedulePass(t.Context())
	if count.Load() != 0 {
		t.Fatal("offline request")
	}
	stop := e.Background(t.Context())
	defer stop()
	e.SetScheduleOnline(true)
	select {
	case <-began:
	case <-time.After(3 * time.Second):
		t.Fatal("no wakeup")
	}
	e.SetScheduleOnline(false)
	until := time.Now().Add(3 * time.Second)
	for run(Request{Action: "state"}).Profiles[0].Fetching {
		if time.Now().After(until) {
			t.Fatal("offline did not cancel fetch")
		}
		time.Sleep(time.Millisecond * 5)
	}
	if e.ScheduledFailures() != 0 {
		t.Fatal("offline cancellation registered as failure")
	}
	for range 15 {
		e.SetScheduleOnline(true)
	}
	until = time.Now().Add(3 * time.Second)
	for run(Request{Action: "state"}).Profiles[0].Updated == p.Updated {
		if time.Now().After(until) {
			t.Fatal("missed reconnect")
		}
		time.Sleep(time.Millisecond * 5)
	}
	if count.Load() != 2 {
		t.Fatal("duplicate updates")
	}
}

func TestSafeFailureTypes(t *testing.T) {
	for code, err := range map[string]error{
		"access": responseError(410), "rate": responseError(429), "address": responseError(404),
		"server": responseError(502), "timeout": connectionError(context.DeadlineExceeded),
		"dns": connectionError(&net.DNSError{Name: "private.name"}), "network": connectionError(errors.New("private-token")),
		"certificate": connectionError(&tls.CertificateVerificationError{}), "policy": errStoreNode,
	} {
		if failureCategory(err, false) != code || strings.Contains(err.Error(), "private") {
			t.Fatal(code)
		}
	}
	e, _, run := withDesktop(t)
	p := scheduled(t, e)
	e.download = func(context.Context, string) (subscription, error) {
		return subscription{}, errors.New("private-token")
	}
	e.updateDue(t.Context())
	b, _ := os.ReadFile(filepath.Join(e.dir, updateFile))
	if bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("example.org")) {
		t.Fatal("secrets in sidecar")
	}
	p.Hours = 0
	run(Request{Action: "save", ID: p.ID, Profile: p})
	if e.ScheduledFailures() != 0 {
		t.Fatal("stale alert after edit")
	}
	_ = os.WriteFile(filepath.Join(e.dir, updateFile), []byte("malformed"), 0600)
	if again, err := New(e.dir, false); err != nil || len(again.updates) != 0 {
		t.Fatal("bad history prevented startup", err)
	}
}
