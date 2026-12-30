package sysproxy

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"maps"
	"runtime"
	"strconv"
	"unsafe"
)

// INTERNET_PER_CONN_OPTION_LISTW with pszConnection=NULL targets the user's
// default LAN connection. WinINet updates both the flags and proxy strings.
type wininet struct{}
type flagOption struct {
	Key   uint32
	Value uintptr
}

// WinINet expects an array of tagged unions. Keep native string fields
// typed throughout the call and match the alignment of the x64 ABI.
type stringOption struct {
	Key   uint32
	Value *uint16
}
type options struct {
	Flags          flagOption
	Server, Bypass stringOption
}
type optionList struct {
	Size          uint32
	Connection    *uint16
	Count, Failed uint32
	Options       *options
}

var (
	inet       = windows.NewLazySystemDLL("wininet.dll")
	query      = inet.NewProc("InternetQueryOptionW")
	set        = inet.NewProc("InternetSetOptionW")
	globalFree = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

const perConnection = 75

func Open(dir string) (*Manager, error) { return open(dir, wininet{}) }
func (wininet) target() (string, error) { return "LAN", nil }
func (wininet) read(target string) (values, error) {
	if target != "LAN" {
		return nil, errors.New("系统代理备份目标不匹配")
	}
	// FLAGS_UI includes auto-detect even when WPAD is temporarily unavailable.
	for _, key := range []uint32{10, 1} {
		opts := options{flagOption{Key: key}, stringOption{Key: 2}, stringOption{Key: 3}}
		list := optionList{Count: 3, Options: &opts}
		list.Size = uint32(unsafe.Sizeof(list))
		size := list.Size
		r, _, _ := query.Call(0, perConnection, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
		for _, ptr := range []*uint16{opts.Server.Value, opts.Bypass.Value} {
			if ptr != nil {
				defer globalFree.Call(uintptr(unsafe.Pointer(ptr)))
			}
		}
		if r != 0 {
			return values{"flags": strconv.Itoa(int(uint32(opts.Flags.Value))), "server": windows.UTF16PtrToString(opts.Server.Value), "bypass": windows.UTF16PtrToString(opts.Bypass.Value)}, nil
		}
	}
	return nil, errors.New("Windows 无法读取当前用户的代理设置")
}
func (wininet) desired(_ values, port int) values {
	return values{"flags": "3", "server": fmt.Sprintf("127.0.0.1:%d", port), "bypass": "<local>;localhost;127.*;[::1]"}
}
func (b wininet) write(target string, expected, next values) error {
	current, err := b.read(target)
	if err != nil {
		return err
	}
	if !maps.Equal(current, expected) {
		return errChanged
	}
	flags, err := strconv.ParseUint(next["flags"], 10, 32)
	if err != nil {
		return err
	}
	server, err := windows.UTF16PtrFromString(next["server"])
	if err != nil {
		return err
	}
	bypass, err := windows.UTF16PtrFromString(next["bypass"])
	if err != nil {
		return err
	}
	opts := options{flagOption{1, uintptr(flags)}, stringOption{2, server}, stringOption{3, bypass}}
	list := optionList{Count: 3, Options: &opts}
	list.Size = uint32(unsafe.Sizeof(list))
	ok, _, _ := set.Call(0, perConnection, uintptr(unsafe.Pointer(&list)), uintptr(list.Size))
	runtime.KeepAlive(server)
	runtime.KeepAlive(bypass)
	if ok == 0 {
		return errors.New("Windows 拒绝更改系统代理，请检查网络策略")
	}
	set.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	set.Call(0, 37, 0, 0) // INTERNET_OPTION_REFRESH
	return nil
}
