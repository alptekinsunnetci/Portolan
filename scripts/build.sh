#!/usr/bin/env bash
# Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>
#
# Builds Portolan on macOS: the Go core as a static C library, the
# localizations, the SwiftUI app, the app bundle (ad-hoc signed) and a disk
# image. Run it from any folder:
#
#   bash scripts/build.sh [--universal] [--debug] [--skip-dmg] [--allow-missing]
#
# Output: build/Portolan.app and build/Portolan-<version>.dmg.
# Works with the bash 3.2 that comes with macOS.

set -euo pipefail

APP_NAME="Portolan"
MIN_MACOS="13.0"
MIN_GO_MINOR=26 # Go 1.26 or later

usage() {
	cat <<'EOF'
Usage: scripts/build.sh [options]

Builds build/Portolan.app and build/Portolan-<version>.dmg.

Options:
  --universal      build for Apple silicon (arm64) and Intel (x86_64);
                   default: only this Mac's architecture
  --debug          debug build (Swift -c debug, Go symbols kept); missing
                   translations are only warnings
  --allow-missing  release build even if translations are missing or
                   unused (missing texts appear in Turkish)
  --skip-dmg       do not create the disk image
  -h, --help       show this help

Needs macOS 13 or later, Xcode 16+ or its Command Line Tools
(xcode-select --install) and Go 1.26+ (https://go.dev/dl/). The first build
downloads the SwiftTerm package from GitHub.
EOF
}

# ------------------------------------------------------------------ helpers

if [ -t 1 ]; then
	BOLD=$'\033[1m' RED=$'\033[31m' YELLOW=$'\033[33m' RESET=$'\033[0m'
else
	BOLD="" RED="" YELLOW="" RESET=""
fi

step() { printf '%s==> %s%s\n' "$BOLD" "$*" "$RESET"; }
warn() { printf '%swarning:%s %s\n' "$YELLOW" "$RESET" "$*" >&2; }
die() {
	printf '%serror:%s %s\n' "$RED" "$RESET" "$*" >&2
	exit 1
}

need() { # need <tool> <hint>
	command -v "$1" >/dev/null 2>&1 || die "'$1' not found. $2"
}

# ------------------------------------------------------------------ options

UNIVERSAL=0
DEBUG=0
SKIP_DMG=0
ALLOW_MISSING=0
while [ $# -gt 0 ]; do
	case "$1" in
	--universal) UNIVERSAL=1 ;;
	--debug) DEBUG=1 ;;
	--skip-dmg) SKIP_DMG=1 ;;
	--allow-missing) ALLOW_MISSING=1 ;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage >&2
		die "unknown option: $1"
		;;
	esac
	shift
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD="$ROOT/build"
APP="$BUILD/$APP_NAME.app"
cd "$ROOT"

# ------------------------------------------------------------- 1. tools

step "Checking tools"
[ "$(uname -s)" = "Darwin" ] || die "build.sh runs on macOS only (this is $(uname -s)). The Go tests run anywhere: go test ./..."

XCODE_HINT="Install Xcode 16 or later, or the Command Line Tools: xcode-select --install"
need go "Install Go 1.26 or later from https://go.dev/dl/ (or: brew install go)."
need xcrun "$XCODE_HINT"
need swift "$XCODE_HINT"
need lipo "$XCODE_HINT"
need codesign "$XCODE_HINT"
need plutil "$XCODE_HINT"
need ditto "ditto is part of macOS; check your PATH."
[ "$SKIP_DMG" = 1 ] || need hdiutil "hdiutil is part of macOS; check your PATH."
xcrun --find clang >/dev/null 2>&1 || die "no C compiler (clang) found. $XCODE_HINT"

GO_VERSION="$(go env GOVERSION 2>/dev/null || true)" # e.g. go1.26.0, go1.27rc1
GO_MAJOR="$(printf '%s' "$GO_VERSION" | sed -nE 's/^go([0-9]+)\.([0-9]+).*/\1/p')"
GO_MINOR="$(printf '%s' "$GO_VERSION" | sed -nE 's/^go([0-9]+)\.([0-9]+).*/\2/p')"
if [ -z "$GO_MAJOR" ] || [ -z "$GO_MINOR" ]; then
	die "cannot read the Go version ('$GO_VERSION'); Go 1.$MIN_GO_MINOR or later is needed."
fi
if [ "$GO_MAJOR" -lt 1 ] || { [ "$GO_MAJOR" -eq 1 ] && [ "$GO_MINOR" -lt "$MIN_GO_MINOR" ]; }; then
	die "Go 1.$MIN_GO_MINOR or later is needed, found $GO_VERSION. Update from https://go.dev/dl/"
fi
SWIFT_VERSION="$(swift --version 2>/dev/null | head -n 1)"
SWIFT_MAJOR="$(printf '%s' "$SWIFT_VERSION" | sed -nE 's/.*Swift version ([0-9]+)\..*/\1/p')"
if [ -z "$SWIFT_MAJOR" ] || [ "$SWIFT_MAJOR" -lt 6 ]; then
	die "Swift 6 or later is needed (SwiftTerm), found '$SWIFT_VERSION'. $XCODE_HINT"
