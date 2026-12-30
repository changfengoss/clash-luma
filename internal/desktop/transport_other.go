//go:build !windows && !darwin && !linux

package desktop

import "net"

func transportOf(net.Interface) string { return "" }
