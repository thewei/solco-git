package nativeui

/**
 * [INPUT]: 依赖 window.go 的仓库与最近列表、welcome.go 的 recentBranches（最近仓库的分支名）、mygo/ui 的 Modal/键盘事件
 * [OUTPUT]: 对外提供 Quick Launch（⇧⌘O）：quickItems（仓库与最近的仓库，按输入过滤、名字命中靠前，输入路径时多一行"打开该路径"）、quickRow（一行：文件夹、命中高亮的名字、路径与分支、当前仓库的对勾/有草稿的圆点；仓库下拉共用）、openQuickLaunch、quickLaunchView（浮层：输入框 + 两节列表 + 底部键位提示；↑↓ 选、↵ 切换或打开、esc 关）
 * [POS]: 打开仓库的快捷路径：同一个仓库根只有一个仓库，所以"打开"一个已在清单里的仓库就是切过去；列表项的"动作"全部走 window.go（chooseRepository / OpenRepository）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// quickLaunch is the palette's state: open, the query, the highlighted row.
type quickLaunch struct {
	open   bool
	tab    int // quickTabFiles / quickTabText / quickTabRepos
	query  string
	sel    int
	reveal bool
	qo     *quickOpenState // the Files / Text tabs' rows and preview (quick_open.go)
}

// quickItem is one row of Quick Launch.
type quickItem struct {
	Name, Path   string // Path is the repository root, absolute
	Branch       string // "" until known
	Open         bool   // a repository
	RepositoryID int    // the repository, when Open
	Current      bool   // the repository in front
	Dirty        bool   // a commit message or a Git operation is pending in it
	Typed        bool   // the "open the path you typed" row
	Changed      int    // working-tree changed files (when snapshot loaded)
	Ahead        int    // commits ahead of upstream
	Behind       int    // commits behind upstream
}

// quickMatch scores how well a repository answers the query: every
// whitespace-separated token must occur in its name or path (case-insensitive).
// 0 = the name starts with the first token, 1 = the name contains all of them,
// 2 = only the path does; ok is false when a token occurs in neither.
func quickMatch(query, name, path string) (score int, ok bool) {
	tokens := strings.Fields(strings.ToLower(query))
	if len(tokens) == 0 {
		return 0, true
	}
	lname, lpath := strings.ToLower(name), strings.ToLower(path)
	inName := true
	for _, token := range tokens {
		switch {
		case strings.Contains(lname, token):
		case strings.Contains(lpath, token):
			inName = false
		default:
			return 0, false
		}
	}
	switch {
	case !inName:
		return 2, true
	case strings.HasPrefix(lname, tokens[0]):
		return 0, true
	}
	return 1, true
}

// quickItems is the list for a query: the typed path (when the query reads as
// one), then the open repositories, then the recent ones that are not open —
// each section filtered by the query and ordered by how well the name matches,
// otherwise as they were.
func quickItems(open, recent []quickItem, query string) []quickItem {
	var out []quickItem
	if path := strings.TrimSpace(query); strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") {
		if abs := expandHome(path); filepath.IsAbs(abs) {
			out = append(out, quickItem{Name: filepath.Base(abs), Path: abs, Typed: true})
		}
	}
	filter := func(items []quickItem) []quickItem {
		type scored struct {
			item  quickItem
			score int
		}
		var hits []scored
		for _, item := range items {
			if score, ok := quickMatch(query, item.Name, item.Path); ok {
				hits = append(hits, scored{item, score})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
		result := make([]quickItem, len(hits))
		for i, h := range hits {
			result[i] = h.item
		}
		return result
	}
	out = append(out, filter(open)...)
	return append(out, filter(recent)...)
}

// quickRows gathers the palette's source rows from the window: every
// repository, and the recent roots that are not one.
func (w *Window) quickRows() (open, recent []quickItem) {
	labels := w.repositoryLabels()
	shown := map[string]bool{}
	for i, ws := range w.repositories {
		shown[ws.sh.dir] = true
		changed, ahead, behind := 0, 0, 0
		if ws.sh.git != nil {
			if snap := ws.sh.gitSnapshot(); snap != nil {
				changed = len(snap.Files)
			}
			if ws.sh.git.upstream.OK {
				ahead, behind = ws.sh.git.upstream.Ahead, ws.sh.git.upstream.Behind
			}
		}
		open = append(open, quickItem{
			Name: labels[i], Path: ws.sh.dir, Open: true, RepositoryID: ws.id,
			Current: i == w.active, Dirty: w.repositoryNeedsConfirm(ws),
			Branch: ws.sh.currentBranchName(), Changed: changed, Ahead: ahead, Behind: behind,
		})
	}
	for _, root := range w.settings.Window.Recent {
		if !shown[root] {
			recent = append(recent, quickItem{Name: pathBase(root), Path: root, Branch: w.recentBranch[root]})
		}
	}
	return open, recent
}

// openQuickLaunch shows the palette with an empty query.
func (w *Window) openQuickLaunch() { w.openQuickTab(quickTabRepos) }

// launch acts on a row: switch to its entry, otherwise open the repository
// (which adds it to the list).
func (w *Window) launch(item quickItem) {
	w.quick.open = false
	if item.Open {
		w.chooseRepository(item.RepositoryID)
		return
	}
	w.OpenRepository(item.Path, "", "")
}

// quickLaunchView is the palette: a query field over the repositories and the
// recent repositories. ↑ ↓ move, ↵ switches or opens, esc closes.
func (w *Window) quickLaunchView(c *ui.Context) {
	q := &w.quick
	if !q.open {
		return
	}
	t := c.Theme()
	k := gorexColorsOf(t.Dark)
	hasRepo := w.activeShell() != nil
	if !hasRepo {
		q.tab = quickTabRepos
	}
	width := float32(560)
	if q.tab != quickTabRepos {
		width = 900
	}
	if windowW, _ := c.Size(); windowW > 0 {
		width = min(width, max(windowW-64, 320))
	}
	ui.Modal(c, &q.open, func() {
		ui.Column(c).Width(width).MaxWidth(width + 60).Gap(Spacing().S).Children(func() {
			if hasRepo {
				tab := q.tab
				segmentedControl(c, &q.tab, "Files", "Text", "Repos").Label("Quick open")
				if q.tab != tab { // the query stays: the same words, another place to look
					q.sel = 0
					return
				}
			}
			if q.tab != quickTabRepos {
				w.quickOpenBody(c, q, k)
				return
			}
			w.quickReposBody(c, q, k)
		})
	})
	if !q.open && q.qo != nil {
		if q.qo.cancel != nil {
			q.qo.cancel()
			q.qo.cancel = nil
		}
		q.qo.gen.Add(1)
		q.qo.prevGen.Add(1)
	}
}

// quickReposBody is the Repos tab, the former Quick Launch: the repositories
// and the recent repositories under a query field.
func (w *Window) quickReposBody(c *ui.Context, q *quickLaunch, k *gorexColors) {
	t := c.Theme()
	open, recent := w.quickRows()
	items := quickItems(open, recent, q.query)
	q.sel = clamp(q.sel, 0, max(len(items)-1, 0))
	field := searchField(c, &q.query).FillWidth().AutoFocus().Label("Quick Launch").
		Placeholder("Open a repository, or type a folder path")
	if field.Changed() {
		q.sel, q.reveal = 0, true
	}
	if field.Shortcut(0, ui.KeyDown) {
		q.sel, q.reveal = min(q.sel+1, max(len(items)-1, 0)), true
	}
	if field.Shortcut(0, ui.KeyUp) {
		q.sel, q.reveal = max(q.sel-1, 0), true
	}
	if field.Submitted() && len(items) > 0 {
		w.launch(items[q.sel])
		return
	}
	reveal := q.reveal
	q.reveal = false
	listMaxH := float32(switcherListMaxHeight + 60)
	if _, windowH := c.Size(); windowH > 0 {
		listMaxH = clampF(windowH-200, 140, switcherListMaxHeight+60)
	}
	ui.Scroll(c).FillWidth().MaxHeight(listMaxH).Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			section := ""
			for i, item := range items {
				head := "Recent"
				switch {
				case item.Typed:
					head = "Path"
				case item.Open:
					head = "Repositories"
				}
				if head != section {
					section = head
					ui.Text(c, head).FontSize(Typography().BodySmall).FontWeight(WeightMedium).
						TextColor(t.TextMuted).Padding(6, 10, 2)
				}
				row := w.quickRow(c, k, item, q.query, i == q.sel, "quick")
				if reveal && i == q.sel {
					row.ScrollIntoView()
				}
				if row.Clicked() {
					w.launch(item)
				}
			}
			if len(items) == 0 {
				ui.Text(c, "No matching repositories").FontSize(Typography().Caption).
					TextColor(t.TextMuted).Padding(Spacing().S)
			}
		})
	})
	ui.Row(c).FillWidth().Padding(4, 10, 0).Gap(12).Children(func() {
		ui.Text(c, "↵ switch or open").FontSize(Typography().Caption).TextColor(t.TextMuted)
		ui.Text(c, "esc close").FontSize(Typography().Caption).TextColor(t.TextMuted)
		ui.Spacer(c)
		if compactButton(c, "Open Repository…").Clicked() {
			q.open = false
			w.pickRepositoryFolder()
		}
	})
}

// quickRow is one row: the folder glyph, the name with the matched part in
// the accent, the path and branch, and — for a repository — a dot while
// something in it is pending and a check on the one in front. scope keeps the
// keys of two lists that show the same repository apart.
func (w *Window) quickRow(c *ui.Context, k *gorexColors, item quickItem, query string, selected bool, scope string) ui.Element {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	var row ui.Element
	ui.Box(c).Children(func() {
		row = tipped(c, ui.ButtonBase(c.Key(scope+":"+item.Path)).FillWidth().Height(32).Radius(Radius().Row).
			Padding(0, 10).Gap(8).AlignItems(ui.Center).Label(item.Name), tildePath(item.Path))
		if tint, ok := rowTint(tokens, selected, row.Hovered()); ok {
			row.Background(tint)
		}
		row.Children(func() {
			ui.Icon(c, iconFolder).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
			pre, mid, post := splitMatch(item.Name, query)
			ui.Row(c).Shrink(0).AlignItems(ui.Center).PassThrough().Children(func() {
				if pre != "" {
					ui.Text(c, pre).FontSize(Typography().Section).SingleLine().PassThrough()
				}
				if mid != "" {
					ui.Text(c, mid).FontSize(Typography().Section).FontWeight(WeightSemibold).TextColor(t.Accent).
						SingleLine().PassThrough()
				}
				if post != "" {
					ui.Text(c, post).FontSize(Typography().Section).SingleLine().PassThrough()
				}
			})
			detail := middlePath(tildePath(item.Path), recentPathMax)
			if item.Branch != "" {
				detail += " · " + item.Branch
			}
			ui.Text(c, detail).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().
				Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
			if item.Changed > 0 {
				ui.Text(c, itoa(item.Changed)+" changed").FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if item.Ahead > 0 {
				ui.Text(c, "↑"+itoa(item.Ahead)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.Accent).SingleLine().Shrink(0).PassThrough()
			}
			if item.Behind > 0 {
				ui.Text(c, "↓"+itoa(item.Behind)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if item.Dirty {
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Shrink(0).PassThrough().
					Background(tokens.StatusColor(ToneWarning, t.Dark))
			}
			if item.Current {
				ui.Icon(c, iconCheck).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.Accent).Shrink(0).PassThrough()
			}
		})
	})
	return row
}

// splitMatch cuts name around the first occurrence of the query's first token
// (case-insensitive): what comes before, the match, what comes after. No
// match, or an empty query, leaves the whole name before.
func splitMatch(name, query string) (pre, mid, post string) {
	tokens := strings.Fields(query)
	if len(tokens) == 0 {
		return name, "", ""
	}
	lower := strings.ToLower(name)
	tok := strings.ToLower(tokens[0])
	at := strings.Index(lower, tok)
	if at < 0 || len(lower) != len(name) { // a case fold that changes length cannot be sliced by byte
		return name, "", ""
	}
	end := at + len(tok)
	if end > len(name) {
		return name, "", ""
	}
	return name[:at], name[at:end], name[end:]
}

// isDir reports whether path names an existing directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
