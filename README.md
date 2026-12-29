# xTTY

A terminal emulator for Linux, built with [NSGo](https://nsgo.dev) for its UI over [Ghostty](https://ghostty.org)'s terminal core, `libghostty-vt`.

English | [简体中文](README.zh-CN.md)

> **Status: early work in progress.** This is a personal terminal project: features and settings are still in flux.

![xTTY screenshot](assets/screenshot.jpg)

## Background and goals

Every terminal I tried was missing one of the pieces I need:

- **Ghostty** gets the terminal right, but its settings are files only (no settings UI), and split-pane focus feedback is limited to dimming.
- **foot** is fast and minimal, but its default look is bare and it gives no guidance: no config file is even written until you find the template yourself.
- **VTE-based terminals** (GNOME Terminal, GNOME Console, …) look polished, but lag on modern keyboard protocols: Shift+Enter to insert a line break is not supported at all.

So this project aims at a terminal that is pleasant by default: a good-looking default theme, native tabs and splits with clear focus, the full set of modern terminal protocols that shells and coding agents rely on (Kitty keyboard protocol, synchronized output, OSC 133 command marks, OSC 7/8/52), a commented TOML config file written on first run that hot-reloads as you edit it, and font fallback through the system's fontconfig without manual configuration.

Non-goals: cloud accounts, a plugin ecosystem, an AI sidebar, or anything that turns the terminal into a do-everything IDE. The terminal itself is the product.

## Features

What works today:

- **Real terminals** running your shell, powered by Ghostty's VT engine: colors, styles, wide characters, scrollback, alternate screen, bracketed paste, Kitty keyboard protocol, Kitty graphics.
- **Tabs and splits**: a window holds tabs, each tab its own split tree, with one global tab bar fixed on the left that lists every tab and a `+` that opens one at once. When tabs exceed the bar's height, the list scrolls with fading top and bottom edges and auto-scrolls while dragging near either edge. Middle-click a tab to close it (asking first while a program runs). Tabs reorder by dragging, and can be dragged to another window or dropped outside to open in a new one (a lone tab leaves and closes its window, as in Firefox). The bar collapses to a rail (hover the top edge for a compact title bar) and resizes by dragging its edge — double-click resets the width. A single pane fills the content area edge to edge; a split gives each pane a card with one shared 6pt spacing. Right-click a terminal for the four split directions (left, up, down, right) in the first row of its menu, then Copy, Paste, Select all and Clear. Splits resize by dragging; a pane that exits hands the keyboard back to the pane it was split from.
- **Motion throughout**: sidebar sliding with trailing contents, pane focus dimming and split fade-ins, tab list changes, the search bar and the size pill all animate on one scale (120–220ms), and everything is instant under reduced motion.
- **Search** the screen and scrollback from the tab bar's search button or `Ctrl+Shift+F`, with a live match count.
- **Your language**: the interface follows the system locale, English or Simplified Chinese.
- **Focus by dimming**: in a split, the unfocused panes dim to 70% instead of getting a border; a lone pane is never dimmed.
- **Configuration file**: hand-edit `~/.config/io.github.everyx.xtty/config.toml` (on Linux; see Configuration below for $XDG_CONFIG_HOME and other platforms) — it is written with comments on first run and hot-reloads as you save. There is no settings UI yet; the config surface is still moving.
- **Multiple windows**, each with its own tabs and splits. `F11` toggles native fullscreen for the focused window; the sidebar hides in fullscreen and returns to its previous expanded or collapsed state when leaving it.
- **Notifications**: programs can raise desktop notifications with OSC 9 and OSC 777.
- **Desktop launch integration**: the `.deb` and Arch packages advertise `X-TerminalArgExec`, `X-TerminalArgDir` and `X-TerminalArgHold` for `xdg-terminal-exec`, and `Implements=org.freedesktop.Terminal1` with `DBusActivatable=true` plus the D-Bus activation service for Terminal Intent (`org.freedesktop.Terminal1.LaunchCommand`). The AppImage keeps its Exec desktop launch and the `X-TerminalArg*` keys, since an AppImage cannot install a host D-Bus activation service.
- **Window material**: Mica behind the terminal, sidebar and title bar on composited Linux, with an opaque fallback where the compositor cannot blur. It is always on; there is no setting.
- **Clipboard**: programs may write the clipboard (OSC 52); reading it is off until `clipboard_read = true`, so a program cannot copy out what you had copied elsewhere without a prompt. Selections also copy to the Linux primary selection; `Shift+Insert` pastes it, and middle click does when the desktop's `gtk-enable-primary-paste` allows (a program capturing the mouse still receives the click).
- **Cursor shape**: `cursor_style` picks the default cursor — `block`, `bar` (the text caret) or `underline` — and hot-switches live terminals without restarting them. Programs can still request their own shape at runtime.
- **Window and sidebar size remembered** between runs: the main window restores its saved size, and new windows start at the live size of the previously active window (the saved size is used at startup and when no live frame is available yet); the sidebar width persists with the window frame. Position is not stored, because Wayland does not let an app place its own windows.

## Requirements

- Linux (the only supported platform)
- Go 1.27.5 or newer
- GTK 4.14+, Pango and Cairo (the NSGo Linux backend)

The `.deb`, Arch package and `.AppImage` from `./scripts/build.sh` carry `libghostty-vt` and need no Go toolchain on the target.

## Build and run

```sh
go run .                  # build and run from the source tree
./scripts/dev.sh          # NSGo's dev loop: rebuild and restart on save
./scripts/build.sh        # Linux packages into dist/releases
```

`./scripts/build.sh` writes a `.deb`, an Arch `.pkg.tar.gz` and an `.AppImage` under `dist/releases/` for each target in `nsgo.yaml`. The first run writes a commented default config file.

The app icon is `assets/Icon.svg`; NSGo packages a PNG, so `go generate .` (run by the scripts before `nsgo dev` or `nsgo build`) rasterizes `build/Icon.png` (gitignored) with NSGo's pure-Go `image/svg` package. No external SVG tool is needed.

## Command line

```sh
xtty [--working-directory DIR | -d DIR] [--new-tab | --new-window] [--hold] [-e COMMAND [ARG...] | -- COMMAND [ARG...]] [--list-themes]
```

`--working-directory` (or `-d`) validates `DIR` in the launching process (relative paths and `~/` are resolved there) and opens the terminal in it. With an instance already running, `--new-tab` adds a tab with that directory to the last-used window (falling back to the most recently active live one), `--new-window` opens a new window, and `--working-directory` alone opens a new window; without a running instance any of them starts the main window in `DIR`. `--new-tab` and `--new-window` are mutually exclusive, and invalid flags or directories fail before a window opens. Bare `xtty` keeps its old behavior: a second launch opens a new window at home.

`-e COMMAND [ARG...]` (or `-- COMMAND [ARG...]`) runs that program in the new terminal instead of the configured shell, with the command's arguments passed through unchanged. The executable is resolved to an absolute path in the launching process (relative paths against `DIR` when given) and validated there, so a missing command fails before a window opens even when the running instance has a different `PATH` or working directory; `--hold` keeps the terminal's last screen after the program exits. The generated desktop entry advertises `X-TerminalArgExec`, `X-TerminalArgDir` and `X-TerminalArgHold`, so `xdg-terminal-exec` can select xTTY for `Terminal=true` applications such as htop.

`--list-themes` prints every available theme name (the bundled themes, files under `$XDG_CONFIG_HOME/io.github.everyx.xtty/themes`, and Ghostty's user themes), one per line, and exits without opening a window. It cannot be combined with the launch flags.

Shell completions are generated on demand and installed by the Linux packages:

```sh
xtty completion bash   # print a bash completion script
xtty completion zsh
xtty completion fish
```

The packages install them under `/usr/share/bash-completion/completions/xtty.bash`, `/usr/share/zsh/site-functions/_xtty` and `/usr/share/fish/vendor_completions.d/xtty.fish`. Bash completion uses the `bash-completion` package.

For Nautilus's "Open in Terminal" action, set `nautilus-open-any-terminal`'s custom local command to `xtty --working-directory %s` (the extension quotes the substituted path); add `--new-tab` to open a tab in the last-used window instead of a new window.

## Configuration

The file is `~/.config/io.github.everyx.xtty/config.toml` (or `$XDG_CONFIG_HOME/io.github.everyx.xtty/config.toml` when `XDG_CONFIG_HOME` is set). It is written with every setting at its default and a comment beside each, and edits reload live.

The old `~/.config/xtty` path is no longer read (a breaking change in this 0.x release, with no automatic migration).

```toml
[appearance]
theme = ""              # "dark", "light", or "" to follow the desktop

[font]
family = ""             # "" asks the desktop's monospace font, then fontconfig's
size = 13               # point size

[terminal]
scrollback = 10485760   # bytes of output kept above the screen
shell = []              # [] runs your login shell
confirm_close = true    # ask before closing a terminal whose program still runs
exit_action = "close"   # "close", "keep" or "restart" when the program exits
clipboard_read = false  # let programs read the clipboard (OSC 52)
cursor_style = "block"  # "block", "bar" or "underline"
theme = ""              # "" keeps VS Code pair; theme name; or "light:Name,dark:Name"
```

`appearance.theme` sets the app's light or dark appearance, following the desktop when empty. `terminal.theme` chooses the terminal palette separately: empty keeps the bundled VS Code dark/light pair; a theme name (or absolute theme file path) applies to both appearances; `light:Name,dark:Name` picks by the effective light or dark appearance. Themes in `$XDG_CONFIG_HOME/io.github.everyx.xtty/themes` (`~/.config/io.github.everyx.xtty/themes` by default) take precedence, then Ghostty's user themes under `$XDG_CONFIG_HOME/ghostty/themes`, then the bundled themes; absolute theme file paths and a leading `~/` work too. `xtty --list-themes` lists the names, and `ghostty +list-themes` does too when Ghostty is installed. Only the terminal colors come from the theme; app chrome still follows the desktop accent and appearance, and window material tints the selected background. An unknown or invalid theme is reported as a config error: startup uses the defaults, and a live reload keeps the last good settings.

Missing glyphs fall back through fontconfig on their own: you only name the main family.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| `Ctrl+Shift+T` | New tab |
| `Ctrl+Shift+W` | Close the active tab (asking first while a program runs) |
| `Ctrl+Shift+B` | Show/hide the tab bar |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | Next / previous tab |
| `Ctrl+PageUp` / `Ctrl+PageDown` | Previous / next tab |
| `Alt+1` … `Alt+8` | Go to tab 1–8 (the last one if there are fewer) |
| `Alt+9` | Go to the last tab |
| `Ctrl+Alt+←` / `Ctrl+Alt+→` (also `↑` / `↓`) | Move focus to the nearest pane in that direction |
| `Ctrl+Shift+N` | New window |
| `F11` | Toggle fullscreen for the active window (hides the sidebar) |
| `Ctrl+Shift+F` | Show/hide the search bar |

In the source these bindings use NSGo's platform modifier `mod`: `Ctrl` on Linux and Windows, `Command` on Apple platforms. xTTY targets Linux today, so the table shows the actual Linux keys; a future macOS port keeps the same bindings with `Command`.

`Ctrl+Shift+C` / `Ctrl+Shift+V` copy and paste the regular clipboard. Selections also copy to the primary selection automatically: with the terminal focused, `Shift+Insert` always pastes it, and middle click does when the desktop's `gtk-enable-primary-paste` allows unless the running program has captured the mouse.

## Development

```sh
./scripts/check.sh                 # the whole chain below
SKIP_BUILD=1 ./scripts/check.sh    # skip the package build
```

The chain is `gofmt`, `go vet ./...`, `go test -race ./...`, `go tool nsgo check -target linux_x64,linux_arm64`, then `./scripts/build.sh` and a check that each Linux installer exists. `.github/workflows/ci.yml` runs it under `xvfb-run`.

The UI tests run headless through NSGo's test harness (`internal/app/app_test.go`). To smoke-test a real window without touching your desktop:

```sh
xvfb-run -a go run .
```

Releases go through release-please: pushing to `master` maintains a release PR (CHANGELOG, version bump in `nsgo.yaml` and the manifest); merging it tags the release, and the dispatch-bridged `release.yml` workflow builds and uploads the packages.

## Known limitations

- A `-channel store` Flatpak manifest needs `--filesystem=home` added to its `finish-args` by hand: a sandboxed terminal otherwise sees an empty home.
- Session restore (reopening the tabs and splits of the last run) is planned; only the window size, maximized state and sidebar width survive a restart.
- Splits are resized by dragging but not rearranged; a pane cannot be dragged into another tab yet.

## License

xTTY is free software under the GNU General Public License, version 3 only (GPL-3.0-only). See [LICENSE](LICENSE).

## Built on

- [NSGo](https://github.com/nsgo-dev/nsgo): native UI in Go
- [libghostty-vt](https://lib.ghostty.org): Ghostty's terminal emulator core
