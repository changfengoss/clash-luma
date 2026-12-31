"""Build a reviewed, signed four-platform directory locally. No network or publication."""
import argparse
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
from zipfile import ZipFile

import release
import version
from artifacts import (COMMUNITY_APK, DESKTOP, LINUX, check, digest, filenames,
                       verify_desktop_archives, verify_source)
from mobile_check import check_native
from public_source import checked_sources

ROOT = version.ROOT
APP = "app.luma.client.community"
ABIS = {"arm64-v8a", "armeabi-v7a", "x86_64"}


def sdk(name):
    return Path(os.environ["ANDROID_HOME"]) / "build-tools/36.0.0" / name


def validate_apk(apk, meta, signed=True):
    """Read metadata without executing APK contents. Never print a certificate subject."""
    check(not apk.is_symlink() and apk.is_file(), "Missing community APK")
    info = subprocess.check_output([sdk("aapt2"), "dump", "badging", apk], text=True)
    header = f"package: name='{APP}' versionCode='{meta['build']}' versionName='{meta['version']}'"
    check(info.startswith(header + " ") and "application-debuggable" not in info
          and "minSdkVersion:'26'" in info and "targetSdkVersion:'36'" in info,
          "Expected the current non-debuggable community package")
    subprocess.run([sdk("zipalign"), "-c", "-P", "16", "4", apk], check=True)
    with ZipFile(apk) as z:
        names = z.namelist()
        check(len(names) == len(set(names)) and "classes.dex" in names, "Invalid APK entries")
        check({name for name in names if name.endswith(".so")} ==
              {f"lib/{abi}/libgojni.so" for abi in ABIS}, "Unexpected community ABIs")
        check_native(z)
        public_key = (ROOT / "internal/release/verify.pub").read_bytes()
        for abi in ABIS:
            check(public_key in z.read(f"lib/{abi}/libgojni.so"), "Stale Android update key")
        assets = {p.name: p for p in (ROOT / "cmd/luma/ui").iterdir() if p.is_file()}
        assets.update({"GPL-3.0.txt": ROOT / "LICENSE", "THIRD_PARTY_NOTICES.txt": ROOT / "desktop/THIRD_PARTY_NOTICES.txt"})
        for name, path in assets.items():
            check(z.read("assets/" + name) == path.read_bytes(), "Stale APK asset " + name)
    if signed:
        expected = meta.get("androidCertificateSHA256", "")
        check(re.fullmatch("[0-9a-f]{64}", expected), "Pin androidCertificateSHA256 before distribution")
        info = subprocess.check_output([sdk("apksigner"), "verify", "--print-certs", apk], text=True)
        fingerprints = re.findall(r"Signer #\d+ certificate SHA-256 digest: ([\da-fA-F]{64})", info)
        check([x.lower() for x in fingerprints] == [expected] and
              not re.search(r"CN\s*=\s*Android Debug", info, re.I), "Unexpected or debug APK signer")


def sign_apk(apk, meta, destination):
    private = Path(os.environ["LUMA_APK_KEYSTORE"]).resolve(strict=True)
    check(ROOT not in private.parents and destination.parent not in private.parents,
          "Keep the Android signing key outside source and output")
    alias = os.environ["LUMA_APK_ALIAS"]
    check(alias.lower() != "androiddebugkey", "Refusing Android Debug")
    validate_apk(apk, meta, signed=False)
    subprocess.run([sdk("apksigner"), "sign", "--ks", private, "--ks-key-alias", alias,
                    "--ks-pass", "env:LUMA_APK_STORE_PASS", "--key-pass", "env:LUMA_APK_KEY_PASS",
                    "--v4-signing-enabled", "false", "--out", destination, apk], check=True)
    validate_apk(destination, meta)


def copy_checked(folder, out, meta, suffixes):
    names = filenames(meta, suffixes)
    # macOS and Ubuntu CI use separate directories. A combined local set also works.
    for name in names:
        path = folder / name
        check(path.is_file() and not path.is_symlink(), "Unsafe package input " + name)
        checksum = digest(path)
        check((folder / "SHA256SUMS.txt").read_text().splitlines().count(checksum + "  " + name) == 1,
              "Missing or stale checksum for " + name)
        target = out / name
        if not target.exists():
            shutil.copyfile(path, target)
        check(digest(target) == checksum, "Input packages are from different builds")


