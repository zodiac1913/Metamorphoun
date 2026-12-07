#!/bin/bash
# Build the Metamorphoun macOS application bundle.

set -e

echo "========================================"
echo "Metamorphoun macOS Build"
echo "========================================"
echo ""

if ! command -v go &> /dev/null; then
    echo "ERROR: Go is not installed"
    echo "Please install Go from https://golang.org/dl/"
    echo "Or use Homebrew: brew install go"
    exit 1
fi

if ! command -v sips &> /dev/null || ! command -v iconutil &> /dev/null; then
    echo "ERROR: sips and iconutil are required to create the macOS app icon"
    exit 1
fi

echo "[1/4] Checking Go installation..."
go version
echo ""

echo "[2/4] Downloading dependencies..."
go mod download
echo ""

echo "[3/4] Building the app bundle..."
app_bundle="Metamorphoun.app"
contents="$app_bundle/Contents"
resources="$contents/Resources"
iconset="$(mktemp -d)"
trap 'rm -rf "$iconset"' EXIT

mkdir -p "$contents/MacOS" "$resources"
go build -o "$contents/MacOS/Metamorphoun"

sips -p 44 44 --padColor FFFFFF shared/static/pics/metamorphoun.png \
    --out "$iconset/icon-source.png" >/dev/null
mkdir "$iconset/Metamorphoun.iconset"
for spec in \
    "16 icon_16x16.png" \
    "32 icon_16x16@2x.png" \
    "32 icon_32x32.png" \
    "64 icon_32x32@2x.png" \
    "128 icon_128x128.png" \
    "256 icon_128x128@2x.png" \
    "256 icon_256x256.png" \
    "512 icon_256x256@2x.png" \
    "512 icon_512x512.png" \
    "1024 icon_512x512@2x.png"; do
    set -- $spec
    sips -z "$1" "$1" "$iconset/icon-source.png" \
        --out "$iconset/Metamorphoun.iconset/$2" >/dev/null
done
iconutil -c icns "$iconset/Metamorphoun.iconset" \
    -o "$resources/Metamorphoun.icns"

cat > "$contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key>
    <string>Metamorphoun</string>
    <key>CFBundleIconFile</key>
    <string>Metamorphoun</string>
    <key>CFBundleIdentifier</key>
    <string>com.zodisoft.metamorphoun</string>
    <key>CFBundleName</key>
    <string>Metamorphoun</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
</dict>
</plist>
PLIST
echo ""

echo "[4/4] Build complete!"
echo ""
echo "Created $app_bundle with the Metamorphoun icon."
echo "Open it with: open \"$app_bundle\""
