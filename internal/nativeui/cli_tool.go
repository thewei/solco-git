package nativeui

/**
 * [INPUT]: 依赖 internal/platform 的 FindBundledCLI / InstallCLI、window.go 的 notice
 * [OUTPUT]: 对外提供 Window.installCLITool（应用菜单 Install Command Line Tool… 的动作）：把包内的 solco-git 命令链到 /usr/local/bin（不可写则 ~/.local/bin），用一句提示说明装在哪、是否在 PATH 上
 * [POS]: 命令行入口（cmd/solco-git，solcogit:// 的另一个发件人）的安装接缝；只链接、不运行它，路径只出现在提示里、不进日志
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"log/slog"
	"path/filepath"

	"github.com/thewei/solco-git/internal/platform"
)

// Seams for tests: the packaged tool exists only inside the .app.
var (
	bundledCLI = platform.FindBundledCLI
	linkCLI    = platform.InstallCLI
)

// installCLITool is the app menu's Install Command Line Tool…: it links the
// bundled `solco-git` where a terminal finds it and says where.
func (w *Window) installCLITool() {
	src, err := bundledCLI()
	if err != nil {
		slog.Warn("command line tool not found", "err_class", "not_packaged")
		w.notice("The command line tool is part of the packaged Solco Git app")
		return
	}
	st, err := linkCLI(src)
	if err != nil {
		slog.Warn("command line tool install failed", "err_class", "other")
		w.notice("Could not install the command line tool: " + err.Error())
		return
	}
	slog.Info("command line tool installed", "on_path", st.InPath)
	dir := filepath.Dir(st.InstallPath)
	if st.InPath {
		w.notice("Installed solco-git in " + dir + ". Try: solco-git .")
		return
	}
	w.notice("Installed solco-git in " + dir + ", which is not on your PATH yet; add it to your shell profile")
}
