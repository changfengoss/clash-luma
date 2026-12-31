"""Read back staging packages without executing or installing them."""
from hashlib import sha256
from pathlib import Path
import plistlib
import re
from zipfile import ZipFile, ZipInfo


def source_inputs(root):
    # Work from a source allowlist. Never bundle build directories or private data.
    sources = [root / f for f in (
        ".gitignore", ".gitattributes", ".github/PULL_REQUEST_TEMPLATE.md",
        ".github/workflows/build.yml", ".github/workflows/release.yml",
        ".github/ISSUE_TEMPLATE/bug.md", ".github/ISSUE_TEMPLATE/feature.md",
        "go.mod", "go.sum", "README.md", "LICENSE", "release.json", "RELEASE.md",
        "GUIDE.md", "IOS.md", "SPONSORS.md", "SECURITY.md", "CONTRIBUTING.md", "OPEN_SOURCE.md",
        "cmd/luma/resource_windows_amd64.syso", "desktop/THIRD_PARTY_NOTICES.txt",
        "desktop/Luma.ico", "desktop/Luma.icns", "internal/engine/sample.yaml",
        "ios/project.yml", "ios/App/en.lproj/InfoPlist.strings",
        "ios/App/zh-Hans.lproj/InfoPlist.strings",
        "ios/App/Assets.xcassets/Contents.json",
        "ios/App/Assets.xcassets/AppIcon.appiconset/Contents.json",
        "ios/App/Assets.xcassets/AppIcon.appiconset/AppIcon.png",
    )]
    for sub in ("cmd", "internal", "mobile", "desktop", "scripts", "android/app/src", "ios", "store"):
        for path in sorted((root / sub).rglob("*")):
            if not path.is_file() or path.is_symlink():
                continue
            if any(p.startswith(".") or p.endswith((".xcframework", ".xcodeproj")) for p in path.relative_to(root).parts):
                continue
            # XcodeGen writes these from project.yml during iOS builds.
            if sub == "ios" and path.relative_to(root / sub).as_posix() in {"App/Info.plist", "Tunnel/Info.plist", "Widget/Info.plist"}:
                continue
            if sub == "store" and path.name not in {
                "BETA.md", "REVIEW.md", "LISTING.md", "privacy-zh.html", "privacy-en.html", "terms-zh.html", "terms-en.html"
            }:
                continue
            if path.suffix in {".go", ".md", ".nsi", ".html", ".css", ".js", ".svg", ".desktop",
                               ".service", ".socket", ".manifest", ".plist", ".swift", ".entitlements",
                               ".cjs", ".sh", ".command", ".py", ".xml", ".java", ".xcprivacy"}:
                sources.append(path)
    # Include the pinned core sources and its embedded certificate bundle.
    for path in sorted((root / "third_party/mihomo").rglob("*")):
        if path.is_file() and not path.is_symlink() and (path.name in {"LICENSE","LICENSE.md","go.mod","go.sum","README.md","LUMA.md"} or path.suffix in {".go",".s",".crt",".proto",".patch"}):
            sources.append(path)
    sources.append(root / "internal/release/verify.pub")
    return sources


def write_source(root, paths, archive):
    """Keep source bytes identical across checkouts, machines and build jobs."""
    # Store rather than deflate so different zlib versions give the same digest.
    with ZipFile(archive, "w") as z:
        for path in sorted(paths, key=lambda item: item.relative_to(root).as_posix()):
            info = ZipInfo("Luma/" + path.relative_to(root).as_posix())
            info.create_system = 3
            mode = 0o755 if path.suffix in (".sh", ".command") else 0o644
            info.external_attr = (0o100000 | mode) << 16
            z.writestr(info, path.read_bytes())


COMMUNITY_APK = "Android-universal.apk"
LINUX = ("Linux-x64.deb", "Linux-x64.tar.gz")
DESKTOP = {
    "windows": ("Windows-x64.zip", "Windows-x64-Setup.exe"),
    "macos": ("macOS-universal.zip", "macOS-universal.dmg"),
}
MOBILE = {"android": ("Android-play-upload.aab",), "ios": ("iOS-TestFlight.ipa",)}
OUTPUTS = {**DESKTOP, **MOBILE}
APKS = ("Android-arm64-debug.apk", "Android-universal-debug.apk", "Android-beta-test.apk")
BUNDLE = "Android-play-unsigned.aab"
STAGING = (*DESKTOP["windows"], *DESKTOP["macos"], *APKS, BUNDLE, "store-kit.zip", "source.zip")


