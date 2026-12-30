package device

import (
	"golang.org/x/sys/unix"
	"net"
	"os"
	"os/exec"
	"time"
)

const head = 4

func prefix(buf []byte) {
	buf[3] = unix.AF_INET
	if buf[4]>>4 == 6 {
		buf[3] = unix.AF_INET6
	}
}
func path(id string) string { return "/tmp/luma-" + id }
func listen(id string) (net.Listener, func(), error) {
	dir := path(id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, nil, err
	}
	l, err := net.Listen("unix", dir+"/tun")
	if err != nil {
		_ = os.Remove(dir)
		return nil, nil, err
	}
	return l, func() { _ = os.Remove(dir) }, nil
}
func connect(id string) (net.Conn, error) {
	if os.Geteuid() != 0 {
		return nil, permission
	}
	_ = os.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	return net.DialTimeout("unix", path(id)+"/tun", 4*time.Second)
}
func trusted(conn net.Conn) bool {
	uid, err := peerOwner(conn)
	return err == nil && uid == "0"
}
func elevate(exe, id string) error {
	const command = `on run argv
set toolPath to quoted form of (item 1 of argv)
set sessionID to quoted form of (item 2 of argv)
do shell script toolPath & " --tun-helper " & sessionID with administrator privileges
end run`
	return exec.Command("/usr/bin/osascript", "-e", command, exe, id).Run()
}
