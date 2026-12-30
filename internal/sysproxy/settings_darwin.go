package sysproxy

import (
	"errors"
	"maps"
	"runtime"
	"strconv"
	"strings"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// SystemConfiguration scopes proxy preferences to the primary service. Save
// its UUID, so changing Wi-Fi/Ethernet later cannot restore onto another one.
type id = objc.ID
type configuration struct {
	dynamic    func(id, id) id
	create     func(id, id, id) id
	authorized func(id, id, id, uintptr) id
	lock       func(id, bool) bool
	unlock     func(id) bool
	get        func(id, id) id
	set        func(id, id, id) bool
	commit     func(id) bool
	apply      func(id) bool
	release    func(id)
	authorize  func(uintptr, uintptr, uint32, *uintptr) int32
	free       func(uintptr, uint32) int32
}

func Open(dir string) (*Manager, error) {
	var c configuration
	for name, syms := range map[string]map[string]any{
		"SystemConfiguration": {
			"SCDynamicStoreCopyValue": &c.dynamic,
			"SCPreferencesCreate":     &c.create, "SCPreferencesCreateWithAuthorization": &c.authorized,
			"SCPreferencesLock": &c.lock, "SCPreferencesUnlock": &c.unlock,
			"SCPreferencesPathGetValue": &c.get, "SCPreferencesPathSetValue": &c.set,
			"SCPreferencesCommitChanges": &c.commit, "SCPreferencesApplyChanges": &c.apply,
		},
		"CoreFoundation": {"CFRelease": &c.release},
		"Security":       {"AuthorizationCreate": &c.authorize, "AuthorizationFree": &c.free},
		"Foundation":     {},
	} {
		h, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return nil, err
		}
		for sym, fn := range syms {
			purego.RegisterLibFunc(fn, h, sym)
		}
	}
	return open(dir, &c)
}
func str(s string) id {
	return id(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}
func value(d id, k string) id { return d.Send(objc.RegisterName("objectForKey:"), str(k)) }
func stringOf(v id) string {
	if v == 0 {
		return ""
	}
	return objc.Send[string](v.Send(objc.RegisterName("description")), objc.RegisterName("UTF8String"))
}
func pool() func() {
	runtime.LockOSThread()
	p := id(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	return func() { p.Send(objc.RegisterName("drain")); runtime.UnlockOSThread() }
}
func (c *configuration) target() (string, error) {
	defer pool()()
	for _, family := range []string{"IPv4", "IPv6"} {
		d := c.dynamic(0, str("State:/Network/Global/"+family))
		if d == 0 {
			continue
		}
		name := stringOf(value(d, "PrimaryService"))
		c.release(d)
		if name != "" {
			return name, nil
		}
	}
	return "", errors.New("找不到 macOS 当前网络服务，请连接网络后重试")
}

var owned = []string{"HTTPEnable", "HTTPProxy", "HTTPPort", "HTTPSEnable", "HTTPSProxy", "HTTPSPort", "ProxyAutoConfigEnable", "ProxyAutoDiscoveryEnable", "SOCKSEnable"}

func extract(d id) values {
	out := values{}
	for _, k := range owned {
		if v := value(d, k); v != 0 {
			out[k] = stringOf(v)
		}
	}
	return out
}
func pathFor(target string) id {
	if target == "" || strings.ContainsAny(target, "/\x00") {
		return 0
	}
	return str("/NetworkServices/" + target + "/Proxies")
}

var errAccess = errors.New("不能访问 macOS 网络服务，请确认系统设置权限")

func (c *configuration) read(target string) (values, error) {
	defer pool()()
	path := pathFor(target)
	if path == 0 {
		return nil, errAccess
	}
	pref := c.create(0, str("Luma"), 0)
	if pref == 0 {
		return nil, errAccess
	}
	defer c.release(pref)
	d := c.get(pref, path)
	if d == 0 {
		return nil, errAccess
	}
	return extract(d), nil
}
func (*configuration) desired(old values, port int) values {
	out := maps.Clone(old)
	for _, prefix := range []string{"HTTP", "HTTPS"} {
		out[prefix+"Enable"] = "1"
		out[prefix+"Proxy"] = "127.0.0.1"
		out[prefix+"Port"] = strconv.Itoa(port)
	}
	for _, k := range []string{"ProxyAutoConfigEnable", "ProxyAutoDiscoveryEnable", "SOCKSEnable"} {
		if _, ok := out[k]; ok {
			out[k] = "0"
		}
	}
	return out
}
func (c *configuration) write(target string, expected, next values) error {
	defer pool()()
	path := pathFor(target)
	if path == 0 {
		return errAccess
	}
	var auth uintptr
	if c.authorize(0, 0, 0, &auth) != 0 {
		return errAccess
	}
	defer c.free(auth, 0)
	pref := c.authorized(0, str("Luma"), 0, auth)
	if pref == 0 {
		return errAccess
	}
	defer c.release(pref)
	if !c.lock(pref, true) {
		return errAccess
	}
	defer c.unlock(pref)
	orig := c.get(pref, path)
	if orig == 0 || !maps.Equal(extract(orig), expected) {
		return errChanged
	}
	d := orig.Send(objc.RegisterName("mutableCopy"))
	defer c.release(d)
	for _, k := range owned {
		v, ok := next[k]
		if !ok {
			d.Send(objc.RegisterName("removeObjectForKey:"), str(k))
			continue
		}
		var obj id
		if strings.HasSuffix(k, "Proxy") {
			obj = str(v)
		} else {
			n, err := strconv.Atoi(v)
			if err != nil {
				return errAccess
			}
			obj = id(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithInteger:"), n)
		}
		d.Send(objc.RegisterName("setObject:forKey:"), obj, str(k))
	}
	if !c.set(pref, path, d) || !c.commit(pref) || !c.apply(pref) {
		return errAccess
	}
	return nil
}