fi
echo "    $GO_VERSION, $SWIFT_VERSION"

# ----------------------------------------------------------- 2. version

APPINFO="core/appinfo/appinfo.go"
[ -f "$APPINFO" ] || die "$APPINFO not found"
VERSION="$(grep -E '^[[:space:]]*Version[[:space:]]*=[[:space:]]*"' "$APPINFO" | head -n 1 | sed -E 's/^[^"]*"([^"]*)".*$/\1/')"
[ -n "$VERSION" ] || die "no 'Version = \"…\"' line in $APPINFO"
if ! printf '%s' "$VERSION" | grep -Eq '^[0-9]+(\.[0-9]+){0,2}$'; then
	warn "version '$VERSION' is not of the form 1.2.3 that macOS expects in CFBundleShortVersionString"
fi
BUILD_NUMBER=1
if command -v git >/dev/null 2>&1 && git -C "$ROOT" rev-parse --git-dir >/dev/null 2>&1; then
	BUILD_NUMBER="$(git -C "$ROOT" rev-list --count HEAD 2>/dev/null || echo 1)"
fi

# Architectures: Swift/clang names; Go names follow from them.
if [ "$UNIVERSAL" = 1 ]; then
	ARCHS="arm64 x86_64"
else
	ARCHS="$(uname -m)"
	case "$ARCHS" in
	arm64 | x86_64) ;;
	*) die "unsupported architecture: $ARCHS" ;;
	esac
fi
goarch() { if [ "$1" = x86_64 ]; then echo amd64; else echo "$1"; fi; }

if [ "$DEBUG" = 1 ]; then
	CONFIG=debug
else
	CONFIG=release
fi
echo "    $APP_NAME $VERSION (build $BUILD_NUMBER), $CONFIG, $ARCHS"

export MACOSX_DEPLOYMENT_TARGET="$MIN_MACOS"

# ------------------------------------------------------------ 3. Go core

step "Building the Go core (libmsccore.a)"
[ -d core/cbridge ] || die "core/cbridge not found"
rm -rf "$BUILD/core"
mkdir -p "$BUILD/core"
if [ "$DEBUG" = 1 ]; then
	GO_LDFLAGS=""
else
	GO_LDFLAGS="-s -w"
fi
for arch in $ARCHS; do
	echo "    $arch"
	mkdir -p "$BUILD/core/$arch"
	CGO_ENABLED=1 GOOS=darwin GOARCH="$(goarch "$arch")" \
		CC="xcrun clang -arch $arch" \
		CGO_CFLAGS="-mmacosx-version-min=$MIN_MACOS" \
		CGO_LDFLAGS="-mmacosx-version-min=$MIN_MACOS" \
		go build -trimpath -buildmode=c-archive -ldflags "$GO_LDFLAGS" \
		-o "$BUILD/core/$arch/libmsccore.a" ./core/cbridge
done
if [ "$UNIVERSAL" = 1 ]; then
	lipo -create -output "$BUILD/core/libmsccore.a" "$BUILD/core/arm64/libmsccore.a" "$BUILD/core/x86_64/libmsccore.a"
else
	cp "$BUILD/core/$ARCHS/libmsccore.a" "$BUILD/core/libmsccore.a"
fi
echo "    $(lipo -archs "$BUILD/core/libmsccore.a")"

# ------------------------------------------------------- 4. localizations

step "Generating localizations"
rm -rf "$BUILD/lproj"
GENSTRINGS_FLAGS="-out build/lproj"
if [ "$DEBUG" = 1 ] || [ "$ALLOW_MISSING" = 1 ]; then
	GENSTRINGS_FLAGS="$GENSTRINGS_FLAGS -allow-missing"
fi
# shellcheck disable=SC2086 # word splitting of the flags is intended
if ! go run ./tools/genstrings $GENSTRINGS_FLAGS; then
	die "the translations in resources/i18n are incomplete or wrong (see above).
       Fix them, or build anyway with --allow-missing (missing texts appear in Turkish)."
fi

# ---------------------------------------------------------- 5. Swift app

step "Building the Swift app"
# One build per architecture, joined with lipo: "swift build" with two
# --arch options switches to the Xcode build system, which cannot run the
# build tool plugin of SwiftTerm.
mkdir -p "$BUILD/swift"
SWIFT_BINS=""
for arch in $ARCHS; do
	echo "    $arch"
	SWIFT_ARGS="-c $CONFIG --package-path app --arch $arch"
	# shellcheck disable=SC2086
	ARCH_BIN_DIR="$(swift build $SWIFT_ARGS --show-bin-path)"
	# SwiftPM does not notice that libmsccore.a changed; remove the binary
	# so that it is linked again with the new core.
	rm -f "$ARCH_BIN_DIR/$APP_NAME"
	# shellcheck disable=SC2086
	swift build $SWIFT_ARGS
	[ -x "$ARCH_BIN_DIR/$APP_NAME" ] || die "swift build did not produce $ARCH_BIN_DIR/$APP_NAME"
	SWIFT_BINS="$SWIFT_BINS $ARCH_BIN_DIR/$APP_NAME"
done
BIN_DIR="$BUILD/swift"
# shellcheck disable=SC2086 # one path per architecture
lipo -create -output "$BIN_DIR/$APP_NAME" $SWIFT_BINS

# --------------------------------------------------------- 6. app bundle

step "Assembling $APP_NAME.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$BIN_DIR/$APP_NAME" "$APP/Contents/MacOS/$APP_NAME"
sed -e "s|__VERSION__|$VERSION|g" -e "s|__BUILD__|$BUILD_NUMBER|g" resources/Info.plist >"$APP/Contents/Info.plist"
printf 'APPL????' >"$APP/Contents/PkgInfo"

if [ ! -f resources/AppIcon.icns ]; then
	warn "resources/AppIcon.icns is missing; drawing it with tools/mkicns"
	go run ./tools/mkicns
fi
cp resources/AppIcon.icns "$APP/Contents/Resources/AppIcon.icns"
if command -v iconutil >/dev/null 2>&1; then
	ICONSET_TMP="$(mktemp -d)"
	if ! iconutil -c iconset -o "$ICONSET_TMP/AppIcon.iconset" resources/AppIcon.icns >/dev/null 2>&1; then
		warn "iconutil cannot read resources/AppIcon.icns; regenerate it with: go run ./tools/mkicns"
	fi
	rm -rf "$ICONSET_TMP"
fi

for dir in "$BUILD"/lproj/*.lproj; do
	[ -d "$dir" ] || continue
	cp -R "$dir" "$APP/Contents/Resources/"
done

# The notices of Go, the Go modules and SwiftTerm, which their licenses ask
# to include with the app: as text, and as JSON for the Licenses window of
# the About box, which also shows the app's own license.
go run ./tools/notices -swift app/.build/checkouts -out "$APP/Contents/Resources/Acknowledgements.txt" \
	-json "$APP/Contents/Resources/Acknowledgements.json" ||
	die "cannot collect the third-party license notices"
cp LICENSE "$APP/Contents/Resources/LICENSE.txt"

# ------------------------------------------------------------ 7. checks

step "Checking the bundle"
plutil -lint "$APP/Contents/Info.plist" >/dev/null || die "Info.plist is not valid"
STRINGS_COUNT=0
for f in "$APP"/Contents/Resources/*.lproj/*.strings; do
	[ -f "$f" ] || continue
	plutil -lint "$f" >/dev/null || die "${f#"$BUILD/"} is not a valid .strings file"
	STRINGS_COUNT=$((STRINGS_COUNT + 1))
done
[ "$(plutil -extract CFBundleExecutable raw -o - "$APP/Contents/Info.plist")" = "$APP_NAME" ] ||
	die "CFBundleExecutable in Info.plist is not $APP_NAME"
grep -q '^SwiftTerm' "$APP/Contents/Resources/Acknowledgements.txt" || die "Acknowledgements.txt lacks SwiftTerm"
grep -q '"name": *"SwiftTerm"' "$APP/Contents/Resources/Acknowledgements.json" || die "Acknowledgements.json lacks SwiftTerm"
[ -s "$APP/Contents/Resources/LICENSE.txt" ] || die "LICENSE.txt is missing"
echo "    Info.plist and $STRINGS_COUNT .strings files OK; binary: $(lipo -archs "$APP/Contents/MacOS/$APP_NAME")"

# ------------------------------------------------------------- 8. signing

step "Signing (ad-hoc)"
xattr -cr "$APP" 2>/dev/null || true # Finder info and quarantine break signing
codesign --force --deep --sign - --timestamp=none "$APP"
codesign --verify --verbose "$APP"

# ---------------------------------------------------------- 9. disk image

DMG=""
if [ "$SKIP_DMG" = 0 ]; then
	step "Creating the disk image"
	DMG="$BUILD/$APP_NAME-$VERSION.dmg"
	STAGE="$BUILD/dmg"
	rm -rf "$STAGE" "$DMG"
	mkdir -p "$STAGE"
	ditto "$APP" "$STAGE/$APP_NAME.app"
	ln -s /Applications "$STAGE/Applications"
	hdiutil create -volname "$APP_NAME" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
	rm -rf "$STAGE"
fi

# ------------------------------------------------------------- 10. summary

echo
step "Done: $APP_NAME $VERSION (build $BUILD_NUMBER, $CONFIG, $(lipo -archs "$APP/Contents/MacOS/$APP_NAME"))"
echo "    App:        $APP"
if [ -n "$DMG" ]; then
	echo "    Disk image: $DMG ($(du -h "$DMG" | cut -f1 | tr -d ' '))"
fi
cat <<EOF

The app is not signed with an Apple Developer ID (ad-hoc signature only),
so on another Mac Gatekeeper blocks the first start of a downloaded copy.
To open it there:
  - try to open it once, then System Settings > Privacy & Security >
    "Open Anyway" (macOS 13 and later), or
  - on macOS 13 and 14 only: Control-click $APP_NAME.app > Open, or
  - remove the quarantine flag in Terminal:
      xattr -dr com.apple.quarantine /Applications/$APP_NAME.app
EOF
