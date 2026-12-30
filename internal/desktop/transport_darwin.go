package desktop

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var ports struct {
	sync.Mutex
	expires time.Time
	kinds   map[string]string
}

func transportOf(i net.Interface) string {
	if !strings.HasPrefix(i.Name, "en") {
		return ""
	}
	ports.Lock()
	defer ports.Unlock()
	if time.Now().After(ports.expires) {
		ports.kinds = map[string]string{}
		ports.expires = time.Now().Add(time.Minute)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		raw, err := exec.CommandContext(ctx, "/usr/sbin/networksetup", "-listallhardwareports").Output()
		if err != nil {
			return ""
		}
		kind := ""
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "Hardware Port:") {
				kind = ""
				if strings.Contains(line, "Wi-Fi") || strings.Contains(line, "AirPort") {
					kind = "wifi"
				} else if strings.Contains(line, "Ethernet") || strings.Contains(line, "LAN") {
					kind = "wired"
				}
			} else if name, ok := strings.CutPrefix(line, "Device: "); ok {
				ports.kinds[strings.TrimSpace(name)] = kind
			}
		}
	}
	return ports.kinds[i.Name]
}
