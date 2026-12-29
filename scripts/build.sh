#!/usr/bin/env bash
# Generate the icon and Linux share files (completions and D-Bus service), then
# build the installers nsgo.yaml names. Arguments pass to nsgo build, so
# `./scripts/build.sh -target linux_x64` builds one target.
#
# NSGo now builds all configured Linux packages in one invocation and omits
# DBusActivatable/Implements from the AppImage desktop entry automatically,
# so no second build is needed. The D-Bus .service file in build/share
# remains part of linux.share in the AppImage (inert there).
set -euo pipefail
cd "$(dirname "$0")/.."
./scripts/completions.sh
go generate .
go tool nsgo build "$@"
