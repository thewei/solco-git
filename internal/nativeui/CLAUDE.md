# nativeui/
> L2 | 父级: ../../CLAUDE.md

Solco Git 的全部呈现层；每个文件开头的 L3 头（`[INPUT]/[OUTPUT]/[POS]`，或首段说明）是该文件的完整说明，这里只按职责分组、一行一组。Git 与 Files 的数据读取与变更全部走 `solco-gitkit`，这里不跑第二条 `git` 路径，也没有 Herdr/Pane/终端（「仓库」只是本应用自己的仓库清单）。

成员清单（按职责分组）

窗口与仓库（Solco Git 自己的，Solco 里没有；「仓库清单」是本应用自己的，与 Herdr 的 workspace 无关）
- `window.go`：Window 状态机——仓库清单（同一仓库根只有一个）、移除确认（`removeAsk`）、偏好与最近列表、待处理链接队列、设置落盘与广播；每一种打开方式（⌘O、Quick Launch、拖放、`solcogit://` 链接、`open -a`、Recent、worktree）都收敛到 `OpenRepository`：新的就加入清单，并显示。
- `window_repositories.go`：仓库清单的视图——侧栏页脚的仓库芯片（Solco 页脚设备芯片的样子，始终是当前仓库；点开向上弹出带搜索、有最大高度、超出滚动的列表，↵ 切换并刷新；侧栏收起时同一个下拉改在标题带里，两颗芯片只有一颗画下拉）、`repositoryLabels`（同名加父目录）、设置里的仓库管理（↑↓ 排序、移除、Add Repository…）、移除有草稿或在跑操作的仓库前的确认。
- `window_nav.go`：Back / Forward——（仓库，视图）位置的历史栈（`navHistory`，每帧由 `Window.View` 记录，所以每条导航路径都进历史；上限 64、移除仓库时折掉它的位置、不落盘），侧栏带右缘的 Back/Forward 一对（Solco 同位同形，无处可去时是禁用脸；侧栏收起后落在侧栏钮旁）与 View 菜单的 ⌘[ / ⌘]；Commit 编辑器未收起时和其他导航一样被拦住。
- `window_view.go`：窗口的单一帧入口：标题带（分支 + 工具；侧栏收起时才多出仓库下拉）+ 活动仓库的工作台；侧栏宽度属于窗口；侧栏钮（连同搜索、刷新）与 Back/Forward 两组悬浮钮；侧栏最窄不小于带里五颗钮所需（`sidebarChromeMin`，经 `sidebarLimits(windowW, bar)`）。
- `sync_capsule.go`（2026-12-06 界面优化 S1）：标题带的 Fetch | Pull ↓n | Push ↑n 是一个胶囊（一圈细边、段间分隔线、每段自己的悬停面；窄窗口只留图形与计数；元素键仍是 `band:<词>`）；`syncCountText` 给计数配方向箭头。
- `title_search.go`（同上）：标题带中央的 ⌘P 搜索框，整块是一个按钮，点它与 ⌘P 一样打开快开的 Files 标签；侧栏开关旁的放大镜仍只过滤侧栏列表。
- `window_menu.go`：菜单栏（File / Repository / View / Window）的单一来源，只调已有方法；⌃⇥ / ⌃⇧⇥ 是 Window 菜单的可见项（AppKit 不把 Control-Tab 交给视图，Hidden 项的键位也不触发）。
- `window_dialogs.go`：不属于任何仓库的浮层（设置、移除仓库确认）；设置页是左侧导航 + 单页内容（Repositories、Appearance、Editor 含 Language servers、Terminal、Window & Git），对话框高度不随页变；当前页 `Window.settingsPage` 只在会话内保留。
- `welcome.go`：零仓库页：复用资源包嵌入的应用图标，显示 Open Repository…（⌘O）、最近列表与拖入提示。
- `quick_launch.go`：快开浮层的壳（Files / Text / Repos 三标签，切标签保留输入）与 Repos 标签：⇧⌘O，已开仓库与最近仓库的筛选列表（仓库下拉复用它的行与匹配）。
- `terminal_drawer.go`：底部终端抽屉（⌃`，每个仓库一个用户登录 shell，工作目录 = 仓库根；官方 plugins/terminal，库在 Contents/Resources）：Restart / Close 在有进程运行时先问，移除仓库同；用 sh 包装写下 shell 的 pid 来判断「有进程在跑」（插件没有这个接口）；本应用自己的本地 shell，不是 Herdr、不持久化、不记终端字节；`openTerminal` 按设置「终端归属」分流：In Solco Git 开抽屉，In Solco 经 `platform.SolcoLink` 把仓库根交给 Solco（没装就说明、不回退）（2026-11-13 决定第 (5) 条）。
- `quick_open.go`：快开的 Files（⌘P，子序列排名、空输入列最近打开的）与 Text（⇧⌘F，内容搜索、停顿后才起进程）两标签：↑↓ / ↵ 打开（Text 落在命中行）、右侧只读预览（读前 256 KiB）；文件索引与侧栏搜索共用，不需要 fzf（2026-11-13 决定第 (3) 条）。
- `external_open.go`：`solcogit://open?repo=&view=&file=` 与 `open -a` 的唯一入口（解析、校验、不记日志）。
- `cli_tool.go`：应用菜单 Install Command Line Tool… 的动作（`Window.installCLITool`）：把包内 `solco-git` 命令链到 PATH 目录，只说装在哪、是否在 PATH 上；非打包运行只说一句、什么也不装（`bundledCLI` / `linkCLI` 是测试接缝）。
- `cli_tool_test.go`：菜单项位置、非打包不装、成功区分在/不在 PATH、失败说原因，以及命令行造出的链接（空格、中文、点开头文件名）被 `parseOpenURL` 原样读回。
- `shortcuts.go`：菜单与窗口级键位的单一来源——菜单里列出的 ⌘ / ⌃ / ⌥ 键就是绑定的键（⌘B 是唯一的窗口内快捷键，其余都是菜单加速键）；列表里的单字母键不在这里，在 `keymap.go`（2026-11-16 决定：单字母键绝不进菜单加速键，否则会在输入框里抢走打字）。
- `keymap.go` / `keymap_nav.go` / `keymap_help.go`（2026-11-16 决定「Solco Git 的键盘交互」，P1）：LazyGit 式按上下文的单字母键——`keymap` 是唯一键位表（上下文 × 键 × 键帽 × 标签 × 动作；无 run 的行只是列表自己处理的键的说明），`keymapPass(el, ctx)` 把它绑到列表元素上（`Element.Shortcut`：焦点在元素内才触发、输入框取走文本时不触发），`keyHelpSheet` 的 `?` 浮层读同一张表（菜单栏 Help ▸ Keyboard Shortcuts 也打开它，按当前视图选上下文，无字母快捷键；`window_menu_test.go` 守着）；动作只调按钮与右键菜单已经在调的 `Shell` 方法，确认框 / 预览表 / Safety Journal 绕不过；表里的键 ⌘ ⌃ ⌥ 不得出现（`TestTheKeymapAgreesWithItself`）。`keymap_nav.go`：Commits 列表的键盘光标（↑↓ / J K / Home End，⇧ 加这些键是 `pickCommit` 的范围多选；审阅等光标停 120 ms 才读，按住不放不会每行起一个 git 进程；列表 `Focusable` 才收得到键）、Enter 把键盘交给 diff / diff 里 Esc 还给原来的列表（`enterDiffFrom` / `takeDiffFocus` / `restoreListFocus`）；Changes 列表的 J K 在 `changes_panel.go` 的 `changesKeys`，References / Files 树的 J K 是 `list_nav.go` 的 `navBindings`；diff 的 J K 只在 diff 有焦点时跳 hunk（`gdDiffList`，原来是全局的）。
- `keymap_changes.go`（P2）：Changes 上下文的键位行——Space 暂存/取消暂存、A 整个列表、D 丢弃（仍先弹确认并留恢复点，只在 Unstaged）、S 储藏、I / ⇧I 忽略（只对未跟踪文件）、E 编辑器打开、O 在 Finder 显示、C / ⇧A 把键盘交给快速提交条的主题输入框（⇧A 同时勾上 Amend）；目标 = 多选，没有多选就是光标行（文件夹 = 其下文件；多选里的文件夹同样 = 窗格里它下面的文件，`choiceFiles`）；`gdChangedTreeList` 在绑键前把这一帧的窗格/行/光标交给 `Shell.keyScope`（`changesScope`），事后清空；已查看提交的文件列表（choice 为空）里这些键不作用。
- `keymap_history.go`（P3）：Commits 与 References 上下文的键位行。Commits（目标 = 多选的一批，没有就是光标提交）：Space 检出（同双击）、N 在此新建分支、⇧T 在此打标签、T 回退（revert）、C 拣选、R 改写说明、S 压入下一个、⇧F fixup（F 已是 Fetch）、D 丢弃、⌥↑ / ⌥↓ 上下移、Y 复制哈希——多选时只有 C S ⇧F D ⌥↑ ⌥↓ 作用，单提交键不动；重写历史的键走 `openHistoryRewrite` 先出预览表。References（目标 = 光标所在的那一行，`gitTreeRow` 把每行身份登记进 `Shell.refRows`、`nav.gitRefs.cursor` 指向当前行）：Space 检出分支 / 远程分支 / 应用储藏、N 新分支（标签行上是新标签）、⇧M 合并进当前、R 把当前分支变基到它上面、⇧R 重命名分支 / 储藏、D 删除（分支 / 远程分支 / 标签 / 储藏，都先弹确认）、Y 复制名字；当前分支上 Space / ⇧M / R / D 不作用。
- `keymap_diff.go`（P4）：Diff 上下文里会写 Git 的键——Space 暂存 / 取消暂存 J / K 所选的 hunk（点行号挑出了行就只动那几行，同 hunk 行上的按钮：`gdMoveLines`）、A 暂存 / 取消暂存整个文件（`gdRowAction`）；已查看的提交里 `gdStageSide` 不放行所以不作用。Diff 里「到处可用」的键只剩 `?`（`answersIn`：F P ⇧P Z 在 diff 里不会碰网络，速查表也不列它们）。
- `keymap_diff_lines.go`（P4 续）：键盘逐行挑选——↑ ↓ 在 J / K 所选 hunk 的改动行（加 / 删，不停上下文行）间移动行光标，光标所在的行就是点行号挑出的行（写进同一份 `gdPick`），所以 Space 不用改；走到 hunk 尽头进入相邻 hunk；v 起一个范围（↑ ↓ 延伸，只在同一个 hunk 里；再按 v 结束并保留，Esc 先收范围、再按才还键盘给列表）；快照一换光标失效。⇧↑ ⇧↓ 不绑（窗口先当文本选区命令吃掉）。
- `shell.go` / `shell_tab.go`：一个仓库 = 一个 Shell（Git + Files 所需的那部分状态）及其作为窗口成员的生命周期接缝；`view.go` 是仓库内的三个视图（Changes / Commits / Files），没有页面栈。
- `frame.go`：三栏版面（侧栏｜标题带｜舞台）落点，侧栏主体按视图加 key；`viewTabs` 是直接铺在侧栏材质上的三行视图开关（2026-11-12 起，原页签条已退役）：一行一个图形加名称，选中的是整行铺满的侧栏选中色（`materialNavGroup` / `materialNavRow`，行高与圆角同树行），Changes 的计数贴行尾，行下一条细线，仍是名为 View 的单选组；侧栏不再有“仓库名 + 搜索 + 刷新”一行（2026-11-14）：搜索与刷新是标题带里侧栏开关右边的两颗按钮（`Window.sidebarSearchRefresh`，目标由 `Shell.sidebarTools` 按视图给：引用树或文件树；收起时点搜索先展开侧栏），搜索打开时 `sidebarSearchField` 才在视图行下画输入框；侧栏页脚 `sidebarFoot` = 仓库芯片 + Settings（原来的 "Fetched … ago" 搬进 Fetch 钮的提示 `fetchTip`）。
- `boundary.go`：从 Solco 复制来的代码原本跨出去调用的几个小边界，在这里用本应用的语义落地。

