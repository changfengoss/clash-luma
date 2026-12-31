"""Build and verify local Luma releases. No publish or store-upload operation."""
import argparse
import base64
import json
import os
from pathlib import Path
import platform
import runpy
import shutil
import subprocess
import sys
import tempfile
import tarfile
from zipfile import BadZipFile, ZipFile

import version
from acceptance import assemble_desktop, record_signing, status, write_json
from artifacts import COMMUNITY_APK, BUNDLE, DESKTOP, LINUX, OUTPUTS, check, digest, filenames, verify_stage, verify_sums

ROOT = version.ROOT
PY = sys.executable


def run(*args, extra=None):
    subprocess.run(args, cwd=ROOT, check=True, env={**os.environ, **(extra or {})})


def validate():
    version.sync()
    run("go", "mod", "verify")
    run(PY, "scripts/public_source.py")
    run(PY, "scripts/audit_notices.py")
    run("go", "test", "-race", "-count=1", "-timeout=240s", "./...")
    run("go", "vet", "./...")
    for osname in ("windows", "darwin"):
        run("go", "vet", "./cmd/luma", "./internal/...",
            extra={"GOOS": osname, "GOARCH": "amd64", "CGO_ENABLED": "0"})
    run("bash", "scripts/test-recovery.sh")
    if sys.platform == "darwin":
        run("bash", "scripts/test-widget.sh")
    for name in ("distribution", "release", "public", "github"):
        run(PY, f"scripts/test-{name}.py", "-v")
    run("node", "scripts/regions-test.cjs")
    run("node", "scripts/mobile-ui-test.cjs", extra={"LUMA_COMMUNITY_TEST":"1", "STORE_SHOTS":""})
    run("node", "scripts/mobile-ui-test.cjs", extra={"LUMA_IMPORT_TEST":"1","STORE_SHOTS":"","LUMA_POLL_TEST":""})
    run("node", "scripts/mobile-ui-test.cjs", extra={"LUMA_PLATFORM_TEST":"1", "STORE_SHOTS":"", "LUMA_POLL_TEST":""})
    run("go", "build", "-race", "-o", "build/luma-race", "./cmd/luma")
    run("node", "scripts/automation-test.cjs", extra={"LUMA_BIN": "./build/luma-race"})
    run("node", "scripts/ui-test.cjs", extra={"LUMA_BIN": "./build/luma-race"})
    run("node", "scripts/node-editor-test.cjs", extra={"LUMA_BIN": "./build/luma-race"})
    run("node", "scripts/mobile-ui-test.cjs", extra={"LUMA_BETA20_TEST": "1", "STORE_SHOTS": "", "LUMA_POLL_TEST": ""})
    run("node", "scripts/mobile-ui-test.cjs", extra={"STORE_SHOTS": "", "LUMA_POLL_TEST": ""})
    run("node", "scripts/mobile-ui-test.cjs", extra={"LUMA_POLL_TEST": "1"})


def prior(meta, previous):
    # Verify the reference packages before using their signing identities.
    from artifacts import APKS
    check(previous.is_dir(), "Supply the previous release directory")
    prior_meta = meta["previous"]
    required = filenames(prior_meta, APKS)
    sums = {}
    for line in (previous / "SHA256SUMS.txt").read_text(encoding="ascii").splitlines():
        value, _, name = line.partition("  ")
        if name in required:
            check(name not in sums, "Duplicate previous package")
            sums[name] = value
    for name in required:
        check(sums.get(name) == digest(previous / name), "Previous release mismatch: " + name)
    from mobile_check import apk_signer
    signer = Path(os.environ["ANDROID_HOME"]) / "build-tools/36.0.0/apksigner"
    pinned = apk_signer(signer, previous / required[0])
    configured = os.getenv("LUMA_TEST_SHA256", pinned).replace(":", "").lower()
    check(configured == pinned, "Previous test signing certificate differs from configured pin")
    return {"LUMA_PREVIOUS_RELEASE": str(previous), "LUMA_TEST_SHA256": pinned,
            "LUMA_PREVIOUS_CODE": str(prior_meta["build"]), "LUMA_PREVIOUS_VERSION": prior_meta["version"]}


def build():
    # Build the native library once, then use precisely that AAR in all variants.
    check(not os.environ.get("MOBILE_AAR"), "Unset MOBILE_AAR for a fresh build")
    run("bash", "scripts/desktop.sh")
    run("bash", "scripts/android.sh")
    aar = {"MOBILE_AAR": str(ROOT / "android/app/libs/mobile.aar")}
    run("bash", "scripts/android.sh", "--bundle", extra=aar)
    run("bash", "scripts/android.sh", "--beta-apk", extra=aar)
    run("node", "scripts/mobile-ui-test.cjs", extra={"STORE_SHOTS": "1", "LUMA_POLL_TEST": ""})


