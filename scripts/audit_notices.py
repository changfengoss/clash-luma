"""Check the licenses shipped with Luma against the platform dependency graphs."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
CORE = "github.com/metacubex/mihomo"
LOCAL = ROOT / "third_party/mihomo"
NOTICE = re.compile(r"^(LICENSE|LICENCE|COPYING|NOTICE)([.-]|$)", re.I)
TARGETS = ("windows/amd64", "linux/amd64", "darwin/arm64", "darwin/amd64",
           "android/arm64", "android/arm", "android/amd64", "ios/arm64")
FORMAT = ("{{with .Module}}{{if not .Main}}{{if and .Replace .Replace.Version}}"
          "{{.Replace.Path}} {{.Replace.Version}}{{else}}{{.Path}} {{.Version}}{{end}}"
          "{{end}}{{end}}\t{{with .Module}}{{.Dir}}{{end}}\t{{.Dir}}")


def go(*args, cwd=ROOT, **env):
    return subprocess.check_output(["go", *args], cwd=cwd, text=True,
                                   env={**os.environ, "GOWORK": "off", **env})


def inventory(notices):
    files, modules = {}, set()
    directories = set()
    for target in TARGETS:
        system, arch = target.split("/")
        mobile = system in ("android", "ios")
        args = ["list", "-mod=readonly", "-deps", "-f", FORMAT]
        if system == "ios":
            args.append("-tags=with_low_memory,no_easytier,no_zerotier")
        output = go(*args, "./mobile" if mobile else "./cmd/luma",
                    GOOS=system, GOARCH=arch, CGO_ENABLED="1" if mobile else "0")
        for row in output.splitlines():
            module, base, package = row.split("\t")
            if not module:
                continue
            root, directory = Path(base), Path(package)
            if not module.split()[-1].startswith("v") or not base or not root.is_dir():
                raise ValueError("Unresolved dependency " + module)
            if module.split()[0] == CORE and root.resolve() != LOCAL.resolve():
                raise ValueError("Go did not select the bundled core")
            if module not in modules and module.startswith("github.com/rasky/go-lzo "):
                if ("GPL-2.0-or-later" not in (root / "README.md").read_text(encoding="utf-8")
                        or "GPL-2.0-or-later" not in notices):
                    raise ValueError("Review go-lzo license scope")
            modules.add(module)
            while (module, directory) not in directories:
                relative = directory.relative_to(root)
                directories.add((module, directory))
                for file in directory.iterdir():
                    if file.is_file() and NOTICE.match(file.name):
                        files[module + " / " + (relative / file.name).as_posix()] = file
                if directory == root:
                    break
                directory = directory.parent
    # gomobile supplies additional generated bridge code outside the package graph.
    # go list -m can omit Dir when the tool module has not been unpacked yet.
    tool = json.loads(go("mod", "download", "-json", "golang.org/x/mobile"))
    name = tool["Path"] + " " + tool["Version"]
    files[name + " / LICENSE"] = Path(tool["Dir"]) / "LICENSE"
    missing = modules - {key.split(" / ")[0] for key in files}
    if missing:
        raise ValueError("No license files for " + ", ".join(sorted(missing)))
    return files, modules


def check_text(notices, files):
    missing = []
    sections = re.split(r"^={70}\n", notices, flags=re.MULTILINE)
    for key, path in files.items():
        content = path.read_text(encoding="utf-8").strip()
        if not content or not any("\n" + key + "\n" in "\n" + section and content in section
                                  for section in sections):
            missing.append(key)
    if missing:
        raise ValueError("Missing or outdated attribution\n" + "\n".join(sorted(missing)))


def replay(module):
    """Apply the documented patches in isolation, without editing the module cache."""
    doc = (LOCAL / "LUMA.md").read_text(encoding="utf-8")
    patches = re.findall(r"\]\((luma-[a-z0-9-]+\.patch)\)", doc)
    if not patches or sorted(patches) != sorted(p.name for p in LOCAL.glob("*.patch")):
        raise ValueError("Core patch list differs from LUMA.md")
    with tempfile.TemporaryDirectory() as temp:
        upstream = json.loads(go("mod", "download", "-json", module.replace(" ", "@"), cwd=temp))
        if "`" + upstream["Sum"] + "`" not in doc:
            raise ValueError("Unexpected upstream module checksum")
        tree = Path(temp) / "upstream"
        shutil.copytree(upstream["Dir"], tree, copy_function=shutil.copyfile)
        for folder in (tree, *tree.rglob("*")):
            if folder.is_dir():
                folder.chmod(0o700)
        for name in patches:
            subprocess.run(["git", "apply", "--whitespace=nowarn", LOCAL / name], cwd=tree, check=True)
        count = 0
        for file in LOCAL.rglob("*"):
            rel = file.relative_to(LOCAL)
            if not file.is_file() or rel.as_posix() in [*patches, "LUMA.md"]:
                continue
            if not (tree / rel).is_file() or (tree / rel).read_bytes() != file.read_bytes():
                raise ValueError("Unrecorded core change in " + rel.as_posix())
            count += 1
        for file in tree.rglob("*"):
            if file.is_file() and NOTICE.match(file.name) and not (LOCAL / file.relative_to(tree)).is_file():
                raise ValueError("Missing upstream notice " + file.relative_to(tree).as_posix())
        print(f"Verified {len(patches)} patches and {count} bundled upstream files")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--replay", action="store_true", help="Retrieve the pinned core and replay patches")
    args = parser.parse_args()
    notices = (ROOT / "desktop/THIRD_PARTY_NOTICES.txt").read_text(encoding="utf-8")
    files, modules = inventory(notices)
    check_text(notices, files)
    if "Go runtime and standard library" not in notices or "jsQR 1.4.0 · " not in notices or (
            "Modified by Luma" not in notices or "github.com/xtaci/tcpraw / LICENSE" not in notices):
        raise ValueError("Check Go, jsQR and faketcp credits")
    for path in (ROOT / "LICENSE", LOCAL / "LICENSE"):
        if "Version 3, 29 June 2007" not in path.read_text(encoding="utf-8"):
            raise ValueError("Missing GPLv3 text")
    print(f"Checked {len(files)} license/notice files for {len(modules)} modules + gomobile on {len(TARGETS)} targets")
    if args.replay:
        replay(next(m for m in modules if m.startswith(CORE + " ")))


if __name__ == "__main__":
    main()
