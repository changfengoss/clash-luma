package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"time"
)

// Failure categories are a closed set. Never persist a download error message,
// profile name, node, subscription URL, or response body in this sidecar.
type updateStatus struct {
	Fetching  bool   `json:"fetching,omitempty"`
	Retry     int64  `json:"retry,omitempty"`
	FailedAt  int64  `json:"failedAt,omitempty"`
	Failures  int    `json:"failures,omitempty"`
	Failure   string `json:"failure,omitempty"`
	Scheduled bool   `json:"scheduledFailure,omitempty"`
}

type fetchError struct{ category, message string }

func (err *fetchError) Error() string { return err.message }

func connectionError(err error) error {
	var dns *net.DNSError
	var timeout net.Error
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.As(err, &certificate):
		return &fetchError{"certificate", "订阅服务器证书校验失败"}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return &fetchError{"timeout", "订阅下载超时"}
	case errors.As(err, &dns):
		return &fetchError{"dns", "无法解析订阅服务器地址"}
	default:
		return &fetchError{"network", "下载失败，请检查网络与订阅地址"}
	}
}

func responseError(status int) error {
	switch status {
	case 401, 403, 410:
		return &fetchError{"access", "订阅已失效或无访问权限"}
	case 404:
		return &fetchError{"address", "找不到订阅地址"}
	case 429:
		return &fetchError{"rate", "订阅请求过于频繁"}
	}
	return &fetchError{"server", "订阅服务器未返回有效响应"}
}

func validFailure(code string) bool {
	switch code {
	case "network", "timeout", "dns", "certificate", "access", "address", "rate", "server", "format", "policy", "apply":
		return true
	}
	return false
}

func failureCategory(err error, applying bool) string {
	var f *fetchError
	switch {
	case errors.Is(err, errStoreNode), errors.Is(err, errMissingEndpoint), errors.Is(err, errStoreRoute), errors.Is(err, errStoreGuard):
		return "policy"
	case errors.As(err, &f) && validFailure(f.category):
		return f.category
	case applying:
		return "apply"
	default:
		return "network"
	}
}

func (s updateStatus) failed(code string, auto bool, now int64) updateStatus {
	n := min(999, s.Failures+1)
	minutes := 15 << min(2, n-1)
	return updateStatus{Failure: code, FailedAt: now, Failures: n, Retry: now + int64(minutes)*60, Scheduled: auto || s.Scheduled}
}

const updateFile = "update-state.json"

type failureRecord struct {
	Updated int64        `json:"updated"`
	Status  updateStatus `json:"status"`
}

func (e *Engine) loadFailures() {
	b, err := e.readProfile(updateFile)
	if err != nil {
		return
	}
	defer clear(b)
	var records map[string]failureRecord
	if json.Unmarshal(b, &records) != nil {
		return
	}
	now := time.Now().Unix()
	for _, p := range e.profiles.Entries {
		r, ok := records[p.ID]
		s := r.Status
		if !ok || p.URL == "" || p.Updated != r.Updated || !validFailure(s.Failure) || s.Failures < 1 || s.Failures > 999 || s.FailedAt < 1 || s.FailedAt > now+60 || s.Retry < s.FailedAt || s.Retry > now+3660 {
			continue
		}
		s.Fetching = false
		e.updates[p.ID] = s
	}
}

// Called under the engine lock. Delivery is coalesced and never blocks a
// config commit. Android reads only the number of scheduled failures.
func (e *Engine) persistFailures() {
	out := make(map[string]failureRecord)
	for _, p := range e.profiles.Entries {
		s := e.updates[p.ID]
		if s.Failure != "" && p.URL != "" {
			s.Fetching = false
			out[p.ID] = failureRecord{Updated: p.Updated, Status: s}
		}
	}
	if err := e.writeProfile(updateFile, out); err != nil {
		e.events.add("warn", "订阅", "无法保存订阅更新状态")
	}
	select {
	case e.updateEvents <- struct{}{}:
	default:
	}
}

func (e *Engine) clearFailure(id string) {
	s := e.updates[id]
	if s.Fetching {
		e.updates[id] = updateStatus{Fetching: true}
	} else {
		delete(e.updates, id)
	}
	if s.Failure != "" {
		e.persistFailures()
	}
}
func (e *Engine) UpdateEvents() <-chan struct{} { return e.updateEvents }
func (e *Engine) ScheduledFailures() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 0
	for _, s := range e.updates {
		if s.Scheduled && s.Failure != "" {
			count++
		}
	}
	return count
}
