# xTTY

一个 Linux 终端模拟器：UI 用 [NSGo](https://nsgo.dev) 构建，终端内核用 [Ghostty](https://ghostty.org) 的 `libghostty-vt`。

[English](README.md) | 简体中文

> **状态：早期开发中。** 这是个人自用的终端项目，功能与配置仍在变动；名字在最终定名之前只是占位。

## 已有功能

- **真实终端**：运行你的 shell，由 Ghostty 的 VT 引擎驱动——颜色、样式、宽字符、回滚、备用屏、括号粘贴、Kitty 键盘协议。
- **标签页与分屏**，与 Ghostty 的模型一致：窗口持有标签，每个标签有自己的分屏树；一条固定在左侧的全局标签栏（可折叠）列出所有标签，`+` 一次点击新建标签；折叠后鼠标移到窗口顶部会浮出带开关和当前标签标题的标题栏。单窗格填满内容区；分屏后每个窗格是一张卡片。右键终端，菜单第一行是四个方向的分屏（左、上、下、右），下面是复制、粘贴、全选和清屏。分隔条可调，窗格可关。
- **搜索**：用标签栏的搜索按钮或 `Ctrl+Shift+F` 在屏幕与回滚内容中查找。
- **跟随你的语言**：界面文案跟随系统 locale，英文或简体中文。
- **焦点靠明暗表达**：分屏时未聚焦的窗格变暗，而不是画边框（可配）；单窗格不会变暗。
- **设置页 + 配置文件**：手改 `~/.config/xtty/config.toml` 或用模态设置页。设置页写回同一文件并保留你的注释；保存后热重载。
- **多窗口**：每个窗口有自己的标签与分屏。
- **通知**：程序可以通过 OSC 9 / OSC 777 弹出桌面通知。
- **窗口材质**：在支持合成与模糊的 Linux 上，终端、侧栏和标题栏后面使用 Mica；不支持时回退为不透明。材质始终开启，不提供设置。
- **剪贴板**：程序可写剪贴板（OSC 52）；读默认关闭，设 `clipboard_read = true` 才允许，避免程序不经询问读走你在别处复制的内容。
- **记住窗口大小**：重启后恢复尺寸与最大化；不恢复位置——Wayland 不允许应用自己摆放窗口。

## 环境要求

- Linux（目前唯一支持的平台）
- Go 1.27.5 或更新
- GTK 4.14+、Pango、Cairo（NSGo 的 Linux 后端）
- 从源码构建需要 `rsvg-convert`（`librsvg2-bin`）

`go tool nsgo build` 产出的 `.deb`、Arch 包和 `.AppImage` 自带 `libghostty-vt`，目标机器不需要 Go 工具链。

## 构建与运行

```sh
go run .                  # 从源码构建并运行
./scripts/dev.sh          # NSGo 的开发循环：保存后重建并重启
./scripts/build.sh        # 生成 Linux 安装包到 dist/releases
```

`./scripts/build.sh` 按 `nsgo.yaml` 的 target 在 `dist/releases/` 下生成 `.deb`、Arch `.pkg.tar.gz` 与 `.AppImage`。首次运行会生成一份带注释的默认配置文件。

应用图标源文件是 `assets/Icon.svg`；NSGo 打包要求 PNG，所以脚本会先用 `rsvg-convert` 生成 `build/Icon.png`（被 git 忽略），再运行 `nsgo dev` 或 `nsgo build`。Debian/Ubuntu 上需要安装 `librsvg2-bin`。

## 配置

文件位于 `~/.config/xtty/config.toml`（或 `$XDG_CONFIG_HOME/xtty/config.toml`），生成时包含全部默认值与逐项注释。

```toml
[appearance]
theme = ""              # "dark"、"light"，或 "" 跟随桌面
accent = ""             # 强调色，"" 跟随桌面
unfocused_opacity = 0.7 # 未聚焦窗格的变暗程度，0.15 到 1
divider_color = ""      # 分隔条颜色，"" 用主题的

[font]
family = ""             # "" 先取桌面的等宽字体，再取 fontconfig 的 monospace
size = 13               # 字号（磅）
padding_x = 8
padding_y = 8

[terminal]
scrollback = 10485760   # 屏幕上方保留的输出字节数
shell = []              # [] 运行你的登录 shell
clipboard_read = false  # 允许程序读取剪贴板（OSC 52）
```

`theme` 决定应用的明暗外观；`accent` 替换标签栏、设置页和焦点状态用的强调色。终端自身的配色仍用 VS Code 的深/浅两套。

缺失字形由 fontconfig 自动回退，你只需指定主字体。

## 快捷键

| 按键 | 操作 |
|---|---|
| `Ctrl+Shift+T` | 新标签页 |
| `Ctrl+Shift+W` | 关闭当前标签（有程序运行时会先确认） |
| `Ctrl+Shift+E` | 在当前标签内向右分屏 |
| `Ctrl+Shift+D` | 在当前标签内向下分屏 |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | 下一个 / 上一个标签 |
| `Alt+→` / `Alt+←`（也可 ↓ / ↑） | 标签内下一个 / 上一个窗格 |
| `Ctrl+Shift+N` | 新窗口 |
| `Ctrl+Shift+F` | 显示/隐藏搜索栏 |
| `Ctrl+,` | 显示/隐藏设置页 |

`Ctrl+Shift+C` / `Ctrl+Shift+V` 复制与粘贴，中键粘贴主选区，与 Linux 终端的惯例一致。

## 开发

```sh
./scripts/check.sh                 # 下面整条检查链
SKIP_BUILD=1 ./scripts/check.sh    # 跳过打包
```

检查链是 `gofmt`、`go vet . ./internal/...`、`go test -race . ./internal/...`、`go tool nsgo check -target linux_x64,linux_arm64`，然后 `./scripts/build.sh` 并确认三种 Linux 安装包都在。`.github/workflows/ci.yml` 在 `xvfb-run` 下跑同一条链。

UI 测试通过 NSGo 的测试框架无头运行（`internal/app/app_test.go`）。想在不打扰桌面的情况下冒烟真实窗口：

```sh
xvfb-run -a go run .
```

## 已知限制

- 标签暂不能拖拽排序，也还不能拖到另一个窗口。
- 终端配色不跟随 `accent`，只有应用外壳跟随。
- `-channel store` 生成的 Flatpak manifest 需要手动在 `finish-args` 里加 `--filesystem=home`，否则沙箱里的终端看到的是空的家目录。
- `line_height` 没有实现：行高由字体度量决定。旧配置里保留此键仍能解析，但值被忽略；新生成的文件不再写入它。
- 会话恢复（重启后恢复上次的标签与分屏）在计划中；目前只有窗口尺寸与最大化状态会保留。
- 分屏可以拖动调整大小，但不能重新排列；窗格还不能拖到另一个标签。

## 许可证

xTTY 是自由软件，采用 GNU 通用公共许可证第 3 版（仅此版本，GPL-3.0-only）。见 [LICENSE](LICENSE)。

## 构建于

- [NSGo](https://github.com/nsgo-dev/nsgo)：Go 写的原生 UI 框架
- [libghostty-vt](https://lib.ghostty.org)：Ghostty 的终端模拟内核
