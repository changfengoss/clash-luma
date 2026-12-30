package device

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

// Require an existing local resolver. Never edit resolv.conf, persistent
// routes or global DNS. The kernel drops the split routes with the private FD.
const linuxTun = "luma0"

func resolvedReady() bool {
	if _, err := os.Stat("/usr/bin/resolvectl"); err != nil {
		return false
	}
	b, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return false
	}
	found := false
	for _, line := range strings.Split(string(b), "\n") {
		words := strings.Fields(line)
		if len(words) > 0 && words[0] == "nameserver" {
			if len(words) < 2 || words[1] != "127.0.0.53" {
				return false
			}
			found = true
		}
	}
	return found
}
func createInterface() (*os.File, error) {
	if !resolvedReady() {
		return nil, failed
	}
	req, err := unix.NewIfreq(linuxTun)
	if err != nil {
		return nil, err
	}
	req.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI | unix.IFF_TUN_EXCL)
	fd, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if err = unix.IoctlIfreq(fd, unix.TUNSETIFF, req); err != nil {
		unix.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), linuxTun)
	if err = configureInterface(); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
func configureInterface() error {
	link, err := netlink.LinkByName(linuxTun)
	if err != nil {
		return err
	}
	if err = netlink.LinkSetMTU(link, mtu); err != nil {
		return err
	}
	for _, address := range []string{"10.63.0.1/30", "fd63:1::1/126"} {
		addr, err := netlink.ParseAddr(address)
		if err != nil {
			return err
		}
		if addr.IP.To4() == nil {
			addr.Flags = unix.IFA_F_NODAD
		}
		if err = netlink.AddrAdd(link, addr); err != nil {
			return err
		}
	}
	if err = netlink.LinkSetUp(link); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	for _, args := range [][]string{{"dns", linuxTun, dns4, dns6}, {"domain", linuxTun, "~."}} {
		if err = exec.CommandContext(ctx, "/usr/bin/resolvectl", args...).Run(); err != nil {
			return errors.New("无法设置 TUN DNS")
		}
	}
	for _, cidr := range []string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"} {
		_, dst, _ := net.ParseCIDR(cidr)
		if err = netlink.RouteAdd(&netlink.Route{LinkIndex: link.Attrs().Index, Dst: dst, Scope: netlink.SCOPE_LINK}); err != nil {
			return err
		}
	}
	return nil
}
func serveTun(conn net.Conn) error {
	d, err := createInterface()
	if err != nil {
		conn.Write([]byte{0})
		return err
	}
	return pump(conn, d)
}