def assemble(meta, args):
    checked_sources(ROOT, index=(ROOT / ".git").exists())
    key = Path(os.environ["LUMA_SIGNING_KEY"]).resolve(strict=True)
    check(re.fullmatch("[0-9a-f]{64}", meta.get("androidCertificateSHA256", "")),
          "Pin androidCertificateSHA256 before distribution")
    check(all(p.resolve() not in key.parents for p in [ROOT, args.out, args.macos, args.windows, args.linux]),
          "Keep the update key outside all package directories")
    if "-" not in meta["version"]:
        check(args.windows.resolve() == args.macos.resolve() == args.linux.resolve(),
              "Stable builds require a single previously accepted, signed desktop set with Linux")
        release.verify_feed(args.windows, meta)

    def populate(out):
        for folder, suffixes in [(args.macos, DESKTOP["macos"]), (args.windows, DESKTOP["windows"]),
                                 (args.linux, LINUX)]:
            copy_checked(folder, out, meta, ["source.zip", *suffixes])
        source = out / filenames(meta, ["source.zip"])[0]
        verify_source(ROOT, source)
        verify_desktop_archives(ROOT, out, f"Luma-{meta['version']}-", source)
        release.check_linux_pair(out, meta, source)
        apk = out / filenames(meta, [COMMUNITY_APK])[0]
        sign_apk(args.apk, meta, apk)
        audit_packages(out)
        (out / "SHA256SUMS.txt").write_text(f"{digest(source)}  {source.name}\n", encoding="ascii")
        runpy.run_path(str(ROOT / "scripts/sign-release.py"))["sign_feed"](out, key, community=True)
        release.verify_feed(out, meta)
    release.fresh(args.out, populate)
    print("Reviewed SHA256SUMS.txt digest", digest(args.out / "SHA256SUMS.txt"))


# Unlike a source scan, executable contents can include NULs and code constants.
# Check embedded build paths and unambiguous credential markers without logging matches.
PRIVATE = re.compile(rb"(?i)(?:/(?:Users|home)/[\w.-]{2,}/|[A-Z]:\\Users\\[\w.-]+\\|/var/folders/[a-z0-9]{2}/[\w-]+/|"
                     rb"-----BEGIN (?:OPENSSH |RSA |EC )?PRIVATE KEY-----|github_pat_[a-z0-9_]{45,}|gh[pousr]_[a-z0-9]{36})")


def audit_blob(data):
    # Prebuilt third-party Rust libraries reference the upstream toolchain.
    for hit in PRIVATE.finditer(data):
        if hit.group() == b"/home/" + b"admin/" and data.startswith(
                (b".cargo/registry/src/", b".rustup/toolchains/"), hit.end()):
            continue
        raise ValueError("Possible private build path or credential in binary")


def audit_packages(folder):
    import tarfile
    for p in folder.iterdir():
        check(p.is_file() and not p.is_symlink(), "Unexpected package entry")
        if p.name in ("latest.json", "SHA256SUMS.txt") or p.name.endswith("-source.zip"):
            continue
        if p.suffix in (".apk", ".zip", ".aab"):
            audit_archive(p)
        elif p.name.endswith(".tar.gz"):
            with tarfile.open(p) as archive:
                audit_blob(archive.extractfile("Luma/luma").read())
        elif p.suffix == ".exe":
            audit_blob(p.read_bytes())


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    sub = cli.add_subparsers(dest="action", required=True)
    sub.add_parser("check-apk").add_argument("apk", type=Path)
    sub.add_parser("audit").add_argument("folder", type=Path)
    build = sub.add_parser("assemble")
    for name in ("windows", "macos", "linux", "apk", "out"):
        build.add_argument("--" + name, required=True, type=Path)
    args = cli.parse_args()
    meta = version.sync()
    if args.action == "check-apk":
        validate_apk(args.apk, meta, signed=False)
        audit_archive(args.apk)
    elif args.action == "audit":
        audit_packages(args.folder)
    else:
        assemble(meta, args)


def audit_archive(p):
    with ZipFile(p) as z:
        for member in z.infolist():
            name = member.filename.lower()
            check(not name.endswith((".pem", ".key", ".jks", ".p12", ".keystore", ".mobileprovision", ".env"))
                  and not name.startswith("/") and ".." not in name.split("/"), "Unsafe package entry")
            if name.endswith((".so", ".dex", ".exe", "/macos/luma", ".js", ".html")):
                check(member.file_size <= 256 << 20, "Oversized member")
                audit_blob(z.read(member))


if __name__ == "__main__":
    main()
