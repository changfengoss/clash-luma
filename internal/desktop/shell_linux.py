"""Embedded Luma window. GTK receives UI commands and status only."""
import json
import os
import signal
import sys
import gi

gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
gi.require_version("WebKit2", "4.1")
from gi.repository import Gdk, GLib, Gtk, WebKit2

GLib.set_prgname("app.luma.client")
GLib.set_application_name("Luma")
startup = json.loads(sys.stdin.readline())
url = startup["url"]
english = startup["english"]
labels = startup["labels"]


def tr(label):
    return labels.get(label, label) if english else label


root = url.partition("#")[0]
win = Gtk.Window(title="Luma")
win.set_default_size(1100, 760)
win.set_size_request(640, 460)
win.set_icon_name("app.luma.client")
context = WebKit2.WebContext.new_ephemeral()
context.get_website_data_manager().set_network_proxy_settings(WebKit2.NetworkProxyMode.NO_PROXY, None)
view = WebKit2.WebView.new_with_context(context)
settings = view.get_settings()
settings.set_enable_developer_extras(False)
settings.set_enable_write_console_messages_to_stdout(False)
settings.set_javascript_can_open_windows_automatically(False)
settings.set_allow_file_access_from_file_urls(False)
settings.set_allow_universal_access_from_file_urls(False)
win.add(view)
tray = None
indicator = None
menu = Gtk.Menu()
recoveries = 0
closing = False


def tell(action):
    print(action, flush=True)


def reveal(*_):
    win.show_all()
    win.deiconify()
    win.present()


def fail(message):
    reveal()
    box = Gtk.MessageDialog(transient_for=win, modal=True, message_type=Gtk.MessageType.WARNING,
                            buttons=Gtk.ButtonsType.CLOSE, text="Luma")
    box.format_secondary_text(message)
    box.run()
    box.destroy()


def request_quit(*_):
    global closing
    if not closing:
        closing = True
        tell("quit")


def close(*_):
    # Never leave an invisible proxy if there is no working tray host.
    if (tray is not None and tray.is_embedded()) or (indicator and indicator.get_property("connected")):
        win.hide()
    else:
        request_quit()
    return True


def policy(web, decision, kind):
    if kind == WebKit2.PolicyDecisionType.NAVIGATION_ACTION:
        target = decision.get_navigation_action().get_request().get_uri()
        if target in (root, url):
            decision.use()
        else:
            decision.ignore()
        return True
    if kind == WebKit2.PolicyDecisionType.NEW_WINDOW_ACTION:
        decision.ignore()
        return True
    return False


def terminated(*_):
    global recoveries
    if recoveries == 0:
        recoveries += 1
        GLib.idle_add(view.load_uri, url)
    else:
        fail(tr("界面进程异常退出，请重启 Luma。"))
        request_quit()


items = []


def item(label, fn):
    entry = Gtk.MenuItem.new_with_label(label)
    entry.connect("activate", fn)
    items.append((entry, label))
    entry.set_label(tr(label))
    menu.append(entry)
    return entry


status = item("Luma", lambda *_: None)
status.set_sensitive(False)
item("打开 Luma", reveal)
routes = item("快速切换节点", lambda *_: tell("route"))
routes.set_sensitive(False)
item("网络诊断", lambda *_: tell("health"))
menu.append(Gtk.SeparatorMenuItem())
power = item("启动代理", lambda *_: tell("power"))
proxy = item("开启系统代理", lambda *_: tell("system"))
tun = item("TUN 模式", lambda *_: tell("tun"))
menu.append(Gtk.SeparatorMenuItem())
rule = item("规则模式", lambda *_: tell("rule"))
glob = item("全局模式", lambda *_: tell("global"))
direct = item("直连模式", lambda *_: tell("direct"))
direct.set_sensitive(False)
menu.append(Gtk.SeparatorMenuItem())
item("退出 Luma", request_quit)
menu.show_all()
icon = "app.luma.client" if Gtk.IconTheme.get_default().has_icon("app.luma.client") else "network-vpn"

try:
    gi.require_version("AyatanaAppIndicator3", "0.1")
    from gi.repository import AyatanaAppIndicator3 as Indicator
    indicator = Indicator.Indicator.new("app.luma.client", icon, Indicator.IndicatorCategory.APPLICATION_STATUS)
    indicator.set_menu(menu)
    indicator.set_status(Indicator.IndicatorStatus.ACTIVE)
    indicator.connect("connection-changed", lambda obj, connected: None if connected else reveal())
except (ImportError, ValueError, TypeError):
    indicator = None
    tray = Gtk.StatusIcon.new_from_icon_name(icon)
    tray.set_tooltip_text("Luma")
    tray.connect("activate", reveal)
    tray.connect("popup-menu", lambda obj, button, when:
                 menu.popup(None, None, Gtk.StatusIcon.position_menu, obj, button, when))
    tray.connect("notify::embedded", lambda obj, _: None if obj.is_embedded() else reveal())


def receive(fd, event):
    global english
    global closing
    if event & (GLib.IO_HUP | GLib.IO_ERR):
        Gtk.main_quit()
        return False
    line = os.read(fd, 8192)
    if not line:
        Gtk.main_quit()
        return False
    receive.pending += line
    while b"\n" in receive.pending:
        msg, receive.pending = receive.pending.split(b"\n", 1)
        state = json.loads(msg)
        if english != state["english"]:
            english = state["english"]
            for entry, label in items:
                entry.set_label(tr(label))
        if state.get("show"):
            reveal()
        if state.get("error"):
            closing = False
            fail(state["error"])
        power.set_label(tr("停止代理" if state["running"] else "启动代理"))
        proxy.set_label(tr("关闭系统代理" if state["system"] else "开启系统代理"))
        status.set_label(state["status"])
        if tray is not None:
            tray.set_tooltip_text("Luma · " + state["status"])
        routes.set_sensitive(state["canPick"])
        tun.set_label(state["tunTitle"])
        direct.set_label(("✓ " if state["mode"] == "direct" else "") + tr("直连模式"))
        direct.set_sensitive(not state["guard"] and not state["busy"])
        for action in (power, proxy, tun, rule, glob):
            action.set_sensitive(not state["busy"])
        rule.set_label(("✓ " if state["mode"] == "rule" else "") + tr("规则模式"))
        glob.set_label(("✓ " if state["mode"] == "global" else "") + tr("全局模式"))
    return True


receive.pending = b""
GLib.io_add_watch(sys.stdin.fileno(), GLib.IO_IN | GLib.IO_HUP | GLib.IO_ERR, receive)
win.connect("delete-event", close)
def loaded(web, event):
    if event == WebKit2.LoadEvent.FINISHED:
        # Reuse the original capability after a renderer restart, but never
        # replay startup preferences. The core also guards against repeats.
        tell("ready")


view.connect("load-changed", loaded)
view.connect("decide-policy", policy)
view.connect("permission-request", lambda _, req: (req.deny(), True)[1])
view.connect("web-process-terminated", terminated)
context.connect("download-started", lambda _, download: download.cancel())
accel = Gtk.AccelGroup()
win.add_accel_group(accel)
accel.connect(Gdk.KEY_q, Gdk.ModifierType.CONTROL_MASK, Gtk.AccelFlags.VISIBLE,
              lambda *_: (request_quit(), True)[1])
GLib.unix_signal_add(GLib.PRIORITY_DEFAULT, signal.SIGTERM, Gtk.main_quit)
reveal()
view.load_uri(url)
Gtk.main()