Git（复制自 Solco，随 `solco-gitkit` 演进）
- `git_service*.go`：Shell 一侧对 `gitworkbench` 的编排——快照缓存与后台刷新、提交事务、变更操作。
- `git_backend.go`：装到每个 `Runner.Backend` 的那一个 LazyGit `engine.Engine`（`SOLCOGIT_GIT_BACKEND=argv` 回到纯 argv 路径）；目前接管的能力见 solco-gitkit `engine/CLAUDE.md`。
- `git_commit_graph.go`：Commits 的路线图（2026-11-12 起整体换成 TanGit / LazyGit 的画法，无开关）：LazyGit getNextPipes 的管道集布局经 TanGit 移植（车道向左收拢），VS Code 风格画法——两像素线贴设备像素、底色光晕、三次贝塞尔 S 弯、带环圆点；槽宽有上限，每行文字起点随该行用到的车道；引用芯片仍用 `git_commit_chips.go` 的 `gitLaneColors`，车道色是自己的 `gitGraphColor`。
- `git_*.go`、`gd_*.go`、`surface.go`、`commit_surface.go`、`changes_panel.go`、`sidebar*.go`：Changes / Commits 的评审面（diff 行、行级暂存、图谱、ref 树、Stash/Reflog/补丁对话框、sequencer 状态条）。Changes 的 Unstaged / Staged 列表开了 MyGo 的 `ListState.DragSelect`（2026-11-18：按住一行拖过其它行即多选，⇧ 范围、⌘ 追加、边缘滚动都是框架自带）；选择里的文件夹行在动作里展开成窗格内它下面的文件（`choiceFiles`，窗格头的 Stage / Unstage、键位、右键菜单共用）；孤零零的一个文件夹不算选择（`pruneChoice`）；已知限制：文件夹行自己接住按下（点一下折叠 / 展开），所以拖动不能从文件夹行起手，只能从文件行起手拖过文件夹行。
- `git_undo.go`：Undo / Redo 的界面一侧（Repository 菜单，⌥⌘Z / ⇧⌥⌘Z；⌘Z 是 Edit 菜单的文本撤销，框架把它交给有焦点的输入框，视图收不到，所以不占用）：先读计划再出确认框写明将被撤销的动作，确认的是它的身份串，期间 HEAD 被别人动了就拒绝；底层是 solco-gitkit `reflog_undo.go`。
- `git_recovery.go`：Recovery 面板（Repository ▸ Recovery…，2026-11-12 决定第 (9) 条）：列出 Safety Journal 里可找回的丢弃 / 删除 / 删分支 / drop stash / Drop All / 应用补丁，每行 Recover（找回前内核重新校验，文件又变了就拒绝）；丢弃、删除、删分支、drop stash、Drop All 的确认框和应用补丁的文件选择框不再写「无法撤销」而指向这里；底层是 solco-gitkit `journal.go`。
- `git_conflict.go`：冲突编辑界面（Resolve Conflicts…：冲突文件右键菜单与合并横幅里的 Resolve…，2026-11-12 决定第 (10) 条）：占满内容栏的工作面（2026-12-06 起取代评审面，不再是弹层；Cancel / Esc 离开，手改过的 Result 先问），每个冲突块一张卡（Current | Incoming 两栏、Base 勾选展开、Current / Incoming / Both / Base 四个选择、上下文只留块前后两行），下方可手改的 Result（MyGo editor），Apply & Stage；选块会重写 Result，Result 被手改后块按钮停用、出现 Reset Result，残留标记时 Apply 停用；不能逐行合并的文件只给原因与整文件选择；底层是 solco-gitkit `conflict.go`。
- `git_command_log.go`：命令日志界面（Repository ▸ Command Log…，2026-11-12 决定第 (11) 条）：本仓库这次运行里做过的 git 命令，新的在前、默认不含读（Show reads 勾选）、点一行复制、Copy All（旧到新，可当脚本）、Clear 只清本仓库；日志是全应用共享的内存 `sharedCommandLog`，Runner 与共享 Engine 同写，不落盘、不进 applog。
- `git_history_ui.go`：历史改写界面（2026-11-12 决定第 (12) 条）：提交列表 ⌘ / ⇧ 多选（`pickCommit`）、右键菜单的 Squash / Fixup / Drop / Move Up·Down / Reword、Amend Staged Changes Into This Commit…、Cherry-pick N Commits…；一切先弹「预览」表（`PreviewHistory` 的结果，已推送的有警告、提示 ⌥⌘Z 可退回）再执行，冲突由内核中止并还原；单个提交的右键还有 Move Commits After This Onto（`rebaseFromMenu` → `confirmRebaseFrom` → `RebaseOntoFrom`）；两个被选中的提交还有 Compare the Two Commits（`compareTwoCommits` → `reviewCommitVs`：`git.pairBase` 与 `compare` 并用，快照来自 `CompareCommits`）。
- `git_patch_ui.go`：Custom Patch 界面（同一条决定）：提交审阅里整文件（文件菜单 Add File to Custom Patch）与按行（点行号，⇧ 连选、⌘ 追加、拖过；hunk 行 Add Hunk to Patch）两种选择，选择记在界面坐标里、执行时才用 `PatchSource` + `PatchLinesFor` 换成 Git 的行号（对不上即拒绝）；审阅顶部的 Custom Patch 条（Remove / Split / Move / Undo / Clear，Move 先选目标提交）；合并提交、stash、不在当前分支的提交不可用；换提交即清空选择。
- `git_courier_ui.go`：Change Courier 界面（2026-11-12 决定第 (13) 条）：Send to Worktree 面板——来源是 Changes 的文件菜单（整文件）、已选行 hunk 行上的 Send…、提交审阅 Custom Patch 条上的 Send…；目标是同一仓库的其它 worktree（单选列表，换目标即对新目标重新预检，旧答案作废）；预检不干净时给 Git 的原话且 Send 不可点；Move 复选框：成功后从源丢弃（仓库整文件 / 暂存之外的行 / 提交里 Remove），有暂存的文件或行不提供并说明；补丁面板打开时一次做好，预检与送达用同一份文本。
- `gd_moved_test.go` / `gd_diffstat.go` / `git_stash_lines_ui.go` / `git_commit_filter_ui.go`：2026-11-12 决定第 (14) 条的四项界面——移动行高亮（`gdLineCell` 用移动色而非增删色、悬停提示 “Moved to / from line N”，结果按 `gdFile` 记住、随 `resetDerived` 清空；View 菜单 “Highlight Moved Lines” 开关，默认开，设置里存反向的 `hide_moved_lines`）、文件行上 +N −N 旁的五格比例条（`gdStatBlocks`：有新增必有绿、有删除必有红、同数同格）、行级 stash（hunk 行上的 “Stash N Lines…”，N 是该文件里选中的全部行；问一句预填的说明；已暂存 / 未跟踪 / 暂存侧不可用并说明原因；对话框开着时仓库换了就拒）、提交过滤（列表头的 Filters 弹层：Path / Since / Until / Current branch only，点 Apply 才由 Git 查，结果在 `cfilter.commits`；文字搜索在其内再筛；筛选中的列表只画圆点；仓库刷新时重查，换仓库与 reveal 时清除）。
- `commit_tree.go`：Fork 的 File Tree——提交评审里 Diff | Tree 切换，按提交看整棵树（读 `ListTree`/`ReadBlob`，只读）。
- `git_clean_state.go`：干净仓库的中心（2026-11-16 用户定：Changes 的空状态与有改动时同一套布局，不再是另起一页）——文件列表栏照常在、两个分区（Unstaged / Staged）为空各带一行淡字，中心是所有空 diff 共用的 `gdEmptyPanel` 横幅：“Working tree clean” + 分支与上游一句话（`upstreamSummary`）+ 紧随其后的那一个动作（Push / Pull / Merge… / Publish Branch / Fetch）；原来的 Recent Commits 与 View All Commits 归 Commits 视图。
- `multi_push.go`：Push Multiple…——一次推多个分支与标签（`ReadPushOffer`/`PushMany`），分叉的标为受阻，永不强推。
- `image_compare.go`：图片改动的 2-up / Swipe / Onion 对比，画在已解码位图上。

