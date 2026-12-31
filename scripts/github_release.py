"""Plan offline by default. Only the protected workflow may write GitHub releases."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

import release
import version
from artifacts import COMMUNITY_APK, DESKTOP, LINUX, check, digest, filenames, verify_source, verify_sums, write_source
from public_source import checked_sources

REPO = "changfengoss/clash-luma"
ROOT = version.ROOT
SUMS = "SHA256SUMS.txt"


def check_request(env, tag, commit):
    operation = env.get("OPERATION", "plan")
    if operation == "plan":
        return operation
    check(operation in ("draft", "publish"), "Unknown operation")
    check(env.get("GITHUB_EVENT_NAME") == "workflow_dispatch" and env.get("GITHUB_REPOSITORY") == REPO
          and env.get("GITHUB_REF") == "refs/heads/main"
          and env.get("GITHUB_WORKFLOW_REF") == REPO + "/.github/workflows/release.yml@refs/heads/main",
          "Use Release on the main branch of the upstream repository")
    check(env.get("GITHUB_SHA") == commit and re.fullmatch("[0-9a-f]{40}", commit),
          "Checkout differs from workflow commit")
    check(env.get("CONFIRMATION") == f"{operation} {tag}", "Type the operation and exact version tag")
    if operation == "publish":
        check(re.fullmatch("[0-9a-f]{64}", env.get("CHECKSUM", "")), "Supply the reviewed checksum file digest")
    return operation


def check_refs(tag, commit):
    ref = "refs/tags/" + tag
    main = "refs/heads/main"
    output = subprocess.check_output(["git", "ls-remote", "--exit-code", f"https://github.com/{REPO}.git",
                                      main, ref, ref + "^{}"], text=True)
    refs = {name: sha for sha, name in (line.split() for line in output.splitlines())}
    check(refs.get(main) == commit, "Main has moved; start a new run")
    check(ref in refs and refs.get(ref + "^{}", refs[ref]) == commit,
          "Create the exact tag on the reviewed main commit before making a draft")


def source_set(meta, folder):
    source = folder / filenames(meta, ["source.zip"])[0]
    write_source(ROOT, checked_sources(ROOT, index=True), source)
    verify_source(ROOT, source)
    (folder / SUMS).write_bytes(f"{digest(source)}  {source.name}\n".encode("ascii"))
    verify_sums(folder, [source.name])
    return source


def asset_policy(meta, names):
    source = filenames(meta, ["source.zip"])[0]
    base = {source, SUMS}
    found = set(names)
    check(len(found) == len(names), "Duplicate release asset")
    if found == base:
        return "source"
    desktop = base | {"latest.json"} | set(filenames(meta, [n for pair in DESKTOP.values() for n in pair]))
    if found == desktop | set(filenames(meta, [*LINUX, COMMUNITY_APK])):
        return "community"
    check("-" not in meta["version"], "Previews require source only or all four community platforms")
    check(found == desktop or found == desktop | set(filenames(meta, LINUX)),
          "Only a complete, signed desktop set may accompany the source")
    return "desktop"


def api(path):
    return json.loads(subprocess.check_output(["gh", "api", f"repos/{REPO}/releases" + path]))


def find_release(tag):
    # A lookup by tag alone can miss unpublished drafts.
    rows = json.loads(subprocess.check_output(
        ["gh", "api", "--paginate", "--slurp", f"repos/{REPO}/releases?per_page=100"]))
    matches = [row for page in rows for row in page if row["tag_name"] == tag]
    check(len(matches) <= 1, "Ambiguous release tag")
    return matches[0] if matches else None


def draft_assets(row, meta, commit):
    check(row and row["draft"] is True and row["tag_name"] == "v" + meta["version"]
          and row["target_commitish"] == commit, "Expected an unpublished draft from this exact commit")
    assets = row["assets"]
    check(all(a["state"] == "uploaded" and type(a["id"]) is int and 0 < a["size"] < 2 ** 31
              for a in assets), "Incomplete draft upload")
    asset_policy(meta, [a["name"] for a in assets])
    return {a["name"]: a["id"] for a in assets}


def verify_downloads(meta, directory, source, reviewed_hash):
    policy = asset_policy(meta, [p.name for p in directory.iterdir()])
    check(digest(directory / SUMS) == reviewed_hash, "Checksum file differs from the reviewed draft")
    check(digest(directory / source.name) == digest(source), "Release source differs from checkout")
    if policy == "source":
        verify_sums(directory, [source.name])
    else:
        if policy == "community":
            from artifacts import verify_desktop_archives
            verify_desktop_archives(ROOT, directory, f"Luma-{meta['version']}-", source)
        # Includes exact filenames, embedded source, all digests and the offline signature.
        release.verify_feed(directory, meta)


def apply(operation, meta, commit, source, reviewed_hash):
    tag = "v" + meta["version"]
    prerelease = "-" in meta["version"]
    row = find_release(tag)
    if operation == "draft":
        check(not row, "A draft or release already exists; refusing to overwrite it")
        notes = (f"Luma {meta['version']} · build {meta['build']}\n\n"
                 f"[Build guide / 构建指南](https://github.com/{REPO}/blob/{commit}/GUIDE.md) · "
                 f"[Licenses / 开源许可](https://github.com/{REPO}/blob/{commit}/OPEN_SOURCE.md)\n\n"
                 "Verify downloads against SHA256SUMS.txt. 请使用 SHA256SUMS.txt 校验下载文件。")
        notes += ("\n\n[Downloads and verification / 下载与校验](https://github.com/" + REPO +
                  "/blob/" + commit + "/RELEASE.md) · [Support Luma / 自愿支持](https://github.com/" +
                  REPO + "/blob/" + commit + "/SPONSORS.md)")
        check_refs(tag, commit)
        cmd = ["gh", "release", "create", tag, "--repo", REPO, "--verify-tag", "--draft",
               "--target", commit, "--title", "Luma " + meta["version"], "--notes", notes]
        if prerelease:
            cmd.append("--prerelease")
        subprocess.run([*cmd, source, source.parent / SUMS], check=True)
        return

    check(operation == "publish", "Invalid promotion")
    assets = draft_assets(row, meta, commit)
    directory = source.parent / "download"
    directory.mkdir()
    # Asset names have already passed the exact allowlist; no globs or archive extraction.
    for name, identifier in assets.items():
        with (directory / name).open("xb") as stream:
            subprocess.run(["gh", "api", "-H", "Accept: application/octet-stream",
                            f"repos/{REPO}/releases/assets/{identifier}"], stdout=stream, check=True)
    verify_downloads(meta, directory, source, reviewed_hash)
    check_refs(tag, commit)
    path = "/" + str(row["id"])
    check(draft_assets(api(path), meta, commit) == assets, "Draft assets changed; review again")
    # Address this draft by ID so a replacement draft cannot be promoted by tag.
    subprocess.run(["gh", "api", "--silent", "--method", "PATCH", f"repos/{REPO}/releases{path}",
                    "-F", "draft=false", "-F", "prerelease=" + str(prerelease).lower(),
                    "-f", "make_latest=" + str(not prerelease).lower()], check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("step", choices=["plan", "apply"], default="plan", nargs="?")
    step = parser.parse_args().step
    meta = version.sync()
    tag = "v" + meta["version"]
    commit = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    operation = check_request(os.environ, tag, commit)
    if operation != "plan":
        check_refs(tag, commit)
    with tempfile.TemporaryDirectory() as temp:
        source = source_set(meta, Path(temp))
        report = (f"Luma {tag} · build {meta['build']} · {operation}\n\nCommit \x60{commit}\x60\n\n"
                  f"Source archive \x60{source.name}\x60\n\n"
                  f"Source-only SHA256SUMS.txt digest \x60{digest(source.parent / SUMS)}\x60\n")
        print(report)
        if os.getenv("GITHUB_STEP_SUMMARY"):
            with open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf-8") as summary:
                summary.write(report)
        if step == "apply":
            check(operation != "plan" and os.getenv("GH_TOKEN") and shutil.which("gh"),
                  "A plan cannot publish. Use the protected Release workflow.")
            apply(operation, meta, commit, source, os.getenv("CHECKSUM"))


if __name__ == "__main__":
    main()
