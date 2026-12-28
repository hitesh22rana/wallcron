#!/usr/bin/env bash
# Standalone-binary timezone availability smoke test. Run on Windows,
# where hiding GOROOT and ZONEINFO leaves no system zoneinfo tree: a
# consumer without time/tzdata must get ErrTimezoneUnavailable for a
# catalog zone (UTC still works), and one importing time/tzdata must
# load it. On Linux the system tree would mask the first case.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
exe=""
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) exe=".exe" ;; esac
go build -o "$tmp/no-tzdata$exe" ./testdata/smoke/no-tzdata
go build -o "$tmp/with-tzdata$exe" ./testdata/smoke/with-tzdata
ZONEINFO="$tmp/no-zoneinfo" GOROOT="$tmp/no-goroot" "$tmp/no-tzdata$exe"
ZONEINFO="$tmp/no-zoneinfo" GOROOT="$tmp/no-goroot" "$tmp/with-tzdata$exe"
