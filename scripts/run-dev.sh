#!/usr/bin/env bash
# Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>
#
# Development run: builds a debug app bundle (no disk image) and starts the
# app binary in this terminal, so that its log output is visible here.
# Arguments are passed to the app, e.g. to try another language:
#
#   bash scripts/run-dev.sh -AppleLanguages '(de)'

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_BIN="$ROOT/build/macSFTPClient.app/Contents/MacOS/macSFTPClient"

case "${1:-}" in
-h | --help)
	sed -n '4,8p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
	exit 0
	;;
esac

bash "$ROOT/scripts/build.sh" --debug --skip-dmg

echo
echo "==> Running $APP_BIN $*"
echo "    (quit the app or press Ctrl-C to stop)"
exec "$APP_BIN" "$@"
