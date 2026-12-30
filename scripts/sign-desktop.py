"""Stage native publisher-signed desktop packages from a trusted local build."""
import argparse
import hashlib
import platform
import plistlib
import re
import shutil
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parents[1]
BUILD = ROOT / "build/desktop"
META = plistlib.loads((ROOT / "desktop/Info.plist").read_bytes())
VERSION = META["LumaVersion"]
PREFIX = "Luma-" + VERSION + "-"
DOCS = [ROOT / "README.md", ROOT / "LICENSE", ROOT / "desktop/THIRD_PARTY_NOTICES.txt"]


def run(*args):
    subprocess.run(args, check=True)


def check_inputs(source, archive, target):
    # Compare the native build with the packaging inputs. Never unpack or
    # execute a downloaded app from a release archive for signing.
    with ZipFile(source) as z:
        for path in DOCS + [ROOT / "desktop/Info.plist", ROOT / "desktop/setup.nsi",
                            ROOT / "internal/release/update.go", ROOT / "scripts/sign-desktop.py"]:
            if z.read("Luma/" + path.relative_to(ROOT).as_posix()) != path.read_bytes():
                raise SystemExit("Source package mismatch: " + path.name)
    with ZipFile(archive) as z:
        if z.read(source.name) != source.read_bytes():
            raise SystemExit("Source and desktop archives belong to different builds")
        paths = [target] if target.is_file() else list(target.rglob("*"))
        for path in paths:
            if path.is_symlink():
                raise SystemExit("Unexpected symlink: " + path.name)
            if path.is_file() and z.read(path.relative_to(target.parent).as_posix()) != path.read_bytes():
                raise SystemExit("Build and packaged application differ: " + path.name)


def windows(work, stage, source, archive, target, identity, url):
    app = work / "Luma.exe"
    installer = stage / (PREFIX + "Windows-x64-Setup.exe")
    shutil.copyfile(target, app)

    def sign(path):
        run("signtool.exe", "sign", "/sha1", identity, "/fd", "SHA256", "/tr", url,
            "/td", "SHA256", path)
        run("signtool.exe", "verify", "/pa", "/all", path)

    sign(app)
    version = META["CFBundleShortVersionString"] + "." + META["CFBundleVersion"]
    run("makensis.exe", "/V2", "/DVERSION=" + VERSION, "/DFILEVERSION=" + version,
        "/DPUBLISHER=" + identity, "/DTIMESTAMP_URL=" + url,
        "/DLUMA_EXE=" + str(app), "/DOUTPUT=" + str(installer),
        "/DSOURCE=" + str(source), ROOT / "desktop/setup.nsi")
    sign(installer)
    with ZipFile(stage / archive.name, "x", compression=ZIP_DEFLATED) as z:
        for path in [app, source, *DOCS]:
            z.write(path, path.name)


def macos(work, stage, source, archive, target, identity, profile):
    identities = subprocess.check_output(["security", "find-identity", "-v", "-p", "codesigning"], text=True)
    if not any(identity in line and '"Developer ID Application:' in line for line in identities.splitlines()):
        raise SystemExit("No valid Developer ID Application identity for this fingerprint")
    content = work / "portable"
    app = content / "Luma.app"
    dmg = stage / (PREFIX + "macOS-universal.dmg")
    shutil.copytree(target, app)
    run("codesign", "--force", "--options", "runtime", "--timestamp", "--sign", identity, app)
    run("codesign", "--verify", "--strict", "--deep", app)

    def notarize(submission, ticket):
        run("xcrun", "notarytool", "submit", submission, "--keychain-profile", profile, "--wait")
        run("xcrun", "stapler", "staple", ticket)
        run("xcrun", "stapler", "validate", ticket)

    if profile:
        package = work / "notary.zip"
        run("ditto", "-c", "-k", "--keepParent", app, package)
        notarize(package, app)
        run("spctl", "--assess", "--type", "execute", app)
    for doc in [*DOCS, source]:
        shutil.copyfile(doc, content / doc.name)
    run("ditto", "-c", "-k", content, stage / archive.name)
    image = work / "image"
    docs = image / "Luma-docs"
    docs.mkdir(parents=True)
    run("ditto", app, image / "Luma.app")
    (image / "Applications").symlink_to("/Applications", target_is_directory=True)
    for doc in DOCS:
        shutil.copyfile(doc, docs / doc.name)
    shutil.copyfile(source, docs / "Luma-source.zip")
    run("hdiutil", "create", "-volname", "Luma", "-srcfolder", image, "-format", "UDZO", dmg)
    run("codesign", "--timestamp", "--sign", identity, dmg)
    run("codesign", "--verify", "--strict", dmg)
    if profile:
        notarize(dmg, dmg)
    run("hdiutil", "verify", dmg)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("dist", type=Path, help="Local output of scripts/package.py")
    cli.add_argument("--identity", required=True, help="40 hex characters of the signing certificate thumbprint")
    cli.add_argument("--timestamp-url", help="Windows HTTPS RFC 3161 timestamp endpoint")
    cli.add_argument("--notarize", metavar="KEYCHAIN_PROFILE", help="Submit signed app and DMG to Apple and staple both")
    opts = cli.parse_args()
    system = platform.system()
    identity = opts.identity.upper()
    if not re.fullmatch("[0-9A-F]{40}", identity):
        cli.error("Expected a certificate thumbprint")
    if system == "Windows":
        if opts.notarize or not re.fullmatch(r"https://[a-zA-Z0-9.-]+(?:/[a-zA-Z0-9._/-]*)?", opts.timestamp_url or ""):
            cli.error("Set a Windows HTTPS timestamp URL without query or credentials")
        target, suffix = BUILD / "windows/Luma.exe", "Windows-x64.zip"
    elif system == "Darwin":
        if opts.timestamp_url:
            cli.error("--timestamp-url is Windows only")
        target, suffix = BUILD / "macos/Luma.app", "macOS-universal.zip"
    else:
        cli.error("Run on Windows or macOS with the platform developer tools")
    dist = opts.dist.resolve()
    source, archive = dist / (PREFIX + "source.zip"), dist / (PREFIX + suffix)
    if not target.exists() or target.is_symlink():
        cli.error("Build the target application locally first")
    check_inputs(source, archive, target)
    destination = dist / ("signed-" + system.lower())
    if destination.exists():
        cli.error("Existing signed output directory, choose a fresh package directory")
    with tempfile.TemporaryDirectory(dir=dist) as tmp:
        work = Path(tmp)
        stage = work / "signed"
        stage.mkdir()
        if system == "Windows":
            windows(work, stage, source, archive, target, identity, opts.timestamp_url)
        else:
            macos(work, stage, source, archive, target, identity, opts.notarize)
        sums = "".join(hashlib.sha256(p.read_bytes()).hexdigest() + "  " + p.name + "\n"
                       for p in sorted(stage.iterdir()))
        (stage / "SHA256SUMS.txt").write_text(sums, encoding="ascii")
        stage.rename(destination)
    print("Signed packages:", destination)
    print("Recreate the update feed after assembling both platforms.")


if __name__ == "__main__":
    main()
