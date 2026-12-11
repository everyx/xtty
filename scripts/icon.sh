#!/usr/bin/env bash
# Regenerate the PNG NSGo packages from the editable SVG. The PNG is a build
# artifact: it lives under build/, which git ignores.
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v rsvg-convert >/dev/null; then
  echo "rsvg-convert is missing: install librsvg2-bin (Debian/Ubuntu) or librsvg" >&2
  exit 1
fi
mkdir -p build
rsvg-convert -w 1024 -h 1024 assets/Icon.svg -o build/Icon.png
