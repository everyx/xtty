#!/usr/bin/env bash
# Generate xTTY's Linux share files into OUTPUT_DIR (default build/share):
# shell completions and the D-Bus activation service. Completions use an
# existing binary through XTTY_BIN or `CGO_ENABLED=0 go run .`.
set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
repo_root=$(cd -- "$script_dir/.." && pwd -P)
caller_pwd=$(pwd -P)

out=${1-"$repo_root/build/share"}
if [ -z "$out" ]; then
  echo "completions: refusing empty output directory" >&2
  exit 1
fi
case "$out" in
  /*) ;;
  *) out="$caller_pwd/$out" ;;
esac
out=$(realpath -m -- "$out")
out=${out%/}
if [ -z "$out" ] || [ "$out" = "/" ] || [ "$out" = "$repo_root" ] || [ "$out" = "$repo_root/build" ]; then
  echo "completions: refusing unsafe output directory: ${out:-<empty>}" >&2
  exit 1
fi

bin=""
if [ -n "${XTTY_BIN:-}" ]; then
  case "$XTTY_BIN" in
    /*) bin="$XTTY_BIN" ;;
    *) bin="$caller_pwd/$XTTY_BIN" ;;
  esac
  bin=$(realpath -m -- "$bin")
  if [ ! -x "$bin" ] || [ -d "$bin" ]; then
    echo "completions: XTTY_BIN is not executable: $bin" >&2
    exit 1
  fi
  run=("$bin")
else
  run=(env CGO_ENABLED=0 go run .)
fi

expected=$(printf '%s\n' \
  bash-completion \
  bash-completion/completions \
  bash-completion/completions/xtty.bash \
  dbus-1 \
  dbus-1/services \
  dbus-1/services/io.github.everyx.xtty.service \
  fish \
  fish/vendor_completions.d \
  fish/vendor_completions.d/xtty.fish \
  zsh \
  zsh/site-functions \
  zsh/site-functions/_xtty | LC_ALL=C sort)

# Older build trees held only the completions; allow replacing that exact
# layout when the share tree gains the D-Bus service.
legacy=$(printf '%s\n' \
  bash-completion \
  bash-completion/completions \
  bash-completion/completions/xtty.bash \
  fish \
  fish/vendor_completions.d \
  fish/vendor_completions.d/xtty.fish \
  zsh \
  zsh/site-functions \
  zsh/site-functions/_xtty | LC_ALL=C sort)

if [ -e "$out" ]; then
  if [ ! -d "$out" ]; then
    echo "completions: output path is not a directory: $out" >&2
    exit 1
  fi
  actual=$(cd -- "$out" && find . -mindepth 1 -printf '%P\n' | LC_ALL=C sort)
  if [ -n "$actual" ] && [ "$actual" != "$expected" ] && [ "$actual" != "$legacy" ]; then
    echo "completions: refusing to replace unexpected contents in $out" >&2
    exit 1
  fi
fi

mkdir -p -- "$(dirname -- "$out")"
tmp=$(mktemp -d "${out}.tmp.XXXXXX")
old=""
swapped=0
created=0
cleanup() {
  status=$?
  if [ -n "$tmp" ] && [ -e "$tmp" ]; then rm -rf -- "$tmp"; fi
  if [ "$swapped" = 1 ] && [ -n "$old" ] && [ -e "$old" ]; then
    rm -rf -- "$out"
    mv -- "$old" "$out" || true
  elif [ "$created" = 1 ] && [ -e "$out" ]; then
    rm -rf -- "$out"
  fi
  exit "$status"
}
trap cleanup EXIT

chmod 755 "$tmp"
install -d -m 755 -- "$tmp/bash-completion" "$tmp/bash-completion/completions" \
  "$tmp/zsh" "$tmp/zsh/site-functions" \
  "$tmp/fish" "$tmp/fish/vendor_completions.d" \
  "$tmp/dbus-1" "$tmp/dbus-1/services"

cd -- "$repo_root"
"${run[@]}" completion bash > "$tmp/bash-completion/completions/xtty.bash"
"${run[@]}" completion zsh > "$tmp/zsh/site-functions/_xtty"
"${run[@]}" completion fish > "$tmp/fish/vendor_completions.d/xtty.fish"
install -m 644 -- "$repo_root/packaging/share/dbus-1/services/io.github.everyx.xtty.service" \
  "$tmp/dbus-1/services/io.github.everyx.xtty.service"
for f in \
  "$tmp/bash-completion/completions/xtty.bash" \
  "$tmp/zsh/site-functions/_xtty" \
  "$tmp/fish/vendor_completions.d/xtty.fish" \
  "$tmp/dbus-1/services/io.github.everyx.xtty.service"; do
  if [ ! -s "$f" ]; then
    echo "completions: generated empty file: $f" >&2
    exit 1
  fi
  chmod 644 "$f"
done

if [ -e "$out" ]; then
  old_candidate="${out}.old.$$"
  if [ -e "$old_candidate" ]; then
    echo "completions: stale backup directory exists: $old_candidate" >&2
    exit 1
  fi
  old="$old_candidate"
  mv -- "$out" "$old"
  swapped=1
fi
mv -- "$tmp" "$out"
tmp=""
created=1
actual=$(cd -- "$out" && find . -mindepth 1 -printf '%P\n' | LC_ALL=C sort)
if [ "$actual" != "$expected" ]; then
  echo "completions: generated tree does not match expected files in $out" >&2
  exit 1
fi
if [ -n "$old" ]; then
  rm -rf -- "$old"
  old=""
fi
trap - EXIT
