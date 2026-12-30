"""Local preflight fixtures. No Apple or Google credentials are needed."""
from datetime import datetime, timedelta, timezone
from pathlib import Path
import os
import plistlib
import runpy
import subprocess
import unittest
import tempfile
from zipfile import ZipFile
from unittest.mock import patch

here = Path(__file__).resolve().parent
verify = runpy.run_path(str(here / "verify-ios.py"))["verify_distribution"]


class Distribution(unittest.TestCase):
    def test_ios_scene(self):
        check_scene = runpy.run_path(str(here / "verify-ios.py"))["verify_scene"]
        scene = {"UISceneDelegateClassName": "Luma.SceneDelegate"}
        manifest = {"UIApplicationSupportsMultipleScenes": False, "UISceneConfigurations": {
            "UIWindowSceneSessionRoleApplication": [scene]}}
        info = {"UIApplicationSceneManifest": manifest,
                "CFBundleURLTypes": [{"CFBundleURLSchemes": ["clash", "luma"]}]}
        check_scene(info)
        for key in info:
            with self.assertRaises(SystemExit):
                check_scene({k: v for k, v in info.items() if k != key})
        scene["UISceneDelegateClassName"] = "$(PRODUCT_MODULE_NAME).SceneDelegate"
        with self.assertRaises(SystemExit):
            check_scene(info)

    def test_ios_privacy_resources(self):
        validate = runpy.run_path(str(here / "verify-ios.py"))["verify_privacy"]
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            app = root / "Luma.app"
            for target, bundle in [("App", app), ("Tunnel", app / "PlugIns/PacketTunnel.appex"),
                                   ("Widget", app / "PlugIns/LumaWidget.appex")]:
                src = Path("ios", target, "PrivacyInfo.xcprivacy")
                data = (here.parent / src).read_bytes()
                (root / src).parent.mkdir(parents=True)
                (root / src).write_bytes(data)
                bundle.mkdir(parents=True)
                (bundle / src.name).write_bytes(plistlib.dumps(plistlib.loads(data), fmt=plistlib.FMT_BINARY))
            validate(app, root)
            widget = app / "PlugIns/LumaWidget.appex/PrivacyInfo.xcprivacy"
            good = widget.read_bytes()
            widget.unlink()
            with self.assertRaises(SystemExit):
                validate(app, root)
            widget.write_bytes((app / "PrivacyInfo.xcprivacy").read_bytes())
            with self.assertRaises(SystemExit):
                validate(app, root)
            widget.write_bytes(good)
            # Matching source and bundle still need the required timer declaration.
            name = "PrivacyInfo.xcprivacy"
            manifest = plistlib.loads((app / name).read_bytes())
            manifest["NSPrivacyAccessedAPITypes"] = [
                entry for entry in manifest["NSPrivacyAccessedAPITypes"]
                if entry["NSPrivacyAccessedAPIType"] != "NSPrivacyAccessedAPICategorySystemBootTime"
            ]
            broken = plistlib.dumps(manifest)
            (app / name).write_bytes(broken)
            (root / "ios/App" / name).write_bytes(broken)
            with self.assertRaises(SystemExit):
                validate(app, root)

    def test_desktop_install(self):
        from plistlib import dumps
        script = runpy.run_path(str(here / "desktop-check.py"))
        inspect = script["inspect_install"]
        version = script["VERSION"]
        for platform in ("win32", "darwin"):
            with self.subTest(platform=platform), tempfile.TemporaryDirectory() as tmp:
                import shutil
                root = Path(tmp)
                target = root / "Luma.app"
                state = root / "private"
                state.mkdir()
                profile = state / "profiles.json"
                profile.write_bytes(b"do not read or change")
                reference = root / "reference.zip"
                windows = platform == "win32"
                source = "Luma-" + version + "-source.zip"
                binary = target / ("Luma.exe" if windows else "Contents/MacOS/Luma")
                binary.parent.mkdir(parents=True)
                binary.write_bytes(b"client")
                binary.chmod(0o755)
                registry = dict(version=version, location=str(target), login=None,
                                command='"' + str(target / "Uninstall-Luma.exe") + '"')
                if windows:
                    (target / "Uninstall-Luma.exe").write_bytes(b"uninstaller")
                    (target / "Luma-docs").mkdir()
                    (target / "Luma-docs/Luma-source.zip").write_bytes(b"source")
                else:
                    (target / "Contents/Info.plist").write_bytes(dumps(script["META"]))
                    (target / "Contents/Resources").mkdir()
                    (target / "Contents/Resources/Luma.icns").write_bytes(b"icon")
                with ZipFile(reference, "w") as archive:
                    archive.writestr(source, b"source")
                    for path in target.rglob("*"):
                        if path.is_file():
                            archive.write(path, path.relative_to(target if windows else root).as_posix())
                def check(removed=False, trust=False):
                    return inspect(platform, target, state, registry, None if removed else reference, trust, True)
                self.assertTrue(check()["passed"])
                self.assertFalse(check(True)["passed"])
                self.assertNotIn(str(root), str(check()))
                with patch.dict(inspect.__globals__, trusted=lambda *args: False):
                    self.assertFalse(check(trust=True)["passed"])
                record = state / "proxy-restore.json"
                record.touch()
                self.assertFalse(check()["passed"])
                record.unlink()
                binary.write_bytes(b"changed")
                self.assertFalse(check()["passed"])
                shutil.rmtree(target)
                if windows:
                    self.assertFalse(check(True)["passed"])
                    registry = dict.fromkeys(registry)
                self.assertTrue(check(True)["passed"])
                self.assertEqual(profile.read_bytes(), b"do not read or change")

    def test_android_pages(self):
        import io, struct
        from mobile_check import check_native
        for alignment, offset, passes in [(4096, 0, False), (16384, 0, True), (65536, 1, False)]:
            elf = bytearray(128)
            elf[:6] = b"\x7fELF\x02\x01"
            struct.pack_into("<H", elf, 18, 183)
            struct.pack_into("<Q", elf, 32, 64)
            struct.pack_into("<HH", elf, 54, 56, 1)
            struct.pack_into("<II6Q", elf, 64, 1, 0, offset, 0, 0, 64, 64, alignment)
            with ZipFile(io.BytesIO(), "w") as z:
                z.writestr("lib/arm64-v8a/test.so", elf)
                if passes:
                    check_native(z)
                else:
                    with self.assertRaises(SystemExit):
                        check_native(z)

    def test_widget(self):
        validate = runpy.run_path(str(here / "verify-ios.py"))["verify_widget"]
        app, team, prefix = "org.example.luma", "TEAM123456", "APFX123456"
        groups = "com.apple.security.application-groups"
        info = {"CFBundleIdentifier": app + ".widget", "LumaGroup": "group." + app,
                "NSExtension": {"NSExtensionPointIdentifier": "com.apple.widgetkit-extension"}}
        signed = {"application-identifier": prefix + "." + app + ".widget",
                  "com.apple.developer.team-identifier": team, groups: ["group." + app]}
        validate(info, signed, app, team)
        for change in [{groups: []}, {"com.apple.developer.networking.networkextension": ["packet-tunnel-provider"]},
                       {"keychain-access-groups": [prefix + "." + app + ".vault"]},
                       {"application-identifier": prefix + "." + app + ".tunnel"}]:
            with self.assertRaises(SystemExit):
                validate(info, {**signed, **change}, app, team)
        profile = {"TeamIdentifier": [team], "ApplicationIdentifierPrefix": [prefix],
                   "ExpirationDate": datetime.now(timezone.utc) + timedelta(days=1), "Entitlements": signed}
        verify(profile, signed, team, True, widget=True)
        device = runpy.run_path(str(here / "verify-ios.py"))["verify_profile"]
        development = {**profile, "DeveloperCertificates": [b"testleaf"], "ProvisionedDevices": ["sample"]}
        device(development, signed, team, True, b"testleaf")
        for cert in (b"", b"another leaf"):
            with self.assertRaises(SystemExit):
                device(development, signed, team, True, cert)
        with self.assertRaises(SystemExit):
            device(development, {**signed, "get-task-allow": True}, team, True, b"testleaf")
        with self.assertRaises(SystemExit):
            verify({**profile, "Entitlements": {**signed, groups: []}}, signed, team, True, widget=True)

    def test_testflight(self):
        for extension in (False, True):
            team = "ABCD012345"
            prefix = "TEST012345"
            app = "org.example.luma"
            groups = "com.apple.security.application-groups"
            vpn = "com.apple.developer.networking.networkextension"
            keys = "keychain-access-groups"
            identifier = prefix + "." + app + (".tunnel" if extension else "")
            signed = {
                "application-identifier": identifier,
                "get-task-allow": False,
                keys: [prefix + "." + app + ".vault"],
                groups: ["group." + app],
                vpn: ["packet-tunnel-provider"],
            }
            if not extension:
                signed["beta-reports-active"] = True
            grants = {**signed, keys: [prefix + ".*"]}
            now = datetime.now(timezone.utc)
            profile = {
                "TeamIdentifier": [team],
                "ApplicationIdentifierPrefix": [prefix],
                "Entitlements": grants,
                "ExpirationDate": (now + timedelta(days=1)).replace(tzinfo=None),
            }
            verify(profile, signed, team, extension)
            verify({**profile, "Entitlements": signed}, signed, team, extension)
            changes = [
                {"ExpirationDate": now - timedelta(days=1)}, {"TeamIdentifier": ["WRONG"]},
                {"ProvisionedDevices": []}, {"ProvisionsAllDevices": True},
                {"ApplicationIdentifierPrefix": [team]},
            ]
            for change in changes:
                with self.subTest(extension=extension, field=list(change)), self.assertRaises(SystemExit):
                    verify({**profile, **change}, signed, team, extension)
            for field in [vpn, groups, keys, "application-identifier"]:
                altered = {k: v for k, v in grants.items() if k != field}
                with self.subTest(extension=extension, entitlement=field), self.assertRaises(SystemExit):
                    verify({**profile, "Entitlements": altered}, signed, team, extension)
            for patch in [{"get-task-allow": True}] + ([] if extension else [{"beta-reports-active": False}]):
                with self.assertRaises(SystemExit):
                    verify(profile, {**signed, **patch}, team, extension)
                with self.assertRaises(SystemExit):
                    verify({**profile, "Entitlements": {**grants, **patch}}, signed, team, extension)

    def test_desktop_commands(self):
        # Record the command sequence only, with placeholder files. No signing
        # tools, certificates, uploads or timestamp services are accessed.
        script = runpy.run_path(str(here / "sign-desktop.py"))
        identity = "A" * 40
        url = "https://tsa.invalid"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            target = root / "input.exe"
            target.write_bytes(b"local input")
            source = root / "source.zip"
            source.write_bytes(b"fixture")
            win = script["windows"]
            stage = root / "stage"
            stage.mkdir()
            with patch.dict(win.__globals__, run=lambda *args: calls.append(args)):
                calls = []
                win(root, stage, source, root / "test.zip", target, identity, url)
                self.assertEqual([c[1] for c in calls], ["sign", "verify", "/V2", "sign", "verify"])
                self.assertIn("/DPUBLISHER=" + identity, calls[2])
                self.assertIn("/DTIMESTAMP_URL=" + url, calls[2])
                with ZipFile(stage / "test.zip") as z:
                    self.assertEqual(z.read("Luma.exe"), target.read_bytes())
                self.assertEqual(target.read_bytes(), b"local input")

            mac = script["macos"]
            app = root / "local.app"
            app.mkdir()
            for profile in (None, "fixture"):
                work = root / str(profile)
                calls = []
                with patch.dict(mac.__globals__, run=lambda *args: calls.append(args)), \
                     patch("subprocess.check_output", return_value=identity + ' "Developer ID Application: Example"'), \
                     patch.object(Path, "symlink_to"):
                    mac(work, stage, source, root / "mac.zip", app, identity, profile)
                self.assertIn("runtime", calls[0])
                self.assertEqual(sum(c[0] == "codesign" for c in calls), 4)
                for operation in ("submit", "staple", "validate"):
                    self.assertEqual(sum(operation in c for c in calls), 2 if profile else 0)

    def test_device_battery(self):
        tool = runpy.run_path(str(here / "android-soak.py"))
        def battery(level, usb="false"):
            return ("Current Battery Service state:\n  AC powered: false\n  USB powered: " + usb +
                    "\n  Wireless powered: false\n  status: 3\n  present: true\n  level: " + str(level) +
                    "\n  scale: 100\n  serial: never-export-this\n")
        for middle, expected in [(battery(81), 3), (battery(81, "true"), None),
                                 (battery(81) + "UPDATES STOPPED", None), ("", None),
                                 (battery(120), None)]:
            readings = [battery(83), middle, battery(80)]
            with patch.dict(tool["measure"].__globals__, preflight=lambda _: 36,
                            sample=lambda _: (123, 1024), shell=lambda *a: readings.pop(0)), \
                 patch("time.sleep"), patch("time.monotonic", side_effect=[0,0,30,60,60]):
                report = tool["measure"]("app.luma.client", 1, 30, True)
            self.assertEqual(report["deviceBattery"]["dropPercentagePoints"], expected)
            self.assertNotIn("never-export", str(report))

    def test_android_sampling(self):
        tool = runpy.run_path(str(here / "android-soak.py"))
        package = "app.luma.client.beta"
        data = f"  versionName={tool['version']}\n  versionCode={tool['build']} minSdk=26\n"
        def dump(pid, total):
            return f"** MEMINFO in pid {pid} [{package}] **\n  " + total + "\n"
        calls = ["36", data, dump(123, "TOTAL 1200 300 400"), "no process",
                 dump(789, "TOTAL PSS: 950 TOTAL RSS: 2900")]
        with patch.dict(tool["measure"].__globals__, shell=lambda *a: calls.pop(0)), \
             patch("time.sleep"), patch("time.monotonic", side_effect=[0, 0, 30, 60, 60]):
            report = tool["measure"](package, 1, 30)
        self.assertEqual(report["observedProcessChanges"], 1)
        self.assertEqual(report["missedSamples"], 1)
        self.assertEqual(report["peakPssKiB"], 1200)
        self.assertEqual(report["lastPssKiB"], 950)
        self.assertNotIn("123", str(report))
        for invalid in [["25"], ["36", data.replace("versionCode=", "versionCode=9")],
                        ["36", data, dump(1, "TOTAL 1").replace(package, "other")]]:
            with patch.dict(tool["measure"].__globals__, shell=lambda *a: invalid.pop(0)), self.assertRaises(RuntimeError):
                tool["measure"](package, 0, 30)

    def test_play_requires_identity(self):
        for env, expected in [
            ({}, "LUMA_PACKAGE_ID"),
            ({"LUMA_PACKAGE_ID": "org.example.luma"}, "LUMA_UPLOAD_SHA256"),
            ({"LUMA_PACKAGE_ID": "app.luma.client.beta", "LUMA_UPLOAD_SHA256": "A"*64}, "Isolated"),
        ]:
            run = subprocess.run(["bash", str(here / "sign-android.sh"), "--play"],
                                 env={"PATH": os.environ["PATH"], **env}, text=True, capture_output=True)
            self.assertNotEqual(run.returncode, 0)
            self.assertIn(expected, run.stderr)


if __name__ == "__main__":
    unittest.main()
