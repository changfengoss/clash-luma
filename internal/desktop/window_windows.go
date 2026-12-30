package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"luma.local/client/internal/engine"
)

var user = windows.NewLazySystemDLL("user32.dll")
var shell = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")

func exclusive(f *os.File) bool {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{}) == nil
}
func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func Alert(message string) {
	windows.MessageBox(0, wide(message), wide("Luma"), windows.MB_ICONWARNING|windows.MB_OK)
}

type notifyIcon struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, Mask        uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	GUID               windows.GUID
	Balloon            uintptr
}

const trayEvent = 0x8000 + 27

func menu(hwnd uintptr, s engine.Switches) int {
	m, _, _ := user.NewProc("CreatePopupMenu").Call()
	defer user.NewProc("DestroyMenu").Call(m)
	add := func(id uintptr, name string, checked bool) {
		flags := uintptr(0)
		if checked {
			flags |= 8
		}
		if id == 0 || s.Busy && id != show && id != panelHealth || s.Guard && id == directMode || id == panelRoute && !canPick(s) {
			flags |= 1
		}
		user.NewProc("AppendMenuW").Call(m, flags, id, uintptr(unsafe.Pointer(wide(Text(s.English, name)))))
	}
	add(0, statusTitle(s), false)
	add(show, "打开 Luma", false)
	add(panelRoute, "快速切换节点", false)
	add(panelHealth, "网络诊断", false)
	user.NewProc("AppendMenuW").Call(m, 0x800, 0, 0)
	add(power, powerTitle(s), false)
	add(system, "系统代理", s.System)
	add(tun, tunTitle(s), s.Tun)
	user.NewProc("AppendMenuW").Call(m, 0x800, 0, 0)
	add(ruleMode, "规则模式", s.Mode == "rule")
	add(globalMode, "全局模式", s.Mode == "global")
	add(directMode, "直连模式", s.Mode == "direct")
	user.NewProc("AppendMenuW").Call(m, 0x800, 0, 0)
	add(quit, "退出 Luma", false)
	var pt struct{ X, Y int32 }
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	user.NewProc("SetForegroundWindow").Call(hwnd)
	id, _, _ := user.NewProc("TrackPopupMenu").Call(m, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	user.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
	return int(id)
}

func Run(ctx context.Context, e *engine.Engine, url, dir string, autoStart bool) error {
	if autoStart {
		e.StartPreferred()
	}
	version, err := webviewloader.GetInstalledVersion()
	if err != nil || version == "" {
		return errors.New("请安装 Microsoft Edge WebView2 Runtime 后重试")
	}
	dpi := uintptr(96)
	if p := user.NewProc("GetDpiForSystem"); p.Find() == nil {
		dpi, _, _ = p.Call()
	}
	metric := func(n uintptr) uint { v, _, _ := user.NewProc("GetSystemMetrics").Call(n); return uint(v) }
	width, height := min(uint(1150*dpi/96), metric(0)*95/100), min(uint(900*dpi/96), metric(1)*91/100)
	view := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: filepath.Join(dir, "WebView2"), AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: "Luma", Width: width, Height: height, Center: true, IconId: 2},
	})
	if view == nil {
		return errors.New("无法初始化 WebView2 窗口")
	}
	view.SetSize(660, 520, webview.HintMin)
	hwnd := uintptr(view.Window())
	// Use the normal window rectangle, never a minimized/maximized frame.
	frameFile := filepath.Join(dir, "window.json")
	var frame windows.Rect
	if b, err := os.ReadFile(frameFile); err == nil && json.Unmarshal(b, &frame) == nil {
		w, h := int64(frame.Right)-int64(frame.Left), int64(frame.Bottom)-int64(frame.Top)
		monitor, _, _ := user.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&frame)), 0)
		if monitor != 0 && w >= 660 && h >= 520 && w <= int64(metric(78)) && h <= int64(metric(79)) {
			var info struct {
				Size         uint32
				Screen, Work windows.Rect
				Flags        uint32
			}
			info.Size = uint32(unsafe.Sizeof(info))
			if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
				work := info.Work
				x := max(work.Left, min(frame.Left, work.Right-160))
				y := max(work.Top, min(frame.Top, work.Bottom-96))
				user.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x14)
			}
		}
	}
	saveFrame := func() {
		iconic, _, _ := user.NewProc("IsIconic").Call(hwnd)
		zoom, _, _ := user.NewProc("IsZoomed").Call(hwnd)
		if iconic != 0 || zoom != 0 {
			return
		}
		if ok, _, _ := user.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&frame))); ok != 0 {
			b, _ := json.Marshal(frame)
			_ = os.WriteFile(frameFile, b, 0600)
		}
	}
	var h windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &h)
	icon, _, _ := user.NewProc("LoadImageW").Call(uintptr(h), 2, 1, 32, 32, 0x8000)
	if icon == 0 {
		icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	n := notifyIcon{Window: hwnd, ID: 1, Flags: 7, Message: trayEvent, Icon: icon}
	n.Size = uint32(unsafe.Sizeof(n))
	tip := statusTitle(e.Switches())
	setTip := func() { clear(n.Tip[:]); copy(n.Tip[:], windows.StringToUTF16("Luma · "+tip)) }
	setTip()
	notify := func(op uintptr) bool {
		ok, _, _ := shell.Call(op, uintptr(unsafe.Pointer(&n)))
		return ok != 0
	}
	tray := notify(0)
	defer notify(2)
	const statusTimer = 0x4c554d41
	user.NewProc("SetTimer").Call(hwnd, statusTimer, 2000, 0)
	defer user.NewProc("KillTimer").Call(hwnd, statusTimer)
	taskbar, _, _ := user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	reveal := func() { user.NewProc("ShowWindow").Call(hwnd, 9); user.NewProc("SetForegroundWindow").Call(hwnd) }
	exit := func() {
		if err := e.Stop(); err != nil {
			Alert(Text(e.English(), err.Error()))
			return
		}
		saveFrame()
		view.Terminate()
	}
	wake, stopWatching := monitorNetwork(ctx, e)
	defer stopWatching()
	var previous uintptr
	callback := windows.NewCallback(func(wnd, msg, w, l uintptr) uintptr {
		switch msg {
		case taskbar:
			tray = notify(0)
			return 0
		case 0x113: // WM_TIMER, keep the tooltip current even with a hidden window.
			if w == statusTimer {
				if s := e.Switches(); !s.Busy && tray && tip != statusTitle(s) {
					tip = statusTitle(s)
					setTip()
					notify(1)
				}
				return 0
			}
		case 0x232: // WM_EXITSIZEMOVE
			saveFrame()
		case 0x10: // WM_CLOSE
			saveFrame()
			if tray {
				user.NewProc("ShowWindow").Call(hwnd, 0)
			} else {
				exit()
			}
			return 0
		case 0x218: // WM_POWERBROADCAST
			if w == 0x12 || w == 0x7 || w == 0x6 { // automatic, interactive, critical resume
				wake()
			}
		case 0x16: // WM_ENDSESSION
			if w != 0 {
				_ = e.Stop()
			}
		case trayEvent:
			if l == 0x202 {
				reveal()
			}
			if l == 0x205 || l == 0x7b {
				switch cmd := menu(hwnd, e.Switches()); cmd {
				case show:
					reveal()
				case panelRoute, panelHealth:
					if cmd == panelRoute {
						e.QueuePanel("route")
					} else {
						e.QueuePanel("health")
					}
					reveal()
				case quit:
					exit()
				case power, system, tun, ruleMode, globalMode, directMode:
					go func() {
						if message := toggle(e, cmd); message != "" {
							view.Dispatch(func() { Alert(message) })
						}
					}()
				}
			}
			return 0
		}
		ret, _, _ := user.NewProc("CallWindowProcW").Call(previous, wnd, msg, w, l)
		return ret
	})
	previous, _, err = user.NewProc("SetWindowLongPtrW").Call(hwnd, ^uintptr(3), callback)
	if previous == 0 {
		return err
	}
	defer user.NewProc("SetWindowLongPtrW").Call(hwnd, ^uintptr(3), previous)
	e.OnImport(func() { view.Dispatch(reveal) })
	defer e.OnImport(nil)
	view.Navigate(url)
	go func() { <-ctx.Done(); view.Dispatch(exit) }()
	view.Run()
	return nil
}
