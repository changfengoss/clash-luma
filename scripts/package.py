"""Package matching desktop builds, optional APKs, Android bundle and review kit."""
import argparse
from public_source import checked_sources
from artifacts import DESKTOP, verify_desktop_archives, verify_source, write_source
from version import sync
import shutil
import tarfile
from hashlib import sha256
from pathlib import Path
from plistlib import loads
from zipfile import ZIP_DEFLATED, ZipFile

root = Path(__file__).resolve().parent.parent
build = root / "build" / "desktop"
cli = argparse.ArgumentParser(description=__doc__)
cli.add_argument("out", nargs="?", type=Path, default=root / "build" / "dist")
desktop = cli.add_mutually_exclusive_group()
desktop.add_argument("--desktop", choices=DESKTOP, help="Package a single desktop platform instead of both")
desktop.add_argument("--without-desktop", action="store_true",
                 help="Package only source and selected Linux or Android variants")
cli.add_argument("--android", action="store_true", help="Include the debug APK from scripts/android.sh")
cli.add_argument("--installers", action="store_true", help="Include the installers for selected desktop platforms")
cli.add_argument("--linux", action="store_true", help="Include the Linux x64 desktop client")
cli.add_argument("--deb", action="store_true", help="Also build a Linux x64 Debian package using dpkg-deb")
cli.add_argument("--bundle", action="store_true", help="Include the unsigned store AAB")
cli.add_argument("--verify-mobile", action="store_true", help="Check Play metadata, APK IDs, signatures and native libraries with Android SDK tools")
cli.add_argument("--beta-apk", action="store_true", help="Include the isolated compatibility test APK")
cli.add_argument("--store-kit", action="store_true", help="Include bilingual pages, review checklist and UI previews")
args = cli.parse_args()
if args.without_desktop and args.installers:
    cli.error("--installers requires a desktop build")
out = args.out.resolve()
out.mkdir(parents=True, exist_ok=True)
version = sync()["version"]
if args.verify_mobile:
    if not all((args.android, args.beta_apk, args.bundle)):
        cli.error("--verify-mobile needs --android --beta-apk --bundle")
    from mobile_check import check_mobile
    check_mobile(root, version, loads((root / "desktop/Info.plist").read_bytes())["CFBundleVersion"])
base = f"Luma-{version}-"
src = out / (base + "source.zip")
win = out / (base + DESKTOP["windows"][0])
mac = out / (base + DESKTOP["macos"][0])
sources = checked_sources(root, index=(root / ".git").exists())
write_source(root, sources, src)
verify_source(root, src)
archives = [src]

if not args.without_desktop:
    targets = (args.desktop,) if args.desktop else tuple(DESKTOP)
    for target in targets:
        archive = out / (base + DESKTOP[target][0])
        folder = build / target
        with ZipFile(archive, "w", compression=ZIP_DEFLATED, compresslevel=6) as z:
            if archive == win:
                z.write(folder / "Luma.exe", "Luma.exe")
            else:
                app = folder / "Luma.app"
                for path in [app, *sorted(app.rglob("*"))]:
                    z.write(path, path.relative_to(folder).as_posix())
            for path in (root / "README.md", root / "LICENSE", root / "desktop/THIRD_PARTY_NOTICES.txt", src):
                z.write(path, path.name)

        archives.append(archive)
    verify_desktop_archives(root, out, base, src, targets)
notices = {"GPL-3.0.txt": root / "LICENSE", "THIRD_PARTY_NOTICES.txt": root / "desktop/THIRD_PARTY_NOTICES.txt"}
def check_assets(z, prefix):
    assets = {path.name: path for path in (root / "cmd/luma/ui").iterdir() if path.is_file()}
    for name, path in {**assets, **notices}.items():
        if z.read(prefix + "assets/" + name) != path.read_bytes():
            raise SystemExit(f"Stale Android asset {name}. Rebuild using scripts/android.sh.")

if args.android:
    for variant, abis in {
        "arm64": {"arm64-v8a"},
        "universal": {"arm64-v8a", "armeabi-v7a", "x86_64"},
    }.items():
        suffix = f"Android-{variant}-debug.apk"
        apk = root / "build" / ("Luma-" + suffix)
        with ZipFile(apk) as z:
            check_assets(z, "")
            libraries = {n for n in z.namelist() if n.endswith(".so")}
            if libraries != {f"lib/{abi}/libgojni.so" for abi in abis}:
                raise SystemExit(f"Unexpected ABI set for {variant}")
            z.getinfo("classes.dex")
        target = out / (base + suffix)
        shutil.copyfile(apk, target)
        archives.append(target)
