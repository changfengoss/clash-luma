//go:build windows || darwin || linux

package device

import (
	"context"
	"net"
)

// Status never requests elevation or opens a network interface.
func Status() (installed, running, busy bool, err error) {
	installed, err = registered()
	if err != nil {
		return false, false, false, errService
	}
	if !installed {
		return
	}
	c, problem := dialResident()
	if problem != nil {
		return true, false, false, nil
	}
	defer c.Close()
	busy, problem = requestService(c, probeService)
	return true, problem == nil, busy, nil
}

func attachResident(ctx context.Context) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c, err := dialResident()
	if err != nil {
		return nil, errService
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	busy, err := requestService(c, attachTun)
	if !stop() || ctx.Err() != nil {
		c.Close()
		return nil, context.Canceled
	}
	if busy || err != nil {
		c.Close()
		if busy {
			return nil, errBusy
		}
		return nil, failed
	}
	return c, nil
}
