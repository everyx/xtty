# xTTY

A terminal emulator for Linux, built with [NSGo](https://nsgo.dev) for its UI over [Ghostty](https://ghostty.org)'s terminal core, `libghostty-vt`.

English | [简体中文](README.zh-CN.md)

> **Status: early work in progress.** This is a personal terminal project: features and settings are still in flux, and the name is a placeholder until a final one is picked.

## Background and goals

Every terminal I tried was missing one of the pieces I need:

- **Ghostty** gets the terminal right, but its settings are files only (no settings UI), and split-pane focus feedback is limited to dimming.
- **foot** is fast and minimal, but its default look is bare and it gives no guidance: no config file is even written until you find the template yourself.
- **VTE-based terminals** (GNOME Terminal, GNOME Console, …) look polished, but lag on modern keyboard protocols: Shift+Enter to insert a line break is not supported at all.

So this project aims at a terminal that is pleasant by default: a good-looking default theme, native tabs and splits with clear focus, the full set of modern terminal protocols that shells and coding agents rely on (Kitty keyboard protocol, synchronized output, OSC 133 command marks, OSC 7/8/52), a settings page that writes the same TOML file you can edit by hand, and font fallback through the system's fontconfig without manual configuration.

Non-goals: cloud accounts, a plugin ecosystem, an AI sidebar, or anything that turns the terminal into a do-everything IDE. The terminal itself is the product.

It is built on Ghostty's terminal core (`libghostty-vt`) for VT correctness, with [NSGo](https://nsgo.dev) drawing the native UI in Go.

## Features

What works today:

- **Real terminals** running your shell, powered by Ghostty's VT engine: colors, styles, wide characters, scrollback, alternate screen, bracketed paste, Kitty keyboard protocol.
- **Tabs and splits**, as Ghostty has them: a window holds tabs, each tab its own split tree, with one global tab bar on the left (collapsible) that lists every tab and a `+` that opens one at once. When it is folded, hovering the top edge shows a compact title bar with the toggle and the active tab's title. A single pane fills the content area; a split gives each pane a card. Right-click a terminal for the four split directions (left, up, down, right) in the first row of its menu, then Copy, Paste, Select all and Clear. Resize splits, close panes.
- **Search** the screen and scrollback from the tab bar's search button or `Ctrl+Shift+F`.
- **Your language**: the interface follows the system locale, English or Simplified Chinese.
- **Focus by dimming**: in a split, the unfocused panes dim instead of getting a border (configurable); a lone pane is never dimmed.
- **Settings page and file**: edit `~/.config/xtty/config.toml` by hand or through the modal settings page. The page writes back to the same file, keeping your comments; the file hot-reloads on save.
- **Multiple windows**, each with its own tabs and splits.
- **Notifications**: programs can raise desktop notifications with OSC 9 and OSC 777.
- **Window material**: Mica behind the terminal, sidebar and title bar on composited Linux, with an opaque fallback where the compositor cannot blur. It is always on; there is no setting.
- **Clipboard**: programs may write the clipboard (OSC 52); reading it is off until `clipboard_read = true`, so a program cannot copy out what you had copied elsewhere without a prompt.
- **Window size remembered** between runs; position is not, because Wayland does not let an app place its own windows.

## Requirements

- Linux (the only supported platform)
- Go 1.27.5 or newer
- GTK 4.14+, Pango and Cairo (the NSGo Linux backend)
- `rsvg-convert` (from `librsvg2-bin`) to build from source

The `.deb`, Arch package and `.AppImage` from `go tool nsgo build` carry `libghostty-vt` and need no Go toolchain on the target.

## Build and run

```sh
go run .                  # build and run from the source tree
./scripts/dev.sh          # NSGo's dev loop: rebuild and restart on save
./scripts/build.sh        # Linux packages into dist/releases
```

`./scripts/build.sh` writes a `.deb`, an Arch `.pkg.tar.gz` and an `.AppImage` under `dist/releases/` for each target in `nsgo.yaml`. The first run writes a commented default config file.

The app icon is `assets/Icon.svg`; NSGo packages a PNG, so the scripts generate `build/Icon.png` (gitignored) with `rsvg-convert` before `nsgo dev` or `nsgo build`. Install `librsvg2-bin` on Debian/Ubuntu to run them.

## Configuration

The file is `~/.config/xtty/config.toml` (or `$XDG_CONFIG_HOME/xtty/config.toml`). It is written with every setting at its default and a comment beside each.

```toml
[appearance]
theme = ""              # "dark", "light", or "" to follow the desktop
accent = ""             # an accent color, or "" to follow the desktop
unfocused_opacity = 0.7 # how much the panes without focus dim, 0.15 to 1
divider_color = ""      # the split handles' color, or "" for the theme's

[font]
family = ""             # "" asks the desktop's monospace font, then fontconfig's
size = 13               # point size
padding_x = 8
padding_y = 8

[terminal]
scrollback = 10485760   # bytes of output kept above the screen
shell = []              # [] runs your login shell
clipboard_read = false  # let programs read the clipboard (OSC 52)
```

`theme` sets the app's light or dark appearance; `accent` replaces the desktop's accent for the tab bar, settings page and focus states. The terminal's own palette stays VS Code's dark/light colors.

Missing glyphs fall back through fontconfig on their own: you only name the main family.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| `Ctrl+Shift+T` | New tab |
| `Ctrl+Shift+W` | Close the active tab (asking first while a program runs) |
| `Ctrl+Shift+E` | Split right in the tab |
| `Ctrl+Shift+D` | Split down in the tab |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | Next / previous tab |
| `Alt+→` / `Alt+←` (also ↓ / ↑) | Next / previous pane in the tab |
| `Ctrl+Shift+N` | New window |
| `Ctrl+Shift+F` | Show/hide the search bar |
| `Ctrl+,` | Show/hide the settings page |

`Ctrl+Shift+C` / `Ctrl+Shift+V` copy and paste, and the middle click pastes the primary selection, as terminals on Linux do.

## Development

```sh
./scripts/check.sh                 # the whole chain below
SKIP_BUILD=1 ./scripts/check.sh    # skip the package build
```

The chain is `gofmt`, `go vet . ./internal/...`, `go test -race . ./internal/...`, `go tool nsgo check -target linux_x64,linux_arm64`, then `./scripts/build.sh` and a check that each Linux installer exists. `.github/workflows/ci.yml` runs it under `xvfb-run`.

The UI tests run headless through NSGo's test harness (`internal/app/app_test.go`). To smoke-test a real window without touching your desktop:

```sh
xvfb-run -a go run .
```

## Known limitations

- Tabs cannot be reordered by dragging them yet, and dragging a tab to another window is not implemented.
- The terminal's palette does not follow the accent color; only the app's chrome does.
- A `-channel store` Flatpak manifest needs `--filesystem=home` added to its `finish-args` by hand: a sandboxed terminal otherwise sees an empty home.
- `line_height` is not implemented: the font's metrics decide the line height. An older file that still sets it keeps parsing, and the value is ignored; new files do not write it.
- Session restore (reopening the tabs and splits of the last run) is planned; only the window size and maximized state survive a restart.
- Splits are resized by dragging but not rearranged; a pane cannot be dragged into another tab yet.

## License

xTTY is free software under the GNU General Public License, version 3 only (GPL-3.0-only). See [LICENSE](LICENSE).

## Built on

- [NSGo](https://github.com/nsgo-dev/nsgo): native UI in Go
- [libghostty-vt](https://lib.ghostty.org): Ghostty's terminal emulator core
