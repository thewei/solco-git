package nativeui

/**
 * [INPUT]: git_service.go 的 s.git.root / s.git.worktrees（ListWorktrees，第 0 项是主工作树）、window_repositories.go 的 OpenRepository、design_system.go 的 StatusColor / StatusBackground、tooltip.go 的 tipped
 * [OUTPUT]: Shell.linkedWorktreeOf（当前根是不是某仓库的链接工作树；是则给出主工作树）、Shell.worktreeChip（标题带分支钮旁的「Worktree · ‹ 主仓库名」信息色胶囊：说明「这是 Worktree」，点一下回到主工作树）、sameDir（按文件身份比目录，不被符号链接或大小写骗）、Window.repositoryTree（仓库下拉的树：仓库为根，它的工作树（已打开的与 Git 列出但未打开的）缩进挂在下面，工作树开在没打开的主仓库时补一个「未打开」的根）、Window.repositoryRow（树里的一行：├ └ 连线、工作树字形用信息色、当前行强调色底 + 左侧竖条 + 勾）、Window.worktreeCrumb（工作树当前时，仓库芯片显示「主仓库 › 工作树」）
 * [POS]: 切到 Worktree 后界面要自己说清「我在 Worktree 里、从哪来、怎么回去」（2026-12-09 用户要求，同日第二次：当前行不够醒目、仓库选择器要能看出工作树属于哪个仓库）；侧栏 Worktrees 分组里当前这一行用 current 标出并带 current / main 徽标
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"path/filepath"
	"slices"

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

// ---- the repository pull-down as a tree ------------------------------------

// repoNode is one row of the repository pull-down: a repository, or one of its
// worktrees hanging under it.
type repoNode struct {
	name, path, branch string
	id                 int  // the window's entry, when open
	open               bool // an entry of the window
	current, dirty     bool
	worktree           bool   // a linked worktree of parent
	parent             string // the repository a worktree belongs to
	level              int    // 0 repository, 1 worktree
	last               bool   // the last worktree under its repository
	changed            int
	ahead, behind      int
}

// repoNodeOf is the row of the open entry i.
func (w *Window) repoNodeOf(i int, labels []string) repoNode {
	ws := w.repositories[i]
	n := repoNode{
		name: labels[i], path: ws.sh.dir, id: ws.id, open: true, current: i == w.active,
		dirty: w.repositoryNeedsConfirm(ws), branch: ws.sh.currentBranchName(),
	}
	if ws.sh.git != nil {
		if snap := ws.sh.gitSnapshot(); snap != nil {
			n.changed = len(snap.Files)
		}
		if ws.sh.git.upstream.OK {
			n.ahead, n.behind = ws.sh.git.upstream.Ahead, ws.sh.git.upstream.Behind
		}
	}
	return n
}

// repositoryTree lists the pull-down's rows for a query. With no query it is a
// tree: each repository, then its worktrees indented under it — the open ones
// and those Git lists but nobody opened (a click opens them). A worktree open
// without its repository gets that repository as a "not open" root, so every
// worktree sits under the repository it was made from. With a query it is flat:
// the matches, a worktree still naming its repository.
func (w *Window) repositoryTree(query string) []repoNode {
	labels := w.repositoryLabels()
	type group struct {
		root    repoNode
		hasRoot bool // the root is an open entry
		shell   *Shell
		kids    []repoNode
	}
	var groups []*group
	find := func(path string) *group {
		for _, g := range groups {
			if sameDir(g.root.path, path) {
				return g
			}
		}
		return nil
	}
	for i, ws := range w.repositories {
		if main, linked := w.linkedMainOf(ws); linked {
			g := find(main.Path)
			if g == nil {
				g = &group{root: repoNode{name: pathBase(main.Path), path: main.Path}}
				groups = append(groups, g)
			}
			kid := w.repoNodeOf(i, labels)
			kid.worktree, kid.parent, kid.level = true, g.root.name, 1
			g.kids = append(g.kids, kid)
			continue
		}
		n := w.repoNodeOf(i, labels)
		g := find(n.path)
		if g == nil {
			g = &group{}
			groups = append(groups, g)
		}
		kids := g.kids
		*g = group{root: n, hasRoot: true, shell: ws.sh, kids: kids}
		for k := range g.kids {
			g.kids[k].parent = n.name
		}
	}
	var out []repoNode
	for _, g := range groups {
		out = append(out, g.root)
		kids := g.kids
		if g.hasRoot && g.shell.git != nil && len(g.shell.git.worktrees) > 1 {
			// Git's own list, in its order: open entries stand in for theirs.
			var listed []repoNode
			for _, wt := range g.shell.git.worktrees[1:] {
				if wt.Bare {
					continue
				}
				at := slices.IndexFunc(kids, func(k repoNode) bool { return sameDir(k.path, wt.Path) })
				if at >= 0 {
					listed = append(listed, kids[at])
					continue
				}
				listed = append(listed, repoNode{
					name: filepath.Base(wt.Path), path: wt.Path, branch: wt.Branch, worktree: true,
					parent: g.root.name, level: 1,
				})
			}
			for _, k := range kids { // open but no longer listed: keep them reachable
				if !slices.ContainsFunc(listed, func(l repoNode) bool { return l.open && l.id == k.id }) {
					listed = append(listed, k)
				}
			}
			kids = listed
		}
		for k := range kids {
			kids[k].last = k == len(kids)-1
		}
		out = append(out, kids...)
	}
	if query == "" {
		return out
	}
	var flat []repoNode
	for _, n := range out {
		if _, ok := quickMatch(query, n.name, n.path); ok {
			n.level, n.last = 0, false
			flat = append(flat, n)
		}
	}
	return flat
}

// pickRepositoryNode switches to an open entry, or opens a worktree or
// repository the list only names.
func (w *Window) pickRepositoryNode(n repoNode) {
	if n.open {
		w.chooseRepository(n.id)
		return
	}
	w.OpenRepository(n.path, "", "")
}

// repoRowHeight is a row of the tree; the connectors are drawn to it.
const repoRowHeight float32 = 32

// repositoryRow draws one row of the tree. A repository wears the folder; a
// worktree wears the info-toned worktree glyph under a ├ / └ connector from the
// repository above. The row in front has the accent wash, a bar at its left
// edge and the check, so it is found at a glance; a worktree nobody opened is
// dimmed and says so.
func (w *Window) repositoryRow(c *ui.Context, n repoNode, query string, selected bool) ui.Element {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	info := tokens.StatusColor(ToneInfo, t.Dark)
	var row ui.Element
	indent := float32(10)
	if n.level > 0 {
		indent = 34
	}
	ui.Box(c).Children(func() {
		row = tipped(c, ui.ButtonBase(c.Key("repo-node:"+n.path)).FillWidth().Height(repoRowHeight).Radius(Radius().Row).
			Padding(0, 10, 0, indent).Gap(8).AlignItems(ui.Center).Label(n.name), tildePath(n.path))
		paintRowTint(row, tokens, selected, Radius().Row)
		if n.current { // after the tint: the row in front keeps the accent wash even while the keyboard rests on it
			wash := float32(0.12)
			if selected {
				wash = 0.2
			}
			row.Background(t.Accent.Alpha(wash))
		}
		row.Children(func() {
			if n.current {
				ui.Box(c.Key("repo-node-bar:" + n.path)).Absolute().Left(0).Top(6).Bottom(6).Width(3).Radius(2).
					Background(t.Accent).PassThrough()
			}
			if n.level > 0 {
				// ├ / └ from the repository above, down the gap between rows.
				line := tokens.TreeLine
				down := repoRowHeight + 1
				if n.last {
					down = repoRowHeight / 2
				}
				ui.Box(c.Key("repo-node-v:" + n.path)).Absolute().Left(17).Top(0).Width(1).Height(down).Background(line).PassThrough()
				ui.Box(c.Key("repo-node-h:" + n.path)).Absolute().Left(17).Top(repoRowHeight / 2).Width(10).Height(1).Background(line).PassThrough()
			}
			glyph, ink := iconFolder, t.TextMuted
			if n.worktree {
				glyph, ink = iconWorktree, info
			}
			if n.current {
				ink = t.Accent
				if n.worktree {
					ink = info
				}
			}
			ui.Icon(c, glyph).Size(Controls().IconRegular, Controls().IconRegular).TextColor(ink).Shrink(0).PassThrough()
			name := highlightedText(c, n.name, nameMatchRanges(n.name, query)).FontSize(Typography().Section).Shrink(0).PassThrough()
			if n.current {
				name.FontWeight(WeightSemibold)
			}
			if !n.open {
				name.TextColor(t.TextMuted)
			}
			detail := ""
			switch {
			case n.worktree && n.branch != "":
				detail = n.branch
			case n.worktree:
				detail = tNow("Worktree")
			case n.open:
				detail = middlePath(tildePath(n.path), recentPathMax)
				if n.branch != "" {
					detail += " · " + n.branch
				}
			default:
				detail = tNow("Not open")
			}
			if n.worktree && query != "" && n.parent != "" {
				detail = n.parent + " › " + detail // flat list: say where it was made from
			}
			if n.worktree && !n.open {
				detail += " · " + tNow("Not open")
			}
			ui.Text(c, detail).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().
				Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
			if n.changed > 0 {
				ui.Text(c, Tf(c, "{0} changed", itoa(n.changed))).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if n.ahead > 0 {
				ui.Text(c, "↑"+itoa(n.ahead)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.Accent).SingleLine().Shrink(0).PassThrough()
			}
			if n.behind > 0 {
				ui.Text(c, "↓"+itoa(n.behind)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if n.dirty {
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Shrink(0).PassThrough().Background(tokens.StatusColor(ToneWarning, t.Dark))
			}
			if n.current {
				ui.Icon(c, iconCheck).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.Accent).Shrink(0).PassThrough()
			}
		})
	})
	return row
}

// worktreeCrumb says, for the repository chips, which repository the entry in
// front is a worktree of: "" when it is a repository of its own.
func (w *Window) worktreeCrumb(ws *repository) string {
	main, ok := w.linkedMainOf(ws)
	if !ok {
		return ""
	}
	for i, other := range w.repositories {
		if other != ws && sameDir(other.sh.dir, main.Path) {
			return w.repositoryLabels()[i]
		}
	}
	return pathBase(main.Path)
}

// linkedMainOf is linkedWorktreeOf for an entry of the window, with one more
// source: before the entry's own Git has answered (it was just opened), another
// open repository that lists its folder as a worktree says whose it is.
func (w *Window) linkedMainOf(ws *repository) (gitworkbench.Worktree, bool) {
	if main, ok := ws.sh.linkedWorktreeOf(); ok {
		return main, true
	}
	for _, other := range w.repositories {
		if other == ws || other.sh.git == nil || len(other.sh.git.worktrees) < 2 {
			continue
		}
		main := other.sh.git.worktrees[0]
		if main.Bare || !sameDir(main.Path, other.sh.dir) {
			continue
		}
		for _, wt := range other.sh.git.worktrees[1:] {
			if sameDir(wt.Path, ws.sh.dir) {
				return main, true
			}
		}
	}
	return gitworkbench.Worktree{}, false
}
