"""Read-only post-install and removal checks for Luma. No profiles or logs are read."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import plistlib
import subprocess
import sys
from zipfile import BadZipFile, ZipFile

META = plistlib.loads((Path(__file__).resolve().parents[1] / "desktop/Info.plist").read_bytes())
VERSION = META["LumaVersion"]


def windows_registry():
    import winreg

    def read(root, key, field):
        try:
            with winreg.OpenKey(root, key, 0, winreg.KEY_READ | winreg.KEY_WOW64_64KEY) as handle:
                return winreg.QueryValueEx(handle, field)[0]
        except FileNotFoundError:
            return None
    user = winreg.HKEY_CURRENT_USER
    uninstall = r"Software\Microsoft\Windows\CurrentVersion\Uninstall\LumaDesktop"
    return {
        "version": read(user, uninstall, "DisplayVersion"),
        "location": read(user, uninstall, "InstallLocation"),
        "command": read(user, uninstall, "UninstallString"),
        "login": read(user, r"Software\Microsoft\Windows\CurrentVersion\Run", "Luma Desktop"),
        "service": read(winreg.HKEY_LOCAL_MACHINE,
                        r"SYSTEM\CurrentControlSet\Services\LumaTUN", "ImagePath") is not None,
    }


def trusted(platform, target):
    # Only requested explicitly. Trust evaluation may consult system certificate services.
    if platform == "darwin":
        commands = [["/usr/bin/codesign", "--verify", "--deep", "--strict", str(target)],
                    ["/usr/sbin/spctl", "--assess", "--type", "execute", str(target)]]
    else:
        powershell = Path(os.environ["SystemRoot"]) / "System32/WindowsPowerShell/v1.0/powershell.exe"
        commands = [[str(powershell), "-NoProfile", "-NonInteractive", "-Command",
                     "if ((Get-AuthenticodeSignature -LiteralPath $env:LUMA_CHECK_TARGET).Status "
                     "-ne 'Valid') { exit 1 }"]]
    return all(subprocess.run(command, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                              stderr=subprocess.DEVNULL, timeout=60,
                              env={**os.environ, "LUMA_CHECK_TARGET": str(target)}).returncode == 0
               for command in commands)


def matches(archive, entry, path):
    if not path.is_file():
        return False
    with archive.open(entry) as source, path.open("rb") as installed:
        return hashlib.file_digest(source, "sha256").digest() == hashlib.file_digest(installed, "sha256").digest()


def inspect_install(platform, target, state_dir, registry, archive, check_trust, service_present):
    windows = platform == "win32"
    binary = target / ("Luma.exe" if windows else "Contents/MacOS/Luma")
    removing = archive is None
    checks = {"noPendingProxyRestore": not (state_dir / "proxy-restore.json").exists()}
    if removing:
        checks["removed"] = not (binary if windows else target).exists()
        if windows:
            checks["uninstallerRemoved"] = not (target / "Uninstall-Luma.exe").exists()
            checks["registrationRemoved"] = all(registry[k] is None for k in ("version", "location", "command"))
            checks["startupCleared"] = (registry["login"] or "").casefold() != ('"' + str(binary) + '"').casefold()
    else:
        with ZipFile(archive) as package:
            source = "Luma-" + VERSION + "-source.zip"
            checks["releaseVersion"] = source in package.namelist()
            if windows:
                uninstaller = target / "Uninstall-Luma.exe"
                checks["program"] = matches(package, "Luma.exe", binary)
                checks["source"] = checks["releaseVersion"] and matches(
                    package, source, target / "Luma-docs/Luma-source.zip")
                checks["registered"] = (registry["version"] == VERSION and
                                        Path(registry["location"] or "") == target)
                checks["uninstaller"] = (uninstaller.is_file() and
                    (registry["command"] or "").casefold() == ('"' + str(uninstaller) + '"').casefold())
            else:
                for item in ("Info.plist", "MacOS/Luma", "Resources/Luma.icns"):
                    checks[item] = matches(package, "Luma.app/Contents/" + item, target / "Contents" / item)
                checks["executable"] = os.access(binary, os.X_OK)
                if checks["Info.plist"]:
                    info = plistlib.loads((target / "Contents/Info.plist").read_bytes())
                    checks["metadata"] = all(info.get(k) == META[k] for k in (
                        "CFBundleIdentifier", "CFBundleVersion", "LumaVersion", "CFBundleExecutable"))
        if check_trust:
            checks["platformTrust"] = trusted(platform, binary if windows else target)
            if windows:
                checks["uninstallerTrust"] = trusted(platform, uninstaller)
    return dict(version=VERSION, platform=platform, stage="removed" if removing else "installed",
                checks=checks, passed=all(checks.values()), servicePresent=service_present,
                trustRequested=check_trust)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    mode = cli.add_mutually_exclusive_group(required=True)
    mode.add_argument("--installed", type=Path, metavar="ZIP", help="Compare with trusted matching platform ZIP")
    mode.add_argument("--removed", action="store_true", help="Check removal, preserving app data")
    cli.add_argument("--target", type=Path, help="Windows installation folder or macOS Luma.app")
    cli.add_argument("--trust", action="store_true", help="Also require platform trust checks")
    args = cli.parse_args()
    if args.removed and args.trust:
        cli.error("--trust requires --installed")
    if sys.platform == "win32":
        registry = windows_registry()
        default = Path(registry["location"] or (Path(os.environ["LOCALAPPDATA"]) / "Programs/Luma"))
        state_dir = Path(os.environ["APPDATA"]) / "Luma"
        service = registry["service"]
    elif sys.platform == "darwin":
        registry = {}
        default = Path("/Applications/Luma.app")
        state_dir = Path.home() / "Library/Application Support/Luma"
        service = any(Path(p).exists() for p in ("/Library/LaunchDaemons/app.luma.tun.plist",
                                                  "/Library/PrivilegedHelperTools/app.luma.tun"))
    else:
        cli.error("Run on the Windows or macOS test computer")
    result = inspect_install(sys.platform, (args.target or default).absolute(), state_dir, registry,
                             args.installed, args.trust, service)
    print(json.dumps(result, indent=2))
    return 0 if result["passed"] else 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, BadZipFile, ValueError, KeyError, subprocess.TimeoutExpired, plistlib.InvalidFileException):
        print("Unable to complete checks. Verify the reference ZIP, installation and permissions.", file=sys.stderr)
        raise SystemExit(2)
