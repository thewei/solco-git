package nativeui

/**
 * [INPUT]: quick_open.go 的 quickOpenState（四个来源各占一个子状态 kids）/ quickSyncOne、quick_search.go 的提交与引用行及其预览、quick_open.go 的文件 / 文本行及其预览、ds_components.go 的 neutralCountBadge / sheetFooter
 * [OUTPUT]: 搜索中心的 All 标签（2026-12-07 设计稿 app-search）：一个输入框同时问 Commits、Branches & tags、Files、Code 四处，每处最多列 quickAllRows 行，各带标题、数量 tag、⌘1–⌘4 与"Show all"（跳到该标签并保留输入）；↑↓ 在所有行之间移动，↵ 按所选行的种类打开（提交 → Commits、引用 → 侧栏定位、文件 / 代码行 → Files），⌘↵ 在 Files 树里定位、⌥↵ 在 Finder 里显示；右侧预览随所选行的种类换（提交说明 / 引用 / 文件）；quickScope 把 ⌘1–⌘4 接到各标签（面板打开时菜单的 ⌘1–⌘3 也走它）
 * [POS]: All 不自己搜索——四个子状态各用原标签的同一套同步（同一份匹配、同一个防抖与取消），这里只负责"并排摆出来、统一选择"；没有命中的来源不画标题
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/filesview"
)

const (
	quickKids    = 4
	quickAllRows = 4 // rows each source lists in All; "Show all" opens its own tab
)

// quickKidTabs are the sources of the All tab, in the order they are listed and
// numbered (⌘1 … ⌘4).
var quickKidTabs = [quickKids]int{quickTabCommits, quickTabRefs, quickTabFiles, quickTabText}

// quickAllItem is one selectable row of the All tab: the source and the row in it.
type quickAllItem struct{ kid, i int }

// kidCount is how many rows the source has.
func (qo *quickOpenState) kidCount(kid int) int {
	k := qo.kids[kid]
	if k == nil {
		return 0
	}
	return k.quickCount(quickKidTabs[kid])
}

// allItems lists the rows All draws, top to bottom.
func (qo *quickOpenState) allItems() []quickAllItem {
	var out []quickAllItem
	for kid := range quickKids {
		for i := range min(qo.kidCount(kid), quickAllRows) {
			out = append(out, quickAllItem{kid, i})
		}
	}
	return out
}

// quickScope jumps the open palette to the source ⌘n names (1 Commits,
// 2 Branches & tags, 3 Files, 4 Code), the query kept. It reports whether the
// key was the palette's (a search tab is showing).
func (w *Window) quickScope(n int) bool {
	q := &w.quick
	if !q.open || q.tab == quickTabRepos || n < 1 || n > quickKids || w.activeShell() == nil {
		return false
	}
	if q.tab != quickKidTabs[n-1] {
		q.tab, q.sel, q.reveal = quickKidTabs[n-1], 0, false
	}
	return true
}

// quickScopeShortcuts reads ⌘1–⌘4 on the query field.
func (w *Window) quickScopeShortcuts(field ui.Element) {
	w.quickNextScope(field)
	for n, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		if field.Shortcut(ui.Super, key) {
			w.quickScope(n + 1)
		}
	}
}

// quickAllAct opens the selected row.
func (w *Window) quickAllAct(sh *Shell, qo *quickOpenState, it quickAllItem) {
	k := qo.kids[it.kid]
	switch quickKidTabs[it.kid] {
	case quickTabCommits:
		w.quickActCommit(sh, k.commits[it.i])
	case quickTabRefs:
		w.quickActRef(sh, k.refs[it.i])
	default:
		w.quickOpenAct(sh, k.rows[it.i])
	}
}

// quickAllCountText is a source's number in its heading: the commits Git found
// (a "+" when it stopped at the limit), the refs and files, and for code the
// matches and how many files hold the rows listed.
func quickAllCountText(kid int, k *quickOpenState) string {
	switch quickKidTabs[kid] {
	case quickTabText:
		seen := map[string]bool{}
		for _, r := range k.rows {
			seen[r.rel] = true
		}
		return tNowf("{0} in {1:file|files}", itoa(k.total), itoa(len(seen)))
	case quickTabCommits:
		if k.capped {
			return itoa(k.total) + "+"
		}
	}
	return itoa(max(k.total, k.quickCount(quickKidTabs[kid])))
}

// quickAllBody is the All tab: the query field, four short lists and the
// preview of the selected row.
func (w *Window) quickAllBody(c *ui.Context, q *quickLaunch, k *gorexColors) {
	t := c.Theme()
	sh := w.activeShell()
	if sh == nil {
		ui.Text(c, T(c, "Open a repository first")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
		return
	}
	field := quickSearchBox(c, q, T(c, "Quick open"), tNow("Search commits, branches, files and code"))
	w.quickOpenSync(sh, q)
	qo := q.qo
	if w.quickScopeBar(c, q) {
		return
	}
	if field.Changed() {
		q.sel, q.reveal = 0, true
	}
	w.quickScopeShortcuts(field)
	if q.tab != quickTabAll { // ⌘n moved the palette to a source's own tab
		return
	}
	if mark, _ := quickScopeSplit(q.query); mark == ">" {
		w.quickActionsBody(c, q, sh, field)
		return
	}
	items := qo.allItems()
	n := len(items)
	if field.Shortcut(0, ui.KeyDown) {
		q.sel, q.reveal = min(q.sel+1, max(n-1, 0)), true
	}
	if field.Shortcut(0, ui.KeyUp) {
		q.sel, q.reveal = max(q.sel-1, 0), true
	}
	q.sel = clamp(q.sel, 0, max(n-1, 0))
	var cur *quickAllItem
	if n > 0 {
		cur = &items[q.sel]
	}
	isFile := func(it *quickAllItem) bool {
		return it != nil && (quickKidTabs[it.kid] == quickTabFiles || quickKidTabs[it.kid] == quickTabText)
	}
	if isFile(cur) {
		row := qo.kids[cur.kid].rows[cur.i]
		switch {
		case field.Shortcut(ui.Super, ui.KeyEnter):
			w.quick.open = false
			sh.locateFile(w.quickOpenAbs(sh, row))
			return
		case field.Shortcut(ui.Alt, ui.KeyEnter):
			w.quick.open = false
			sh.openExternalPathParent(w.quickOpenAbs(sh, row))
			return
		}
	}
	if field.Submitted() && cur != nil {
		w.quickAllAct(sh, qo, *cur)
		return
	}
	windowW, windowH := c.Size()
	showPreview := windowW <= 0 || windowW >= 720
	listH := float32(switcherListMaxHeight + 120)
	if windowH > 0 {
		listH = clampF(windowH-220, 180, switcherListMaxHeight+120)
	}
	var selectedCommit *quickCommitRow
	var selectedFile *quickOpenRow
	if cur != nil && showPreview {
		kid := qo.kids[cur.kid]
		switch quickKidTabs[cur.kid] {
		case quickTabCommits:
			selectedCommit = &kid.commits[cur.i]
		case quickTabFiles, quickTabText:
			selectedFile = &kid.rows[cur.i]
		}
	}
	var selectedRef *quickRefRow
	if cur != nil && showPreview && quickKidTabs[cur.kid] == quickTabRefs {
		selectedRef = &qo.kids[cur.kid].refs[cur.i]
	}
	w.quickLoadTip(sh, qo, selectedRef)
	w.quickLoadMessage(sh, qo, selectedCommit)
	w.quickOpenPreview(sh, qo, selectedFile)
	reveal := q.reveal
	q.reveal = false

	ui.Row(c).FillWidth().Gap(Spacing().M).Children(func() {
		scroll := ui.Scroll(c).Height(listH)
		if showPreview {
			scroll.Width(460).Shrink(0)
		} else {
			scroll.Grow(1).MinWidth(0)
		}
		scroll.Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				flat := 0
				for kid := range quickKids {
					rows := min(qo.kidCount(kid), quickAllRows)
					if rows == 0 {
						continue
					}
					if w.quickAllHead(c, q, qo, kid) {
						return
					}
					for i := range rows {
						row := w.quickAllRow(c, k, qo, kid, i, flat == q.sel)
						if reveal && flat == q.sel {
							row.ScrollIntoView()
						}
						if row.Clicked() {
							q.sel = flat
							w.quickAllAct(sh, qo, quickAllItem{kid, i})
							return
						}
						flat++
					}
				}
				if q.hashHit() {
					quickHashHint(c)
				}
				if msg := qo.allMessage(q.query); msg != "" {
					ui.Text(c, msg).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
				}
			})
		})
		if showPreview {
			switch {
			case selectedFile != nil:
				quickFilePreview(c, qo, listH)
			default:
				ui.Column(c).Grow(1).MinWidth(0).Height(listH).Radius(Radius().Row).Padding(Spacing().M).Gap(Spacing().S).
					BorderWidth(1).BorderColor(designTokens(t.Dark).BorderSubtle).Children(func() {
					switch {
					case selectedCommit != nil:
						w.quickCommitPreview(c, qo, selectedCommit, q.query)
					case cur != nil && quickKidTabs[cur.kid] == quickTabRefs:
						quickRefPreview(c, qo, &qo.kids[cur.kid].refs[cur.i])
					}
				})
			}
		}
	})
	sheetFooter(c, true, []string{T(c, "↑↓ select"), T(c, "↵ open"), T(c, "⌘↵ reveal in tree"), T(c, "⇥ next scope")}, func() {
		ui.Text(c, quickResultsLine(q)).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine()
	})
}

// allMessage is what the list says when no source has a row: why, or that
// nothing matched.
func (qo *quickOpenState) allMessage(query string) string {
	if len(qo.allItems()) > 0 {
		return ""
	}
	loading := false
	for _, k := range qo.kids {
		if k == nil {
			continue
		}
		if k.note != "" {
			return k.note
		}
		loading = loading || k.loading
	}
	switch {
	case loading:
		return tNow("Searching…")
	case strings.TrimSpace(query) == "":
		return tNow("Type to search commits, branches, files and code")
	case len([]rune(strings.TrimSpace(query))) < filesview.MinContentQuery:
		return tNow("Type at least two characters")
	}
	return tNow("No matches")
}

// quickAllHead is a source's heading: glyph, title, count, ⌘n and — when the
// source has more than the list shows — "Show all". It reports whether that
// was clicked (the palette has moved to the source's tab).
func (w *Window) quickAllHead(c *ui.Context, q *quickLaunch, qo *quickOpenState, kid int) bool {
	t := c.Theme()
	k := qo.kids[kid]
	tab := quickKidTabs[kid]
	title, glyph := T(c, "Commits"), iconCommit
	switch tab {
	case quickTabRefs:
		title, glyph = T(c, "Branches & tags"), iconBranch
	case quickTabFiles:
		title, glyph = T(c, "Files"), iconFile
	case quickTabText:
		title, glyph = T(c, "Code"), iconFile
	}
	more := k.total > quickAllRows || k.capped
	clicked := false
	ui.Row(c).FillWidth().Height(28).Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, glyph).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, title).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).TextColor(t.TextMuted).SingleLine().Shrink(0)
		neutralCountBadge(c, quickAllCountText(kid, k))
		ui.Spacer(c)
		if more {
			btn := ui.ButtonBase(c.Key("qa-more:"+itoa(kid))).Padding(0, 6).Height(20).Radius(Radius().Row).AlignItems(ui.Center).Label(title + " · " + tNow("Show all"))
			btn.Children(func() {
				ui.Text(c, T(c, "Show all")).FontSize(Typography().Caption).TextColor(t.Accent).SingleLine().PassThrough()
			})
			if btn.Clicked() {
				q.tab, q.sel, q.reveal = tab, 0, false
				clicked = true
			}
		}
		ui.Text(c, "⌘"+itoa(kid+1)).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0)
	})
	return clicked
}

// quickAllRow draws one row of a source with that source's own row view.
func (w *Window) quickAllRow(c *ui.Context, k *gorexColors, qo *quickOpenState, kid, i int, selected bool) ui.Element {
	src := qo.kids[kid]
	switch quickKidTabs[kid] {
	case quickTabCommits:
		return w.quickCommitRowView(c, &src.commits[i], selected, i)
	case quickTabRefs:
		return w.quickRefRowView(c, &src.refs[i], selected, i)
	case quickTabFiles:
		return w.quickOpenRowView(c, k, &src.rows[i], selected, i)
	}
	return w.quickOpenRowView(c, k, &src.rows[i], selected, 1000+i) // another key than the Files rows'
}
