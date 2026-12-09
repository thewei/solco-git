# platform/
> L2 | 父级: ../../CLAUDE.md

有时限的桌面小助手：用系统默认编辑器打开文件（MyGo 的 `Shell.OpenPath` 按类型打开，`open -t` 的文本编辑器框架没有对应调用）；Quick Look（`qlmanage -p`，框架没有对应调用，每次一个子进程、不等它退出）；到 Solco 的单向链接（`solco://terminal?cwd=`：找到 Solco.app 并 `open -a` 把仓库根交给它，由 Herdr 拥有终端；不 import solco，链接里没有 command，路径不进日志）。参数一律 argv，不拼 shell 字符串；超时 `DesktopActionTimeout`（3 s）。

成员清单
- `desktop_actions.go`：`OpenFile`、`QuickLook` 与超时常量。
- `solco_link.go`：`SolcoTerminalURL`（只带一个绝对路径）、`SolcoLink`（`SOLCO_APP` 覆盖 → `/Applications` → `~/Applications`，必须是 `.app` 目录，答案缓存 5 s 因为界面每帧都在问；`Available` / `OpenTerminal`，只用 argv、链接交给选中的那个包；非 macOS 恒为「没有」）、`NewSolcoLinkAt`（测试用：固定包路径与执行函数，不会启动 Solco）。
- `solco_link_test.go`：链接形状（首条字面量与 Solco 的 `TestParseTerminalURL` 各钉一次）、查找顺序 / 缓存 / 重新检查 / 非 macOS / 非 .app、打开用的包与链接、先拒绝后问系统。
- `gitlink.go`：`SolcoGitOpenURL`（`solcogit://open?repo=&view=&file=` 的唯一构造者：绝对路径、无 NUL、≤8192 字节；命令行工具用它，字面量与 nativeui 的 `TestOpenURLParsing` 及 Solco 的构造者各钉一次）、`SolcoGitBundleID`（`open -b` 的目标）。
- `cli_install.go`：命令行工具的安装：`FindBundledCLI`（只认 `Contents/Resources/solco-git`，开发运行直接说不是打包版）、`InstallCLI`（链到 `/usr/local/bin`，不可写回退 `~/.local/bin`，返回目录是否在 PATH 上；旧符号链接会被换掉，**真实文件绝不覆盖且不回退**）。
  - 2026-12-09 加固：从磁盘映像（`/Volumes/…`）或隔离副本（`AppTranslocation`）运行时拒绝（`ErrUnstableLocation`，链接下次启动就悬空）；失败只给每个目录一句简短原因（`linkFailure`，不是系统调用的 `symlink a b: …`，permission 原因保留给 `errors.Is`）；挡路的真实文件（`ErrFileInTheWay`）说"移走或删掉再装"。
- `cli_path.go`：`TerminalPathHas(dir)`：终端会不会找到它。应用进程的 PATH 是 launchd 的，几乎总不含 `~/.local/bin`，所以问用户的 shell：先 `-lc`（约 40 ms，读 .zprofile），没有再 `-ilc`（读 .zshrc，可能几秒，4 s 超时）；超时是"不知道"，不是"没有"。输出用标记夹住，profile 自己的横幅不干扰。
- `open_in.go`：右上角 Open in… 菜单的系统侧：`OpenWith`（`open -a`）、`OpenFolder` / `OpenPath`、`InstalledApps`（在 /Applications、/System/Applications、~/Applications 等里找候选 App 是否安装）、`XcodeProjects`（仓库顶层的 `.xcworkspace` / `.xcodeproj`）。argv 调用，不拼 shell。
- `open_in_test.go`：安装探测与 Xcode 工程列表。
- `gitlink_test.go`、`cli_install_test.go`：链接形状与拒绝、主目录/回退/旧链接/真实文件/缺失工具、非打包运行找不到。

[PROTOCOL]: 变更时更新此头部，然后检查 ../../CLAUDE.md