def fresh(destination, create):
    """Make a batch visible only after successful checks, in a new folder."""
    check(not destination.exists() and not destination.is_symlink(), "Choose an unused output directory")
    destination.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination.parent) as tmp:
        output = Path(tmp) / "output"
        output.mkdir()
        create(output)
        check(not destination.exists(), "Output appeared during build")
        output.rename(destination)


def package(meta, previous, destination):
    env = prior(meta, previous)

    def populate(output):
        run(PY, "scripts/package.py", output, "--android", "--beta-apk", "--bundle", "--verify-mobile",
            "--store-kit", "--installers", extra=env)
        sums = verify_stage(ROOT, output, meta)
        write_json(output / "READINESS.json", status(meta, sums, output / "signed"))
    fresh(destination, populate)


def sign(meta, stage, sums, opts):
    name = opts.platform
    target = opts.signed / name
    system = platform.system()
    check(not opts.notarize or name == "macos", "--notarize is for the macOS target only")
    check(not opts.timestamp_url or name == "windows", "--timestamp-url is for Windows only")

    def populate(output):
        if name in DESKTOP:
            native = {"windows": "Windows", "macos": "Darwin"}[name]
            check(system == native, "Native signing requires " + native)
            args = [PY, "scripts/sign-desktop.py", stage, "--identity", os.environ["LUMA_CERT"]]
            if name == "macos":
                check(opts.notarize, "Explicit --notarize KEYCHAIN_PROFILE required to submit to Apple")
                args += ["--notarize", opts.notarize]
            else:
                check(opts.timestamp_url, "Windows timestamp URL required")
                args += ["--timestamp-url", opts.timestamp_url]
            run(*args)
            work = stage / ("signed-" + native.lower())
            expected = filenames(meta, DESKTOP[name])
            verify_sums(work, expected)
            for item in expected:
                shutil.copyfile(work / item, output / item)
        elif name == "android":
            bundle = ROOT / "build/Luma-Android-play-unsigned.aab"
            check(sums[filenames(meta, [BUNDLE])[0]] == digest(bundle), "Play bundle differs from staging")
            run("bash", "scripts/sign-android.sh", "--play")
            shutil.copyfile(ROOT / "build/Luma-Android-play-upload.aab", output / filenames(meta, OUTPUTS[name])[0])
        else:
            check(system == "Darwin", "iOS requires macOS and Xcode")
            run("bash", "scripts/ios-beta.sh", "--testflight",
                extra={"LUMA_IPA_OUT": str(output / filenames(meta, OUTPUTS[name])[0])})
        record_signing(meta, name, sums, output)
    fresh(target, populate)


def check_linux_pair(directory, meta, source):
    """Compare the two packages without executing or extracting their contents."""
    deb, tar = (directory / name for name in filenames(meta, LINUX))

    def member(archive, path):
        entries = [f for f in archive if f.name.removeprefix("./") == path]
        check(len(entries) == 1 and entries[0].isfile(), "Invalid Linux package member " + path)
        return archive.extractfile(entries[0]).read()

    with tarfile.open(tar, "r:gz") as archive:
        check(member(archive, "Luma/" + source.name) == source.read_bytes(), "Linux archive source differs")
        binary = member(archive, "Luma/luma")
        check(binary.startswith(b"\x7fELF\x02\x01") and binary[18:20] == b"\x3e\x00", "Expected x64 ELF")
    with tempfile.TemporaryFile() as stream:
        subprocess.run(["dpkg-deb", "--fsys-tarfile", deb], stdout=stream, check=True)
        stream.seek(0)
        with tarfile.open(fileobj=stream) as archive:
            check(member(archive, "usr/share/doc/luma/" + source.name) == source.read_bytes(),
                  "Debian package source differs")
            check(member(archive, "usr/bin/luma") == binary, "Linux binaries differ")


