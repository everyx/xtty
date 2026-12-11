#!/usr/bin/env bash
# Generate the icon, then run NSGo's dev loop. Arguments pass to nsgo dev.
set -euo pipefail
cd "$(dirname "$0")/.."
./scripts/icon.sh
exec go tool nsgo dev "$@"