def check(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    check(not path.is_symlink() and path.is_file() and path.stat().st_size, "Missing or invalid " + path.name)
    with path.open("rb") as stream:
        return file_digest(stream)


def file_digest(stream):
    result = sha256()
    for block in iter(lambda: stream.read(1 << 20), b""):
        result.update(block)
    return result.hexdigest()


def filenames(meta, suffixes):
    return [f"Luma-{meta['version']}-{suffix}" for suffix in suffixes]


def verify_sums(directory, expected):
    manifest = directory / "SHA256SUMS.txt"
    check(not manifest.is_symlink(), "Invalid checksum file")
    records = {}
    for line in manifest.read_text(encoding="ascii").splitlines():
        checksum, _, name = line.partition("  ")
        check(name in expected and name not in records and re.fullmatch("[0-9a-f]{64}", checksum),
              "Invalid, duplicate or unexpected entry in SHA256SUMS.txt")
        records[name] = checksum
    check(set(records) == set(expected), "Incomplete checksum list")
    for name, checksum in records.items():
        check(digest(directory / name) == checksum, "Checksum mismatch for " + name)
    return records


def verify_source(root, archive):
    required = {"Luma/" + path.relative_to(root).as_posix(): path for path in source_inputs(root)}
    with ZipFile(archive) as z:
        check(len(z.namelist()) == len(required) and set(z.namelist()) == set(required), "Source inventory differs")
        for name, path in required.items():
            check(not path.is_symlink() and path.read_bytes() == z.read(name), "Source differs: " + name)


def verify_desktop_archives(root, directory, prefix, source, targets=tuple(DESKTOP)):
    resources = {p.name: p.read_bytes() for p in (root / "cmd/luma/ui").iterdir() if p.is_file()}
    for target in targets:
        archive = DESKTOP[target][0]
        with ZipFile(directory / (prefix + archive)) as z:
            check(z.read(source.name) == source.read_bytes(), "Mismatched desktop source")
            if target == "macos":
                info = plistlib.loads(z.read("Luma.app/Contents/Info.plist"))
                check(info == plistlib.loads((root / "desktop/Info.plist").read_bytes()), "macOS metadata differs")
                binary = z.read("Luma.app/Contents/MacOS/Luma")
            else:
                binary = z.read("Luma.exe")
                check((root / "desktop/windows.manifest").read_bytes() in binary, "Stale Windows manifest")
            for name, value in resources.items():
                check(value in binary, f"{target} stale UI {name}")
            check((root / "internal/release/verify.pub").read_bytes() in binary, "Stale desktop update key")


def verify_stage(root, directory, meta):
    check(not (directory / "latest.json").exists(), "Staging must not contain a live update feed")
    sums = verify_sums(directory, filenames(meta, STAGING))
    prefix = f"Luma-{meta['version']}-"
    source = directory / (prefix + "source.zip")
    verify_source(root, source)
    verify_desktop_archives(root, directory, prefix, source)
    resources = {p.name: p.read_bytes() for p in (root / "cmd/luma/ui").iterdir() if p.is_file()}
    for suffix in (*APKS, BUNDLE):
        with ZipFile(directory / (prefix + suffix)) as z:
            folder = "base/assets/" if suffix == BUNDLE else "assets/"
            for name, value in resources.items():
                check(z.read(folder + name) == value, f"{suffix} stale UI {name}")
    with ZipFile(directory / (prefix + "store-kit.zip")) as z:
        check(len([p for p in z.namelist() if p.endswith(".png")]) == 24, "Incomplete store kit")
        for file in (root / "store").iterdir():
            if file.suffix in {".md", ".html"}:
                check(z.read(file.name) == file.read_bytes(), "Stale store file " + file.name)
    return sums
