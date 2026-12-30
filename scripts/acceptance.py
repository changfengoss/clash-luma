"""Local signing receipts and explicit human acceptance for a specific set of bytes.

These JSON records are for a trusted release team. They do not establish
publisher identity. Only platform tools verify OS signatures.
"""
import json
import shutil
from zipfile import ZipFile

from artifacts import DESKTOP, OUTPUTS, check, digest, filenames

COMMON = ("realDevice", "installUpgrade", "sleepWake", "networkHandover", "disconnectRecovery",
          "batteryReviewed", "licenseReviewed")
CHECKS = {
    "windows": COMMON + ("win10And11", "systemProxyRestored", "tunService", "uninstall", "publisherVerified"),
    "macos": COMMON + ("intelAndAppleSilicon", "systemProxyRestored", "tunService", "uninstall", "gatekeeper"),
    "android": COMMON + ("playInternalTrack", "vpnConsent", "revokePermission", "storeDisclosures", "realScreenshots"),
    "ios": COMMON + ("testFlight", "packetTunnel", "revokePermission", "storeDisclosures", "realScreenshots"),
}
PROOFS = {
    "windows": "authenticode",
    "macos": "developer-id-notarized",
    "android": "play-upload",
    "ios": "testflight-export",
}


def write_json(path, value):
    with path.open("x", encoding="utf-8") as stream:
        json.dump(value, stream, sort_keys=True, indent=2, ensure_ascii=False)
        stream.write("\n")


def read_json(path):
    check(path.is_file() and not path.is_symlink(), "Missing " + path.name)
    value = json.loads(path.read_text(encoding="utf-8"))
    check(isinstance(value, dict), "Invalid object in " + path.name)
    return value


def receipt(meta, platform, sums, directory):
    names = filenames(meta, OUTPUTS[platform])
    source = filenames(meta, ["source.zip"])[0]
    hashes = {name: digest(directory / name) for name in names}
    check(not set(hashes.values()).intersection(sums.values()), "Unsigned staging bytes cannot be promoted")
    if platform in DESKTOP:
        from hashlib import sha256
        with ZipFile(directory / names[0]) as z:
            check(sha256(z.read(source)).hexdigest() == sums[source], "Signed archive has a different source package")
    return dict(platform=platform, version=meta["version"], build=meta["build"],
                sourceSHA256=sums[source], files=hashes, verification=PROOFS[platform])


def record_signing(meta, platform, sums, directory):
    record = directory / "signing.json"
    write_json(record, receipt(meta, platform, sums, directory))
    write_json(directory / "acceptance.json", dict(signingSHA256=digest(record), deviceOS="", continuousHours=0,
                                                  checks=dict.fromkeys(CHECKS[platform], False)))


def review(meta, platform, sums, directory):
    check(not directory.is_symlink(), "Invalid platform directory")
    record = directory / "signing.json"
    value = read_json(record)
    check(value == receipt(meta, platform, sums, directory), "Signing record or package mismatch")
    form = read_json(directory / "acceptance.json")
    check(form.get("signingSHA256") == digest(record), "Acceptance is for another build")
    pending = []
    device = form.get("deviceOS")
    if not isinstance(device, str) or not device.strip():
        pending.append("deviceOS")
    hours = form.get("continuousHours")
    if type(hours) not in (int, float) or not 8 <= hours < float("inf"):
        pending.append("continuousHours >= 8")
    answers = form.get("checks")
    check(isinstance(answers, dict) and set(answers) == set(CHECKS[platform]), "Invalid acceptance checklist")
    pending.extend(key for key in CHECKS[platform] if answers[key] is not True)
    return pending


def status(meta, sums, signed):
    result = {}
    for platform in OUTPUTS:
        folder = signed / platform
        if not (folder / "signing.json").is_file():
            remaining = [PROOFS[platform], "deviceOS", "continuousHours >= 8", *CHECKS[platform]]
        else:
            remaining = review(meta, platform, sums, folder)
        result[platform] = {"accepted": not remaining, "pending": remaining}
    return {"version": meta["version"], "build": meta["build"], "platforms": result}


def assemble_desktop(meta, sums, signed, staging, output):
    """Copy exactly four accepted desktop files and the matching source ZIP."""
    for platform in DESKTOP:
        pending = review(meta, platform, sums, signed / platform)
        check(not pending, f"{platform} acceptance incomplete: " + ", ".join(pending))
    source = filenames(meta, ["source.zip"])[0]
    expected = {source: sums[source]}
    shutil.copyfile(staging / source, output / source)
    for platform in DESKTOP:
        directory = signed / platform
        record = read_json(directory / "signing.json")
        for name in filenames(meta, OUTPUTS[platform]):
            expected[name] = record["files"][name]
            shutil.copyfile(directory / name, output / name)
    for name, value in expected.items():
        check(digest(output / name) == value, "Assembled file differs: " + name)
    (output / "SHA256SUMS.txt").write_text(
        "".join(f"{value}  {name}\n" for name, value in expected.items()), encoding="ascii")
