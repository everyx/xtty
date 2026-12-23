#!/usr/bin/env bash
# Generate the icon and Linux share files (completions and D-Bus service), then
# build the installers nsgo.yaml names. Arguments pass to nsgo build, so
# `./scripts/build.sh -target linux_x64` builds one target.
set -euo pipefail
cd "$(dirname "$0")/.."
repo_root=$(pwd -P)
./scripts/completions.sh
go generate .
go tool nsgo build "$@"

# An AppImage cannot register a host D-Bus activation service, so its
# integrated desktop entry must keep launching through Exec instead of failing
# to activate io.github.everyx.xtty. Build it from a copy without the
# DBusActivatable/Implements keys (the deb and Arch packages carry them).
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/src"
tar -C "$repo_root" --exclude=.git --exclude=dist --exclude=build --exclude=.nsgo -cf - . |
  tar -C "$tmp/src" -xf -
cp -a "$repo_root/build" "$tmp/src/build"
rm -f "$tmp/src/build/share/dbus-1/services/io.github.everyx.xtty.service"
awk '
  /^linux:/ { print; print "  packages: [appimage]"; in_linux = 1; next }
  in_linux && /^  packages:/ { next }
  /^    (DBusActivatable|Implements):/ { next }
  { print }
' "$tmp/src/nsgo.yaml" > "$tmp/src/nsgo.yaml.new"
mv "$tmp/src/nsgo.yaml.new" "$tmp/src/nsgo.yaml"
(cd "$tmp/src" && go tool nsgo build "$@" -output "$tmp/out")
mkdir -p "$repo_root/dist/releases"
shopt -s nullglob
for f in "$tmp"/out/releases/*.AppImage "$tmp"/out/releases/*.AppImage.zsync \
  "$tmp"/out/releases/*.AppImage.sha256 "$tmp"/out/releases/*.AppImage.zsync.sha256; do
  cp -a "$f" "$repo_root/dist/releases/"
done
