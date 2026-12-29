# xTTY

一个 Linux 终端模拟器：UI 用 [NSGo](https://nsgo.dev) 构建，终端内核用 [Ghostty](https://ghostty.org) 的 `libghostty-vt`。

[English](README.md) | 简体中文

> **状态：早期开发中。** 这是个人自用的终端项目，功能与配置仍在变动。

![xTTY 截图](assets/screenshot.jpg)

## 背景与目标

我试过的每个终端都缺了我需要的某块拼图：

- **Ghostty** 内核做得对，但设置只有文件（没有设置界面），分屏焦点反馈也只有变暗一种；
- **foot** 快且极简，但默认外观素净，也没有任何指引：不自己去找模板，配置文件根本不会生成；
- **基于 VTE 的终端**（GNOME Terminal、GNOME Console 等）外观精致，但在现代键盘协议上落后：Shift+Enter 换行完全不支持。

所以这个项目的目标是：默认就好看的主题、原生标签与分屏且焦点清晰、支持 shell 与编程代理依赖的成套现代终端协议（Kitty 键盘协议、同步输出、OSC 133 命令标记、OSC 7/8/52）、首次运行即生成带注释且手改即热重载的 TOML 配置文件，以及通过系统的 fontconfig 自动回退字体、无需手动配置。

非目标：云账户、插件生态、AI 侧边栏，或任何把终端变成全能 IDE 的东西。终端本身就是产品。

## 已有功能

- **真实终端**：运行你的 shell，由 Ghostty 的 VT 引擎驱动：颜色、样式、宽字符、回滚、备用屏幕、括号粘贴、Kitty 键盘协议、Kitty 图形协议。
- **标签与分屏**：一个窗口里有多个标签，每个标签是自己的分屏树；左侧一张全局标签栏（固定、可折叠、可拖宽改大小、双击恢复默认宽度）列出所有标签，`+` 直接新建，标签超出侧栏高度时列表可滚动、上下两端渐隐，拖拽到上下边缘时自动滚动，鼠标中键点击标签可关闭（有程序在跑时先确认）。标签可拖拽排序，也可拖到另一个窗口或拖出成新窗口（唯一标签移出后原窗口关闭，与 Firefox 相同）。折叠后悬停顶部边缘浮出紧凑标题栏（toggle + 当前标签标题）。单窗格全出血铺满，分屏时每格是一张卡片，间距统一 6pt。右键菜单第一行是四个分屏方向（左、上、下、右），其后是复制、粘贴、全选、清屏。分屏可拖动调整；某窗格退出后，键盘还给派生它的那个窗格。
- **全程动效**：侧栏滑动（内层滞后淡入）、窗格焦点变淡与新分屏淡入、标签列表增删、搜索条、尺寸 HUD、错误面板都在同一节奏尺度（120–220ms）上过渡；开启减少动效时全部瞬时切换。
- **搜索**：标签栏搜索按钮或 `Ctrl+Shift+F`，搜索屏幕与回滚缓冲，带实时匹配计数。
- **跟随语言**：界面跟随系统区域设置，支持英文与简体中文。
- **靠变暗区分焦点**：分屏中未聚焦窗格降至 70% 透明度而非加边框；单窗格永不变暗。
- **配置文件**：手改 `~/.config/io.github.everyx.xtty/config.toml`（Linux；`$XDG_CONFIG_HOME` 与其他平台见下文“配置”）——首次运行会生成带注释的文件，保存后即热重载。暂时没有设置界面；配置面仍在变动中。
- **多窗口**：每个窗口有自己的标签与分屏。`F11` 切换当前窗口的原生全屏；全屏时隐藏侧栏，退出后恢复进入前的展开或折叠状态。
- **通知**：程序可通过 OSC 9 与 OSC 777 发桌面通知。
- **桌面启动集成**：`.deb` 与 Arch 包声明 `X-TerminalArgExec`、`X-TerminalArgDir` 与 `X-TerminalArgHold` 供 `xdg-terminal-exec` 使用，并声明 `Implements=org.freedesktop.Terminal1`、`DBusActivatable=true` 及 D-Bus 激活服务以支持 Terminal Intent（`org.freedesktop.Terminal1.LaunchCommand`）。AppImage 因为无法向宿主安装 D-Bus 激活服务，保留 Exec 启动和 `X-TerminalArg*` 键。
- **窗口材质**：合成器可用的 Linux 上，终端、侧栏与标题栏背后透出 Mica 材质；合成器不支持模糊时回退为不透明。材质始终开启，没有配置项。
- **剪贴板**：程序可写入剪贴板（OSC 52）；读取默认关闭，需 `clipboard_read = true`，以免程序读走你刚复制到别处的其他内容。选中文本也会写入 Linux 主选择区；`Shift+Insert` 可粘贴它，鼠标中键在桌面 `gtk-enable-primary-paste` 开启时也可粘贴（捕获鼠标的程序仍先收到该点击）。
- **光标形状**：`cursor_style` 选择默认光标——块状、`bar`（竖线插入符）或下划线——改文件即对存活终端热切换，不重启程序。程序运行时仍可发出自己的光标形状序列。
- **窗口与侧栏尺寸记忆**：重启后恢复窗口大小、最大化状态与侧栏宽度；新窗口以上一个激活窗口的实时大小打开（保存值用于启动恢复以及尚无实时 frame 时的回退），侧栏宽度随窗口记录持久化；位置不恢复，因为 Wayland 不允许应用自己摆放窗口。

## 环境要求

- Linux（唯一支持的平台）
- Go 1.27.5 或更新版本
- GTK 4.14+、Pango 与 Cairo（NSGo 的 Linux 后端）

`./scripts/build.sh` 生成的 `.deb`、Arch 包与 `.AppImage` 自带 `libghostty-vt`，目标机器不需要 Go 工具链。

## 构建与运行

```sh
go run .                  # 从源码直接构建运行
./scripts/dev.sh          # NSGo 开发循环：保存后重编译并重启
./scripts/build.sh        # 生成 Linux 安装包到 dist/releases
```

`./scripts/build.sh` 会为 `nsgo.yaml` 中的每个目标，在 `dist/releases/` 下生成 `.deb`、Arch 的 `.pkg.tar.gz` 与 `.AppImage`。首次运行会写入一份带注释的默认配置文件。

应用图标是 `assets/Icon.svg`；NSGo 打包的是 PNG，所以 `go generate .`（脚本会在 `nsgo dev` 或 `nsgo build` 前自动执行）用 NSGo 的纯 Go `image/svg` 包生成 `build/Icon.png`（已 gitignore），不需要外部 SVG 工具。

## 命令行

```sh
xtty [--working-directory DIR | -d DIR] [--new-tab | --new-window] [--hold] [-e COMMAND [ARG...] | -- COMMAND [ARG...]] [--list-themes]
```

`--working-directory`（或 `-d`）在启动进程里校验并解析 `DIR`（相对路径和 `~/` 都在那里展开），让终端在该目录打开。已有实例在运行时，`--new-tab` 会在最后一个在用的窗口里加一个该目录的标签（若该窗口已关闭，则取最近活跃的存活窗口），`--new-window` 开一个新窗口，只给 `--working-directory` 则开一个新窗口；没有运行中的实例时，这些参数都会让主窗口直接在 `DIR` 打开。`--new-tab` 与 `--new-window` 互斥，参数或目录无效时窗口不会打开并直接报错退出。裸 `xtty` 保持原行为：第二次启动在主目录开新窗口。

`-e COMMAND [ARG...]`（或 `-- COMMAND [ARG...]`）会在新终端里运行该程序而不是配置的 shell，命令参数原样传入。启动进程会把可执行文件解析为绝对路径（给了 `DIR` 时相对路径按 `DIR` 解析）并在那里校验，因此即使运行中的实例有不同 `PATH` 或工作目录，命令缺失时也不会打开窗口；`--hold` 会在程序退出后保留终端最后的画面。生成的桌面项会声明 `X-TerminalArgExec`、`X-TerminalArgDir` 与 `X-TerminalArgHold`，让 `xdg-terminal-exec` 能为 htop 这类 `Terminal=true` 应用选择 xTTY。

`--list-themes` 会列出所有可用的主题名（内置主题、`$XDG_CONFIG_HOME/io.github.everyx.xtty/themes` 下的文件，以及 Ghostty 的用户主题），每行一个，然后退出，不打开窗口；不能和启动参数一起使用。

shell 补全脚本按需生成，Linux 安装包会自动安装：

```sh
xtty completion bash   # 输出 bash 补全脚本
xtty completion zsh
xtty completion fish
```

安装包会放到 `/usr/share/bash-completion/completions/xtty.bash`、`/usr/share/zsh/site-functions/_xtty` 与 `/usr/share/fish/vendor_completions.d/xtty.fish`；Bash 补全依赖 `bash-completion` 包。

配合 Nautilus 的“在终端中打开”，可把 `nautilus-open-any-terminal` 的自定义本地命令设为 `xtty --working-directory %s`（扩展会负责给替换进去的路径加引号）；加上 `--new-tab` 可开在最后一个在用的窗口而不是新窗口。

## 配置

文件位于 `~/.config/io.github.everyx.xtty/config.toml`（设置了 `XDG_CONFIG_HOME` 时为 `$XDG_CONFIG_HOME/io.github.everyx.xtty/config.toml`），首次生成时包含全部默认值与逐项注释，改完保存即热重载。

旧的 `~/.config/xtty` 路径不再被读取（这是 0.x 版本的破坏性变更，不做自动迁移）。

```toml
[appearance]
theme = ""              # "dark"、"light" 或 ""（跟随桌面）

[font]
family = ""             # "" 表示用桌面的等宽字体，之后是 fontconfig 的 monospace
size = 13               # 字号（pt）

[terminal]
scrollback = 10485760   # 屏幕上方保留的输出字节数
shell = []              # [] 表示用你的登录 shell
confirm_close = true    # 关闭仍有程序在跑的终端时先确认
exit_action = "close"   # 程序退出后："close"、"keep" 或 "restart"
clipboard_read = false  # 允许程序读剪贴板（OSC 52）
cursor_style = "block"  # 默认光标形状："block"、"bar" 或 "underline"
theme = ""              # "" 保留 VS Code 两套；主题名；或 "light:名称,dark:名称"
```

`appearance.theme` 决定应用的明暗外观，为空时跟随桌面；`terminal.theme` 单独选择终端配色：为空保留内置 VS Code 深/浅两套；填写主题名（或主题文件的绝对路径）时明暗外观共用这一套；`light:名称,dark:名称` 按当前生效的明暗外观取用。主题优先从 `$XDG_CONFIG_HOME/io.github.everyx.xtty/themes`（默认 `~/.config/io.github.everyx.xtty/themes`）查找，其次是 Ghostty 用户主题目录 `$XDG_CONFIG_HOME/ghostty/themes`，最后是内置主题；也支持绝对路径和 `~/` 开头。可用 `xtty --list-themes` 查看名称，装了 Ghostty 也可用 `ghostty +list-themes`。主题只作用于终端配色，应用外壳仍跟随桌面的强调色与外观，窗口材质会按既有透明度给所选主题背景染色。未知或无效主题会报配置错误：启动时使用默认值，热重载时保留上一份生效的设置。

缺失字形由 fontconfig 自动回退：你只需指定主字体。

## 快捷键

| 按键 | 动作 |
|---|---|
| `Ctrl+Shift+T` | 新建标签 |
| `Ctrl+Shift+W` | 关闭当前标签（有程序在跑时先确认） |
| `Ctrl+Shift+B` | 显示/隐藏标签栏 |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | 下个 / 上个标签 |
| `Ctrl+PageUp` / `Ctrl+PageDown` | 上个 / 下个标签 |
| `Alt+1` … `Alt+8` | 跳到第 1–8 个标签（标签更少时停在最后一个） |
| `Alt+9` | 跳到最后一个标签 |
| `Ctrl+Alt+←` / `Ctrl+Alt+→`（含 `↑` / `↓`） | 焦点移到该方向最近的窗格 |
| `Ctrl+Shift+N` | 新窗口 |
| `F11` | 切换当前窗口全屏（全屏时隐藏侧栏） |
| `Ctrl+Shift+F` | 显示/隐藏搜索条 |

源码里这些快捷键使用 NSGo 的平台修饰键 `mod`：Linux 和 Windows 上是 `Ctrl`，Apple 平台上是 `Command`。xTTY 目前只支持 Linux，所以上表按 Linux 实际按键写作 `Ctrl`；将来若移植到 macOS，同一组绑定会变成 `Command`。

`Ctrl+Shift+C` / `Ctrl+Shift+V` 对普通剪贴板复制粘贴；选中的文本还会自动写入主选择区：终端有焦点时，`Shift+Insert` 始终粘贴它，鼠标中键在桌面 `gtk-enable-primary-paste` 开启且程序未捕获鼠标时粘贴它。

## 开发

```sh
./scripts/check.sh                 # 下面整条检查链
SKIP_BUILD=1 ./scripts/check.sh    # 跳过打包
```

检查链是 `gofmt`、`go vet ./...`、`go test -race ./...`、`go tool nsgo check -target linux_x64,linux_arm64`，然后 `./scripts/build.sh` 并确认每种 Linux 安装包都生成。`.github/workflows/ci.yml` 在 `xvfb-run` 下跑同一条链。

UI 测试通过 NSGo 的测试框架无头运行（`internal/app/app_test.go`）。想在不打扰桌面的情况下冒烟真实窗口：

```sh
xvfb-run -a go run .
```

发版走 release-please：push 到 `master` 后由它维护一个 Release PR（生成 CHANGELOG、更新 `nsgo.yaml` 与清单里的版本号）；合并该 PR 即打 tag 发版，随后由 dispatch 桥接的 `release.yml` workflow 构建安装包并上传到 Release。

## 已知限制

- `-channel store` 生成的 Flatpak manifest 需要手动在 `finish-args` 里加 `--filesystem=home`，否则沙箱里的终端看到的是空的家目录。
- 会话恢复（重启后恢复上次的标签与分屏布局）在计划中；目前只有窗口尺寸、最大化状态和侧栏宽度会保留。
- 分屏可以拖动调整大小，但不能重新排列；窗格还不能拖到另一个标签。

## 许可证

xTTY 是自由软件，采用 GNU 通用公共许可证第 3 版（仅此版本，GPL-3.0-only）。见 [LICENSE](LICENSE)。

## 构建于

- [NSGo](https://github.com/nsgo-dev/nsgo)：Go 写的原生 UI 框架
- [libghostty-vt](https://lib.ghostty.org)：Ghostty 的终端模拟内核
