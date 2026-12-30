"""Test local release controls without real developer identities or network requests."""
import json
from pathlib import Path
import plistlib
import runpy
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

import acceptance
from artifacts import DESKTOP, OUTPUTS, digest, filenames, source_inputs, verify_sums
import release
import version


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.stage = self.root / "stage"
        self.stage.mkdir()
        self.meta = version.metadata()
        self.signed = self.root / "signed"
        self.source = self.stage / filenames(self.meta, ["source.zip"])[0]
        self.source.write_bytes(b"sample source")
        self.sums = {self.source.name: digest(self.source)}

    def fixture(self, platform, complete=True):
        folder = self.signed / platform
        folder.mkdir(parents=True)
        for item in filenames(self.meta, OUTPUTS[platform]):
            if item.endswith(".zip"):
                with ZipFile(folder / item, "w") as archive:
                    archive.write(self.source, self.source.name)
                    archive.writestr("marker", platform)
            else:
                (folder / item).write_bytes(b"local fixture " + item.encode())
        acceptance.record_signing(self.meta, platform, self.sums, folder)
        form = folder / "acceptance.json"
        if complete:
            body = acceptance.read_json(form)
            body.update(deviceOS="fixture", continuousHours=8, checks=dict.fromkeys(body["checks"], True))
            form.write_text(json.dumps(body))
        return form

    def test_generated_ios_plists_do_not_change_inventory(self):
        (self.root / "ios").mkdir()
        for item in ("project.yml", "App/App.swift", "Tunnel/PacketTunnelProvider.swift", "Widget/LumaWidget.swift"):
            path = self.root / "ios" / item
            path.parent.mkdir(exist_ok=True)
            path.write_text("fixture")
        manifests = [self.root / "ios" / sub / "PrivacyInfo.xcprivacy" for sub in ("App", "Tunnel", "Widget")]
        for manifest in manifests:
            manifest.write_bytes(plistlib.dumps({}))
        before = source_inputs(self.root)
        self.assertIn(self.root / "ios/project.yml", before)
        self.assertTrue(set(manifests).issubset(before))
        for sub in ("App", "Tunnel", "Widget"):
            (self.root / "ios" / sub / "Info.plist").write_bytes(plistlib.dumps({}))
        self.assertEqual(before, source_inputs(self.root))

    def test_metadata(self):
        self.assertLess(version.version_key("1.0.0-rc.3"), version.version_key("1.0.0"))
        for value in ("1.00.0", "1.0.0-rc.0", "1.0.0+data", "1.0.65536", "../version", "1.0.0-rc.65535"):
            with self.assertRaises(ValueError):
                version.version_key(value)
        for field, value in (("version", self.meta["previous"]["version"]), ("build", True),
                             ("build", 65536), ("build", self.meta["previous"]["build"])):
            (self.root / "release.json").write_text(json.dumps({**self.meta, field: value}))
            with self.assertRaises(ValueError):
                version.metadata(self.root)

    def test_version_edits_preserve_addresses(self):
        new = {**self.meta, "version": "2.3.4-rc.2", "build": 444}
        changes = version.desired(new)
        page = changes[version.ROOT / "cmd/luma/ui/index.html"]
        self.assertIn("tls://1.0.0.1", page)
        self.assertIn("2.3.4-rc.2 (444)", page)
        self.assertIn("2.3.4.444", changes[version.ROOT / "desktop/windows.manifest"])

    def test_manifest(self):
        sums = self.stage / "SHA256SUMS.txt"
        correct = digest(self.source) + "  " + self.source.name + "\n"
        for bad in ("", correct + correct, correct.replace("  ", "  ../"), "0" * 64 + correct[64:]):
            sums.write_text(bad)
            with self.assertRaises(ValueError):
                verify_sums(self.stage, [self.source.name])
        sums.write_text(correct)
        self.assertEqual(self.sums, verify_sums(self.stage, [self.source.name]))

    def test_unapproved_and_incomplete(self):
        state = acceptance.status(self.meta, self.sums, self.signed)
        self.assertFalse(any(item["accepted"] for item in state["platforms"].values()))
        out = self.root / "public"
        with self.assertRaises(ValueError):
            release.assemble(self.meta, self.stage, self.signed, self.sums, out)
        self.assertFalse(out.exists())
        self.fixture("windows")
        form = self.fixture("macos", complete=False)
        with self.assertRaises(ValueError):
            release.assemble(self.meta, self.stage, self.signed, self.sums, out)
        self.assertFalse(out.exists())
        body = acceptance.read_json(form)
        body.update(continuousHours=7.99, deviceOS="fixture", checks=dict.fromkeys(body["checks"], "yes"))
        form.write_text(json.dumps(body))
        pending = acceptance.review(self.meta, "macos", self.sums, form.parent)
        self.assertIn("continuousHours >= 8", pending)
        self.assertIn("realDevice", pending)
        self.assertIn("gatekeeper", pending)

    def test_changed_payload(self):
        for platform in OUTPUTS:
            with self.subTest(platform=platform):
                form = self.fixture(platform)
                self.assertEqual(acceptance.review(self.meta, platform, self.sums, form.parent), [])
                item = form.parent / filenames(self.meta, OUTPUTS[platform])[-1]
                item.write_bytes(b"replacement")
                with self.assertRaises(ValueError):
                    acceptance.review(self.meta, platform, self.sums, form.parent)
                with self.assertRaises(ValueError):
                    acceptance.receipt(self.meta, platform, {**self.sums, "test.apk": digest(item)}, form.parent)

    def test_receipt_binding(self):
        form = self.fixture("android")
        data = acceptance.read_json(form)
        data["signingSHA256"] = "0" * 64
        form.write_text(json.dumps(data))
        with self.assertRaises(ValueError):
            acceptance.review(self.meta, "android", self.sums, form.parent)
        with self.assertRaises(ValueError):
            acceptance.review({**self.meta, "build": 10}, "android", self.sums, form.parent)

    def test_isolated_desktop_feed(self):
        # Ephemeral fixture, never the embedded production trust anchor.
        project = self.root / "project"
        (project / "desktop").mkdir(parents=True)
        (project / "internal/release").mkdir(parents=True)
        (project / "desktop/Info.plist").write_bytes(plistlib.dumps({"LumaVersion": self.meta["version"]}))
        private = self.root / "fixture.pem"
        public = project / "internal/release/verify.pub"
        subprocess.run(["openssl", "genpkey", "-algorithm", "ED25519", "-out", private], check=True)
        subprocess.run(["openssl", "pkey", "-in", private, "-pubout", "-out", public], check=True)
        for osname in DESKTOP:
            self.fixture(osname)
        sign = runpy.run_path(str(version.ROOT / "scripts/sign-release.py"))["sign_feed"]
        out = self.root / "desktop-release"
        with patch.dict(sign.__globals__, root=project), patch.object(release, "ROOT", project):
            release.fresh(out, lambda path: acceptance.assemble_desktop(
                self.meta, self.sums, self.signed, self.stage, path))
            sign(out, private)
            release.verify_feed(out, self.meta)
            self.assertEqual(len(list(out.iterdir())), 7)
            self.assertFalse(any(out.glob("*Android*")))
            with self.assertRaises(ValueError):
                release.fresh(out, lambda path: None)
            stray = out / "unrelated.apk"
            stray.write_bytes(b"unrelated")
            with self.assertRaisesRegex(ValueError, "Only the verified"):
                release.verify_feed(out, self.meta)
            stray.unlink()
            sums = out / "SHA256SUMS.txt"
            original = sums.read_text()
            source = out / self.source.name
            source.write_bytes(b"unrelated source")
            sums.write_text(original.replace(digest(self.source), digest(source)))
            with self.assertRaisesRegex(ValueError, "Published source differs"):
                release.verify_feed(out, self.meta)
            source.write_bytes(self.source.read_bytes())
            sums.write_text(original)
            (out / "latest.json").write_text("{}")
            with self.assertRaises(ValueError):
                release.verify_feed(out, self.meta)


if __name__ == "__main__":
    unittest.main()
