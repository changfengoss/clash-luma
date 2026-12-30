package device

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// The resident service accepts two fixed operations over local IPC. Neither
// profiles, command lines nor route settings cross this privilege boundary.
const (
	probeService byte = 'P'
	attachTun    byte = 'T'
	ready        byte = 1
	occupied     byte = 2
)

var (
	errService = errors.New("无法连接 TUN 常驻服务，请检查权限或在偏好设置中重新安装")
	errBusy    = errors.New("另一个 Luma 实例正在使用 TUN")
)

func requestService(c net.Conn, op byte) (bool, error) {
	defer c.SetDeadline(time.Time{})
	limit := 2 * time.Second
	if op == attachTun {
		limit = 25 * time.Second
	}
	c.SetDeadline(time.Now().Add(limit))
	if n, err := c.Write([]byte{'L', 'T', 1, op}); err != nil || n != 4 {
		return false, errService
	}
	var b [1]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return false, errService
	}
	switch b[0] {
	case ready:
		return false, nil
	case occupied:
		return true, nil
	default:
		return false, errService
	}
}

type broker struct {
	active atomic.Bool
	serve  func(net.Conn) error
}

func (b *broker) handle(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var msg [4]byte
	if _, err := io.ReadFull(c, msg[:]); err != nil || string(msg[:3]) != "LT\x01" {
		return
	}
	if msg[3] != probeService && msg[3] != attachTun {
		return
	}
	// A slow status reader must never reserve the only tunnel slot.
	if msg[3] == probeService {
		status := byte(ready)
		if b.active.Load() {
			status = occupied
		}
		c.Write([]byte{status})
		return
	}
	if !b.active.CompareAndSwap(false, true) {
		c.Write([]byte{occupied})
		return
	}
	defer b.active.Store(false)
	c.SetDeadline(time.Time{})
	_ = b.serve(c)
}

func (b *broker) run(ctx context.Context, l net.Listener, authorized func(net.Conn) bool) error {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ctx, func() { l.Close() })
	var wg sync.WaitGroup
	defer func() { cancel(); stop(); l.Close(); wg.Wait() }()
	slots := make(chan struct{}, 16)
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if !authorized(c) {
			c.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			stop := context.AfterFunc(ctx, func() { c.Close() })
			defer stop()
			b.handle(c)
		}()
	}
}
