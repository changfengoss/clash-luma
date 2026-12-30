package engine

import (
	"context"
	"errors"
	"io"
	"time"
)

// Recovery uses only the installed broker. It never calls the interactive
// OpenTun path, even if the service was removed during a retry.
type tunRecoverer interface {
	RecoverTun(context.Context) (io.ReadWriteCloser, error)
}

type tunRecoveryState struct {
	attempt  int
	attempts []time.Time
	cancel   context.CancelFunc
}

const waitingTun = "TUN 已断开，正在尝试恢复。此期间流量可能直连。"
const exhaustedTun = "TUN 自动恢复已达上限，请检查常驻服务和网络后手动开启。"

func (e *Engine) setTunRecovery(p Profile, enabled bool) (State, error) {
	svc, ok := e.network.(serviceController)
	_, canRecover := e.network.(tunRecoverer)
	if e.mobile || !ok || !canRecover {
		return State{}, errors.New("仅 Windows 和 macOS 支持 TUN 常驻服务")
	}
	if enabled {
		status, err := svc.TunServiceStatus()
		if err != nil || !status.Installed || !status.Running {
			return State{}, errors.New("请先安装并启动 TUN 常驻服务")
		}
	}
	c := e.profiles
	c.TunRecovery = enabled
	if err := e.commit(c); err != nil {
		return State{}, err
	}
	if !enabled {
		e.cancelTunRetry()
	}
	return e.state(p), nil
}

// All state changes are serialized by Engine.mu. Cancellation also closes
// a pending IPC handshake. A late success must release its own interface.
func (e *Engine) cancelTunRetry() {
	r := &e.recovery
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
		r.attempt = 0
		if e.warning == waitingTun {
			e.warning = "TUN 已断开，已取消自动恢复。"
		}
	}
}

func (r *tunRecoveryState) next(now time.Time) time.Duration {
	for len(r.attempts) > 0 && now.Sub(r.attempts[0]) >= 10*time.Minute {
		r.attempts = r.attempts[1:]
	}
	delays := [...]time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}
	if len(r.attempts) >= len(delays) {
		return 0
	}
	r.attempts = append(r.attempts, now)
	return delays[len(r.attempts)-1]
}

func (e *Engine) retryResidentTun() {
	svc, ok := e.network.(tunRecoverer)
	if !ok || !e.profiles.TunRecovery || e.device != nil || e.active == nil || e.recovery.cancel != nil {
		return
	}
	delay := e.recovery.next(time.Now())
	if delay == 0 {
		e.warning = exhaustedTun
		e.events.add("warn", "网络", e.warning)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.recovery.cancel = cancel
	e.recovery.attempt = len(e.recovery.attempts)
	e.warning = waitingTun
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		device, err := svc.RecoverTun(ctx)
		e.finishTunRetry(ctx, device, err)
	}()
}

func (e *Engine) finishTunRetry(ctx context.Context, device io.ReadWriteCloser, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		if device != nil {
			_ = device.Close()
		}
		return
	}
	e.cancelTunRetry()
	if err == nil && device != nil {
		// Use the profile selected now, not the one that was active at disconnect.
		err = e.enableTun(e.profiles.active(), func() (io.ReadWriteCloser, error) {
			d := device
			device = nil // ownership moves to enableTun, including on stack failure
			return d, nil
		})
		if err == nil {
			e.warning = ""
			e.session.TunRestores++
			e.events.add("info", "网络", "已通过常驻服务恢复 TUN")
			return
		}
	}
	if device != nil {
		_ = device.Close()
	}
	e.retryResidentTun()
}
