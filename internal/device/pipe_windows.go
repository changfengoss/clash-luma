package device

import (
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"time"
)

const head = 0

func prefix([]byte)         {}
func path(id string) string { return `\\.\pipe\Luma-TUN-` + id }
func listen(id string) (net.Listener, func(), error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	// Administrators and SYSTEM may connect. The owner also needs the right
	// to create server pipe instances. go-winio rejects remote clients.
	acl := "D:P(A;;GA;;;BA)(A;;GA;;;SY)(A;;GA;;;" + u.User.Sid.String() + ")"
	l, err := winio.ListenPipe(path(id), &winio.PipeConfig{SecurityDescriptor: acl, InputBufferSize: 256 << 10, OutputBufferSize: 256 << 10})
	return l, func() {}, err
}
func elevate(exe, id string) error {
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	args, _ := windows.UTF16PtrFromString("--tun-helper " + id)
	return windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE)
}
func trusted(net.Conn) bool { return true } // named pipe DACL
func connect(id string) (net.Conn, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, permission
	}
	d := 4 * time.Second
	return winio.DialPipe(path(id), &d)
}
