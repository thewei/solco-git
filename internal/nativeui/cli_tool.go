package nativeui

/**
 * [INPUT]: 依赖 internal/platform 的 FindBundledCLI / InstallCLI、window.go 的 notice
 * [OUTPUT]: 对外提供 Window.installCLITool（应用菜单 Install Command Line Tool… 的动作）：把包内的 solco-git 命令链到 /usr/local/bin（不可写则 ~/.local/bin），用一句提示说明装在哪；是否在 PATH 上不问本进程（应用的 PATH 是 launchd 的、几乎总是否），而是后台问一次终端会启动的登录 shell，结果回来后更新提示；从磁盘映像 / 隔离副本运行时拒绝（链接下次启动就悬空）；失败只说每个目录的简短原因，日志只记错误类别
 * [POS]: 命令行入口（cmd/solco-git，solcogit:// 的另一个发件人）的安装接缝；只链接、不运行它，路径只出现在提示里、不进日志
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"

	"github.com/thewei/solco-git/internal/platform"
)

// Seams for tests: the packaged tool exists only inside the .app, and the
// PATH a terminal starts with comes from a shell.
var (
	bundledCLI  = platform.FindBundledCLI
	linkCLI     = platform.InstallCLI
	terminalHas = platform.TerminalPathHas
)

// installCLITool is the app menu's Install Command Line Tool…: it links the
// bundled `solco-git` where a terminal finds it and says where.
func (w *Window) installCLITool() {
	src, err := bundledCLI()
	if err != nil {
		slog.Warn("command line tool not found", "err_class", "not_packaged")
		w.notice(tNow("The command line tool is part of the packaged Solco Git app"))
		return
	}
	st, err := linkCLI(src)
	if err != nil {
		slog.Warn("command line tool install failed", "err_class", cliErrClass(err))
		if errors.Is(err, platform.ErrUnstableLocation) {
			w.notice(tNow("Move Solco Git to the Applications folder and open it from there, then install again"))
			return
		}
		w.notice(tNowf("Could not install the command line tool: {0}", err.Error()))
		return
	}
	slog.Info("command line tool installed", "on_path", st.InPath)
	dir := filepath.Dir(st.InstallPath)
	if st.InPath {
		w.notice(tNowf("Installed solco-git in {0}. Try: solco-git .", dir))
		return
	}
	// This process' PATH is the app launcher's, not a terminal's: ask the
	// shell a terminal would start (off the UI lane; it can take a moment).
	w.notice(tNowf("Installed solco-git in {0}. Checking your terminal's PATH…", dir))
	check := func() {
		onPath, ok := terminalHas(dir)
		w.onUI(func() {
			switch {
			case onPath:
				w.notice(tNowf("Installed solco-git in {0}. Try: solco-git .", dir))
			case !ok:
				w.notice(tNowf("Installed solco-git in {0}. If a terminal does not find it, add that folder to your PATH", dir))
			default:
				w.notice(tNowf("Installed solco-git in {0}, which is not on your PATH yet; add it to your shell profile", dir))
			}
		})
	}
	if w.win == nil {
		check() // headless: no second thread to hop to
		return
	}
	go check()
}

// cliErrClass is the kind of failure, for the log: never the paths in it.
func cliErrClass(err error) string {
	switch {
	case errors.Is(err, platform.ErrUnstableLocation):
		return "unstable_location"
	case errors.Is(err, platform.ErrFileInTheWay):
		return "file_in_the_way"
	case errors.Is(err, fs.ErrPermission):
		return "permission"
	}
	return "other"
}
