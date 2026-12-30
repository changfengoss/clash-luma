"""Check Luma's embedded resources and, by default, all three signing identities."""
import argparse
from datetime import datetime, timezone
import plistlib
from pathlib import Path
import subprocess
import tempfile


def check(ok, message):
    if not ok:
        raise SystemExit(message)


def verify_metadata(info, ent, app_id, team, extension):
    expected_id = app_id + (".tunnel" if extension else "")
    routing = "com.apple.developer.networking.networkextension"
    app_group = "group." + app_id
    identifier = ent.get("application-identifier", "")
    prefix = identifier.split(".", 1)[0]
    vault = prefix + "." + app_id + ".vault"
    check(info.get("CFBundleIdentifier") == expected_id, "Wrong bundle ID")
    check(bool(prefix) and identifier == prefix + "." + expected_id, "Wrong application identifier")
    check(ent.get("com.apple.developer.team-identifier") == team, "Wrong signing team")
    check("packet-tunnel-provider" in ent.get(routing, []), "Missing Packet Tunnel capability")
    check(info.get("LumaGroup") == app_group and
          app_group in ent.get("com.apple.security.application-groups", []), "App Group mismatch")
    check(info.get("LumaKeyGroup") == vault and vault in ent.get("keychain-access-groups", []),
          "Shared Keychain mismatch")
    if extension:
        ext = info.get("NSExtension", {})
        check(ext.get("NSExtensionPointIdentifier") == "com.apple.networkextension.packet-tunnel",
              "Invalid extension point")
        check(ext.get("NSExtensionPrincipalClass", "").endswith(".PacketTunnelProvider"),
              "Missing tunnel entry point")
    return vault


def verify_widget(info, ent, app_id, team):
    ident = app_id + ".widget"
    group = "group." + app_id
    check(info.get("CFBundleIdentifier") == ident and
          ent.get("application-identifier", "").partition(".")[2] == ident, "Wrong widget ID")
    check(ent.get("com.apple.developer.team-identifier") == team, "Wrong widget team")
    check(info.get("LumaGroup") == group and ent.get("com.apple.security.application-groups") == [group],
          "Wrong widget group")
    check(info.get("NSExtension", {}).get("NSExtensionPointIdentifier") == "com.apple.widgetkit-extension",
          "Wrong widget extension point")
    check(not ent.get("com.apple.developer.networking.networkextension") and
          not any(key.endswith(".vault") for key in ent.get("keychain-access-groups", [])),
          "Unexpected widget privileges")


def verify_profile(profile, signed, team, widget, certificate=None):
    """Check entitlements and leaf signing identity for device and store builds."""
    if certificate is not None:
        check(bool(certificate) and certificate in profile.get("DeveloperCertificates", []),
              "Signing certificate not authorized by provisioning profile")
    expiry = profile.get("ExpirationDate")
    check(isinstance(expiry, datetime), "Missing profile expiry")
    if expiry.tzinfo is None:
        expiry = expiry.replace(tzinfo=timezone.utc)
    check(expiry > datetime.now(timezone.utc), "Expired provisioning profile")
    check(team in profile.get("TeamIdentifier", []), "Provisioning team mismatch")
    grants = profile.get("Entitlements", {})
    check(not signed.get("get-task-allow") or grants.get("get-task-allow") is True,
          "Profile does not authorize debugging")
    identifier = signed["application-identifier"]
    prefix = identifier.split(".", 1)[0]
    check(grants.get("application-identifier") == identifier, "Profile application ID mismatch")
    check(prefix in profile.get("ApplicationIdentifierPrefix", []), "Profile prefix mismatch")
    if not widget:
        check("packet-tunnel-provider" in grants.get("com.apple.developer.networking.networkextension", []),
              "Profile missing Packet Tunnel")
    groups = "com.apple.security.application-groups"
    check(set(signed[groups]).issubset(grants.get(groups, [])), "Profile missing App Group")
    keys = "keychain-access-groups"
    for group in (signed.get(keys, []) if widget else signed[keys]):
        allowed = grants.get(keys, [])
        check(group in allowed or (group.startswith(prefix + ".") and prefix + ".*" in allowed),
              "Profile missing Keychain group")


def verify_distribution(profile, signed, team, extension, widget=False, certificate=None):
    """Reject development, ad hoc, enterprise, expired and mismatched profiles."""
    verify_profile(profile, signed, team, widget, certificate)
    check("ProvisionedDevices" not in profile and not profile.get("ProvisionsAllDevices"),
          "TestFlight needs an App Store distribution profile")
    grants = profile.get("Entitlements", {})
    check(not grants.get("get-task-allow") and not signed.get("get-task-allow"),
          "Debug entitlement in distribution build")
    if not extension:
        check(grants.get("beta-reports-active") is True and signed.get("beta-reports-active") is True,
              "Missing TestFlight entitlement")


def verify_scene(info):
    manifest = info.get("UIApplicationSceneManifest", {})
    configs = manifest.get("UISceneConfigurations", {}).get("UIWindowSceneSessionRoleApplication", [])
    check(manifest.get("UIApplicationSupportsMultipleScenes") is False and len(configs) == 1 and
          configs[0].get("UISceneDelegateClassName") == "Luma.SceneDelegate", "Invalid Luma scene delegate")
    schemes = {scheme for entry in info.get("CFBundleURLTypes", []) for scheme in entry.get("CFBundleURLSchemes", [])}
    check({"luma", "clash"} <= schemes, "Missing URL entry point")


