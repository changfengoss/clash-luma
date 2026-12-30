"""Build a non-privileged Linux client with explicit desktop dependencies."""
from pathlib import Path
import shutil
import subprocess
import tempfile


def build_deb(root, out, version, source):
    target = out / f"Luma-{version}-Linux-x64.deb"
    release = version.replace("-", "~", 1)
    with tempfile.TemporaryDirectory(prefix="luma-deb-") as temp:
        stage = Path(temp) / "pkg"
        doc = "usr/share/doc/luma"
        files = {
            "usr/bin/luma": root / "build/luma",
            "usr/lib/systemd/system/luma-tun@.service": root / "desktop/luma-tun@.service",
            "usr/lib/systemd/system/luma-tun@.socket": root / "desktop/luma-tun@.socket",
            "usr/share/icons/hicolor/scalable/apps/app.luma.client.svg": root / "cmd/luma/ui/mark.svg",
            "usr/share/applications/app.luma.client.Launcher.desktop": root / "desktop/app.luma.client.Launcher.desktop",
            doc + "/copyright": root / "LICENSE",
            doc + "/README.md": root / "README.md",
            doc + "/THIRD_PARTY_NOTICES.txt": root / "desktop/THIRD_PARTY_NOTICES.txt",
            doc + "/" + source.name: source,
        }
        for name, src in files.items():
            path = stage / name
            path.parent.mkdir(mode=0o755, exist_ok=True, parents=True)
            shutil.copyfile(src, path)
            path.chmod(0o755 if name == "usr/bin/luma" else 0o644)
        size = sum(((stage / name).stat().st_size + 1023) // 1024 for name in files)
        control = stage / "DEBIAN/control"
        control.parent.mkdir()
        control.write_text(f"""Package: luma
Version: {release}
Section: net
Priority: optional
Architecture: amd64
Installed-Size: {size}
Maintainer: Luma
Depends: python3 (>= 3.9), python3-gi, gir1.2-gtk-3.0, gir1.2-webkit2-4.1 (>= 2.40), dconf-cli, gsettings-desktop-schemas
Recommends: gir1.2-ayatanaappindicator3-0.1, libsecret-tools, xdg-utils, libnotify-bin, pkexec
Suggests: systemd-resolved
Description: Luma desktop proxy client
 Local mihomo engine with a GTK window, tray, GNOME/KDE system proxy and
 subscription manager. The optional TUN service is disabled by default.
""", encoding="utf8")
        control.chmod(0o644)
        # Never opt in at install time. Disable only this package's individual
        # socket instances on removal. An upgrade preserves opt-in and sessions.
        for name, text in {
            "postinst": """if [ "$1" = configure ] && [ -d /run/systemd/system ]; then
    systemctl daemon-reload
fi
""",
            "prerm": """if [ "$1" = remove ] && [ -d /run/systemd/system ]; then
    for entry in /etc/systemd/system/sockets.target.wants/luma-tun@[0-9]*.socket; do
        [ -L "$entry" ] || continue
        unit=${entry##*/}
        number=${unit#luma-tun@}
        case "${number%.socket}" in ''|*[!0-9]*) continue;; esac
        systemctl disable --now "$unit"
    done
fi
""",
            "postrm": """if [ "$1" = remove ] && [ -d /run/systemd/system ]; then
    systemctl daemon-reload
fi
""",
        }.items():
            script = control.parent / name
            script.write_text("#!/bin/sh\nset -eu\n" + text, encoding="utf8")
            script.chmod(0o755)
        for directory in [stage, *stage.rglob("*")]:
            if directory.is_dir():
                directory.chmod(0o755)
        subprocess.run(["dpkg-deb", "--build", "--root-owner-group", "-Zxz", "-z2", stage, target], check=True)
        dest = Path(temp) / "verify"
        subprocess.run(["dpkg-deb", "--extract", target, dest], check=True)
        for name, src in files.items():
            actual = dest / name
            if (not actual.is_file() or actual.is_symlink() or actual.read_bytes() != src.read_bytes()
                    or (actual.stat().st_mode & 0o777) != ((stage / name).stat().st_mode & 0o777)):
                raise ValueError("Invalid Linux package entry " + name)
    return target
