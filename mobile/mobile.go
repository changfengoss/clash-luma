// Package mobile exposes only strings and byte slices to gomobile.
package mobile

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"luma.local/client/internal/engine"
)

var instance *engine.Engine
var initLock sync.Mutex
var active atomic.Pointer[packetDevice]

var stopBackground func()

// ConfigureSecure is only called by native code after local consent.
func ConfigureSecure(dir string, key []byte, store bool) error {
	initLock.Lock()
	defer initLock.Unlock()
	if instance == nil {
		debug.SetMemoryLimit(32 << 20)
		var err error
		instance, err = openLibrary(dir, key, store)
		if err != nil {
			return err
		}
	}
	return nil
}

// The observer hands off to the native main queue; it never receives the
// profile, URL or raw network error. It must not call back into the core.
func startTasks(online bool, notify func(int)) {
	initLock.Lock()
	defer initLock.Unlock()
	if instance == nil || stopBackground != nil {
		return
	}
	e := instance
	e.SetScheduleOnline(online)
	ctx, cancel := context.WithCancel(context.Background())
	stop := e.Background(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		last := -1
		for {
			count := e.ScheduledFailures()
			if count != last && ctx.Err() == nil {
				notify(count)
				last = count
			}
			select {
			case <-ctx.Done():
				return
			case <-e.UpdateEvents():
			}
		}
	}()
	stopBackground = func() { cancel(); stop(); <-done }
}

func PauseBackground() {
	initLock.Lock()
	defer initLock.Unlock()
	if stopBackground != nil {
		stopBackground()
		stopBackground = nil
	}
}

func Call(body string) string {
	if instance == nil {
		return `{"error":"内核未初始化"}`
	}
	return instance.Call(body)
}

func TakeVPNStartup() bool { return instance != nil && instance.TakeVPNStartup() }

func Stop() {
	if instance != nil {
		instance.Stop()
	}
	active.Store(nil)
}

// iOS uses NEPacketTunnelFlow, which passes raw IP packets via public APIs.
var packetSerial atomic.Int64

type packetDevice struct {
	serial  int64
	in, out chan []byte
	done    chan struct{}
	once    sync.Once
}

func (d *packetDevice) Close() error {
	d.once.Do(func() { close(d.done) })
	return nil
}
func (d *packetDevice) Read(b []byte) (int, error) {
	select {
	case <-d.done:
		return 0, os.ErrClosed
	case p := <-d.in:
		return copy(b, p), nil
	}
}
func (d *packetDevice) Write(p []byte) (int, error) {
	select {
	case <-d.done:
		return 0, os.ErrClosed
	case d.out <- bytes.Clone(p):
		return len(p), nil
	}
}

var _ io.ReadWriteCloser = (*packetDevice)(nil)

func StartPackets() error {
	if instance == nil {
		return os.ErrInvalid
	}
	device := &packetDevice{serial: packetSerial.Add(1), in: make(chan []byte, 128), out: make(chan []byte, 128), done: make(chan struct{})}
	if err := instance.StartVPN(device); err != nil {
		return err
	}
	active.Store(device)
	return nil
}
func Input(packet []byte) {
	d := active.Load()
	if d == nil || len(packet) == 0 || len(packet) > 1400 {
		return
	}
	select {
	case d.in <- bytes.Clone(packet):
	case <-d.done:
	default: // Drop on backpressure instead of blocking the Network Extension.
	}
}
func Output() []byte {
	d := active.Load()
	if d == nil {
		return nil
	}
	select {
	case <-d.done:
		return nil
	case p := <-d.out:
		return p
	}
}

// PacketSession binds the iOS writer to one tunnel, including across fast restarts.
func PacketSession() int64 {
	if d := active.Load(); d != nil {
		return d.serial
	}
	return 0
}

// OutputBatch waits only for the first packet. Each frame has a big-endian
// 16-bit length. A bounded drain amortizes gomobile and NEPacketTunnelFlow calls.
func OutputBatch(serial int64) []byte {
	d := active.Load()
	if serial == 0 || d == nil || d.serial != serial {
		return nil
	}
	var packet []byte
	select {
	case <-d.done:
		return nil
	case packet = <-d.out:
	}
	n := min(15, len(d.out))
	buf := make([]byte, 0, len(packet)+2+n*256)
	for {
		if len(packet) == 0 || len(packet) > 1400 {
			return nil
		}
		buf = binary.BigEndian.AppendUint16(buf, uint16(len(packet)))
		buf = append(buf, packet...)
		if n == 0 {
			break
		}
		select {
		case packet = <-d.out:
			n--
		default:
			return buf
		}
	}
	if active.Load() != d {
		return nil
	}
	return buf
}

func SetWifiReady(ready bool) {
	if instance != nil {
		instance.SetWifiReady(ready)
	}
}

func SetTransport(kind string) {
	if instance != nil {
		instance.SetTransport(0, kind)
	}
}

func NetworkUnavailable() {
	if instance != nil {
		instance.NetworkUnavailable()
	}
}

// NetworkChanged refreshes the resolver after a mobile path change or wake.
func NetworkChanged() {
	if instance != nil {
		instance.NetworkChanged()
	}
}