Files
- `page_files.go`、`right_panel*.go`、`files_*.go`：Files 视图——忽略感知的树、原生预览分级（2026-11-08「Files preview: native first」，与 Solco 同一份：`files_markdown.go` 的 `planPreviewTier` 把文本/代码交 `ui/editor`、≤ 2 MiB 的 Markdown 交 MyGo `ui/markdown`（Rendered | Source 一键切换，默认 Rendered；长文档由 `files_markdown_rows.go` 分行，`files_markdown_find.go` 管 ⌘F 查找，`files_markdown_html.go` 把原始 HTML 译成 Markdown 块，`files_markdown_rich.go` 画数学与 Mermaid）、≤ 1 MiB 的 SVG 画出来（Image | Source）、PNG/JPEG/GIF/WebP/BMP 原生解码；只有 AVIF/ICO 经 `files_webview.go` 里 Go 现拼的几百字节页面，底色 `filesWebviewFill` = 窗口画布）、起始页、搜索、文件操作；Quick Look / Copy Path / Reveal in Finder 由 `files_ops.go` 的 `filesPathItems` 给所有文件表面（树行、正文右键、Actions 菜单）。
- `files_edit.go`（2026-11-13 决定第 (1)(2) 条，E1）：Files 里的就地编辑——文件默认只读，头部铅笔图标钮开关编辑（`fileEditState`，随预览文件重置）；⌘S / Save 原子写盘（同目录临时文件 + 重命名，保留权限与换行，符号链接写到仓库内的目标）；Revert / Reload from disk；有未保存编辑时切文件、做会写仓库的 Git 操作（`dirtySafeOps` 之外的都问）、退出、移除仓库前先问（Save and Continue / Discard Edits / Cancel）；重命名 / 删除含脏文件的路径直接拒绝；`syncEditedFile` 随每次快照比对磁盘：干净缓冲区静默重载，脏缓冲区只出 Reload from disk / Keep mine 条且 Save 拒绝。编辑器自己不跑 git；截断 / 非 UTF-8 / 非文本不可编辑；未实现：自动保存设置、Compare…、另存为、LSP、⌘P、终端（E2–E5）。
- 快开的 ⌘↵ / ⌥↵（2026-11-13 用户定：⌘↵ = 在 Files 树里定位，⌥↵ = 在 Finder 里显示，↵ 仍是定位并打开）：`Shell.locateFile` 切到 Files、展开上级目录、把「Changed」切回「All」、清掉树搜索，`rightPanel.locateFlash` 让它先闪一下找色（`gitFlashFor`，与被定位的提交同一套；`sidebarTreeSpec.Flashing`）再落定，`rightPanel.located` 让该行穿更强的选中色（`sidebarTreeSpec.Located` → `SidebarSelectStrong`，与已打开文件的柔和选中色区分；定位到的恰是打开的文件时仍是后者）、`locateScroll` 让它滚进视野一次；打开任何文件都会清掉 `located`；⌥↵ 走 `openExternalPathParent`。
- `quick_open_match.go`（E2 补）：快开结果行的匹配高亮——重放 `filesview.MatchFiles` 的逐词规则（名字前缀 / 名字子串 / 路径子串 / 名字子序列 / 路径子序列）得出命中的字节区间，Files 行标出名字与目录里命中的字符、Text 行标出命中行里的查询，颜色同 Markdown 查找标记；大小写折叠改变字节数的路径不标。
- `files_edit_more.go`（E1 遗留）：自动保存（`Workbench.AutoSave`，默认关；每帧 `autoSaveTick` 看缓冲区版本，停手 1 s 后 `autoSaveFire` 静默写盘，Git 操作进行中顺延重试，磁盘被改写 / 文件已不在时不写）；Compare…（磁盘被改写的横条上第三个按钮：把磁盘文本放进编辑器的 `DiffBase`，槽沟标出差异，Done / Keep mine / Reload 之后还原 HEAD 的槽沟；不自造 diff 视图）；Save As…（⇧⌘S 与「文件已不在」横条上的按钮，原生保存面板 → `saveAsTo`：仓库内写好后刷新 Files 树并打开它（面板给的路径可能经符号链接：`underRoot` 连候选路径一起解析，按仓库里的真实路径打开）、旧缓冲区算已存，仓库外只存副本、缓冲区不动，同一路径把被 Git 删掉的文件写回；写盘用 `writeAtomicOpt(create)`）。
- `files_lsp.go`（2026-11-13 决定第 (4) 条，E4）：Files 里的语言服务器只读能力——每个仓库一个 `lsp.Manager`（`lspState`，Shell.Close 时有序结束）；缓冲区是真相：每帧比一次 `Buffer.Version`，变了等 250 ms 静止把整份文本交给 Manager；发给服务器的版本 = 缓冲区版本 + 本文档的基数（新缓冲区——换文件、整个重建——基数抬高，LSP 版本永远递增）；诊断带版本回来 → `SetDiagnostics`（过期的由编辑器自己挪）；`OnHover` / `OnDefinition` 在 UI 道发起、请求在别处跑、结果回 UI 道并核对缓冲区版本；定义在仓库内走 `revealFileAt`、仓库外只 toast 一句；页脚一行（没装 / 启动中 / 反复崩溃后关闭 / 运行时的错误与警告计数，点它跳到下一个问题）；Settings 的语言服务器清单（`languageServers`，5 s 缓存，测试可固定）。
- `files_lsp_edit.go`（E5）：语言服务器的写能力——补全（`OnCompletion`，请求前先把缓冲区此刻的文本交给服务器，答案带版本、文本已变就丢；编辑器一次替换一段，取多数条目共有的起点、其余丢掉）、格式化（缓冲区里的一步撤销、不写盘；⌥⇧F 或右键；macOS 会在按键之后再把 ⌥ 字符 “Ï” 当文本送进来，`lspState.dropText` 让它被吞掉，否则缓冲区版本变了、格式化答案被当作过期丢弃）；服务器的改动（格式化、重命名对打开缓冲区）落下后关掉补全列表（`applyServerEdits` 里 `ShowCompletions(0, nil)`），列表的起点与过滤属于被改写前的文本、重命名（F2 或右键 → 共用文本对话框 → 服务器答复 → 先检查：会碰仓库外的文件一个也不写；打开的文件有未保存编辑就弹 Save All and Rename / Cancel；应用时先读好所有已关闭文件再写，已关闭的走 `writeAtomic` 原样字节（保留 CRLF），打开的走缓冲区一步撤销、保存仍归用户）；服务器没有该能力就不进菜单也不发请求；只在编辑模式。保存时自动格式化（`Workbench.FormatOnSave`，默认关，Settings → Editor 里的开关）：只管 ⌘S 与 Save 按钮（`saveRequested`），先格式化、答复后再写；服务器慢（5 s）/失败/没有该能力/文本在等待中又变了，都照原样保存、从不拦住保存；「改前先保存」的几张表仍按缓冲区原样写。
- `files_git.go`：Files 比 Solco 多出的 Git 层——Changed | All、M/U 标记与文件夹点、槽边改动条（对照 HEAD）、Plain | Blame、History、底栏图例；全部读自 git 快照/blame/cat-file。

