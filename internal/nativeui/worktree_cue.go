package nativeui

/**
 * [INPUT]: git_service.go 的 s.git.root / s.git.worktrees（ListWorktrees，第 0 项是主工作树）、window_repositories.go 的 OpenRepository、design_system.go 的 StatusColor / StatusBackground、tooltip.go 的 tipped
 * [OUTPUT]: Shell.linkedWorktreeOf（当前根是不是某仓库的链接工作树；是则给出主工作树）、Shell.worktreeChip（标题带分支钮旁的「Worktree · ‹ 主仓库名」信息色胶囊：说明「这是 Worktree」，点一下回到主工作树）、sameDir（按文件身份比目录，不被符号链接或大小写骗）
 * [POS]: 切到 Worktree 后界面要自己说清「我在 Worktree 里、从哪来、怎么回去」（2026-12-09 用户要求）；侧栏 Worktrees 分组里当前这一行用 current 标出
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

// sameDir reports whether two paths are the same directory.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ia, err := os.Stat(a)
	if err != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ia, ib)
}

// linkedWorktreeOf says whether the open root is a linked worktree, and which
// worktree is the repository's own (Git lists it first). A bare main has no
// working directory to go back to, so it counts as none.
func (s *Shell) linkedWorktreeOf() (gitworkbench.Worktree, bool) {
	if s.git == nil || s.git.root == "" || len(s.git.worktrees) < 2 {
		return gitworkbench.Worktree{}, false
	}
	main := s.git.worktrees[0]
	if main.Bare || sameDir(main.Path, s.git.root) {
		return gitworkbench.Worktree{}, false
	}
	return main, true
}

// worktreeChip sits beside the branch pull-down while the open root is a
// linked worktree: the info-toned pill says "Worktree" and names the
// repository it belongs to; a click goes back to that repository's own
// working directory (where its own branch is still checked out).
func (s *Shell) worktreeChip(c *ui.Context) {
	main, ok := s.linkedWorktreeOf()
	if !ok {
		return
	}
	t := c.Theme()
	tokens := designTokens(t.Dark)
	typ := Typography()
	fg := tokens.StatusColor(ToneInfo, t.Dark)
	name := filepath.Base(main.Path)
	tip := tNowf("A linked worktree of {0}.\nClick to go back to {1}.", name, tildePath(main.Path))
	chip := tipped(c, ui.ButtonBase(c.Key("band-worktree")).Height(Controls().RegularHeight).Padding(0, 9).Gap(5).
		Radius(Radius().Row).AlignItems(ui.Center).Shrink(1).MinWidth(0).Background(tokens.StatusBackground(ToneInfo, t.Dark)).
		Label(T(c, "Back to the main worktree")), tip)
	chip.Children(func() {
		ui.Icon(c, iconWorktree).Size(Controls().IconRegular, Controls().IconRegular).TextColor(fg).Shrink(0).PassThrough()
		ui.Text(c, T(c, "Worktree")).FontSize(typ.BodySmall).FontWeight(WeightSemibold).TextColor(fg).SingleLine().Shrink(0).PassThrough()
		ui.Icon(c, iconArrowLeft).Size(Controls().IconSmall, Controls().IconSmall).TextColor(fg.Alpha(0.75)).Shrink(0).PassThrough()
		ui.Text(c, name).FontSize(typ.BodySmall).FontWeight(WeightMedium).TextColor(fg.Alpha(0.85)).
			SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).MaxWidth(140).PassThrough()
	})
	if chip.Clicked() {
		if s.w != nil {
			s.w.OpenRepository(main.Path, "", "")
		} else {
			s.openExternalPathParent(main.Path)
		}
	}
}
