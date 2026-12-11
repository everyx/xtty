#!/usr/bin/env bash
# Check everything xtty ships, the way CI does: formatting, vet, the Go tests
# (with the race detector), NSGo's per-target check, then the release build
# and its Linux packages.
set -euo pipefail
cd "$(dirname "$0")/.."

targets="${TARGETS:-linux_x64,linux_arm64}"
skip_build="${SKIP_BUILD:-0}"

echo "== icon =="
./scripts/icon.sh

echo "== gofmt =="
unformatted="$(gofmt -l main.go internal)"
if [ -n "$unformatted" ]; then
  echo "not gofmt'd:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "== go vet =="
go vet . ./internal/...

echo "== go test -race =="
go test -race . ./internal/...

echo "== nsgo check ($targets) =="
go tool nsgo check -target "$targets"

if [ "$skip_build" = "1" ]; then
  echo "== build skipped (SKIP_BUILD=1) =="
  exit 0
fi

echo "== nsgo build =="
rm -rf dist
./scripts/build.sh -target "$targets"

echo "== installers =="
shopt -s nullglob
for target in ${targets//,/ }; do
  case "$target" in
    linux_x64) arch=x64 ;;
    linux_arm64) arch=arm64 ;;
    *) echo "no installer names known for $target" >&2; exit 1 ;;
  esac
  for ext in '.deb' '.pkg.tar.gz' '.AppImage'; do
    matches=(dist/releases/*-"$arch""$ext")
    if [ "${#matches[@]}" -ne 1 ]; then
      echo "want exactly one *-$arch$ext in dist/releases, found ${#matches[@]}" >&2
      exit 1
    fi
    echo "${matches[0]}"
  done
done
