package desktop

import (
	"context"
	"errors"
	"os"
	"runtime"
	"structs"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
	"luma.local/client/internal/engine"
)

func init()                     { runtime.LockOSThread() }
func exclusive(f *os.File) bool { return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil }

type id = objc.ID
type sel = objc.SEL
type size struct {
	_    structs.HostLayout
	W, H float64
}
type rect struct {
	_            structs.HostLayout
	Origin, Size size
}

func cls(name string) id                       { return id(objc.GetClass(name)) }
func send(obj id, name string, args ...any) id { return obj.Send(objc.RegisterName(name), args...) }
func str(s string) id                          { return send(cls("NSString"), "stringWithUTF8String:", s) }
func load(name string) error {
	_, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	return err
}
func Alert(message string) {
	if load("Cocoa") != nil {
		return
	}
	send(cls("NSApplication"), "sharedApplication")
	alert := send(cls("NSAlert"), "new")
	send(alert, "setMessageText:", str("Luma"))
	send(alert, "setInformativeText:", str(message))
	send(alert, "runModal")
	send(alert, "release")
}

func add(menu id, name, action, key string, target id) id {
	var selector sel
	if action != "" {
		selector = objc.RegisterName(action)
	}
	item := send(send(cls("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", str(name), selector, str(key))
	if target != 0 {
		send(item, "setTarget:", target)
	}
	send(menu, "addItem:", item)
	send(item, "release")
	return item
}
func separator(menu id) { send(menu, "addItem:", send(cls("NSMenuItem"), "separatorItem")) }

// WebKit supplies an Objective-C completion block. Invoke its native ABI
// while the callback is live, with nil for cancellation.
func chooseFile(_ id, _ sel, web, params, frame, completion id) {
	panel := send(cls("NSOpenPanel"), "openPanel")
	send(panel, "setCanChooseFiles:", true)
	send(panel, "setCanChooseDirectories:", false)
	send(panel, "setAllowsMultipleSelection:", false)
	var urls id
	if send(panel, "runModal") == 1 {
		urls = send(panel, "URLs")
	}
	type block struct {
		isa             uintptr
		flags, reserved uint32
		invoke          uintptr
	}
	b := *(**block)(unsafe.Pointer(&completion))
	var finish func(id, id)
	purego.RegisterFunc(&finish, b.invoke)
	finish(completion, urls)
}
func Run(ctx context.Context, e *engine.Engine, url, dir string, autoStart bool) error {
	if autoStart {
		e.StartPreferred()
	}
	if err := load("Cocoa"); err != nil {
		return err
	}
	if err := load("WebKit"); err != nil {
		return err
	}
	pool := send(cls("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	app := send(cls("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", 0)
	bounds := rect{Size: size{W: 1110, H: 840}}
	win := send(send(cls("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", bounds, 15, 2, false)
	send(win, "setTitle:", str("Luma"))
	send(win, "setReleasedWhenClosed:", false)
	send(win, "setContentMinSize:", size{W: 660, H: 510})
	send(win, "center")
	send(win, "setFrameAutosaveName:", str("LumaMain"))
	send(win, "setFrameUsingName:", str("LumaMain"))
	config := send(cls("WKWebViewConfiguration"), "new")
	send(config, "setWebsiteDataStore:", send(cls("WKWebsiteDataStore"), "nonPersistentDataStore"))
	web := send(send(cls("WKWebView"), "alloc"), "initWithFrame:configuration:", bounds, config)
	if win == 0 || web == 0 {
		return errors.New("无法创建 WebKit 窗口")
	}
	send(web, "setAutoresizingMask:", 18)
	send(win, "setContentView:", web)
	reveal := func() {
		send(app, "activateIgnoringOtherApps:", true)
		send(win, "makeKeyAndOrderFront:", id(0))
	}
	// AppKit retains the menus. Retitle existing items on the main thread
	// when the WebView reloads, without rebuilding shortcuts or targets.
	titles := make(map[id]string)
	english := e.English()
	refreshTitles := func() {
		if enabled := e.English(); enabled != english {
			english = enabled
			for item, name := range titles {
				send(item, "setTitle:", str(Text(english, name)))
			}
		}
	}
	var statusItem, routeItem, powerItem, proxyItem, tunItem, ruleItem, globalItem, directItem, delegate id
	report := func(msg string) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p := send(cls("NSAutoreleasePool"), "new")
		defer send(p, "drain")
		send(delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", objc.RegisterName("report:"), str(msg), false)
	}
	doToggle := func(cmd int) {
		go func() {
			if message := toggle(e, cmd); message != "" {
				report(message)
			}
		}()
	}
	method := func(name string, fn any) objc.MethodDef { return objc.MethodDef{Cmd: objc.RegisterName(name), Fn: fn} }
	wake, stopWatching := monitorNetwork(ctx, e)
	defer stopWatching()
	class, err := objc.RegisterClass("LumaDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		method("workspaceDidWake:", func(id, sel, id) { wake() }),
		method("reveal:", func(id, sel, id) { reveal() }),
		method("openRoutes:", func(id, sel, id) { e.QueuePanel("route"); reveal() }),
		method("openHealth:", func(id, sel, id) { e.QueuePanel("health"); reveal() }),
		method("power:", func(id, sel, id) { doToggle(power) }),
		method("system:", func(id, sel, id) { doToggle(system) }),
		method("ruleMode:", func(id, sel, id) { doToggle(ruleMode) }),
		method("globalMode:", func(id, sel, id) { doToggle(globalMode) }),
		method("directMode:", func(id, sel, id) { doToggle(directMode) }),
		method("tun:", func(id, sel, id) { doToggle(tun) }),
		method("report:", func(_ id, _ sel, msg id) { Alert(objc.Send[string](msg, objc.RegisterName("UTF8String"))) }),
		method("application:openURLs:", func(_ id, _ sel, _ id, urls id) {
			if send(urls, "count") != 1 {
				return
			}
			ns := send(send(urls, "firstObject"), "absoluteString")
			size := int(send(ns, "lengthOfBytesUsingEncoding:", uint64(4)))
			if size > 0 && size <= 32768 {
				buf := make([]byte, size+1)
				if send(ns, "getCString:maxLength:encoding:", unsafe.Pointer(&buf[0]), uint64(size+1), uint64(4)) != 0 {
					reveal()
					if err := e.OfferLink(string(buf[:size])); err != nil {
						Alert(Text(e.English(), err.Error()))
					}
				}
			}
		}),
		method("applicationShouldHandleReopen:hasVisibleWindows:", func(_ id, _ sel, _ id, _ bool) bool { reveal(); return true }),
		method("windowShouldClose:", func(_ id, _ sel, window id) bool { send(window, "orderOut:", id(0)); return false }),
		method("applicationShouldTerminate:", func(_ id, _ sel, _ id) uint64 {
			if err := e.Stop(); err != nil {
				Alert(Text(e.English(), err.Error()))
				return 0
			}
			return 1
		}),
		method("webView:didFinishNavigation:", func(_ id, _ sel, web, nav id) { refreshTitles() }),
		method("menuWillOpen:", func(_ id, _ sel, _ id) {
			refreshTitles()
			state := e.Switches()
			send(statusItem, "setTitle:", str(statusTitle(state)))
			send(routeItem, "setEnabled:", canPick(state))
			send(powerItem, "setTitle:", str(powerTitle(state)))
			send(proxyItem, "setState:", state.System)
			send(tunItem, "setTitle:", str(tunTitle(state)))
			send(tunItem, "setState:", state.Tun)
			send(ruleItem, "setState:", state.Mode == "rule")
			send(globalItem, "setState:", state.Mode == "global")
			send(directItem, "setState:", state.Mode == "direct")
			send(directItem, "setEnabled:", !state.Busy && !state.Guard)
			for _, item := range []id{powerItem, proxyItem, tunItem, ruleItem, globalItem} {
				send(item, "setEnabled:", !state.Busy)
			}
		}),
		method("webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:", chooseFile),
	})
	if err != nil {
		return err
	}
	delegate = send(id(class), "new")
	center := send(send(cls("NSWorkspace"), "sharedWorkspace"), "notificationCenter")
	send(center, "addObserver:selector:name:object:", delegate, objc.RegisterName("workspaceDidWake:"), str("NSWorkspaceDidWakeNotification"), id(0))
	defer send(center, "removeObserver:", delegate)
	send(win, "setDelegate:", delegate)
	send(web, "setUIDelegate:", delegate)
	send(web, "setNavigationDelegate:", delegate)
	send(app, "setDelegate:", delegate)

	localizedItem := func(menu id, name, action, key string, target id) id {
		item := add(menu, Text(english, name), action, key, target)
		titles[item] = name
		return item
	}
	main := send(cls("NSMenu"), "new")
	submenu := func(name string) id {
		m := send(send(cls("NSMenu"), "alloc"), "initWithTitle:", str(Text(english, name)))
		titles[m] = name
		send(localizedItem(main, name, "", "", 0), "setSubmenu:", m)
		return m
	}
	appMenu := submenu("Luma")
	localizedItem(appMenu, "显示主窗口", "reveal:", "", delegate)
	localizedItem(appMenu, "快速切换节点", "openRoutes:", "", delegate)
	localizedItem(appMenu, "网络诊断", "openHealth:", "", delegate)
	localizedItem(appMenu, "隐藏 Luma", "hide:", "h", app)
	separator(appMenu)
	localizedItem(appMenu, "退出 Luma", "terminate:", "q", app)
	edit := submenu("编辑")
	localizedItem(edit, "撤销", "undo:", "z", 0)
	localizedItem(edit, "剪切", "cut:", "x", 0)
	localizedItem(edit, "复制", "copy:", "c", 0)
	localizedItem(edit, "粘贴", "paste:", "v", 0)
	localizedItem(edit, "全选", "selectAll:", "a", 0)
	windowMenu := submenu("窗口")
	localizedItem(windowMenu, "最小化", "performMiniaturize:", "m", win)
	localizedItem(windowMenu, "关闭窗口", "performClose:", "w", win)
	send(app, "setMainMenu:", main)

	bar := send(cls("NSStatusBar"), "systemStatusBar")
	status := send(bar, "statusItemWithLength:", float64(-1))
	send(status, "retain")
	button := send(status, "button")
	send(button, "setTitle:", str("Luma"))
	tray := send(cls("NSMenu"), "new")
	send(tray, "setAutoenablesItems:", false)
	statusItem = add(tray, statusTitle(e.Switches()), "", "", 0)
	send(statusItem, "setEnabled:", false)
	localizedItem(tray, "打开 Luma", "reveal:", "", delegate)
	routeItem = localizedItem(tray, "快速切换节点", "openRoutes:", "", delegate)
	localizedItem(tray, "网络诊断", "openHealth:", "", delegate)
	separator(tray)
	powerItem = localizedItem(tray, "启动代理", "power:", "", delegate)
	proxyItem = localizedItem(tray, "系统代理", "system:", "", delegate)
	tunItem = localizedItem(tray, "TUN 模式", "tun:", "", delegate)
	separator(tray)
	ruleItem = localizedItem(tray, "规则模式", "ruleMode:", "", delegate)
	globalItem = localizedItem(tray, "全局模式", "globalMode:", "", delegate)
	directItem = localizedItem(tray, "直连模式", "directMode:", "", delegate)
	separator(tray)
	localizedItem(tray, "退出 Luma", "terminate:", "", app)
	send(tray, "setDelegate:", delegate)
	send(status, "setMenu:", tray)
	request := send(cls("NSURLRequest"), "requestWithURL:", send(cls("NSURL"), "URLWithString:", str(url)))
	send(web, "loadRequest:", request)
	reveal()
	go func() {
		<-ctx.Done()
		send(app, "performSelectorOnMainThread:withObject:waitUntilDone:", objc.RegisterName("terminate:"), id(0), false)
	}()
	send(app, "run")
	return nil
}
