"""Serialize only proxy endpoint keys. Never read stored proxy credentials."""
import json
import subprocess
import sys
from gi.repository import Gio, GLib

before, after = json.load(sys.stdin)
fields = {"": ("mode",), "http": ("host", "port", "use-authentication"),
          "https": ("host", "port"), "socks": ("host", "port")}
snapshot = {}
lines = []
for scheme, keys in fields.items():
    prefs = Gio.Settings.new("org.gnome.system.proxy" + ("." + scheme if scheme else ""))
    lines.append("[" + (scheme or "/") + "]")
    for key in keys:
        path = (scheme + "/" if scheme else "") + key
        current = prefs.get_value(key)
        snapshot[path] = current.print_(True)
        if after is not None:
            value = GLib.Variant.parse(current.get_type(), after[path], None, None)
            encoded = value.print_(True)
            if (not prefs.is_writable(key) or not prefs.range_check(key, value)
                    or "\n" in encoded or "\r" in encoded or encoded != after[path]):
                sys.exit(1)
            lines.append(key + "=" + encoded)

if after is not None:
    if snapshot != before or set(after) != set(snapshot):
        sys.exit(1)
    # dconf load writes the whole change set together, preserving unrelated keys.
    subprocess.run(["dconf", "load", "/system/proxy/"], input="\n".join(lines) + "\n",
                   text=True, check=True, timeout=4)
print(json.dumps(snapshot))
