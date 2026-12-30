"""Synthetic fixtures only. Never copy live credentials into a test."""
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

from artifacts import source_inputs, verify_source
from audit_notices import check_text
from public_source import ROOT, checked_sources, scan


class PublicTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def test_secret_errors_are_redacted(self):
        for value in (b"-----BEGIN " + b"OPENSSH PRIVATE KEY-----",
                      b"ghp_" + b"X" * 36, b"BEARER " + b"a" * 30,
                      b"/Users" + b"/fixture/Library",
                      b"DEVELOPMENT_TEAM = " + b"X" * 10,
                      b'trojan://' + b'fake@real-host.com:443',
                      b'vmess://' + b'X' * 50,
                      b'https://real-host.com/' + b'node-sub/' + b'x' * 24,
                      b'https://real-host.com/api?' + b'token=dummy'):
            with self.subTest(length=len(value)):
                with self.assertRaisesRegex(ValueError, "line 2") as error:
                    scan("example.go", b"first\n" + value)
                self.assertNotIn(value.decode(), str(error.exception))

    def test_public_inputs(self):
        scan("sample.go", b"trojan://test@localhost:443\nhttps://demo.example.org/sub/example")
        scan("verify.pub", (ROOT / "internal/release/verify.pub").read_bytes())
        with self.assertRaisesRegex(ValueError, "binary"):
            scan("test.py", b"unexpected\0bytes")

    def test_inventory_boundaries(self):
        for name in ("scripts/cache.pyc", "build/trace.go", "internal/live.yaml",
                     "ios/.env", "ios/Local.xcodeproj/secrets.swift", "desktop/private.txt",
                     "cmd/luma/ui/credentials.yml", "ios/Mobile.xcframework/key.plist"):
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text("fixture")
            self.assertNotIn(path, source_inputs(self.root))

    def test_index_rejects_unreviewed_files_and_content(self):
        def git(*args):
            subprocess.run(["git", *args], cwd=self.root, check=True, capture_output=True)
        git("init", "-q")
        path = self.root / "README.md"
        path.write_text("reviewed")
        git("add", "README.md")
        with patch("public_source.source_inputs", return_value=[path]):
            self.assertEqual(checked_sources(self.root, True), [path])
            path.write_text("different")
            with self.assertRaisesRegex(ValueError, "index differs"):
                checked_sources(self.root, True)
            (self.root / "extra").write_text("extra")
            git("add", "-f", "extra")
            with self.assertRaisesRegex(ValueError, "inventory mismatch"):
                checked_sources(self.root, True)

    def test_symlink_rejected(self):
        target = self.root / "test"
        target.write_text("fixture")
        path = self.root / "link"
        try:
            path.symlink_to(target)
        except OSError:
            self.skipTest("Symlinks not supported")
        with patch("public_source.source_inputs", return_value=[path]):
            with self.assertRaisesRegex(ValueError, "linked"):
                checked_sources(self.root)

    def test_notice_requires_version_and_text(self):
        path = self.root / "NOTICE"
        path.write_text("original attribution")
        key = "example.invalid/test v1 / NOTICE"
        check_text("\n" + key + "\noriginal attribution", {key: path})
        # Some bundled license texts contain their own longer separators.
        path.write_text("first\n" + "=" * 72 + "\nlast")
        check_text(key + "\n" + path.read_text(), {key: path})
        path.write_text("original attribution")
        for bad in ("\n" + key + "\noutdated", "\nwrong v2 / NOTICE\noriginal attribution",
                    key + "\n" + "=" * 70 + "\nother module\noriginal attribution"):
            with self.assertRaises(ValueError):
                check_text(bad, {key: path})

    def test_source_archive_round_trip(self):
        archive = self.root / "source.zip"
        with ZipFile(archive, "w") as z:
            for path in checked_sources(ROOT):
                z.write(path, "Luma/" + path.relative_to(ROOT).as_posix())
            for locale in ("en", "zh-Hans"):
                self.assertIn(f"Luma/ios/App/{locale}.lproj/InfoPlist.strings", z.namelist())
        verify_source(ROOT, archive)
        with ZipFile(archive, "a") as z:
            z.writestr("Luma/extra.txt", "fixture")
        with self.assertRaisesRegex(ValueError, "inventory"):
            verify_source(ROOT, archive)


if __name__ == "__main__":
    unittest.main()
