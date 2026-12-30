"""Verify Android candidate metadata, native libraries and upgrade identities."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
from xml.etree import ElementTree
from zipfile import ZipFile


def require(condition, context):
    if not condition:
        raise SystemExit("Android release check failed: " + context)


def check_native(archive):
    """ZIP alignment does not guarantee 16 KiB Android ELF loadability."""
    import struct
    count = 0
    for name in archive.namelist():
        if not name.endswith(".so"):
            continue
        parts = name.split("/")
        require(len(parts) >= 3 and parts[-3] == "lib", "Unexpected JNI path")
        abi = parts[-2]
        machines = {"arm64-v8a": (2, 183), "x86_64": (2, 62), "armeabi-v7a": (1, 40)}
        require(abi in machines, "Unsupported ABI " + abi)
        data = archive.read(name)
        width, machine = machines[abi]
        require(len(data) >= 64 and data[:6] == b"\x7fELF" + bytes([width, 1])
                and struct.unpack_from("<H", data, 18)[0] == machine, name + " ELF architecture")
        if width == 2:
            offset = struct.unpack_from("<Q", data, 32)[0]
            size, n = struct.unpack_from("<HH", data, 54)
            require(size == 56 and offset + n * size <= len(data), name + " program headers")
            loads = 0
            for i in range(n):
                kind, _, pos, address, _, length, _, alignment = struct.unpack_from(
                    "<II6Q", data, offset + i * size)
                if kind != 1:
                    continue
                loads += 1
                require(alignment >= 16384 and alignment & (alignment - 1) == 0
                        and (pos - address) % alignment == 0 and pos + length <= len(data),
                        name + " PT_LOAD must be 16 KiB compatible")
            require(loads, name + " missing PT_LOAD")
        count += 1
    require(count, "Missing native libraries")


def apk_signer(signer, apk):
    signed = subprocess.check_output([signer, "verify", "--print-certs", apk], text=True)
    cert = re.findall(r"Signer #\d+ certificate SHA-256 digest: ([\da-fA-F]{64})", signed)
    require(len(cert) == 1, apk.name + " signer")
    return cert[0].lower()


def check_upgrade(previous, tag, package, build_number, cert, aapt, signer):
    matches = list(Path(previous).glob("Luma-*-Android-" + tag + ".apk"))
    require(len(matches) == 1, "expected one previous " + tag + " APK")
    apk = matches[0]
    meta = subprocess.check_output([aapt, "dump", "badging", apk], text=True)
    match = re.search(r"^package: name='([^']+)' versionCode='(\d+)'", meta, re.M)
    require(match and match.group(1) == package, tag + " previous package ID")
    if "LUMA_PREVIOUS_CODE" in os.environ:
        require(match.group(2) == os.environ["LUMA_PREVIOUS_CODE"], tag + " previous version code mismatch")
    if "LUMA_PREVIOUS_VERSION" in os.environ:
        require(("versionName='" + os.environ["LUMA_PREVIOUS_VERSION"] + "'") in meta.splitlines()[0],
                tag + " previous version mismatch")
    require(int(match.group(2)) < int(build_number), tag + " version code did not increase")
    require(apk_signer(signer, apk) == cert, tag + " upgrade certificate mismatch")
    print("Upgrade metadata verified", tag, match.group(2), "->", build_number, flush=True)


def check_mobile(root, version, build_number):
    android = "{http://schemas.android.com/apk/res/android}"
    manifest = ElementTree.parse(root / "android/app/src/main/AndroidManifest.xml").getroot()
    require(manifest.get(android + "versionName") == version, "version name")
    require(manifest.get(android + "versionCode") == build_number, "build number")
    sdk = Path(os.environ["ANDROID_HOME"]) / "build-tools/36.0.0"
    bundletool = os.environ["BUNDLETOOL"]
    exe = ".exe" if os.name == "nt" else ""
    signer = sdk / ("apksigner.bat" if os.name == "nt" else "apksigner")
    build = root / "build"
    bundle = build / "Luma-Android-play-unsigned.aab"
    dump = subprocess.check_output(["java", "-jar", bundletool, "dump", "manifest",
                                   "--bundle=" + str(bundle), "--module=base"])
    play = ElementTree.fromstring(dump)
    expected_id = os.getenv("LUMA_PACKAGE_ID") or manifest.get("package")
    require(play.get("package") == expected_id, "Play application ID")
    require(play.find("application").get(android + "debuggable", "false") == "false", "debuggable AAB")
    for field in ("versionCode", "versionName"):
        require(play.get(android + field) == manifest.get(android + field), "Play " + field)
    require(play.find("uses-sdk").get(android + "targetSdkVersion") == "36", "Play SDK")
    with ZipFile(bundle) as z:
        check_native(z)
        play_code = z.read("base/dex/classes.dex")
        native = {n[5:]: hashlib.sha256(z.read(n)).digest() for n in z.namelist() if n.endswith(".so")}
    certificates = set()
    direct_code = None
    for tag in ("arm64-debug", "universal-debug", "beta-test"):
        apk = build / ("Luma-Android-" + tag + ".apk")
        beta = tag == "beta-test"
        package = "app.luma.client.beta" if beta else "app.luma.client"
        label = "Luma Beta" if beta else "Luma"
        meta = subprocess.check_output([sdk / ("aapt2"+exe), "dump", "badging", apk], text=True)
        for value in ("package: name='" + package + "'", "versionCode='" + build_number + "'",
                      "versionName='" + version + "'", "targetSdkVersion:'36'", "minSdkVersion:'26'",
                      "application: label='" + label + "'"):
            require(value in meta, tag + " " + value)
        subprocess.run([sdk / ("zipalign"+exe), "-c", "-P", "16", "4", apk], check=True)
        cert = apk_signer(signer, apk)
        certificates.add(cert)
        previous = os.getenv("LUMA_PREVIOUS_RELEASE")
        if previous:
            check_upgrade(previous, tag, package, build_number, cert, sdk / ("aapt2"+exe), signer)
        with ZipFile(apk) as z:
            check_native(z)
            code = z.read("classes.dex")
            require(code != play_code, tag + " must not use the Play-only node policy")
            if direct_code is None:
                direct_code = code
            require(code == direct_code, tag + " must use the same compatibility policy as the other APKs")
            for name in z.namelist():
                if name.endswith(".so"):
                    require(native.get(name) == hashlib.sha256(z.read(name)).digest(), tag + " " + name)
        print("Verified", tag, package, version, flush=True)
    require(len(certificates) == 1, "mismatched test signatures")
    pinned = os.getenv("LUMA_TEST_SHA256")
    if pinned:
        require(pinned.replace(":", "").lower() in certificates, "test signing key changed")