def verify_privacy(app, root):
    for target, bundle in [("App", app), ("Tunnel", app / "PlugIns/PacketTunnel.appex"),
                           ("Widget", app / "PlugIns/LumaWidget.appex")]:
        path = bundle / "PrivacyInfo.xcprivacy"
        check(path.is_file(), "Missing privacy manifest in " + target)
        # Xcode can convert resource property lists to binary during packaging.
        source = root / "ios" / target / path.name
        manifest = plistlib.loads(path.read_bytes())
        check(manifest == plistlib.loads(source.read_bytes()), "Outdated privacy manifest in " + target)
        check(manifest.get("NSPrivacyTracking") is False, "Review tracking declaration in " + target)
        reasons = {entry["NSPrivacyAccessedAPIType"]: entry["NSPrivacyAccessedAPITypeReasons"]
                   for entry in manifest["NSPrivacyAccessedAPITypes"]}
        if target != "Widget":
            check("35F9.1" in reasons.get("NSPrivacyAccessedAPICategorySystemBootTime", []),
                  "Missing timer reason in " + target)
            required = {"C617.1", "3B52.1"} if target == "App" else {"C617.1"}
            check(required.issubset(reasons.get("NSPrivacyAccessedAPICategoryFileTimestamp", [])),
                  "Missing file metadata reason in " + target)


def verify_resources(app, root):
    verify_scene(plistlib.loads((app / "Info.plist").read_bytes()))
    verify_privacy(app, root)
    ui = root / "cmd/luma/ui"
    assets = {"LICENSE": root / "LICENSE", "THIRD_PARTY_NOTICES.txt": root / "desktop/THIRD_PARTY_NOTICES.txt"}
    assets.update({"ui/" + src.name: src for src in ui.iterdir() if src.is_file() and not src.name.startswith(".")})
    for resource, source in assets.items():
        path = app / resource
        check(path.is_file(), "Missing resource " + resource)
        check(path.read_bytes() == source.read_bytes(), "Outdated resource " + resource)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("bundle", type=Path)
    cli.add_argument("app_id", nargs="?")
    cli.add_argument("team", nargs="?")
    cli.add_argument("--resources-only", action="store_true", help="Unsigned build check, no signing claims")
    cli.add_argument("--testflight", action="store_true", help="Check exported App Store distribution profiles")
    args = cli.parse_args()
    if args.resources_only:
        if args.testflight or args.app_id or args.team:
            cli.error("--resources-only cannot be combined with signing or TestFlight checks")
    elif not args.app_id or not args.team:
        cli.error("Signed verification requires app_id and team")
    app = args.bundle.resolve()
    desktop = Path(__file__).resolve().parents[1] / "desktop/Info.plist"
    reference = plistlib.loads(desktop.read_bytes())
    vaults = set()
    certificates = set()
    check({p.name for p in (app / "PlugIns").glob("*.appex")} == {"PacketTunnel.appex", "LumaWidget.appex"},
          "Missing or unexpected extension")
    verify_resources(app, desktop.parent.parent)
    widget = app / "PlugIns/LumaWidget.appex"
    for path in [app / "PlugIns/PacketTunnel.appex", widget, app]:
        info = plistlib.loads((path / "Info.plist").read_bytes())
        for name in ("CFBundleVersion", "CFBundleShortVersionString"):
            check(info.get(name) == reference[name], "Version mismatch in " + path.name)
        if args.resources_only:
            continue
        subprocess.run(["codesign", "--verify", "--strict", str(path)], check=True)
        signed = subprocess.check_output(["codesign", "-d", "--entitlements", ":-", str(path)])
        ent = plistlib.loads(signed)
        if path == widget:
            verify_widget(info, ent, args.app_id, args.team)
        else:
            vaults.add(verify_metadata(info, ent, args.app_id, args.team, path != app))
        profile_path = path / "embedded.mobileprovision"
        check(profile_path.is_file(), "No embedded profile in " + path.name)
        data = subprocess.check_output(["security", "cms", "-D", "-i", str(profile_path)])
        profile = plistlib.loads(data)
        with tempfile.TemporaryDirectory() as folder:
            subprocess.run(["codesign", "-d", "--extract-certificates", str(path)], cwd=folder, check=True)
            cert = (Path(folder) / "codesign0").read_bytes()
        certificates.add(cert)
        if args.testflight:
            verify_distribution(profile, ent, args.team, path != app, path == widget, cert)
        else:
            verify_profile(profile, ent, args.team, path == widget, cert)
        print("Verified embedded profile and certificate for", path.name)
    if args.resources_only:
        print("Verified scenes, privacy manifests, versions and offline resources. Signatures not checked.")
        return
    check(len(certificates) == 1, "App, widget and tunnel must share their signing identity")
    check(len(vaults) == 1, "App and tunnel must share the same Keychain prefix")
    print("Verified app, widget and tunnel signatures, capabilities, app IDs, versions and offline resources")


if __name__ == "__main__":
    main()
