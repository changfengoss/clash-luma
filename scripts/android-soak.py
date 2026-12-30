"""Sample a local Luma test build on an authorized Android device. Read-only."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import sys
import time
from xml.etree import ElementTree

manifest = Path(__file__).resolve().parents[1] / "android/app/src/main/AndroidManifest.xml"
attrs = ElementTree.parse(manifest).getroot().attrib
ns = "{http://schemas.android.com/apk/res/android}"
version, build = attrs[ns + "versionName"], attrs[ns + "versionCode"]


def shell(*args):
    # Never include device identifiers, raw dumps or adb diagnostics in a report.
    try:
        result = subprocess.run(["adb", "shell", *args], text=True, capture_output=True,
                                errors="replace", timeout=15)
    except (OSError, subprocess.TimeoutExpired):
        raise RuntimeError("ADB unavailable or timed out") from None
    if result.returncode:
        raise RuntimeError("ADB command failed. Check the selected device and running app.")
    return result.stdout


def preflight(package):
    sdk = shell("getprop", "ro.build.version.sdk").strip()
    if not sdk.isdecimal() or not 26 <= int(sdk) <= 999:
        raise RuntimeError("Requires Android API 26 or higher")
    data = shell("dumpsys", "package", package)
    if not (re.search(r"(?m)^\s*versionCode=" + build + r"\b", data) and
            re.search(r"(?m)^\s*versionName=" + re.escape(version) + r"\s*$", data)):
        raise RuntimeError("Installed package does not match the source version and build")
    return int(sdk)


def sample(package):
    data = shell("dumpsys", "meminfo", package)
    pid = re.search(r"MEMINFO in pid (\d+) \[" + re.escape(package) + r"\]", data)
    total = re.search(r"(?m)^\s*TOTAL PSS:\s*(\d+)\b", data) or re.search(r"(?m)^\s*TOTAL\s+(\d+)\b", data)
    if not pid or not total or len(re.findall(r"MEMINFO in pid", data)) != 1:
        raise RuntimeError("No unique process or unsupported memory report")
    return int(pid[1]), int(total[1])


def battery_sample():
    data = shell("dumpsys", "battery")
    # Retain only the device charge level and whether the sample is suitable
    # for a discharge comparison. Discard all other diagnostics immediately.
    fields = dict(re.findall(r"(?m)^\s*([\w ]+):\s*([^\n]+?)\s*$", data))
    try:
        level, scale = int(fields["level"]), int(fields["scale"])
    except (ValueError, KeyError):
        raise RuntimeError("Battery readings unavailable") from None
    if scale <= 0 or not 0 <= level <= scale or "UPDATES STOPPED" in data.upper() or fields.get("present") == "false":
        raise RuntimeError("Invalid battery readings")
    unplugged = (fields.get("status") == "3" and fields.get("USB powered") == "false"
                 and all(v == "false" for k, v in fields.items() if k.endswith(" powered")))
    return round(level * 100 / scale, 2), unplugged


def measure(package, minutes, interval, battery=False):
    sdk = preflight(package)
    start = time.monotonic()
    last = None
    samples = changes = gaps = 0
    first = current = peak = None
    initial_charge = charge = None
    powered = missing = 0
    while True:
        try:
            pid, current = sample(package)
            if last is not None and last != pid:
                changes += 1
            last = pid
            samples += 1
            if first is None:
                first = current
            peak = max(peak or 0, current)
        except RuntimeError:
            if not samples:
                raise
            gaps += 1
        if battery:
            try:
                charge, unplugged = battery_sample()
                if initial_charge is None:
                    initial_charge = charge
                if not unplugged:
                    powered += 1
            except RuntimeError:
                missing += 1
        remaining = minutes * 60 - (time.monotonic() - start)
        if remaining <= 0:
            break
        time.sleep(min(interval, remaining))
    report = dict(package=package, version=version, build=int(build), api=sdk,
                elapsedSeconds=round(time.monotonic() - start), samples=samples,
                missedSamples=gaps, observedProcessChanges=changes,
                firstPssKiB=first, lastPssKiB=current, peakPssKiB=peak)
    if battery:
        valid = minutes > 0 and not (missing or powered or gaps or changes) and charge <= initial_charge
        report["deviceBattery"] = dict(startPercent=initial_charge, endPercent=charge,
            unavailableSamples=missing, nonDischargingSamples=powered,
            dropPercentagePoints=round(initial_charge - charge, 2) if valid else None)
    return report


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--variant", choices=["beta", "compat"], required=True)
    cli.add_argument("--minutes", type=int, default=0, help="0 takes one sample, up to 1440")
    cli.add_argument("--interval", type=int, default=60, help="Seconds between samples (10 to 600)")
    cli.add_argument("--battery", action="store_true", help="Also sample device battery level and charging state")
    args = cli.parse_args()
    if not 0 <= args.minutes <= 1440 or not 10 <= args.interval <= 600:
        cli.error("Invalid sampling duration or interval")
    package = attrs["package"] + (".beta" if args.variant == "beta" else "")
    try:
        report = measure(package, args.minutes, args.interval, args.battery)
    except RuntimeError as err:
        sys.exit(str(err))
    print(json.dumps(report, indent=2))
    if args.battery and args.minutes and report["deviceBattery"]["dropPercentagePoints"] is None:
        sys.exit(2)
    if report["missedSamples"] or report["observedProcessChanges"]:
        sys.exit(2)


if __name__ == "__main__":
    main()
