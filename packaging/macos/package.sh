#!/usr/bin/env bash
set -euo pipefail
binary="$1"
output="$2"
version="$3"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
app="$stage/Applications/OJAS-Layer.app/Contents"
mkdir -p "$app/MacOS" "$stage/usr/local/bin"
install -m 0755 "$binary" "$stage/usr/local/bin/ojas"
cat > "$app/MacOS/ojas-desktop" <<'APP'
#!/bin/sh
exec /usr/local/bin/ojas desktop
APP
chmod +x "$app/MacOS/ojas-desktop"
cat > "$app/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.ojaslayer.desktop</string>
<key>CFBundleExecutable</key><string>ojas-desktop</string>
<key>CFBundleName</key><string>OJAS-Layer</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$version</string>
</dict></plist>
PLIST
if [[ -n "${OJAS_MAC_APP_IDENTITY:-}" ]]; then
  codesign --force --options runtime --timestamp --sign "$OJAS_MAC_APP_IDENTITY" "$stage/usr/local/bin/ojas"
  codesign --force --options runtime --timestamp --sign "$OJAS_MAC_APP_IDENTITY" "$stage/Applications/OJAS-Layer.app"
fi
args=(--root "$stage" --identifier com.ojaslayer.pkg --version "$version" --install-location /)
if [[ -n "${OJAS_MAC_INSTALLER_IDENTITY:-}" ]]; then
  args+=(--sign "$OJAS_MAC_INSTALLER_IDENTITY")
fi
pkgbuild "${args[@]}" "$output"
if [[ -n "${OJAS_MAC_NOTARY_PROFILE:-}" ]]; then
  xcrun notarytool submit "$output" --keychain-profile "$OJAS_MAC_NOTARY_PROFILE" --wait
  xcrun stapler staple "$output"
fi
