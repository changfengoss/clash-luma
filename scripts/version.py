"""Synchronize Luma version metadata from release.json. Default is read-only."""
import argparse
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def version_key(value):
    parts = re.fullmatch(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(beta|rc)\.([1-9]\d*))?", str(value), re.ASCII)
    if not parts:
        raise ValueError("Expected canonical x.y.z, x.y.z-rc.N or x.y.z-beta.N")
    numbers = tuple(map(int, parts.group(1, 2, 3)))
    seq = int(parts[5] or 0)
    if max(numbers) > 65535 or seq >= 65535:
        raise ValueError("Version component out of range")
    return numbers + ({"beta": 0, "rc": 1, None: 2}[parts[4]], seq)


def metadata(root=ROOT):
    data = json.loads((root / "release.json").read_text(encoding="utf-8"))
    prev = data["previous"]
    for item in [prev, data]:
        if type(item["build"]) is not int or not 1 <= item["build"] <= 65535:
            raise ValueError("Build must fit the Windows file version")
    if data["build"] <= prev["build"] or version_key(data["version"]) <= version_key(prev["version"]):
        raise ValueError("Version and build must both increase")
    return data


def desired(data, root=ROOT):
    v, b = data["version"], str(data["build"])
    base = v.split("-")[0]
    label = f"{v} ({b})"
    # Anchored edits keep unrelated IP addresses, historical notes and DNS samples intact.
    fields = [
        ("internal/release/update.go", 'const Version = "', '[^"]+', '"', v, 1),
        ("desktop/Info.plist", "<key>CFBundleShortVersionString</key><string>", "[^<]+", "</string>", base, 1),
        ("desktop/Info.plist", "<key>LumaVersion</key><string>", "[^<]+", "</string>", v, 1),
        ("desktop/Info.plist", "<key>CFBundleVersion</key><string>", "[^<]+", "</string>", b, 1),
        ("desktop/windows.manifest", '<assemblyIdentity version="', '[^"]+', '"', base + "." + b, 1),
        ("desktop/THIRD_PARTY_NOTICES.txt", "Luma ", r"\d+\.\d+\.\d+(?:-(?:beta|rc)\.\d+)?", "\n", v, 1),
        ("android/app/src/main/AndroidManifest.xml", 'android:versionName="', '[^"]+', '"', v, 1),
        ("android/app/src/main/AndroidManifest.xml", 'android:versionCode="', '[^"]+', '"', b, 1),
        ("ios/project.yml", "CURRENT_PROJECT_VERSION: ", r"\d+", "\n", b, 1),
        ("ios/project.yml", "MARKETING_VERSION: ", r"[\d.]+", "\n", base, 1),
        ("cmd/luma/ui/index.html", '<span class="muted">v', '[^<]+', '</span>', v, 1),
        ("cmd/luma/ui/index.html", '<small id="buildInfo">', '[^<]+', '</small>', label, 1),
        ("cmd/luma/ui/index.html", 'Luma · ', r'\d[^<]+?', ' · GPLv3', label, 1),
        ("cmd/luma/ui/app.js", "text('buildInfo', '", "[^']+?", ' · mihomo ', label, 1),
        ("cmd/luma/ui/health.js", "'Luma ", "[^']+?", ' · mihomo ', label, 1),
        ("cmd/luma/ui/legal.js", '本说明适用于 Luma 移动端 ', '[^。]+', '。', v, 1),
        ("cmd/luma/ui/legal.js", 'This notice covers Luma mobile ', '[^\\n]+?', '. Luma is', v, 1),
        ("store/REVIEW.md", "# Luma ", "[^ ]+", " · 商店审核准备清单", v, 1),
        ("store/LISTING.md", "# Luma 商店文案草稿 · ", r"[^\n]+", "\n", v, 1),
        ("store/BETA.md", "# Luma ", r"[^\n]+?", " 测试指南", v, 1),
        ("store/BETA.md", "本轮构建号为 ", r"\d+", "，", b, 1),
        ("GUIDE.md", "# Luma ", r"[^\n]+", "\n", v, 1),
        ("README.md", "# Luma ", r"[^\n]+", "\n", v, 1),
    ]
    changes = {}
    for file, prefix, old, suffix, new, count in fields:
        path = root / file
        before = changes.get(path, path.read_text(encoding="utf-8"))
        pattern = re.escape(prefix) + old + re.escape(suffix)
        updated, n = re.subn(pattern, lambda _: prefix + new + suffix, before)
        if n != count:
            raise ValueError(f"Review version field in {file} near {prefix!r}")
        changes[path] = updated
    for file in ("README.md", "GUIDE.md", "store/BETA.md"):
        path = root / file
        changes[path] = re.sub(r"Luma-\d+\.\d+\.\d+(?:-(?:rc|beta)\.\d+)?-(?=(?:Android|Windows|macOS|Linux|store-kit))",
                               "Luma-" + v + "-", changes[path])
    return changes


def sync(write=False, root=ROOT):
    data = metadata(root)
    changes = {p: s for p, s in desired(data, root).items() if s != p.read_text(encoding="utf-8")}
    resource = root / "cmd/luma/resource_windows_amd64.syso"
    manifest = root / "desktop/windows.manifest"
    stale = not resource.exists() or manifest.read_bytes() not in resource.read_bytes()
    if write and (manifest in changes or stale):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "resource.syso"
            source = Path(tmp) / "windows.manifest"
            source.write_bytes(changes[manifest].encode() if manifest in changes else manifest.read_bytes())
            subprocess.run(["rsrc", "-arch", "amd64", "-ico", root / "desktop/Luma.ico",
                            "-manifest", source, "-o", target], check=True)
            if source.read_bytes() not in target.read_bytes():
                raise ValueError("Windows resource did not embed manifest")
            shutil.copyfile(target, resource)
    if write:
        for path, text in changes.items():
            path.write_bytes(text.encode())
    elif changes or stale:
        names = [str(p.relative_to(root)) for p in changes] + (["Windows resource"] if stale else [])
        raise ValueError("Run scripts/version.py --write to reconcile " + ", ".join(names))
    subprocess.run(["node", "scripts/store-pages.cjs", *([] if write else ["--check"])], cwd=root, check=True)
    return data


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--write", action="store_true", help="Update version fields, Windows resource and store pages")
    try:
        result = sync(cli.parse_args().write)
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError) as error:
        cli.error(str(error))
    print("Version synchronized", result["version"], "build", result["build"])
