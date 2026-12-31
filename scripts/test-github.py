"""Offline regression tests. Never contact GitHub or run a release command."""
import io
import os
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

import community
import github_release as gh
import installers
import version
from artifacts import DESKTOP, LINUX, digest, filenames, write_source


class GitHubTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name)
        self.commit = "a" * 40
        self.meta = version.metadata()
        self.tag = "v" + self.meta["version"]
        self.env = dict(OPERATION="draft", GITHUB_EVENT_NAME="workflow_dispatch",
                        GITHUB_REPOSITORY=gh.REPO, GITHUB_REF="refs/heads/main",
                        GITHUB_WORKFLOW_REF=gh.REPO + "/.github/workflows/release.yml@refs/heads/main",
                        GITHUB_SHA=self.commit, CONFIRMATION="draft " + self.tag)
        self.source = self.folder / filenames(self.meta, ["source.zip"])[0]
        self.source.write_bytes(b"test source")
        self.sums = self.folder / gh.SUMS
        self.sums.write_text(f"{digest(self.source)}  {self.source.name}\n")
        self.row = dict(id=42, tag_name=self.tag, draft=True, target_commitish=self.commit,
                        assets=[dict(name=f.name, id=i, state="uploaded", size=f.stat().st_size)
                                for i, f in enumerate([self.source, self.sums], 1)])

    def test_plan_is_default_and_has_no_network(self):
        self.assertEqual(gh.check_request({}, self.tag, self.commit), "plan")
        with patch("builtins.print"), patch.dict(os.environ, {}, clear=True), patch("sys.argv", ["release", "plan"]), \
                patch.object(gh.version, "sync", return_value=self.meta), \
                patch.object(gh, "source_set", return_value=self.source), \
                patch.object(gh.subprocess, "check_output", return_value=self.commit), \
                patch.object(gh, "check_refs") as refs, patch.object(gh, "apply") as apply:
            gh.main()
            apply.assert_not_called()
            refs.assert_not_called()

    def test_main_only_and_confirmation(self):
        self.assertEqual(gh.check_request(self.env, self.tag, self.commit), "draft")
        for key in self.env:
            with self.subTest(key=key), self.assertRaises(ValueError):
                gh.check_request({**self.env, key: "changed"}, self.tag, self.commit)
        env = dict(self.env, OPERATION="publish", CONFIRMATION="publish " + self.tag)
        with self.assertRaises(ValueError):
            gh.check_request(env, self.tag, self.commit)
        env["CHECKSUM"] = digest(self.sums)
        self.assertEqual(gh.check_request(env, self.tag, self.commit), "publish")

    def test_tag_must_exist_and_match_including_annotated_tags(self):
        main = self.commit + "\trefs/heads/main\n"
        tag = "\trefs/tags/" + self.tag
        with patch.object(gh.subprocess, "check_output") as run:
            for data in (main, main + "b" * 40 + tag, self.commit + tag):
                run.return_value = data
                with self.assertRaises(ValueError):
                    gh.check_refs(self.tag, self.commit)
            for data in (main + self.commit + tag, main + "b" * 40 + tag + "\n" + self.commit + tag + "^{}"):
                run.return_value = data
                gh.check_refs(self.tag, self.commit)

    def test_assets_fail_closed(self):
        base = [self.source.name, gh.SUMS]
        for extra in ("debug.apk", "test.ipa", "play.aab", "latest.json", "secret.key", "../extra", gh.SUMS):
            with self.assertRaises(ValueError):
                gh.asset_policy(self.meta, base + [extra])
        stable = dict(self.meta, version="2.0.0")
        members = ["latest.json", gh.SUMS] + filenames(stable, ["source.zip"] +
                                                      [n for pair in DESKTOP.values() for n in pair])
        self.assertEqual(gh.asset_policy(stable, members), "desktop")
        self.assertEqual(gh.asset_policy(stable, members + filenames(stable, LINUX)), "desktop")
        with self.assertRaises(ValueError):
            gh.asset_policy(stable, members + filenames(stable, LINUX[:1]))
        with self.assertRaises(ValueError):
            gh.asset_policy(dict(stable, version="2.0.0-rc.1"), members)

    def test_exact_community_set_stable_and_preview(self):
        for version_name in ("2.0.0", "2.0.0-beta.5", "2.0.0-rc.2"):
            meta = dict(self.meta, version=version_name)
            apk = filenames(meta, [gh.COMMUNITY_APK])[0]
            names = ["latest.json", gh.SUMS, apk] + filenames(meta, ["source.zip", *LINUX] +
                        [n for pair in DESKTOP.values() for n in pair])
            self.assertEqual(gh.asset_policy(meta, names), "community")
            for item in names:
                if item != apk or "-" in version_name:
                    with self.subTest(missing=item), self.assertRaises(ValueError):
                        gh.asset_policy(meta, [n for n in names if n != item])
            for item in ("android-debug.apk", "android-beta.apk", "test.ipa", "test.aab", "private.jks", apk):
                with self.assertRaises(ValueError):
                    gh.asset_policy(meta, names + [item])

    def test_private_build_metadata_never_echoed(self):
        for private in (b"/Users" + b"/private-machine/Desktop", b"/home" + b"/runner/work",
                        b"-----BEGIN " + b"PRIVATE KEY-----", b"git" + b"hub_pat_" + b"X" * 55):
            with self.assertRaisesRegex(ValueError, "private build path") as failure:
                community.audit_blob(b"binary" + bytes(3) + private)
            self.assertNotIn(private.decode(), str(failure.exception))
        with ZipFile(self.folder / "package.apk", "w") as z:
            z.writestr("assets/signing.jks", b"test")
        with self.assertRaisesRegex(ValueError, "Unsafe"):
            community.audit_packages(self.folder)

    def test_apk_rejects_debug_or_unpinned_identity(self):
        apk = self.folder / "signed.apk"
        with ZipFile(apk, "w") as z:
            for arch in community.ABIS:
                z.writestr("lib/" + arch + "/libgojni.so", (version.ROOT / "internal/release/verify.pub").read_bytes())
            z.writestr("classes.dex", b"dex")
            for path in (version.ROOT / "cmd/luma/ui").iterdir():
                if path.is_file():
                    z.write(path, "assets/" + path.name)
            z.write(version.ROOT / "LICENSE", "assets/GPL-3.0.txt")
            z.write(version.ROOT / "desktop/THIRD_PARTY_NOTICES.txt", "assets/THIRD_PARTY_NOTICES.txt")
        info = ("package: name='" + community.APP + "' versionCode='46' versionName='2.0.0' " +
                "minSdkVersion:'26' targetSdkVersion:'36'")
        cert = "Signer #1 certificate SHA-256 digest: " + "a"*64
        meta = dict(version="2.0.0", build=46, androidCertificateSHA256="a"*64)
        with patch.object(community, "sdk", side_effect=lambda name:name), patch.object(community, "check_native"), \
             patch.object(community.subprocess, "run"), patch.object(community.subprocess, "check_output") as call:
            call.side_effect = [info, cert]
            community.validate_apk(apk, meta)
            for hdr, signer, pin in [(info, cert, ""), (info, cert, "b"*64),
                    (info, cert + "\nSigner #1 certificate DN: CN=Android Debug", "a"*64),
                    (info.replace("community","beta"), cert, "a"*64), (info + " application-debuggable", cert, "a"*64)]:
                call.side_effect = [hdr, signer]
                with self.assertRaises(ValueError):
                    community.validate_apk(apk, dict(meta, androidCertificateSHA256=pin))

    def test_cannot_replace_or_republish(self):
        with patch.object(gh, "find_release", return_value=self.row), patch.object(gh.subprocess, "run") as run:
            with self.assertRaises(ValueError):
                gh.apply("draft", self.meta, self.commit, self.source, "")
            run.assert_not_called()
        for fields in (dict(draft=False), dict(target_commitish="other"), dict(assets=[])):
            with self.assertRaises(ValueError):
                gh.draft_assets(dict(self.row, **fields), self.meta, self.commit)

    def test_draft_command_never_publishes(self):
        with patch.object(gh, "find_release", return_value=None), patch.object(gh, "check_refs"), \
                patch.object(gh.subprocess, "run") as run:
            gh.apply("draft", self.meta, self.commit, self.source, "")
            command = run.call_args.args[0]
            self.assertIn("--draft", command)
            self.assertIn("--verify-tag", command)
            self.assertEqual("--prerelease" in command, "-" in self.meta["version"])
            self.assertNotIn("--clobber", command)

    def publish(self, *, changed=False, checksum=None):
        calls = []

        def client(cmd, **kwargs):
            if "stdout" in kwargs:
                kwargs["stdout"].write((self.source if cmd[-1].endswith("/1") else self.sums).read_bytes())
            else:
                calls.append(cmd)

        row = dict(self.row, assets=[]) if changed else self.row
        with patch.object(gh, "find_release", return_value=self.row), patch.object(gh, "check_refs"), \
                patch.object(gh, "api", return_value=row), patch.object(gh.subprocess, "run", side_effect=client):
            gh.apply("publish", self.meta, self.commit, self.source, checksum or digest(self.sums))
        return calls

    def test_publish_by_id_uses_the_correct_channel(self):
        cmd, = self.publish()
        self.assertIn("PATCH", cmd)
        self.assertIn("repos/" + gh.REPO + "/releases/42", cmd)
        beta = "-" in self.meta["version"]
        self.assertIn("prerelease=" + str(beta).lower(), cmd)
        self.assertIn("make_latest=" + str(not beta).lower(), cmd)

    def test_changed_assets_block_publish(self):
        with self.assertRaises(ValueError):
            self.publish(changed=True)

    def test_digest_mismatch_blocks_publish(self):
        with self.assertRaises(ValueError):
            self.publish(checksum="0" * 64)

    def test_reproducible_sources_preserve_executable_modes(self):
        first = self.folder / "one.zip"
        second = self.folder / "two.zip"
        script = self.folder / "tool.sh"
        script.write_text("echo test")
        write_source(self.folder, [self.sums, script], first)
        os.utime(script, (1600000000, 1600000000))
        write_source(self.folder, [script, self.sums], second)
        self.assertEqual(digest(first), digest(second))
        with ZipFile(second) as archive:
            self.assertEqual(archive.getinfo("Luma/tool.sh").external_attr >> 16 & 0o777, 0o755)

    def test_independent_desktop_installers(self):
        # Each hosted build must succeed without the other platform's tools.
        root = version.ROOT
        def make_setup(*args):
            output = next(arg for arg in args if str(arg).startswith("-DOUTPUT="))
            Path(output.split("=", 1)[1]).write_bytes(b"MZ" + bytes(62))

        with patch.object(installers, "run", side_effect=make_setup), patch.object(installers, "make_image") as dmg:
            paths = installers.build_installers(root, self.folder, "1", self.source, ("windows",))
            self.assertEqual([p.name for p in paths], ["Luma-1-Windows-x64-Setup.exe"])
            dmg.assert_not_called()
        app = self.folder / "build/desktop/macos/Luma.app"
        app.mkdir(parents=True)
        for src in ("README.md", "LICENSE", "desktop/THIRD_PARTY_NOTICES.txt"):
            path = self.folder / src
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(b"fixture")
        with patch.object(installers, "run") as nsis, patch.object(installers, "make_image",
                side_effect=lambda stage, output, scratch: output.write_bytes(b"image")):
            paths = installers.build_installers(self.folder, self.folder, "1", self.source, ("macos",))
            self.assertEqual([p.name for p in paths], ["Luma-1-macOS-universal.dmg"])
            nsis.assert_not_called()

    def test_linux_pair_requires_matching_source_and_executable(self):
        binary = b"\x7fELF\x02\x01" + bytes(12) + b"\x3e\x00"

        def pack(stream, base, data, name, content):
            with tarfile.open(fileobj=stream, mode="w") as archive:
                for filename, payload in [(base + self.source.name, data), (name, content)]:
                    entry = tarfile.TarInfo(filename)
                    entry.size = len(payload)
                    archive.addfile(entry, io.BytesIO(payload))

        import gzip
        with gzip.open(self.folder / filenames(self.meta, LINUX)[1], "wb") as stream:
            pack(stream, "Luma/", self.source.read_bytes(), "Luma/luma", binary)
        with patch.object(gh.release.subprocess, "run") as run:
            for src, exe in ((b"other", binary), (self.source.read_bytes(), b"wrong"), (self.source.read_bytes(), binary)):
                run.side_effect = lambda cmd, stdout, check: pack(stdout, "./usr/share/doc/luma/", src,
                                                                 "./usr/bin/luma", exe)
                if src == self.source.read_bytes() and exe == binary:
                    gh.release.check_linux_pair(self.folder, self.meta, self.source)
                else:
                    with self.assertRaises(ValueError):
                        gh.release.check_linux_pair(self.folder, self.meta, self.source)


if __name__ == "__main__":
    unittest.main()
