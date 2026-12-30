package desktop

import (
	"golang.org/x/sys/windows"
	"net"
)

func transportOf(i net.Interface) string {
	r := windows.MibIfRow2{InterfaceIndex: uint32(i.Index)}
	if windows.GetIfEntry2Ex(0, &r) != nil || r.InterfaceAndOperStatusFlags&1 == 0 {
		return ""
	}
	switch r.Type {
	case 71:
		return "wifi"
	case 6:
		return "wired"
	case 243, 244:
		return "cellular"
	}
	return ""
}