UI kit（复制自 Solco；`scripts/kit-parity.sh` 列出与 `../solco` 的差异）
- `theme.go`、`design_system.go`、`ds_components.go`、`components.go`、`controls.go`、`gorex_style.go`、`icons.go`、`tooltip.go`、`motion.go`、`constants.go`、`list_nav.go`、`dialogs.go`、`code_theme.go`、`chrome_parts.go`、`script_actions.go`、`workbench_ui.go`、`page_common.go`、`page_settings.go`：token、控件、图标、提示、动效、列表键盘导航、设置页等共享部件。改视觉先改 token 或共享默认，不在业务组件上 inline 覆盖。侧栏没有自己的底色（vibrancy 透出来），放在它上面的控件（视图三行、Files 的 Changed | All、搜索的 Files | Content）一律用 `ds_components.go` 的 `materialFace` 一族——选中是侧栏选中色的一层淡墨、悬停是侧栏悬停色，不是 `segmentedTrack` 那种不透明的白槽；`segmentedTrack` 只留给画布上的控件。（`ds_components.go` 的 `splitHandle` 带握把；`sheetFooter` 是 Push / Quick Open / Quick Launch 共用的 sheet 脚：左边淡色提示，右边操作）

测试（无原生窗口，直接驱动 Window/Shell 模型；后台结果进队列，由测试线程排空）
- `testutil_test.go`：共享夹具（真实临时仓库 `gitFixture`、`newTestWindow`、`uiPump`、`settle`、`saveEvidence`）。
- `window_nav_test.go`：Back/Forward 的合同——历史栈（记录、去重、回退后新去处丢前方、上限、移除仓库折叠）、跨仓库与视图往返且不自己再写历史、Commit 编辑器拦住、按钮真点、位置（侧栏带右缘 → 收起后落在侧栏钮旁，内容让位）、View 菜单随历史启停。
- `window_foot_test.go`：页脚仓库芯片在侧栏最下方并向上弹出、收起时才在标题带里、侧栏滑动的几帧里只有一颗芯片画下拉（否则同一滚动状态绑两次会崩）、Fetch 钮提示带 "Fetched … ago"。
- `window_test.go`：仓库/最近/外部链接（含 view=changes 带文件时在 Changes 里选中）/Quick Launch/设置规范化的回归；首帧的分支芯片不说 Detached HEAD；Theme 偏好映射到框架的 theme source。
- `files_markdown_test.go`：预览原生优先合同——每种文件的分级归属、Markdown 渲染⇄源码切换且不重读（Source 仍带对 HEAD 的槽边）、搜索命中落在 Source、链接只放行该放行的、图片只读仓库里且有像素预算、主题随外观只换一次、AVIF/ICO 整页只有几百字节且底色 = 窗口画布、设置里没有旧的 Rich file preview 开关；设置 SOLCOGIT_EVIDENCE 时落下 Markdown 渲染的 PNG；各条都做过变异检查。
- `log_privacy_test.go`：日志合同——打开仓库、跑一次 Git 操作、收到一条被拒的链接后，默认级别的日志有操作名与仓库数，没有仓库路径/目录名/文件名/链接参数（抓取本身也被断言）。
- `quick_commit_test.go`：空闲提交条上第一次点击 Commit 就打开提交对话框（按钮 KeepFocus；去掉则红：按下展开表单、按钮换了父级，松手落空）。
- `staged_pane_test.go`：Staged 列表的高度——分隔条真的改它（旧的 Height 被 Grow 的 0% basis 吞掉，两个列表等分）、一个暂存文件不把 Unstaged 行挤到 Staged 头后面。分隔条逐像素跟手、上下都动（旧版从列表从未有过的存高度起拖，头一段拖动无效）、双击回默认；拖过之后 Staged 列表按用户高度站住，没拖时仍按行数封顶。五条拖拽缝（侧栏宽、Changes 两栏、历史/差异、文件导航、终端抽屉）共用 `ds_components.go` 的 `splitHandle`（8 pt 抓取带、居中发丝线、悬停/按住变 TextMuted、双击复位），不再各画各的。
- `zero_stats_test.go`：零不上屏——`gdStatText`（+/- 统计只写非零的一侧）、分区标题的零计数不画、整屏没有恰好是 "0" / "-0" 的文字；`countBadge` / `neutralCountBadge`（`ds_components.go`）是所有数字角标的唯一药丸（分区计数、领先/落后、“+N”折叠与隐藏提交）。
- `pane_sizes.go`：拖拽缝的尺寸记忆（`loadPaneSizes` 新仓库带上次尺寸、`splitFinished` 一次拖拽或双击复位结束的瞬间、`savePaneSizes` 四个尺寸一次写回 `window.panes`，未动过的存 0）；`pane_sizes_test.go`：拖完才写（途中不写）、下一个窗口按存值站、双击清掉、越界被夹住，短历史得短提交列表（用户拖过则保持其高度）。
- `band_tools_test.go`：搜索与刷新在侧栏开关右边、Back 在其后；侧栏里没有仓库名一行；收起时点搜索先展开侧栏；最窄侧栏装得下带里的按钮。
- `view_tabs_test.go`：侧栏三行视图的合同——Changes / Commits / Files 自上而下三行、整行宽、名称在 200/252/400 三种侧栏宽度下都画出；Changes 的三位数计数贴行尾且完整；选中是侧栏选中色的一层淡墨整行铺满、不是白纸（明暗两种外观），Files 树的 Changed | All 与搜索的 Files | Content 同样；点、方向键、悬停淡墨与提示（名称 + 计数 + ⌘1–3）。
- `git_commit_graph_test.go`：路线图的合同——布局（线性、分叉/合并、车道收拢、多尖端与窗口外的父、分支线色沿线不变）、几何有界（槽宽不超上限、每行宽度随该行用到的车道）、画法（点与线真的画在车道上、车道之外是纸）、真实合并仓库经真实读取后画成两车道并渲染；变异（丢颜色传递、关掉收拢、合并标记）各自变红已核对。
- `git_undo_test.go`：先问后动（确认前 HEAD 不动）、确认期间 HEAD 被动过则拒绝、没有可撤销时只给提示、Repository 菜单两项带 ⌥⌘Z 系加速键（不占 Edit 菜单的 ⌘Z）且各开对应确认。
- `git_recovery_test.go`：丢弃 + 删除后列表有对应条目且新的在前、Recover 放回内容、确认框指向 Recovery、Repository 菜单有 Recovery…、删掉的分支与 drop 的 stash 一并找回、应用的补丁与清空的 stash 一并找回。
- `git_conflict_test.go`：真实合并冲突上的打开、点 Incoming 改写 Result 且 Apply 前不落盘、手改锁块与 Reset Result、Apply 暂存、残留标记时不能 Apply、一方删除只给整文件选择、Recovery 重开冲突；`SOLCOGIT_EVIDENCE` 保留 PNG。
- `git_command_log_test.go`：丢弃后表里有写命令且默认不含读、Show reads 后读也出现、Copy All 旧到新每命令一行、Clear 只清本仓库、Repository 菜单有 Command Log…；SOLCOGIT_EVIDENCE 落 PNG。
- `git_compare_commits_test.go`：⌘ 选两个不相邻的提交后右键首项是 Compare the Two Commits，审阅的是两者之间的差异（`DiffBase` 为 base..hash，c3/c4 之间的文件而非较新提交与其父之差），标题条写明方向，Back to Commit 退回单个提交；选一个或三个时没有这一项。
- `git_rebase_from_test.go`：提交右键 Move Commits After This Onto → 选本地分支 → 先确认（确认前日志不动）→ 所点提交之后的提交落在目标分支上、该提交及之前离开当前分支。
- `git_ignore_ui_test.go`：未跟踪文件的行菜单有 Add to .gitignore / Add to .git/info/exclude，选后写对应文件、文件从变更列表消失、本机排除不碰 .gitignore；已跟踪文件没有这两项。 Files 树里同样：只有未跟踪的文件才出这两项（`TestFilesTreeOffersIgnoreOnlyForUntrackedFiles`）。
- `git_fixup_ui_test.go`：Rewrite History 的 Create Fixup Commit…（需暂存内容，没有则灰）与 Squash Fixups From Here…（确认后 fixup 提交折进目标，日志少了对应几条）。
- `git_discard_all_test.go`：Actions 的 Discard All Unstaged Changes… 与 Delete All Untracked Files…（先确认；已暂存内容保留）。
- `git_stash_modes_test.go`：Actions 的 Stash Staged Changes / Stash Changes, Keep Staged（无暂存则灰）。
- `git_commit_authors_test.go`：提交面板的 Co-authors 字段（`;` 分隔，写成 trailer）与 Amend 时的 Reset author。
- `git_hide_untracked_test.go`：Actions 的 Hide Untracked Files（会话级勾选）同时从列表和 diff 卡片里去掉未跟踪文件，再选一次恢复；全是未跟踪时中心给出 Show Untracked Files。
- `git_reset_menu_test.go`：提交右键 Reset Current Branch to Here 的 Soft / Mixed / Hard 先确认（确认前 HEAD 不动）、再挪分支，仓库分别是已暂存 / 未跟踪 / 文件被删。
- `git_history_ui_test.go`：先预览再改写（Drop / Squash / Fixup / Move / Reword / Amend / Cherry-pick N）、取消不动仓库、预览拒绝成 toast、已推送警告、冲突的改写被中止且仓库原样、改写可由 Undo 退回、⌘ / ⇧ 多选规则；SOLCOGIT_EVIDENCE 落 PNG。
- `git_patch_ui_test.go`：选择规则（点选 / ⌘ / ⇧ / 整文件被行选收窄 / 换提交清空）、合并 / 他分支提交不可用、Remove / Split / Move / Undo 的结果与选择一致、改名文件的按行移除、冲突与对不上时仓库原样；每条规则做过变异检查。
- `git_courier_ui_test.go`：文件送达后在目标里是未暂存改动、源不变；Move 整文件（含未跟踪）与行；有暂存的文件 / 行可送不可移；对不上时不能送；换目标重新预检；没有其它 worktree 时给原因不开面板；提交里 Custom Patch 的选择送出并 Move（从提交里移除）；每条规则做过变异检查。
- `gd_moved_test.go` / `gd_diffstat_test.go` / `git_stash_lines_ui_test.go` / `git_commit_filter_ui_test.go`：移动行用移动色、悬停提示方向、开关关掉后一个移动色像素都不剩；比例条的格数规则与文件行上真有一条；跨 hunk 选行后点 “Stash N Lines…”，stash 只含选中行、仓库只少这些行，已暂存 / 未跟踪 / 暂存侧不提供并说明原因，过期对话框被拒；Filters 弹层里填路径点 Apply 只剩 Git 答复的提交且画出来的行也只剩它们，文字搜索在其内，当前分支 / 被隐藏分支 / 错误日期保留旧列表 / 历史前进后重查 / reveal 清除。
- `window_menu_test.go`：应用菜单合同——About 之后才是 Check for Updates…（main 接上更新器才有，每次重装菜单拿新菜单项），Settings… 与 Quit 不丢。
- `window_repositories_test.go`：仓库下拉与管理的合同——chip 始终是当前仓库；搜索（过滤、↑↓、↵ 切换并刷新、无命中时 ↵ 什么也不做）、最大高度与滚动、行右键移除、设置里的排序/移除/Add Repository…（添加不抢前台）、下拉与设置里的行都能拖到另一行的位置（`dragRepositoryRow`/`dropRepository`；新切片不原地改，正在遍历的视图不会见到同一仓库两次；前台仓库不变）、每一种打开方式都加入清单、旧版 `tabs` 键读成仓库、清单上限、共享图标按钮是 Tab 停靠点。
- `window_landing_test.go`：冷启动经链接落点——首读之后列表顶上是被点名文件的卡，内容分批读到后也不动，过了揭示窗口选中行仍是它。
- `window_polish_test.go`：首读之前侧栏说 Reading references… 而不是五个 0；外部改动直接读到、没有「Files changed on disk」提示；窄卡不画 Viewed 框；提交计数按单复数（1 commit）；欢迎页的两句话各占一行。
- `clean_state_layout_test.go`：干净仓库与有改动时文件列表栏同一 X、中心横幅在列表右侧、没有 Recent Commits / View All Commits 的独立页；领先时中心给 “Push 1 commit” 与 “↑1 ahead of origin/main”；变异（干净时丢掉列表栏）必红。
- `ui_polish_test.go`：2026-11-16 界面打磨批次——侧栏开关 / Split / Unified 三个框形图标各不相同（Unified 不再是上下分割的框）、引用分组头带自己的图标且标题与行标题同一 X、`middlePath` 从中间收短并保留最后一级（按字符数计，不按字节）、作者列在 760–900 的中心只剩头像（名字在提示里）、设置滚动区随窗口增高（460 起，到 720）、点开提交时只有提交条的一处「Reading commit…」；每条规则做过变异检查。
- `refresh_freshness_test.go`：2026-11-16 「窗口拿到焦点、以及开着的每个节拍里就重读」的合同——终端里新建的分支 / 提交 / 文件不必 ⌘R 就出现（`Window.onWindowFocus` → `refreshGitOnActivation`：快照 + 引用与提交图 + Files 静默重读；节拍 `pollGit` 每 `refsPollEvery`=30 s 重读引用）、两秒内的焦点来回只读一次、有 Git 操作在跑时不抢读、Files 的重读不先清空列表（不 bump `filesGen`）；每条规则做过变异检查。真实窗口的 `OnFocus` 在 `AttachWindow` 里接线。
- `focus_fetch_test.go`：2026-11-16 「窗口回来时距上次 Fetch 超过 10 分钟就静默 fetch」的合同——`Window.onWindowFocus` → `fetchOnActivation` → `quietFetch`：FETCH_HEAD 新鲜则不 fetch、同一仓库不并发、Git 操作 / 提交中不插手、失败静默、设置「Fetch when you return」（`workbench.no_fetch_on_focus`）关掉就不 fetch，落地后重读引用与提交图；变异：去掉 10 分钟门槛 / 忙时守卫 / 设置开关各有一条红灯。
- `ref_cap_test.go`：2026-11-16 引用列表每组最多画 `gitRefRowCap`=100 行、其余收在「Show N more」一行（点开只展开该组，`gitRefsAll`）、收起的文件夹只算一行、搜索画全部命中；变异：数量算错（负数）、搜索也封顶各一条红灯。
- `list_focus_ring_test.go`：2026-11-16 侧栏列表行与分区标题被键盘走到时画蓝色焦点环（内缩 `treeRowRingInset`），鼠标点选不画环；变异：关掉行 / 标题的环各一条红灯。
- `window_render_test.go`、`files_evidence_test.go`：与设计稿逐屏对照的 PNG 证据（设置 `SOLCOGIT_EVIDENCE` 才落盘）。
- `terminal_solco_test.go`：终端归属的合同——默认是抽屉；选 In Solco 后 ⌃` / 按钮 / View 菜单项把仓库根交给 Solco 且不开抽屉；Solco 没装就说明、不悄悄退回抽屉；设置页的二选一写进偏好、菜单项与按钮随之改；去掉归属判断 / 没装时回退 / 换目录三个变异必红。
- `terminal_drawer_test.go`：shell 在仓库根起、包装层的 pid 就是 shell 的 pid、Close / Restart 无进程直接结束有进程先问（Cancel 不动、确认才杀进程）、移除仓库有进程先问、shell 退出后显示退出码；取不到终端库时整组跳过；去掉询问 / Dir / pid 文件三个变异检查必红。
- `quick_open_test.go`：Files 排名与 ↵ 打开、名字命中先于文件夹命中、空输入列最近打开的与无命中说明、Text 落在命中行与不足两字不搜、切标签保留输入、无仓库时落在 Repos；预览 / 排名 / ↵ 打开做过变异检查。
- `files_edit_test.go`：默认只读与铅笔、原子写盘（CRLF / 权限 / 无残留）、符号链接与仓库边界、写失败不动原文件、Git 写操作与切文件前先问（Cancel / Save / Discard 三条路）、磁盘被改写的三种处理与 Save 自查、不可编辑的文件、退出与移除仓库的确认、重命名 / 删除拒绝；每条规则做过变异检查。
- `files_lsp_test.go`：E4 的合同——打开 Go 文件后行内诊断与页脚计数（点计数跳到问题）、干净文件写「No problems」、没装服务器的文件页脚说一句且不弹错误、编辑静止后整份文本才发出且诊断随之更新、保存前先交文本再通知 didSave、换文件服务器收到 didClose、悬停显示服务器的话且文本已变的过期答案被丢弃、定义在仓库内落到 Files 的那一行那一列（UTF-16 → 字节）而仓库外只说一句、没装服务器时跳转定义有解释、Settings 列出找到 / 没找到的服务器。变异检查：页脚不计数、保存不先交文本、悬停不比版本，对应测试必红。
- `quick_open_test.go` 的 ⌘↵ / ⌥↵ 用例：⌘↵ 关面板、不换已打开的文件、行被标记且目录展开、Changed 切回 All、滚动只做一次，打开别的文件后标记消失；⌥↵ 把那一行的路径交给 Finder 且什么都不打开。变异检查：⌘↵ 改成打开、滚动不清、不切回 All、⌥↵ 改成定位，对应测试必红。另有 `TestTheLocatedRowReadsApartFromTheOpenFile`：定位行先闪、落定后与打开文件在像素上不是同一个底色（去掉 `Flashing` / `Located` 分支必红）。
- `quick_open_test.go` 的标记用例：每类命中（名字 / 子序列 / 文件夹 / 多词 / 大小写）标出的正是命中处，折叠改变偏移的路径不标，行带着自己的标记并画出来。
- `terminal_drawer_test.go` 的退出用例：空闲 shell 不拦退出、有进程在跑时 ⌘Q 弹「Quit with a running process?」、Cancel 什么都不动、Quit Anyway 才退（`Window.QuitNeedsAsk` / `BusyTerminals`，`main.go` 的 OnBeforeQuit 用它）。
- `files_edit_more_test.go`：自动保存默认关且开了之后静默写盘、Git 忙时顺延、磁盘被改写不写；Compare… 的 DiffBase 与还原；Save As 仓库内 / 仓库外 / 同一路径 / 覆盖已有文件 / 经符号链接指向仓库的路径（也要列进 Files 树）。变异检查：自动保存忽略开关（两处守卫都去掉才红）/ 忽略 Git 忙、Compare 不还原、Save As 仓库内不标已存、`underRoot` 不解析候选路径、Save As 后不刷新 Files 树，对应测试必红。
- `files_edit_more_test.go` 的未保存圆点用例（`TestTheOpenFilesTreeRowCarriesAnUnsavedDot`）：打开的文件缓冲区有未写入的编辑时，Files 树里那一行带一个圆点（`filesUnsavedDot`，名字 “Unsaved changes”），保存后消失；去掉判断必红。设置页顺序见 `files_lsp_test.go` 的 `TestSettingsPutsEditorAndLanguageServersAfterAppearance`（调回旧顺序、或把滚动区压矮到 Editor 组掉到 Done 之下，必红；滚动区 460 高度已够让整个 Editor 组在第一屏，所以高度没动）。
- `files_lsp_edit_test.go`：E5 的合同——补全列出条目且不列需要 import 的、文本已变的答案丢掉、只读不发请求、格式化一步撤销且不写盘、重命名原样改已关闭文件（CRLF 与整词）且缓冲区一步撤销、有未保存编辑时先弹表（取消什么都不动、保存后一并改）、碰仓库外的重命名不写任何东西、没有能力不发请求、F2 / ⌥⇧F 的路由、⌥⇧F 后紧跟的 “Ï” 文本被吞（去掉 `dropText` 必红）。格式化会关掉打开着的补全列表。变异检查：补全不比版本、重命名不查仓库外、脏缓冲区不弹表、已关闭文件按 LF 写、保存时格式化忽略开关或应用过期的格式化，对应测试必红。
- `keymap_test.go` / `keymap_arrows_test.go`：2026-11-16 键盘 P1 的合同——键位表自洽（同上下文内键不重复、不被「到处可用」的键盖住、字母键不带 ⌘ ⌃ ⌥、每个上下文都有速查）；列表有焦点时 F / P / ⇧P 真的 fetch / pull / push（带裸远程的真实仓库，每步等上一个操作结束）、`?` 打开当前上下文的速查、`/` 打开该列表的搜索；输入框取走文本时 f p z ⇧P ? 全部只是文字；diff 有焦点时 F 什么也不做；J K 在 Commits / Changes / References 里走行、在 diff 里跳 hunk；↑↓ 在 Commits 与 Changes 列表里走行且审阅跟着走；Enter 进 diff、Esc 回列表。变异：去掉绑定、去掉光标、列表不可聚焦、J K 绑定、Enter / Esc 各一条、字母键漏进 diff，各自变红已核对。
- `keymap_changes_test.go`：P2 的合同（真实临时仓库）——Space 暂存光标文件 / 在 Staged 列表取消暂存 / 作用于多选的每个文件、A 暂存整个列表、D 先弹删除确认且文件未动、I 只给未跟踪文件写 .gitignore、S 开储藏单、C 之后键入进主题输入框、⇧A 勾 Amend、已查看提交里这些键不作用。
- `keymap_history_test.go`：P3 的合同——Commits 的每个键开出与右键菜单同一个确认框 / 预览表 / 对话框；Space 真的把 HEAD 切到光标提交所在的分支；多选时单提交键不动、D 的预览表列出整批；引用树的键作用于光标行（登记表被拿掉即变红）、在当前分支上不作用。
- `keymap_diff_test.go`：P4 的合同——没选 hunk 时 Space 不动；J 选到某文件首个 hunk 后 Space 只暂存它（另一个 hunk 仍未暂存）；点行号挑出的行 Space 只暂存那一行；A 暂存整个文件；diff 速查表只列 diff 自己答的键。
- `keymap_diff_lines_test.go`：逐行挑选的合同——↓ 挑出下一个改动行、Space 只暂存那一行；v + ↓ ↓ 画出三行的范围，↑ 收回一行，Space 暂存范围；Esc 先收范围、第二下才离开 diff；↓ 过 hunk 尽头进入下一个 hunk、↑ 回去；diff 速查表列出这些键。
- `gd_shortcuts_test.go`：Changes 视图的单键快捷键（⌥Z；J / K 已改为只在列表/diff 有焦点时生效，见 keymap_test.go）在提交主题输入框取走文本时让路——键入 jk 与 macOS 随后送来的 “Ω” 都进输入框、⌥Z 不切换换行；输入框之外 ⌥Z 照常切换。
- `files_git_test.go`、`commit_tree_test.go`、`multi_push_test.go`、`image_compare_test.go`：2026-11-07「Solco Git」决定里 Files 一节、按提交看整棵树、多引用推送、图片对比的回归防线。

[PROTOCOL]: 变更时更新此头部，然后检查 ../../CLAUDE.md
