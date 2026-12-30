package device

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	serviceID     = "app.luma.tun"
	serviceBin    = "/Library/PrivilegedHelperTools/" + serviceID
	servicePlist  = "/Library/LaunchDaemons/" + serviceID + ".plist"
	serviceSocket = "/private/var/run/" + serviceID + ".sock"
)

func validOwner(owner string) bool {
	uid, err := strconv.ParseUint(owner, 10, 32)
	return err == nil && uid > 0 && uid < 1<<31 && strconv.FormatUint(uid, 10) == owner
}

func peerOwner(conn net.Conn) (string, error) {
	c, ok := conn.(*net.UnixConn)
	if !ok {
		return "", permission
	}
	raw, err := c.SyscallConn()
	if err != nil {
		return "", err
	}
	var owner string
	err = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err == nil {
			owner = strconv.FormatUint(uint64(cred.Uid), 10)
		}
	})
	if err != nil || owner == "" {
		return "", permission
	}
	return owner, nil
}

func registered() (bool, error) {
	_, err := os.Lstat(servicePlist)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}
func dialResident() (net.Conn, error) {
	c, err := net.DialTimeout("unix", serviceSocket, time.Second)
	if err != nil {
		return nil, err
	}
	if !trusted(c) {
		c.Close()
		return nil, permission
	}
	return c, nil
}

func protectedDirectory(dir string) error {
	var st unix.Stat_t
	if err := unix.Lstat(dir, &st); err != nil {
		return err
	}
	if st.Uid != 0 || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Mode&0022 != 0 {
		return permission
	}
	return nil
}
func launchctl(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/bin/launchctl", args...).Run()
}
func installResident(owner string) error {
	if err := os.Mkdir(filepath.Dir(serviceBin), 0755); err != nil && !os.IsExist(err) {
		return err
	}
	for _, p := range []string{serviceBin, servicePlist} {
		if err := protectedDirectory(filepath.Dir(p)); err != nil {
			return err
		}
	}
	if err := installCopy(serviceBin); err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
 <key>Label</key><string>%s</string>
 <key>ProgramArguments</key><array>
  <string>%s</string><string>--tun-helper</string><string>run:%s</string>
 </array>
 <key>RunAtLoad</key><true/>
 <key>KeepAlive</key><true/>
 <key>ThrottleInterval</key><integer>10</integer>
 <key>ProcessType</key><string>Background</string>
</dict></plist>
`, serviceID, serviceBin, owner)
	if err := installFile(servicePlist, strings.NewReader(plist), 0644); err != nil {
		os.Remove(serviceBin)
		return err
	}
	if err := launchctl("bootstrap", "system", servicePlist); err != nil {
		os.Remove(servicePlist)
		os.Remove(serviceBin)
		return err
	}
	return nil
}

func removeResident() error {
	for _, p := range []string{serviceBin, servicePlist} {
		if err := protectedDirectory(filepath.Dir(p)); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(servicePlist)
	if err != nil || !bytes.Contains(data, []byte("<string>"+serviceBin+"</string>")) {
		return permission
	}
	if err := launchctl("bootout", "system/"+serviceID); err != nil && launchctl("print", "system/"+serviceID) == nil {
		return err
	}
	if err := removeIfPresent(serviceBin); err != nil {
		return err
	}
	return removeIfPresent(servicePlist)
}

func runResident(owner string) error {
	if os.Geteuid() != 0 {
		return permission
	}
	if err := protectedDirectory(filepath.Dir(serviceSocket)); err != nil {
		return err
	}
	// launchd runs a single instance. Clean up only a stale socket after a crash.
	if st, err := os.Lstat(serviceSocket); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			return permission
		}
		if err = os.Remove(serviceSocket); err != nil {
			return err
		}
	}
	l, err := net.Listen("unix", serviceSocket)
	if err != nil {
		return err
	}
	defer l.Close()
	uid, _ := strconv.Atoi(owner)
	if err = os.Chmod(serviceSocket, 0600); err != nil {
		return err
	}
	if err = os.Chown(serviceSocket, uid, -1); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	return (&broker{serve: serveTun}).run(ctx, l, func(c net.Conn) bool {
		peer, err := peerOwner(c)
		return err == nil && peer == owner
	})
}
