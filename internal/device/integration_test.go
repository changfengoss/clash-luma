//go:build !windows && !darwin

package device

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"luma.local/client/internal/engine"
)

// The Linux harness drives the same framed device that a desktop helper
// would use, without creating a system interface or changing any routes.
type fixture struct{ *framed }

func (f fixture) OpenTun() (io.ReadWriteCloser, error) { return f.framed, nil }
func (fixture) ProxyEnabled() bool                     { return false }
func (fixture) SetProxy(int) error                     { return nil }

func TestDesktopTunnelDNS(t *testing.T) {
	app, err := engine.New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	peer := wrap(b)
	defer peer.Close()
	defer app.Stop()
	defer a.Close()
	app.AttachDesktop(fixture{wrap(a)})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	call := func(r engine.Request) engine.State {
		t.Helper()
		data, _ := json.Marshal(r)
		res := app.Call(string(data))
		var state engine.State
		if json.Unmarshal([]byte(res), &state) != nil || !state.Desktop {
			t.Fatal(res)
		}
		return state
	}
	profile := engine.Profile{Name: "fixture", Port: port, YAML: "hosts: {box.test: 192.0.2.7}\nrules: ['MATCH,DIRECT']"}
	call(engine.Request{Action: "save", Profile: profile})
	if s := call(engine.Request{Action: "tun", Enabled: true}); !s.Running || !s.Tun {
		t.Fatal(s)
	}
	// IP/UDP query, as supplied by a device with checksum offload.
	packet := []byte{
		0x45, 0, 0, 54, 0, 1, 0, 0, 64, 17, 0, 0, 10, 63, 0, 1, 10, 63, 0, 2,
		0x98, 0x76, 0, 53, 0, 34, 0, 0,
		0x23, 0x42, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0,
		3, 'b', 'o', 'x', 4, 't', 'e', 's', 't', 0, 0, 1, 0, 1,
	}
	for _, last := range []byte{7, 8} {
		if last == 8 {
			profile.YAML = "hosts: {box.test: 192.0.2.8}\nrules: ['MATCH,DIRECT']"
			if s := call(engine.Request{Action: "save", Profile: profile}); !s.Tun {
				t.Fatal("reload detached interface")
			}
		}
		peer.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := peer.Write(packet); err != nil {
			t.Fatal(err)
		}
		reply, release, err := peer.ReadPacket()
		if err != nil {
			t.Fatal(err)
		}
		if len(reply) < 44 || !bytes.Equal(reply[12:20], []byte{10, 63, 0, 2, 10, 63, 0, 1}) || !bytes.Contains(reply, []byte{192, 0, 2, last}) {
			t.Fatalf("invalid response %x", reply)
		}
		release()
	}
	peer.Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s := call(engine.Request{Action: "state"})
		if !s.Tun {
			if !s.Running || s.Warning == "" {
				t.Fatal(s)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper exit not observed")
		}
		time.Sleep(time.Millisecond)
	}
}
