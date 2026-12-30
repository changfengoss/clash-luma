"""Build per-user NSIS setup and a drag-and-drop HFS+ disk image."""

import os
import plistlib
import platform
import shutil
import subprocess
import tempfile
from pathlib import Path

from artifacts import DESKTOP


def run(*args):
    subprocess.run(args, check=True, stdout=subprocess.DEVNULL)


def make_image(stage, output, scratch):
    if platform.system() == "Darwin":
        run("hdiutil", "create", "-volname", "Luma", "-fs", "HFS+", "-srcfolder", stage,
            "-format", "UDZO", "-ov", output)
    else:
        # libdmg-hfsplus edits a regular file, without mounts or root access.
        raw = scratch / "Luma.hfs"
        paths = sorted(stage.rglob("*"))
        size = sum(p.lstat().st_size for p in paths)
        with raw.open("wb") as f:
            f.truncate(((size >> 20) + 48) << 20)
        run("mkfs.hfsplus", "-v", "Luma", raw)
        for path in paths:
            name = "/" + path.relative_to(stage).as_posix()
            if path.is_symlink():
                run("hfsplus", raw, "symlink", name, os.readlink(path))
                continue
            if path.is_dir():
                run("hfsplus", raw, "mkdir", name)
            else:
                run("hfsplus", raw, "add", path, name)
            run("hfsplus", raw, "chmod", "755" if path.stat().st_mode & 0o111 else "644", name)
        run("fsck.hfsplus", "-fn", raw)
        run("dmg", "build", raw, output)
    with output.open("rb") as image:
        image.seek(-512, os.SEEK_END)
        if image.read(4) != b"koly":
            raise ValueError("Missing UDIF trailer")


def build_installers(root, out, version, src, targets=tuple(DESKTOP)):
    build = root / "build" / "desktop"
    with tempfile.TemporaryDirectory(dir=out) as tmp:
        scratch = Path(tmp)
        outputs = {target: scratch / f"Luma-{version}-{DESKTOP[target][1]}" for target in targets}
        if "windows" in outputs:
            exe = outputs["windows"]
            print("Building Windows installer", flush=True)
            meta = plistlib.loads((root / "desktop/Info.plist").read_bytes())
            fileversion = meta["CFBundleShortVersionString"] + "." + meta["CFBundleVersion"]
            run("makensis", "-V2", f"-DVERSION={version}", f"-DFILEVERSION={fileversion}", f"-DOUTPUT={exe}",
                f"-DSOURCE={src}", root / "desktop/setup.nsi")
            with exe.open("rb") as stream:
                if stream.read(2) != b"MZ":
                    raise ValueError("Invalid NSIS executable")
        if "macos" in outputs:
            dmg = outputs["macos"]
            print("Building macOS disk image", flush=True)
            stage = scratch / "stage"
            shutil.copytree(build / "macos/Luma.app", stage / "Luma.app", symlinks=True)
            (stage / "Applications").symlink_to("/Applications", target_is_directory=True)
            docs = stage / "Luma-docs"
            docs.mkdir()
            for path in (root / "README.md", root / "LICENSE", root / "desktop/THIRD_PARTY_NOTICES.txt"):
                shutil.copyfile(path, docs / path.name)
            shutil.copyfile(src, docs / "Luma-source.zip")
            make_image(stage, dmg, scratch)
        return [p.replace(out / p.name) for p in outputs.values()]
