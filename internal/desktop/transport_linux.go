package desktop

import (
	"net"
	"os"
	"path/filepath"
	"strings"
)

func transportOf(i net.Interface) string {
	root := filepath.Join("/sys/class/net", i.Name)
	if _, err := os.Stat(filepath.Join(root, "device")); err != nil {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, "wireless")); err == nil {
		return "wifi"
	}
	if strings.HasPrefix(i.Name, "ww") {
		return "cellular"
	}
	if strings.HasPrefix(i.Name, "en") || strings.HasPrefix(i.Name, "eth") {
		return "wired"
	}
	return ""
}
