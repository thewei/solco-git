# herdr/
> L2 | 父级: ../../CLAUDE.md

用户自己的 Herdr 的命令行客户端（2026-12-07，herdr 0.9.5，spike 笔记在 Hub `projects/solco/docs/herdr-engine-spike.md`）。无界面、无 VT：终端怎么画是 `herdr terminal attach` 跑在我们自己的 pty 里（`Client.AttachCommand`，`<id>` 在前、`--takeover` 在后）。从不安装 / 更新 Herdr；server 只在调用方要求时（`EnsureServer`）以 `Setsid` 分离起，因为它必须比 App 活得久。

成员清单
- `herdr.go`：`Locate`（PATH + `~/.local/bin`、homebrew 等，问 `--version`；`Info.Supported` = 0.x 且 ≥0.9）、`Client{Bin,Session}`（`""` = default 会话）、`Status`（`session list --json` + `herdr status` 的 `endpoint_compatible`）、`StartServer` / `EnsureServer`、`Workspaces` / `Tabs` / `Panes`（`Pane` 带 `Label`、`Title`、`Agent` / `AgentStatus`：agent 只在 Herdr 确认那个进程是 agent 时才有，对普通 shell 的上报很快被释放）、`FindWorkspace`（工作区没有文件夹字段，用 pane 的 cwd 反推，两边都 `EvalSymlinks`：`/tmp` = `/private/tmp`）、`CreateWorkspace` / `CreateTab`（可带 `KEY=VALUE`，`SHELL=…` 决定 pane 跑哪个 shell，已实测）/ `RenameTab` / `CloseTab`、`PaneExists`（`pane_not_found` 才算没有）、`Process`（`pane process-info`：忙 + 前台组长的命令行；`Busy` 是它的一半）、`Layout`（`pane layout`：area、panes 的 rect、splits 的 direction / ratio / rect）与 `Layout.Tree()`（按「split 的 rect = 其下 pane 的包围盒」把平铺列表重建成二叉树；对不上就退成等宽一行，绝不失败）、`Node.Graft` / `Without` / `Panes`、`Row`、`Split`（`pane split --direction right|down --cwd --no-focus`，`right` = 左右并排）、`ClosePane`、`Busy`（前台进程组 ≠ shell 自己才算忙；空闲 shell 读 rc 时的子进程不算）、`StopSession`（只给测试，绝不停 default）。
- `herdr_test.go`：版本门、attach 命令形状、缺二进制是错误；真实 herdr 的命名会话端到端（取不到则跳过）：起 server、按文件夹匹配、开 / 改名 / 关 tab、忙碌随 `sleep` 变、关掉的 tab 的 pane 确实没了；拆分 / layout 树 / 关 pane / process 命令行；`Tree` 与 `Graft` / `Without` 的纯函数测试（含不自洽时退成一行）。

[PROTOCOL]: 变更时更新此头部，然后检查 ../../CLAUDE.md
