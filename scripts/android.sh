#!/usr/bin/env bash
# No argument builds compatibility APKs. --bundle builds the store variant.
# --beta-apk keeps the isolated app ID and uses the same policy as the direct APKs.
# Signing an upload bundle is an explicit separate step in sign-android.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ANDROID_HOME:?Set ANDROID_HOME to the Android SDK directory}"
community=false
beta=false
store=false
case "${1:-}" in
    "") ;;
    --beta-apk) beta=true; LUMA_PACKAGE_ID=app.luma.client.beta ;;
    --community) community=true; LUMA_PACKAGE_ID=app.luma.client.community ;;
    --bundle) store=true ;;
    *) echo "Usage: scripts/android.sh [--bundle|--beta-apk|--community]" >&2; exit 2 ;;
esac
# Both builds use bundletool for packaging. Only the Play AAB is a store build.
bundle=false
if [[ $store == true || $beta == true ]]; then
    bundle=true
    : "${BUNDLETOOL:?Set BUNDLETOOL to bundletool-all-1.18.2.jar}"
fi
export PATH="$ANDROID_HOME/build-tools/36.0.0:$(go env GOPATH)/bin:$PATH"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/27.3.13750724}"
platform="$ANDROID_HOME/platforms/android-36/android.jar"
src=android/app/src/main
mkdir -p build android/app/libs
work=$(mktemp -d "${TMPDIR:-$PWD/build}/android.XXXXXX")
# Each invocation owns its staging directory, including the expanded native libraries.
trap 'rm -rf -- "$work"' EXIT
aar="${MOBILE_AAR:-$PWD/android/app/libs/mobile.aar}"
if [[ -z "${MOBILE_AAR:-}" ]]; then
    go install golang.org/x/mobile/cmd/gobind golang.org/x/mobile/cmd/gomobile
    bash scripts/bind-mobile.sh android "$aar"
fi
unzip -q "$aar" 'classes.jar' 'jni/*' -d "$work"
mv "$work/jni" "$work/lib"
aapt2 compile --dir "$src/res" -o "$work/res.zip"
printf 'package app.luma.client; final class BuildPolicy { static final boolean STORE = %s; static final boolean COMMUNITY = %s; }\n' "$store" "$community" > "$work/BuildPolicy.java"
flags=()
if [[ $bundle == true ]]; then
    flags+=(--proto-format)
fi
if [[ $bundle == true || $community == true ]]; then
    if [[ -n "${LUMA_PACKAGE_ID:-}" ]]; then
        [[ "$LUMA_PACKAGE_ID" =~ ^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$ ]] || exit 3
        flags+=(--rename-manifest-package "$LUMA_PACKAGE_ID")
    fi
fi
mkdir "$work/notices"
cp LICENSE "$work/notices/GPL-3.0.txt"
cp desktop/THIRD_PARTY_NOTICES.txt "$work/notices/"
manifest="$src/AndroidManifest.xml"
if [[ $beta == true ]]; then
    # Make the isolated build easy to recognize in the launcher and system VPN settings.
    sed -e 's/android:label="Luma"/android:label="Luma Beta"/' \
        -e 's/android:label="Luma VPN"/android:label="Luma Beta VPN"/' \
        "$manifest" > "$work/AndroidManifest.xml"
    manifest="$work/AndroidManifest.xml"
fi
mkdir -p "$work/generated"
aapt2 link "${flags[@]}" --java "$work/generated" --custom-package app.luma.client -I "$platform" --manifest "$manifest" -A cmd/luma/ui -A "$work/notices" -o "$work/base.apk" "$work/res.zip"
mkdir "$work/classes"
javac --release 8 -encoding UTF-8 -cp "$platform:$work/classes.jar" -d "$work/classes" "$src"/java/app/luma/client/*.java "$work/BuildPolicy.java" "$work/generated/app/luma/client/R.java"
jar cf "$work/app.jar" -C "$work/classes" .
d8 --min-api 26 --lib "$platform" --output "$work" "$work/app.jar" "$work/classes.jar"
if [[ $store == false && $community == false && ! -f build/debug.jks ]]; then
    keytool -genkeypair -keystore build/debug.jks -storepass android -keypass android \
        -alias androiddebugkey -keyalg RSA -keysize 2048 -validity 3650 -dname 'CN=Android Debug,O=Android,C=US'
fi
if [[ $bundle == true ]]; then
    mkdir -p "$work/module"/{dex,manifest}
    unzip -q "$work/base.apk" -d "$work/module"
    mv "$work/module/AndroidManifest.xml" "$work/module/manifest/"
    cp "$work/classes.dex" "$work/module/dex/"
    cp -r "$work/lib" "$work/module/lib"
    (cd "$work/module" && zip -q -r "$work/module.zip" .)
    java -jar "$BUNDLETOOL" build-bundle --modules="$work/module.zip" --output="$work/play.aab"
    java -jar "$BUNDLETOOL" validate --bundle="$work/play.aab"
    if [[ $beta == true ]]; then
        java -jar "$BUNDLETOOL" build-apks --bundle="$work/play.aab" \
            --output="$work/beta.apks" --mode=universal --ks=build/debug.jks \
            --ks-key-alias=androiddebugkey --ks-pass=pass:android --key-pass=pass:android
        unzip -p "$work/beta.apks" universal.apk > "$work/beta.apk"
        apksigner verify --min-sdk-version 26 --max-sdk-version 36 "$work/beta.apk"
        PYTHONPATH=scripts python3 -c 'from mobile_check import check_native, ZipFile; import sys; check_native(ZipFile(sys.argv[1]))' "$work/beta.apk"
        zipalign -c -P 16 4 "$work/beta.apk"
        aapt2 dump badging "$work/beta.apk" | grep -F "package: name='app.luma.client.beta'"
        aapt2 dump badging "$work/beta.apk" | grep -F "application: label='Luma Beta'"
        mv "$work/beta.apk" build/Luma-Android-beta-test.apk
        exit 0
    fi
    mv "$work/play.aab" build/Luma-Android-play-unsigned.aab
    echo "Unsigned store build ready. Supply your own upload key to scripts/sign-android.sh."
    exit 0
fi
package_apk() {
    local target=$1
    shift
    local out=build/Luma-Android-$target-debug.apk
    cp "$work/base.apk" "$work/$target.apk"
    (cd "$work" && zip -q -r "$target.apk" classes.dex "$@")
    zipalign -P 16 -f 4 "$work/$target.apk" "$work/$target-aligned.apk"
    if [[ $community == true ]]; then
        zipalign -c -P 16 4 "$work/$target-aligned.apk"
        mv "$work/$target-aligned.apk" build/Luma-Android-community-unsigned.apk
        exit 0
    fi
    apksigner sign --ks build/debug.jks --ks-pass pass:android --out "$out" "$work/$target-aligned.apk"
    apksigner verify --verbose "$out"
    zipalign -c -P 16 4 "$out"
    aapt2 dump badging "$out" | grep -E 'package:|SdkVersion|native-code'
}
for abi in arm64-v8a armeabi-v7a x86_64; do
    test -s "$work/lib/$abi/libgojni.so" || { echo "Missing ABI: $abi" >&2; exit 1; }
done
if [[ $community != true ]]; then package_apk arm64 lib/arm64-v8a; fi
package_apk universal lib/arm64-v8a lib/armeabi-v7a lib/x86_64
