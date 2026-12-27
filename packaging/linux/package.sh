#!/usr/bin/env bash
set -euo pipefail
binary="$1"
output="$2"
version="$3"
arch="$4"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/DEBIAN" "$stage/usr/bin" "$stage/usr/share/applications"
install -m 0755 "$binary" "$stage/usr/bin/ojas"
cat > "$stage/DEBIAN/control" <<CONTROL
Package: ojas-layer
Version: $version
Architecture: $arch
Maintainer: OJAS-Layer
Section: devel
Priority: optional
Depends: xdg-utils
Description: Local MCP context tools and AI gateway for coding applications
CONTROL
cat > "$stage/usr/share/applications/ojas-layer.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=OJAS-Layer
Exec=/usr/bin/ojas desktop
Terminal=false
Categories=Development;
DESKTOP
dpkg-deb --root-owner-group --build "$stage" "$output"
