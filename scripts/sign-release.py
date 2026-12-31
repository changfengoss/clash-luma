"""Sign a desktop or community feed offline with an Ed25519 PEM key, using OpenSSL 3."""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import plistlib
import subprocess
import tempfile

from artifacts import COMMUNITY_APK


def b64(data):
    return base64.b64encode(data).decode("ascii")


root = Path(__file__).resolve().parent.parent


def sign_feed(out, key, community=False):
    if out in key.parents or root in key.parents:
        raise SystemExit("Store the private key away from the project and distribution directory")
    version = plistlib.loads((root / "desktop/Info.plist").read_bytes())["LumaVersion"]
    pub = subprocess.check_output(["openssl", "pkey", "-in", key, "-pubout"])
    if pub.strip() != (root / "internal/release/verify.pub").read_bytes().strip():
        raise SystemExit("Signing key does not match the client")

    files = {}
    for target in ("Windows-x64", "macOS-universal"):
        name = f"Luma-{version}-{target}.zip"
        files[name] = hashlib.sha256((out / name).read_bytes()).hexdigest()
    for target in ("Windows-x64-Setup.exe", "macOS-universal.dmg", "Linux-x64.deb", "Linux-x64.tar.gz"):
        name = f"Luma-{version}-{target}"
        if (out / name).is_file():
            files[name] = hashlib.sha256((out / name).read_bytes()).hexdigest()
    if community:
        name = f"Luma-{version}-{COMMUNITY_APK}"
        files[name] = hashlib.sha256((out / name).read_bytes()).hexdigest()
    payload = json.dumps(dict(version=version, files=files), sort_keys=True, separators=(",", ":")).encode()
    with tempfile.TemporaryDirectory() as tmp:
        data = Path(tmp) / "payload.json"
        data.write_bytes(payload)
        sig = subprocess.check_output(
            ["openssl", "pkeyutl", "-sign", "-rawin", "-inkey", key, "-in", data]
        )
    feed = out / "latest.json"
    feed.write_text(json.dumps(dict(payload=b64(payload), signature=b64(sig))) + "\n", encoding="ascii")
    sums = out / "SHA256SUMS.txt"
    if sums.exists():
        # Publisher signatures and notarization change the packaged desktop bytes.
        lines = [s for s in sums.read_text().splitlines()
                 if s.partition("  ")[2] not in {*files, "latest.json"}]
        lines.extend(f"{digest}  {name}" for name, digest in files.items())
        lines.append(f"{hashlib.sha256(feed.read_bytes()).hexdigest()}  latest.json")
        sums.write_text("\n".join(lines) + "\n", encoding="ascii")


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("out", type=Path, help="Preview directory produced by package.py")
    cli.add_argument("key", type=Path, help="Private update key outside the project")
    args = cli.parse_args()
    version = plistlib.loads((root / "desktop/Info.plist").read_bytes())["LumaVersion"]
    if "-" not in version:
        cli.error("For stable releases use scripts/release.py assemble with signed and accepted inputs")
    sign_feed(args.out.resolve(), args.key.resolve())


if __name__ == "__main__":
    main()
