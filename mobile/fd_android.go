package mobile

import (
	"io"
	"os"
	"runtime/debug"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

var trimming atomic.Bool
var lastTrim atomic.Int64

// Invoked only on memory pressure. Keep collection off the service looper,
// coalesce activity/service callbacks, and never touch connections or secrets.
func TrimMemory() {
	if !trimming.CompareAndSwap(false, true) {
		return
	}
	now := time.Now().Unix()
	if last := lastTrim.Load(); now >= last && now-last < 90 {
		trimming.Store(false)
		return
	}
	lastTrim.Store(now)
	go func() { defer trimming.Store(false); debug.FreeOSMemory() }()
}

type UpdateObserver interface {
	OnFailures(count int)
}

func StartBackground(online bool, observer UpdateObserver) {
	if observer != nil {
		startTasks(online, observer.OnFailures)
	}
}

func SetScheduleOnline(online bool) {
	initLock.Lock()
	defer initLock.Unlock()
	if instance != nil && stopBackground != nil {
		instance.SetScheduleOnline(online)
	}
}

// TunnelObserver posts a failure to the service's main looper. Its callback
// must not block on the packet reader or invoke Stop synchronously.
type TunnelObserver interface {
	OnFailure()
}

// TunnelOpener transfers ownership of a detached descriptor, or returns -1.
type TunnelOpener interface {
	Open() int
}

// StartTunnel lets the service establish routes after core initialization.
func StartTunnel(opener TunnelOpener, observer TunnelObserver) error {
	if instance == nil || opener == nil || observer == nil {
		return os.ErrInvalid
	}
	return instance.StartAndroidVPN(func() (io.ReadWriteCloser, error) {
		return tunnelDevice(opener.Open(), observer)
	})
}

// A nonblocking FD lets the Go runtime wake a pending read on Close.
func tunnelDevice(fd int, observer TunnelObserver) (io.ReadWriteCloser, error) {
	if fd < 0 {
		return nil, os.ErrInvalid
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "vpn")
	if instance == nil || observer == nil {
		_ = file.Close()
		return nil, os.ErrInvalid
	}
	return &observedTunnel{ReadWriteCloser: file, failed: observer.OnFailure}, nil
}

// StartFD takes an already established replacement during recovery.
func StartFD(fd int, observer TunnelObserver) error {
	device, err := tunnelDevice(fd, observer)
	if err != nil {
		return err
	}
	return instance.StartVPN(device)
}

// AppOwner resolves numeric tunnel socket tuples using the platform VPN API.
type AppOwner interface {
	Resolve(protocol int, src string, sp int, dst string, dp int) string
}

func SetAppOwner(owner AppOwner) {
	initLock.Lock()
	defer initLock.Unlock()
	if instance != nil && owner != nil {
		instance.SetAppOwner(owner.Resolve)
	}
}
