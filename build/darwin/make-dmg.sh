#!/usr/bin/env bash
# Builds the disk image the website offers for macOS: the app next to a link
# to Programme on the papierleicht background. Updates keep using the ZIP:
# the in-app updater cannot open a disk image.
#
# Usage: build/darwin/make-dmg.sh bin/papierleicht.app out.dmg
#
# dmgbuild writes the Finder layout without scripting the Finder, so this
# also works on CI runners. It is installed with pinned versions and hashes.
set -euo pipefail

app=${1:?usage: make-dmg.sh path/to/App.app out.dmg}
out=${2:?usage: make-dmg.sh path/to/App.app out.dmg}
[ -d "$app/Contents" ] || { echo "$app is not an app bundle" >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# One TIFF with both resolutions, so the background is sharp on Retina.
tiffutil -cathidpicheck "$here/dmg-background.png" "$here/dmg-background@2x.png" -out "$tmp/background.tiff"
python3 -m venv "$tmp/venv"
"$tmp/venv/bin/pip" install --quiet --disable-pip-version-check --no-deps --require-hashes -r "$here/dmg-requirements.txt"

rm -f "$out"
"$tmp/venv/bin/dmgbuild" -s "$here/dmg-settings.py" -D app="$app" -D background="$tmp/background.tiff" papierleicht "$out"
hdiutil verify "$out"
