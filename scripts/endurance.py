"""Run the Luma packet-stack endurance test and save only numeric measurements."""
import argparse
import csv
import json
import os
from pathlib import Path
import re
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
SAMPLE = re.compile(r"elapsed=(?:(\d+)h)?(?:(\d+)m)?(\d+)s queries=(\d+) starts=(\d+) "
                    r"refreshes=(\d+) heapKiB=(\d+) goroutines=(\d+)")
TOTAL = re.compile(r"queries=(\d+) starts=(\d+) refreshes=(\d+) sampledMaxHeapKiB=(\d+) sampledMaxGoroutines=(\d+)")


def collect(lines, stream):
    writer = csv.writer(stream)
    writer.writerow(["elapsed_seconds", "dns_replies", "starts", "network_refreshes", "go_heap_KiB", "goroutines"])
    result = None
    for line in lines:
        sample = SAMPLE.search(line)
        if sample:
            h, m, s, *values = map(int, sample.groups("0"))
            writer.writerow([h * 3600 + m * 60 + s, *values])
            stream.flush()
        total = TOTAL.search(line)
        if total:
            result = dict(zip(["dnsReplies", "starts", "networkRefreshes", "sampledMaxHeapKiB",
                               "sampledMaxGoroutines"], map(int, total.groups())))
    return result


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    mode = cli.add_mutually_exclusive_group(required=True)
    mode.add_argument("--seconds", type=int, help="Real time from 3 to 86400 seconds")
    mode.add_argument("--replay", action="store_true", help="Replay the eight-hour event sequence without idle time")
    cli.add_argument("output", type=Path, help="New directory for samples.csv and summary.json")
    args = cli.parse_args()
    if not args.replay and not 3 <= args.seconds <= 86400:
        cli.error("--seconds must be between 3 and 86400")
    if args.output.exists():
        cli.error("Choose a new output directory")
    args.output.mkdir(parents=True)
    test = "TestEightHourReplay" if args.replay else "TestMobileSoak"
    env = os.environ.copy()
    env["LUMA_REPLAY" if args.replay else "LUMA_SOAK"] = "1" if args.replay else f"{args.seconds}s"
    limit = "15m" if args.replay else f"{args.seconds + 900}s"
    command = ["go", "test", "-race", "-v", "-count=1", "-timeout", limit, "-run", "^" + test + "$", "./mobile"]
    start = time.monotonic()
    with (args.output / "samples.csv").open("x", newline="") as stream:
        with subprocess.Popen(command, cwd=ROOT, env=env, stdout=subprocess.PIPE, text=True) as process:
            try:
                result = collect(process.stdout, stream)
            except BaseException:
                process.terminate()
                raise
    summary = dict(test=test, requestedSeconds=args.seconds, accelerated=args.replay,
                   commandElapsedSeconds=round(time.monotonic() - start, 2),
                   passed=process.returncode == 0 and result is not None, **(result or {}))
    data = json.dumps(summary, indent=2) + "\n"
    (args.output / "summary.json").write_text(data, encoding="utf-8")
    print(data)
    if not summary["passed"]:
        raise SystemExit("Endurance test incomplete. Run go test -v directly for diagnostics.")


if __name__ == "__main__":
    main()
