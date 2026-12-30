#!/usr/bin/env bash
# Sign only the store build. Supply passwords through CI secrets, not CLI arguments.
set -euo pipefail
umask 077
case ${1:-} in
    --play)
        : "${LUMA_PACKAGE_ID:?Specify the registered Play package ID}"
        : "${LUMA_UPLOAD_SHA256:?Pin the expected upload certificate SHA-256}"
        [[ $LUMA_PACKAGE_ID != app.luma.client.beta ]] || { echo "Isolated test package ID" >&2; exit 2; }
        ;;
    "") ;;
    *) echo 'Usage: bash scripts/sign-android.sh [--play]' >&2; exit 2 ;;
esac
cd "$(dirname "$0")/.."
: "${BUNDLETOOL:?Set BUNDLETOOL}"
: "${LUMA_KEYSTORE:?Set path to the upload keystore outside the repository}"
: "${LUMA_KEY_ALIAS:?Set upload key alias}"
: "${LUMA_STORE_PASS:?Supply keystore password through environment}"
: "${LUMA_KEY_PASS:?Supply key password through environment}"
keystore=$(realpath "$LUMA_KEYSTORE")
if [[ "$keystore" == "$PWD/"* || "${LUMA_KEY_ALIAS,,}" == androiddebugkey ]]; then
    echo "Use a separate publisher upload key outside the project." >&2
    exit 1
fi
src=build/Luma-Android-play-unsigned.aab
out=build/Luma-Android-play-upload.aab
# Only the certificate (public data) leaves the keystore. Refuse the standard
# test certificate even if a local copy has been given another alias.
cert=$(keytool -exportcert -keystore "$keystore" -storepass:env LUMA_STORE_PASS \
    -alias "$LUMA_KEY_ALIAS" -rfc)
digest=$(printf '%s\n' "$cert" | openssl x509 -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':')
expected=${LUMA_UPLOAD_SHA256:-$digest}
expected=${expected//:/}
if [[ ! $digest =~ ^[0-9A-F]{64}$ || $digest != "${expected^^}" ]]; then
    echo "Upload certificate fingerprint does not match LUMA_UPLOAD_SHA256." >&2
    exit 1
fi
if printf '%s\n' "$cert" | openssl x509 -subject -noout | grep -Eiq 'CN[[:space:]]*=[[:space:]]*Android Debug'; then
    echo "Refusing Android Debug certificate." >&2
    exit 1
fi
java -jar "$BUNDLETOOL" validate --bundle="$src"
if unzip -Z1 "$src" | grep -Ei '^META-INF/[^/]+\.(SF|RSA|DSA|EC)$' >/dev/null; then
    echo 'Expected unsigned input' >&2
    exit 1
fi
stage=$(mktemp -d "$PWD/build/upload.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
java -jar "$BUNDLETOOL" dump manifest --bundle="$src" --module=base > "$stage/manifest.xml"
python3 - "$stage/manifest.xml" "${LUMA_PACKAGE_ID:-app.luma.client}" <<'PY'
import sys, xml.etree.ElementTree as ET
candidate = ET.parse(sys.argv[1]).getroot()
reference = ET.parse("android/app/src/main/AndroidManifest.xml").getroot()
android = "{http://schemas.android.com/apk/res/android}"
if candidate.attrib["package"] != sys.argv[2]:
    raise SystemExit("Play package ID mismatch")
for field in ("versionCode", "versionName"):
    if candidate.get(android+field) != reference.get(android+field):
        raise SystemExit("Stale bundle: "+field)
if candidate.find("uses-sdk").get(android+"targetSdkVersion") != reference.find("uses-sdk").get(android+"targetSdkVersion"):
    raise SystemExit("Play target SDK mismatch")
if candidate.find("application").get(android+"debuggable", "false") != "false":
    raise SystemExit("Refusing a debuggable bundle")
PY
jarsigner -keystore "$keystore" -storepass:env LUMA_STORE_PASS -keypass:env LUMA_KEY_PASS \
  -digestalg SHA-256 -signedjar "$stage/upload.aab" "$src" "$LUMA_KEY_ALIAS"
jarsigner -verify -keystore "$keystore" -storepass:env LUMA_STORE_PASS "$stage/upload.aab" "$LUMA_KEY_ALIAS"
java -jar "$BUNDLETOOL" validate --bundle="$stage/upload.aab"
signed_digest=$(keytool -printcert -jarfile "$stage/upload.aab" -rfc | \
    openssl x509 -noout -fingerprint -sha256 | cut -d= -f2 | tr -d ':')
[[ $signed_digest == "$digest" ]] || { echo 'Unexpected signer' >&2; exit 1; }
echo "Verified upload certificate SHA-256 $digest"
mv "$stage/upload.aab" "$out"
echo "Signed locally: $out"
