#!/usr/bin/env bash
# Generate the icon and shell completions, then build the installers nsgo.yaml
# names. Arguments pass to nsgo build, so `./scripts/build.sh -target linux_x64`
# builds one target.
set -euo pipefail
cd "$(dirname "$0")/.."
./scripts/icon.sh
./scripts/completions.sh
exec go tool nsgo build "$@"
