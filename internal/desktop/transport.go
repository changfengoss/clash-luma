package desktop

import (
	"net"
	"slices"
	"strconv"
	"strings"
)

// Capture transport and addresses from one enumeration. Remember interface
// indexes so a handover between networks using the same subnet is visible.
// This is process-local only. No SSID, hostname or probe is needed.
type networkSnapshot struct {
	key  string
	kind string
}

func localNetwork() (networkSnapshot, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return networkSnapshot{}, err
	}
	return snapshotOf(ifs, func(i net.Interface) ([]net.Addr, error) { return i.Addrs() }, transportOf)
}

func snapshotOf(ifs []net.Interface, read func(net.Interface) ([]net.Addr, error), classify func(net.Interface) string) (networkSnapshot, error) {
	var keys []string
	var kind string
	ambiguous := false
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		a, err := read(i)
		if err != nil {
			return networkSnapshot{}, err
		}
		value := addresses(a)
		if value == "" {
			continue
		}
		keys = append(keys, strconv.Itoa(i.Index)+"="+value)
		if i.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		next := classify(i)
		if next == "" {
			continue
		}
		if kind != "" && next != kind {
			ambiguous = true
		}
		kind = next
	}
	if ambiguous {
		kind = ""
	}
	slices.Sort(keys)
	return networkSnapshot{strings.Join(keys, ";"), kind}, nil
}
