"""Validate the source package and optionally require an identical Git index."""
import argparse
import hashlib
from pathlib import Path
import re
import subprocess
from urllib.parse import urlsplit

from artifacts import source_inputs

ROOT = Path(__file__).resolve().parents[1]
PATTERNS = {
    "private key": rb"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----",
    "access token": rb"\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}|AKIA[A-Z0-9]{16}|AIza[\w-]{35}|xox[baprs]-[\w-]{20,})",
    "bearer token": rb"(?i)\bbearer\s+[a-z0-9._~-]{20,}",
    "local home": rb"(?i)(?:/Users/|/home/|[a-z]:\\+Users\\+)[\w.-]+[/\\]|/var/folders/[\w-]+/",
    "signing identity": rb"""(?:DEVELOPMENT_TEAM|LUMA_TEAM_ID)\s*[:=]\s*["']?[A-Z0-9]{10}\b""",
    "credential assignment": rb"""(?i)\b(?:api_key|access_token|private_key|client_secret|password)\s*[:=]\s*["'][\w+/=.-]{20,}["']""",
}
URL = re.compile(rb"""(?i)\b(https?|vless|vmess|ssr?|trojan|tuic|hy2|hysteria2?|anytls|wireguard)://[^\s"'<>\\\x60]+""")
SOURCE_URL = re.compile(rb"(?i)/(?:node-sub|sub(?:scribe|scription)?|api/v1/client/subscribe|link|files/public)/|[?&](?:token|access_token|apikey|key|secret|password)=")
BINARY = {"desktop/Luma.ico", "desktop/Luma.icns", "cmd/luma/resource_windows_amd64.syso",
          "ios/App/Assets.xcassets/AppIcon.appiconset/AppIcon.png"}


def sensitive_url(match):
    raw = match.group()
    web = match[1].lower() in (b"http", b"https")
    if web and b"@" not in raw and not SOURCE_URL.search(raw):
        return False
    if raw == b"https://user@github.com/":  # Redirect rejection fixture, no password.
        return False
    if raw == b"ss://!" or raw.startswith(b"ssr://host:port:protocol:method:obfs:"):
        return False  # Invalid test input and upstream protocol syntax.
    try:
        uri = urlsplit(raw.decode("utf-8"))
        host = (uri.hostname or "").lower().rstrip(".")
    except ValueError:
        return True
    if web and uri.username is None and not SOURCE_URL.search(raw):
        return False
    return not (host in {"localhost", "127.0.0.1", "::1", "example.com", "example.net", "example.org"}
                or host.endswith((".invalid", ".test", ".example.com", ".example.org", ".example.net")))


def scan(name, data):
    # Diagnostics must never contain the matching text or credentials.
    if name not in BINARY and b"\0" in data:
        raise ValueError(f"{name} unexpected binary content")
    for category, pattern in PATTERNS.items():
        found = re.search(pattern, data)
        if found:
            line = data.count(b"\n", 0, found.start()) + 1
            raise ValueError(f"{name} line {line} possible {category}")
    for found in URL.finditer(data):
        if sensitive_url(found):
            line = data.count(b"\n", 0, found.start()) + 1
            raise ValueError(f"{name} line {line} possible private URL")


def staged(root):
    output = subprocess.check_output(["git", "ls-files", "--stage", "-z"], cwd=root)
    result = {}
    for row in output.split(b"\0"):
        if not row:
            continue
        attrs, name = row.split(b"\t", 1)
        mode, oid, stage = attrs.split()
        if mode not in (b"100644", b"100755") or stage != b"0":
            raise ValueError("Git index contains a link, submodule or unresolved merge")
        result[name.decode("utf-8")] = oid.decode("ascii")
    return result


def checked_sources(root, index=False):
    paths = source_inputs(root)
    expected = {p.relative_to(root).as_posix() for p in paths}
    if len(expected) != len(paths):
        raise ValueError("Duplicate source inventory entry")
    entries = staged(root) if index else {}
    if index and set(entries) != expected:
        raise ValueError(f"Git inventory mismatch ({len(set(entries) - expected)} unexpected, "
                         f"{len(expected - set(entries))} missing). Review git diff --cached --stat.")
    for path in paths:
        relative = path.relative_to(root)
        name = relative.as_posix()
        if any((root / part).is_symlink() for part in (relative, *relative.parents)) or not path.is_file():
            raise ValueError(f"Missing or linked source file {name}")
        data = path.read_bytes()
        scan(name, data)
        if index:
            # Compute the blob ID on raw bytes, independent of Git clean filters.
            oid = entries[name]
            h = hashlib.new("sha256" if len(oid) == 64 else "sha1")
            h.update(b"blob %d\0" % len(data))
            h.update(data)
            if h.hexdigest() != oid:
                raise ValueError(f"Git index differs from working file {name}")
    return paths


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--index", action="store_true", help="Compare every staged file with its source")
    options = parser.parse_args()
    try:
        paths = checked_sources(ROOT, index=options.index)
    except ValueError as error:
        parser.error(str(error))
    print(f"Checked {len(paths)} source files" + (" against the Git index" if options.index else ""))
