#!/bin/zsh
# Builds RELIC.app next to this file, or at the path you give. ZIP=1 also makes RELIC.zip for a release.
set -e; cd "${0:h}"; APP="${1:-RELIC.app}"; A="$APP/Contents"; mkdir -p "$A/MacOS" "$A/Resources"
for c in arm64 x86_64; do swiftc -O -parse-as-library -swift-version 5 -target $c-apple-macos14.0 src/*.swift -o "$A/MacOS/RELIC.$c" & P+=($!); done
for p in $P; do wait $p; done
lipo -create "$A/MacOS/RELIC.arm64" "$A/MacOS/RELIC.x86_64" -output "$A/MacOS/RELIC.new"; rm "$A/MacOS/RELIC.arm64" "$A/MacOS/RELIC.x86_64"
mv "$A/MacOS/RELIC.new" "$A/MacOS/RELIC" # a copy that is open keeps working
cp icon/RELIC.icns "$A/Resources/"
cat > "$A/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>${ID:-local.relic}</string><key>CFBundleName</key><string>RELIC</string><key>CFBundleExecutable</key><string>RELIC</string>
<key>CFBundleIconFile</key><string>RELIC</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>1.1</string><key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/><key>NSLocalNetworkUsageDescription</key><string>RELIC connects to the FTP app on your Switch.</string>
</dict></plist>
P
codesign --force -s - "$APP"
if [[ -n "$ZIP" ]]; then rm -f RELIC.zip; ditto -c -k --norsrc --keepParent "$APP" RELIC.zip; fi
