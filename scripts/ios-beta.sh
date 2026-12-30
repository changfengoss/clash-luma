#!/usr/bin/env bash
# Create local artifacts only. Provisioning and upload stay under the team's control.
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:---check}
case "$mode" in
    --check|--device|--archive|--export|--testflight) ;;
    *) echo 'Usage: bash scripts/ios-beta.sh [--check|--device|--archive|--export|--testflight]' >&2; exit 2 ;;
esac
if [[ $(uname -s) != Darwin ]]; then
    echo 'Building for iPhone requires macOS, Xcode and the iPhoneOS SDK.' >&2
    exit 2
fi
for tool in go xcodebuild xcrun xcodegen python3 codesign; do
    command -v "$tool" >/dev/null || { echo "Missing $tool" >&2; exit 2; }
done
xcrun --sdk iphoneos --show-sdk-path
common=(-project ios/Luma.xcodeproj -scheme Luma -destination 'generic/platform=iOS')
if [[ $mode != --check ]]; then
    : "${LUMA_ID:?Set the registered app bundle ID}"
    : "${LUMA_TEAM_ID:?Set the Apple developer team ID}"
    [[ $LUMA_ID =~ ^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z0-9-]+)+$ && $LUMA_ID != app.luma.preview ]] || exit 2
    [[ $LUMA_TEAM_ID =~ ^[A-Z0-9]{10}$ ]] || exit 2
    common+=("LUMA_ID=$LUMA_ID" "DEVELOPMENT_TEAM=$LUMA_TEAM_ID")
fi
distribution=no
if [[ $mode == --testflight ]]; then
    distribution=yes
elif [[ $mode == --export ]]; then
    : "${LUMA_EXPORT_PLIST:?Set the path to local Xcode export options}"
    distribution=$(python3 - "$LUMA_EXPORT_PLIST" <<'PY'
import plistlib,sys
with open(sys.argv[1], 'rb') as stream:
    options = plistlib.load(stream)
if options.get('destination','export') != 'export':
    raise SystemExit('Only local export is allowed')
if options.get('method') not in {'app-store-connect','release-testing','debugging'}:
    raise SystemExit('Use app-store-connect, release-testing or debugging')
if options.get('manageAppVersionAndBuildNumber', True) is not False:
    raise SystemExit('Set manageAppVersionAndBuildNumber to false to retain the build number')
print('yes' if options['method']=='app-store-connect' else 'no')
PY
)
fi
bash scripts/ios.sh
mkdir -p build/ios
out=$(mktemp -d "$PWD/build/ios/beta.XXXXXX")
common+=(-derivedDataPath "$out/DerivedData")
if [[ $mode == --testflight ]]; then
    LUMA_EXPORT_PLIST="$out/ExportOptions.plist"
    python3 - "$LUMA_EXPORT_PLIST" "$LUMA_TEAM_ID" <<'PY'
import plistlib, sys
with open(sys.argv[1], 'wb') as stream:
    plistlib.dump(dict(method='app-store-connect', destination='export',
                       manageAppVersionAndBuildNumber=False, teamID=sys.argv[2]), stream)
PY
fi
if [[ $mode == --check ]]; then
    xcodebuild "${common[@]}" -configuration Release CODE_SIGNING_ALLOWED=NO build
    python3 scripts/verify-ios.py --resources-only "$out/DerivedData/Build/Products/Release-iphoneos/Luma.app"
    echo "Unsigned device build in $out/DerivedData/Build/Products/Release-iphoneos"
elif [[ $mode == --device ]]; then
    xcodebuild "${common[@]}" -configuration Debug build
    app="$out/DerivedData/Build/Products/Debug-iphoneos/Luma.app"
    python3 scripts/verify-ios.py "$app" "$LUMA_ID" "$LUMA_TEAM_ID"
    echo "Device build: $app"
else
    archive="$out/Luma.xcarchive"
    xcodebuild "${common[@]}" -configuration Release -archivePath "$archive" archive
    python3 scripts/verify-ios.py "$archive/Products/Applications/Luma.app" "$LUMA_ID" "$LUMA_TEAM_ID"
    echo "Local archive: $archive"
    if [[ $mode == --export || $mode == --testflight ]]; then
        xcodebuild -exportArchive -archivePath "$archive" -exportOptionsPlist "$LUMA_EXPORT_PLIST" -exportPath "$out/export"
        packages=("$out"/export/*.ipa)
        [[ ${#packages[@]} -eq 1 && -s "${packages[0]}" ]]
        ditto -x -k "${packages[0]}" "$out/validation"
        verify=(python3 scripts/verify-ios.py "$out/validation/Payload/Luma.app" "$LUMA_ID" "$LUMA_TEAM_ID")
        if [[ $distribution == yes ]]; then verify+=(--testflight); fi
        "${verify[@]}"
        if [[ -n ${LUMA_IPA_OUT:-} ]]; then
            [[ $mode == --testflight && ! -e $LUMA_IPA_OUT ]] || exit 2
            cp "${packages[0]}" "$LUMA_IPA_OUT"
        fi
        echo "Exported locally: ${packages[0]}"
    fi
fi
