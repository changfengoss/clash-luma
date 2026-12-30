package device

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Only the packaged root-owned unit and executable can be enabled. The GUI
// never runs elevated and never supplies an executable path, route or config.
const systemBinary = "/usr/bin/luma"
const template = "/usr/lib/systemd/system/luma-tun@.socket"
const head = 0

func prefix([]byte) {}
func ownerID(s string) (uint32, error) {
	id, err := strconv.ParseUint(s, 10, 32)
	if err != nil || id == 0 || id >= 4294967295 || strconv.FormatUint(id, 10) != s {
		return 0, permission
	}
	return uint32(id), nil
}
func socketPath(uid uint32) string { return fmt.Sprintf("/run/luma-tun-%d.sock", uid) }
func unitName(uid uint32) string   { return fmt.Sprintf("luma-tun@%d.socket", uid) }
func registered() (bool, error) {
	uid := uint32(os.Getuid())
	for _, p := range []string{socketPath(uid), "/etc/systemd/system/sockets.target.wants/" + unitName(uid)} {
		if _, err := os.Lstat(p); err == nil {
			return true, nil
		} else if !os.IsNotExist(err) {
			return false, err
		}
	}
	return false, nil
}
func peerIs(c net.Conn, uid uint32) bool {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return false
	}
	var valid bool
	err = raw.Control(func(fd uintptr) {
		peer, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		valid = e == nil && peer.Pid > 0 && peer.Uid == uid
	})
	return err == nil && valid
}
func dialResident() (net.Conn, error) {
	c, err := net.DialTimeout("unix", socketPath(uint32(os.Getuid())), 2*time.Second)
	if err != nil {
		return nil, err
	}
	if !peerIs(c, 0) {
		c.Close()
		return nil, permission
	}
	return c, nil
}
func Open() (io.ReadWriteCloser, error) {
	if ok, _ := registered(); !ok {
		return nil, errors.New("请先使用 Linux DEB 版，在偏好设置中安装 TUN 服务")
	}
	if !resolvedReady() {
		return nil, errors.New("Linux TUN 需要 systemd-resolved 和本机 127.0.0.53 DNS 存根")
	}
	return OpenResident()
}

func Manage(install bool) error {
	installed, running, busy, err := Status()
	if err != nil {
		return err
	}
	if busy {
		return errBusy
	}
	if installed == install && (!install || running) {
		return nil
	}
	for _, path := range []string{systemBinary, template, "/usr/bin/pkexec", "/run/systemd/system"} {
		if _, err := os.Stat(path); err != nil {
			return errors.New("请安装 Luma DEB 包、systemd 和 pkexec，并使用图形桌面会话")
		}
	}
	if install && !resolvedReady() {
		return errors.New("请先启用 systemd-resolved 并使用本机 127.0.0.53 DNS 存根")
	}
	action := "remove"
	if install {
		action = "install"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "/usr/bin/pkexec", systemBinary, "-tun-helper", action).Run() != nil {
		return permission
	}
	installed, running, _, err = Status()
	if err != nil || installed != install || running != install {
		return errService
	}
	return nil
}

func Helper(action string) error {
	if os.Geteuid() != 0 {
		return permission
	}
	if user, ok := strings.CutPrefix(action, "resident:"); ok {
		uid, err := ownerID(user)
		if err != nil || os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
			return permission
		}
		inherited := os.NewFile(3, "systemd")
		if inherited == nil {
			return permission
		}
		l, err := net.FileListener(inherited)
		inherited.Close()
		if err != nil {
			return err
		}
		defer l.Close()
		if l.Addr().Network() != "unix" || l.Addr().String() != socketPath(uid) {
			return permission
		}
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer cancel()
		b := broker{serve: serveTun}
		return b.run(ctx, l, func(c net.Conn) bool { return peerIs(c, uid) })
	}
	uid, err := ownerID(os.Getenv("PKEXEC_UID"))
	if err != nil {
		return permission
	}
	verb := "enable"
	switch action {
	case "install":
	case "remove":
		verb = "disable"
	default:
		return permission
	}
	cmd := exec.Command("/usr/bin/systemctl", "--system", verb, "--now", unitName(uid))
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C"}
	return cmd.Run()
}