def verify_feed(directory, meta):
    expected = filenames(meta, [part for pair in DESKTOP.values() for part in pair])
    source = filenames(meta, ["source.zip"])[0]
    linux = filenames(meta, LINUX)
    if any((directory / name).exists() for name in linux):
        expected.extend(linux)
    apk = filenames(meta, [COMMUNITY_APK])[0]
    if (directory / apk).exists():
        check(all(n in expected for n in linux), "Community releases require both Linux packages")
        expected.append(apk)
    sums = verify_sums(directory, expected + [source, "latest.json"])
    check({path.name for path in directory.iterdir()} == set(sums) | {"SHA256SUMS.txt"},
          "Only the verified desktop release files belong in the public directory")
    for archive, _ in DESKTOP.values():
        with ZipFile(directory / filenames(meta, [archive])[0]) as z:
            check(z.namelist().count(source) == 1 and z.read(source) == (directory / source).read_bytes(),
                  "Published source differs from the signed desktop archive")
    feed = json.loads((directory / "latest.json").read_text(encoding="ascii"))
    payload = base64.b64decode(feed["payload"], validate=True)
    signature = base64.b64decode(feed["signature"], validate=True)
    with tempfile.TemporaryDirectory() as tmp:
        body, sig = Path(tmp) / "body", Path(tmp) / "sig"
        body.write_bytes(payload)
        sig.write_bytes(signature)
        run("openssl", "pkeyutl", "-verify", "-rawin", "-pubin", "-inkey", "internal/release/verify.pub",
            "-in", body, "-sigfile", sig)
    check(json.loads(payload) == {"version": meta["version"], "files": {k: sums[k] for k in expected}},
          "Signed payload does not match desktop release")
    if apk in sums:
        from community import validate_apk, audit_packages
        validate_apk(directory / apk, meta)
        audit_packages(directory)
    if linux[0] in sums:
        check_linux_pair(directory, meta, directory / source)


def assemble(meta, stage, signed, sums, destination, accepted_linux=None):
    check("-" not in meta["version"], "Stable desktop releases only")

    def populate(output):
        assemble_desktop(meta, sums, signed, stage, output)
        if accepted_linux is not None:
            source = filenames(meta, ["source.zip"])[0]
            files = filenames(meta, LINUX)
            verified = verify_sums(accepted_linux, [source, *files])
            check(verified[source] == sums[source], "Linux packages are from a different source")
            for name in files:
                shutil.copyfile(accepted_linux / name, output / name)
                check(digest(output / name) == verified[name], "Linux file changed")
            check_linux_pair(output, meta, output / source)
        key = Path(os.environ["LUMA_SIGNING_KEY"]).resolve()
        check(all(folder.resolve() not in key.parents for folder in (stage, signed, destination)),
              "Keep signing keys outside all release directories")
        runpy.run_path(str(ROOT / "scripts/sign-release.py"))["sign_feed"](output, key)
        verify_feed(output, meta)
    fresh(destination, populate)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("check", help="Metadata, Go, JVM, distribution and UI checks")
    for name in ("build", "package"):
        task = commands.add_parser(name, help="Full rehearsal" if name == "build" else "Package existing local builds")
        task.add_argument("directory", type=Path)
        task.add_argument("--previous", type=Path, required=True)
    for name in ("verify", "sign", "status", "assemble", "verify-feed"):
        task = commands.add_parser(name)
        task.add_argument("directory", type=Path)
        if name in ("status", "sign", "assemble"):
            task.add_argument("--signed", type=Path, required=True)
        if name == "sign":
            task.add_argument("platform", choices=tuple(OUTPUTS))
            task.add_argument("--timestamp-url")
            task.add_argument("--notarize", metavar="KEYCHAIN_PROFILE")
        if name == "assemble":
            task.add_argument("--out", type=Path, required=True)
            task.add_argument("--accepted-linux", type=Path,
                              help="Include a separately tested and approved Linux-only package set")
    opts = parser.parse_args()
    if opts.action == "check":
        validate()
        return 0
    meta = version.sync()
    directory = opts.directory.absolute()
    if opts.action in ("build", "package"):
        check(not directory.exists(), "Choose a new staging directory")
        if opts.action == "build":
            validate()
            build()
        package(meta, opts.previous.resolve(), directory)
        print("Internal staging complete", directory.name)
        return 0
    if opts.action == "verify-feed":
        verify_feed(directory, meta)
        return 0
    sums = verify_stage(ROOT, directory, meta)
    if opts.action == "verify":
        print("Staging verified", meta["version"], meta["build"], len(sums), "artifacts")
        return 0
    opts.signed = opts.signed.absolute()
    if opts.action == "status":
        report = status(meta, sums, opts.signed)
        print(json.dumps(report, indent=2))
        return 0 if all(item["accepted"] for item in report["platforms"].values()) else 2
    if opts.action == "sign":
        sign(meta, directory, sums, opts)
    elif opts.action == "assemble":
        assemble(meta, directory, opts.signed, sums, opts.out.absolute(), opts.accepted_linux)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError, BadZipFile) as err:
        print("Release checks failed:", err, file=sys.stderr)
        sys.exit(1)