if args.beta_apk:
    suffix = "Android-beta-test.apk"
    variant = root / "build" / ("Luma-" + suffix)
    with ZipFile(variant) as z:
        check_assets(z, "")
        z.getinfo("classes.dex")
        for abi in ("arm64-v8a", "armeabi-v7a", "x86_64"):
            z.getinfo(f"lib/{abi}/libgojni.so")
    target = out / (base + suffix)
    shutil.copyfile(variant, target)
    archives.append(target)
if args.bundle:
    suffix = "Android-play-unsigned.aab"
    bundle = root / "build" / ("Luma-" + suffix)
    with ZipFile(bundle) as z:
        check_assets(z, "base/")
        for entry in ("BundleConfig.pb", "base/dex/classes.dex", "base/manifest/AndroidManifest.xml", "base/resources.pb"):
            z.getinfo(entry)
        libs = {name for name in z.namelist() if name.endswith(".so")}
        if libs != {f"base/lib/{abi}/libgojni.so" for abi in ("arm64-v8a", "armeabi-v7a", "x86_64")}:
            raise SystemExit("Unexpected ABI set in Play bundle")
        if any(n.upper().startswith("META-INF/") and n.upper().endswith((".RSA", ".DSA", ".EC", ".SF")) for n in z.namelist()):
            raise SystemExit("Expected unsigned AAB")
    target = out / (base + suffix)
    shutil.copyfile(bundle, target)
    archives.append(target)
if args.store_kit:
    kit = out / (base + "store-kit.zip")
    with ZipFile(kit, "w", compression=ZIP_DEFLATED) as z:
        for doc in ("BETA.md", "REVIEW.md", "LISTING.md", "privacy-zh.html", "privacy-en.html", "terms-zh.html", "terms-en.html"):
            z.write(root / "store" / doc, doc)
        for name, path in notices.items():
            z.write(path, "licenses/" + name)
        for platform in ("android", "ios"):
            views = ["privacy", "home", "config", "diagnostics"]
            if platform == "android":
                views.extend(("preferences", "policy", "recovery", "update-alert"))
            for lang in ("zh", "en"):
                for view in views:
                    image = root / "build" / f"Luma-{platform}-{lang}-{view}.png"
                    z.write(image, f"previews/{platform}/{lang}/{view}.png")
    archives.append(kit)
for archive in archives:
    with ZipFile(archive) as z:
        assert z.testzip() is None
        if archive in (win, mac):
            assert z.read(src.name) == src.read_bytes()
        if archive == mac:
            assert z.getinfo("Luma.app/Contents/MacOS/Luma").external_attr >> 16 & 0o111
if args.installers:
    from installers import build_installers
    archives.extend(build_installers(root, out, version, src, targets))
if args.linux or args.deb:
    linux = root / "build/luma"
    with linux.open("rb") as stream:
        header = stream.read(20)
    if header[:6] != b"\x7fELF\x02\x01" or header[18:] != b"\x3e\x00":
        raise SystemExit("Expected a Linux x64 build at build/luma")
    target = out / (base + "Linux-x64.tar.gz")
    with tarfile.open(target, "w:gz", compresslevel=6) as tar:
        for path in (linux, root / "scripts/install-links.sh", root / "scripts/install-linux.sh",
                     root / "desktop/app.luma.client.Launcher.desktop", root / "cmd/luma/ui/mark.svg", root / "README.md", root / "LICENSE", root / "desktop/THIRD_PARTY_NOTICES.txt", src):
            info = tar.gettarinfo(str(path), arcname="Luma/" + path.name)
            info.mode = 0o755 if path == linux or path.suffix == ".sh" else 0o644
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            with path.open("rb") as source:
                tar.addfile(info, source)
    with tarfile.open(target) as tar:
        assert tar.extractfile("Luma/luma").read() == linux.read_bytes()
        assert tar.extractfile("Luma/" + src.name).read() == src.read_bytes()
    archives.append(target)
    if args.deb:
        from linux_package import build_deb
        archives.append(build_deb(root, out, version, src))

lines = []
for archive in archives:
    lines.append(f"{sha256(archive.read_bytes()).hexdigest()}  {archive.name}\n")
    print(archive.name, archive.stat().st_size, flush=True)
(out / "SHA256SUMS.txt").write_text("".join(lines), encoding="ascii")
