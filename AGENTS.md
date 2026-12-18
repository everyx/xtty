# xtty 项目约定

## 决策参考：必附 Ghostty 与 Ptyxis 行为

向用户呈现任何需要拍板的设计或行为决策时（生命周期、键位、外观、协议支持等），必须同时给出两个参考终端的实际行为作对照，再附我的推荐：

- **Ghostty**（ghostty.org 文档 / 配置 reference / 源码）
- **Ptyxis**（GNOME 新默认终端，基于 VTE；gitlab.gnome.org/chergert/ptyxis）

格式：

| 决策项 | Ghostty 行为（含确切配置名与默认值） | Ptyxis 行为 | 我的推荐 |
|---|---|---|---|

要求：
- 行为必须有官方文档、源码或 release notes 依据并附来源；查不到就写「未核实」，不臆测。
- 默认值、可配置项名、边界情况（进程退出、最后一个标签、确认弹窗等）要写全，不要只给概括印象。
- 用户明确说不需要参考的决策除外。


## 测试节奏（原型期）

原型开发阶段默认只跑 headless 测试，不跑 `-target linux` 全量：

- 日常验收：`go test ./...`（含 `go test ./internal/app` 的结构与行为断言）。
- `-target linux` 会起真实窗口、合成键鼠并抢焦点，且受 Xvfb 帧推进影响（动画相关测试如 `TestTabBarToggle` /
  `TestCollapsedTitlebar` 已降级为 headless-only）。只在发版时随 `./scripts/check.sh` 跑一次，不要为每处 UI
  改动反复跑 target 全量。
- 真机验证用 Xvfb 时，AGENTS 只杀自己启动的 PID（启动时记下 `$!`），禁止 `pkill xtty` / `pkill Xvfb` 这类按名杀进程：用户日常在用 xtty，按名杀会误杀正在用的实例。
- 报 GitHub issue（本仓或上游）必须先向用户确认内容再发；没复现的猜测不报。
- 禁止直接给上游/第三方仓库提交 PR（即使 issue 已确认）；上游改动只准备或在本地说明，由我决定是否反馈。
