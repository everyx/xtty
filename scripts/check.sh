#!/usr/bin/env bash
# Check everything xtty ships, the way CI does: formatting, vet, the Go tests
# (with the race detector), shell completions, NSGo's per-target check, then
# the release build and its Linux packages.
set -euo pipefail
cd "$(dirname "$0")/.."
repo_root=$(pwd -P)

targets="${TARGETS:-linux_x64,linux_arm64}"
skip_build="${SKIP_BUILD:-0}"
completion_tmp=$(mktemp -d)
trap 'rm -rf "$completion_tmp"' EXIT

completion_paths=(
  "usr/share/bash-completion/completions/xtty.bash"
  "usr/share/zsh/site-functions/_xtty"
  "usr/share/fish/vendor_completions.d/xtty.fish"
)
package_paths=(
  "${completion_paths[@]}"
  "usr/share/dbus-1/services/io.github.everyx.xtty.service"
)
expected_tree=$(printf '%s\n' \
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

assert_completions_tree() {
  local dir=$1 path mode actual
  if [ ! -d "$dir" ]; then
    echo "completions tree missing: $dir" >&2
    exit 1
  fi
  mode=$(stat -c '%a' "$dir")
  if [ "$mode" != 755 ]; then
    echo "completion root $dir has mode $mode, want 755" >&2
    exit 1
  fi
  actual=$(cd -- "$dir" && find . -mindepth 1 -printf '%P\n' | LC_ALL=C sort)
  if [ "$actual" != "$expected_tree" ]; then
    echo "unexpected completion tree in $dir:" >&2
    echo "$actual" >&2
    exit 1
  fi
  while IFS= read -r path; do
    [ -n "$path" ] || continue
    mode=$(stat -c '%a' "$dir/$path")
    if [ -d "$dir/$path" ]; then
      if [ "$mode" != 755 ]; then
        echo "completion directory $dir/$path has mode $mode, want 755" >&2
        exit 1
      fi
    elif [ "$mode" != 644 ] || [ ! -s "$dir/$path" ]; then
      echo "completion file $dir/$path has mode $mode or is empty, want 644 non-empty" >&2
      exit 1
    fi
  done <<<"$expected_tree"
}

assert_members() {
  local label=$1 members=$2
  shift 2
  local path
  for path in "$@"; do
    if ! grep -Fxq -- "$path" <<<"$members"; then
      echo "$label is missing $path" >&2
      exit 1
    fi
  done
}

echo "== icon =="
go generate .

echo "== shell syntax =="
for f in scripts/*.sh packaging/arch/PKGBUILD; do
  bash -n "$f"
done

echo "== gofmt =="
unformatted="$(gofmt -l main.go cmd internal locales)"
if [ -n "$unformatted" ]; then
  echo "not gofmt'd:" >&2
  echo "$unformatted" >&2
  exit 1
fi

echo "== go vet =="
go vet ./...

echo "== go test -race =="
go test -race ./...

echo "== completions (headless) =="
for shell in bash zsh fish; do
  env -u DISPLAY -u WAYLAND_DISPLAY CGO_ENABLED=0 go run . completion "$shell" > "$completion_tmp/$shell"
  if [ ! -s "$completion_tmp/$shell" ]; then
    echo "xtty completion $shell produced no output" >&2
    exit 1
  fi
done
env -u DISPLAY -u WAYLAND_DISPLAY CGO_ENABLED=0 go run . __complete "" > "$completion_tmp/complete" 2>/dev/null
if ! grep -q '^completion' "$completion_tmp/complete"; then
  echo "xtty __complete did not return the completion subcommand" >&2
  exit 1
fi

echo "== list themes (headless) =="
env -u DISPLAY -u WAYLAND_DISPLAY CGO_ENABLED=0 XDG_CONFIG_HOME="$completion_tmp/xdg" go run . --list-themes > "$completion_tmp/themes"
if ! grep -qx 'Dracula' "$completion_tmp/themes"; then
  echo "xtty --list-themes did not include Dracula" >&2
  exit 1
fi

echo "== completions script =="
./scripts/completions.sh "$completion_tmp/share"
./scripts/completions.sh "$completion_tmp/share"
assert_completions_tree "$completion_tmp/share"
mkdir -p "$completion_tmp/stale/zsh/site-functions"
touch "$completion_tmp/stale/zsh/site-functions/old"
if ./scripts/completions.sh "$completion_tmp/stale" >/dev/null 2>&1; then
  echo "completions.sh replaced unexpected existing contents" >&2
  exit 1
fi

echo "== nsgo check ($targets) =="
go tool nsgo check -target "$targets"

if [ "$skip_build" = "1" ]; then
  echo "== build skipped (SKIP_BUILD=1) =="
  exit 0
fi

echo "== nsgo build =="
rm -rf dist
./scripts/build.sh -target "$targets"
assert_completions_tree build/share

built_arch=x64
case "$(uname -m)" in
  aarch64 | arm64) built_arch=arm64 ;;
esac
built_bin=$(ls dist/xtty-*-linux_"$built_arch"/xtty 2>/dev/null | head -n 1 || true)
if [ -z "$built_bin" ] || [ ! -x "$built_bin" ]; then
  echo "built binary for linux_$built_arch not found under dist" >&2
  exit 1
fi
service_file="$repo_root/build/share/dbus-1/services/io.github.everyx.xtty.service"
if ! grep -qx 'Name=io.github.everyx.xtty' "$service_file" ||
   ! grep -qx 'Exec=/usr/bin/xtty --dbus-activated' "$service_file"; then
  echo "D-Bus activation service file has unexpected contents: $service_file" >&2
  exit 1
fi
built_desktop=$(ls dist/xtty-*-linux_"$built_arch"/io.github.everyx.xtty.desktop 2>/dev/null | head -n 1 || true)
if [ -z "$built_desktop" ]; then
  echo "built desktop entry not found under dist" >&2
  exit 1
fi
for line in \
  'DBusActivatable=true' \
  'Implements=org.freedesktop.Terminal1' \
  'X-TerminalArgExec=-e' \
  'X-TerminalArgDir=--working-directory=' \
  'X-TerminalArgHold=--hold'; do
  if ! grep -qxF -- "$line" "$built_desktop"; then
    echo "$built_desktop is missing $line" >&2
    exit 1
  fi
done
for shell in bash zsh fish; do
  env -u DISPLAY -u WAYLAND_DISPLAY "$built_bin" completion "$shell" > "$completion_tmp/built-$shell"
  if [ ! -s "$completion_tmp/built-$shell" ]; then
    echo "built binary produced no $shell completion output" >&2
    exit 1
  fi
done
env -u DISPLAY -u WAYLAND_DISPLAY "$built_bin" __complete "" > "$completion_tmp/built-complete" 2>/dev/null
if ! grep -q '^completion' "$completion_tmp/built-complete"; then
  echo "built binary __complete did not return the completion subcommand" >&2
  exit 1
fi

if command -v fish >/dev/null 2>&1; then
  echo "== fish completion runtime =="
  fish_bin_dir=$(cd -- "$(dirname -- "$built_bin")" && pwd -P)
  fish_script="$repo_root/build/share/fish/vendor_completions.d/xtty.fish"
  mkdir -p "$completion_tmp/fish-runtime/dir with space"
  touch "$completion_tmp/fish-runtime/file.txt"
  fish_out=$(cd "$completion_tmp/fish-runtime" && env -u DISPLAY -u WAYLAND_DISPLAY PATH="$fish_bin_dir:$PATH" XTTY_FISH_SCRIPT="$fish_script" fish --no-config -c 'source "$XTTY_FISH_SCRIPT"; complete -C "xtty "')
  if ! grep -q '^completion' <<<"$fish_out"; then
    echo "fish completion did not list the completion subcommand: $fish_out" >&2
    exit 1
  fi
  fish_dirs=$(cd "$completion_tmp/fish-runtime" && env -u DISPLAY -u WAYLAND_DISPLAY PATH="$fish_bin_dir:$PATH" XTTY_FISH_SCRIPT="$fish_script" fish --no-config -c 'source "$XTTY_FISH_SCRIPT"; complete -C "xtty --working-directory "')
  if ! grep -Fxq 'dir with space/' <<<"$fish_dirs" || grep -q 'file.txt' <<<"$fish_dirs"; then
    echo "fish directory completion = $fish_dirs" >&2
    exit 1
  fi
fi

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

  deb=$(ls dist/releases/*-"$arch".deb)
  deb_members=$(ar p "$deb" data.tar.gz | tar tzf - | sed 's#^\./##')
  assert_members "$deb" "$deb_members" "${package_paths[@]}"

  arch_pkg=$(ls dist/releases/*-"$arch".pkg.tar.gz)
  arch_members=$(tar tzf "$arch_pkg" | sed 's#^\./##')
  assert_members "$arch_pkg" "$arch_members" "${package_paths[@]}"

  appimage=$(ls dist/releases/*-"$arch".AppImage)
  appimage_extract="$completion_tmp/appimage-${target}"
  if [ "$arch" = "$built_arch" ]; then
    mkdir -p "$appimage_extract"
    (cd "$appimage_extract" && "$repo_root/$appimage" --appimage-extract >/dev/null)
    appimage_root="$appimage_extract/squashfs-root"
    appimage_members=$(cd "$appimage_root" && find . -mindepth 1 -printf '%P\n' | LC_ALL=C sort)
    if [ -z "$appimage_members" ]; then
      echo "$appimage: extraction returned no members" >&2
      exit 1
    fi
    assert_members "$appimage" "$appimage_members" "${completion_paths[@]}"
    if [ -e "$appimage_root/usr/share/dbus-1/services/io.github.everyx.xtty.service" ]; then
      echo "$appimage: AppImage must not carry the host D-Bus activation service" >&2
      exit 1
    fi
    appimage_desktop="$appimage_root/io.github.everyx.xtty.desktop"
    if [ ! -f "$appimage_desktop" ]; then
      echo "$appimage: missing desktop entry" >&2
      exit 1
    fi
    if grep -qE '^(DBusActivatable|Implements)=' "$appimage_desktop"; then
      echo "$appimage: AppImage desktop entry must not advertise D-Bus activation/Terminal Intent" >&2
      exit 1
    fi
    for line in \
      'X-TerminalArgExec=-e' \
      'X-TerminalArgDir=--working-directory=' \
      'X-TerminalArgHold=--hold'; do
      if ! grep -qxF -- "$line" "$appimage_desktop"; then
        echo "$appimage: desktop entry is missing $line" >&2
        exit 1
      fi
    done
  elif command -v unsquashfs >/dev/null 2>&1; then
    # A foreign architecture's AppImage runtime cannot execute on this host.
    offset=""
    while IFS= read -r off; do
      [ -n "$off" ] || continue
      major=$(od -An -tu2 -j $((off + 28)) -N2 "$appimage" 2>/dev/null | tr -d '[:space:]')
      minor=$(od -An -tu2 -j $((off + 30)) -N2 "$appimage" 2>/dev/null | tr -d '[:space:]')
      block_log=$(od -An -tu2 -j $((off + 22)) -N2 "$appimage" 2>/dev/null | tr -d '[:space:]')
      block_size=$(od -An -tu4 -j $((off + 12)) -N4 "$appimage" 2>/dev/null | tr -d '[:space:]')
      compression=$(od -An -tu2 -j $((off + 20)) -N2 "$appimage" 2>/dev/null | tr -d '[:space:]')
      if [ "$major" = 4 ] && [ "$minor" = 0 ] &&
        [ "${block_log:-0}" -ge 12 ] && [ "${block_log:-0}" -le 20 ] &&
        [ "${block_size:-0}" -eq $((1 << ${block_log:-0})) ] &&
        [ "${compression:-0}" -ge 1 ] && [ "${compression:-0}" -le 6 ]; then
        offset=$off
        break
      fi
    done < <(grep -Fabo hsqs "$appimage" | cut -d: -f1 || true)
    if [ -z "$offset" ]; then
      echo "$appimage: no valid SquashFS 4 superblock found" >&2
      exit 1
    fi
    appimage_members=$(unsquashfs -ll -o "$offset" "$appimage" | awk '{print $NF}' | sed 's#^squashfs-root/##')
    if [ -z "$appimage_members" ]; then
      echo "$appimage: unsquashfs returned no members" >&2
      exit 1
    fi
    assert_members "$appimage" "$appimage_members" "${completion_paths[@]}"
    if printf '%s\n' "$appimage_members" | grep -qx 'usr/share/dbus-1/services/io.github.everyx.xtty.service'; then
      echo "$appimage: AppImage must not carry the host D-Bus activation service" >&2
      exit 1
    fi
  else
    echo "warning: unsquashfs missing; skipping non-native AppImage check" >&2
  fi
done

if command -v makepkg >/dev/null 2>&1; then
  echo "== makepkg smoke =="
  pkg_smoke="$completion_tmp/makepkg"
  mkdir -p "$pkg_smoke/src/xtty" "$pkg_smoke/build"
  tar -C "$repo_root" --exclude=.git --exclude=dist --exclude=build -cf - . |
    tar -C "$pkg_smoke/src/xtty" -xf -
  tar -C "$pkg_smoke/src" -czf "$pkg_smoke/build/xtty-local.tar.gz" xtty
  sed \
    -e 's|^source=.*|source=("xtty-local.tar.gz")|' \
    -e "s|^sha256sums=.*|sha256sums=('SKIP')|" \
    packaging/arch/PKGBUILD > "$pkg_smoke/build/PKGBUILD"
  sed -i '/^pkgver() {/,/^}/d' "$pkg_smoke/build/PKGBUILD"
  (cd "$pkg_smoke/build" && GOMODCACHE="$(go env GOMODCACHE)" makepkg --nodeps --noconfirm --skipinteg >/dev/null)
  pkg_archive=$(ls "$pkg_smoke/build"/xtty-git-*.pkg.tar.* | head -n 1)
  if [ -z "$pkg_archive" ]; then
    echo "makepkg produced no package" >&2
    exit 1
  fi
  pkg_listing=$(bsdtar -tvf "$pkg_archive" 2>/dev/null || tar -tvf "$pkg_archive")
  pkg_members=$(printf '%s\n' "$pkg_listing" | awk '{print $NF}' | sed -e 's#^\./##' -e 's#/$##')
  assert_members "$pkg_archive" "$pkg_members" "${package_paths[@]}"
  expected_pkg_tree=$(printf '%s\n' "$expected_tree" | sed 's#^#usr/share/#' | LC_ALL=C sort)
  actual_pkg_tree=$(printf '%s\n' "$pkg_members" | grep -E '^usr/share/(bash-completion|zsh|fish|dbus-1)(/|$)' | LC_ALL=C sort || true)
  if [ "$actual_pkg_tree" != "$expected_pkg_tree" ]; then
    echo "$pkg_archive: unexpected completion tree under usr/share:" >&2
    echo "$actual_pkg_tree" >&2
    exit 1
  fi
  for path in "${package_paths[@]}"; do
    mode=$(printf '%s\n' "$pkg_listing" | awk -v p="$path" '$NF==p || $NF=="./"p {print $1}')
    if [[ "$mode" != -rw-r--r--* ]]; then
      echo "$pkg_archive: $path mode $mode, want 644" >&2
      exit 1
    fi
  done
  for path in usr/share usr/share/bash-completion usr/share/bash-completion/completions \
    usr/share/zsh usr/share/zsh/site-functions \
    usr/share/fish usr/share/fish/vendor_completions.d \
    usr/share/dbus-1 usr/share/dbus-1/services; do
    mode=$(printf '%s\n' "$pkg_listing" | awk -v p="$path" '$NF==p || $NF=="./"p || $NF==p"/" || $NF=="./"p"/" {print $1}')
    if [[ "$mode" != drwxr-xr-x* ]]; then
      echo "$pkg_archive: $path mode $mode, want 755 directory" >&2
      exit 1
    fi
  done
fi
