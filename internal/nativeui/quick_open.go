package nativeui

/**
 * [INPUT]: quick_launch.go 的浮层与 quickLaunch 状态、files_search.go 的文件索引（filesSearchEnsureIndex）、filesview.MatchFiles / SearchContent、editor.State
 * [OUTPUT]: 搜索中心的六个标签（All / Commits / Branches & tags / Files / Code / Repos；All 见 quick_all.go，Code 即原来的 Text）：Files / Text（2026-11-13 决定第 (3) 条，E2）与 Commits / Branches & tags（2026-12-07，见 quick_search.go：提交说明走 gitkit 的 SearchCommits，引用在内存里按名字找，↵ 切到 Commits 并选中），⌘P（Files：当前仓库的文件名，子序列匹配，空输入列最近打开的）、⇧⌘F（Text：内容搜索，停顿后才起进程）；↑↓ 选、↵ 打开（Text 落在命中行）、⌘↵ 在 Files 树里定位但不打开（切到 Files、展开、行标成选中并滚到位，右侧已打开的文件不动）、⌥↵ 在 Finder 里显示、右侧只读预览（Files 看开头，Text 落在命中行）；Repos 标签就是原 Quick Launch（⇧⌘O）
 * [POS]: 不需要 fzf：匹配是 filesview 的 Go 实现；索引与侧栏搜索共用同一份（刷新 / 文件操作后一并失效）；预览读文件的前 256 KiB，不是 Files 视图的那一个编辑器
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/thewei/solco-gitkit/filesview"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// The palette's tabs, in the order of its segmented control.
const (
	quickTabAll = iota
	quickTabCommits
	quickTabRefs
	quickTabFiles
	quickTabText // the "Code" tab: text inside files
	quickTabRepos
)

const (
	quickOpenRows   = 80
	quickPreviewCap = 256 << 10
)

// quickOpenRow is one result: a file, and for a text hit the line.
type quickOpenRow struct {
	rel               string   // slash-separated, relative to the root
	line, col, length int      // line from 1; 0 for a file row
	text              string   // the matching line, for a text hit
	hl                [][2]int // where the query matched in rel (a file row) or in text (a text hit)
}

// quickOpenState is the Files / Text tabs' results and preview. The rows
// belong to the repository in front when the key was made.
type quickOpenState struct {
	key     string
	rows    []quickOpenRow
	total   int
	note    string
	loading bool
	capped  bool // the rows are the newest N of more

	// When the query was asked and when its answer was complete: the footer's
	// "· N ms" (frame resolution: it is what the user waited for).
	askedAt, doneAt time.Time

	// The Commits and Branches & tags tabs' rows (quick_search.go) and the
	// selected commit's whole message.
	commits []quickCommitRow
	refs    []quickRefRow
	msgAsk  string
	msg     string
	msgGen  atomic.Uint64
	// The files of the selected commit, read with its message (the preview's
	// "N files" list).
	files []gitworkbench.ChangeFile

	// The selected branch or tag's tip commit (quick_search.go).
	tipAsk string
	tip    *gitworkbench.CommitInfo
	tipGen atomic.Uint64

	gen    atomic.Uint64
	cancel context.CancelFunc

	// The All tab's four sources, one state each (quick_all.go).
	kids [quickKids]*quickOpenState

	// The preview of the selected row: what was asked for and what was read.
	prevAsk  string
	prev     *editor.State
	prevNote string
	prevGen  atomic.Uint64

	list ui.ListState
}

// openQuickTab shows the palette on a tab. It comes back where it was left
// (2026-12-09: a closed palette forgot the tab, the text and the row): ⌘P
// (All) returns to the tab the user last chose, with its query and row; a
// tab's own shortcut (⇧⌘F, ⇧⌘O) opens that tab, with its text when that
// was the tab left. Repos never comes back through ⌘P — it is the one tab
// that is not a search of the repository in front.
func (w *Window) openQuickTab(tab int) {
	if w.hasProtectedModal() {
		return
	}
	w.dismissTransientModals()
	if tab != quickTabRepos && w.activeShell() == nil {
		tab = quickTabRepos // no repository to look into
	}
	prev := w.quick
	prev.qo.stop()
	next := quickLaunch{open: true, tab: tab}
	// Only a closed palette comes back; a shortcut pressed with it open is a
	// switch of tab and starts clean, as it always did.
	resume := !prev.open
	if resume && tab == quickTabAll && prev.tab != quickTabRepos && w.activeShell() != nil {
		next.tab = prev.tab
	}
	if resume && next.tab == prev.tab {
		next.query, next.sel, next.reveal = prev.query, prev.sel, true
		if next.tab != quickTabRepos {
			next.resumeSel = true
			next.qo = prev.qo.forgetAnswers()
		}
	}
	w.quick = next
	w.loadRecentBranches()
}

// forgetAnswers keeps a state's rows on screen but marks them stale, so the
// next pass asks again (the search was cancelled when the palette closed, and
// the index or history may have moved since).
func (qo *quickOpenState) forgetAnswers() *quickOpenState {
	if qo == nil {
		return nil
	}
	qo.key, qo.doneAt = "", time.Time{}
	for _, k := range qo.kids {
		if k != nil {
			k.key, k.doneAt = "", time.Time{}
		}
	}
	return qo
}

// quickOpenSync keeps the rows in step with the query, the tab and the index.
// The All tab keeps four sources in step instead (quick_all.go).
func (w *Window) quickOpenSync(sh *Shell, q *quickLaunch) {
	if q.qo == nil {
		q.qo = &quickOpenState{}
	}
	changed := false
	if q.tab == quickTabAll {
		for i, tab := range quickKidTabs {
			if q.qo.kids[i] == nil {
				q.qo.kids[i] = &quickOpenState{}
			}
			changed = w.quickSyncOne(sh, q, q.qo.kids[i], tab) || changed
		}
	} else {
		changed = w.quickSyncOne(sh, q, q.qo, q.tab)
	}
	if changed {
		if q.resumeSel {
			q.resumeSel = false // the row left on is the row shown
		} else {
			q.sel = 0
			q.qo.list.ScrollTo(0, ui.Start)
		}
	}
	q.qo.markDone(q.tab == quickTabAll)
}

// markDone stamps the moment every source of this state has answered.
func (qo *quickOpenState) markDone(all bool) {
	if qo == nil || !qo.doneAt.IsZero() {
		return
	}
	states := []*quickOpenState{qo}
	if all {
		states = qo.kids[:]
	}
	for _, k := range states {
		if k == nil || k.loading {
			return
		}
	}
	qo.doneAt = time.Now()
	for _, k := range qo.kids {
		if k != nil {
			k.doneAt = qo.doneAt
		}
	}
}

// answeredIn is how long the last query took to answer; ok is false while it
// is still being answered.
func (qo *quickOpenState) answeredIn() (time.Duration, bool) {
	if qo == nil || qo.doneAt.IsZero() {
		return 0, false
	}
	asked := qo.askedAt
	for _, k := range qo.kids {
		if k != nil && k.askedAt.After(asked) {
			asked = k.askedAt
		}
	}
	return max(qo.doneAt.Sub(asked), 0), true
}

// quickScopeSplit reads a query's scope mark: "#" commit, "@" author, "/" path,
// ">" action. rest is the query without it.
func quickScopeSplit(query string) (mark, rest string) {
	q := strings.TrimSpace(query)
	if q != "" && strings.ContainsRune("#@/>", rune(q[0])) {
		return q[:1], strings.TrimSpace(q[1:])
	}
	return "", q
}

// stop cancels this state's search and whatever its sources are running.
func (qo *quickOpenState) stop() {
	if qo == nil {
		return
	}
	if qo.cancel != nil {
		qo.cancel()
		qo.cancel = nil
	}
	qo.gen.Add(1)
	qo.prevGen.Add(1)
	for _, k := range qo.kids {
		k.stop()
	}
}

// quickSyncOne fills qo with what tab answers for the query; it reports whether
// anything was asked again.
func (w *Window) quickSyncOne(sh *Shell, q *quickLaunch, qo *quickOpenState, tab int) bool {
	sh.syncRightPanelRoot()
	idx := &sh.filesSearch
	if tab == quickTabFiles {
		sh.filesSearchEnsureIndex()
	}
	query := strings.TrimSpace(q.query)
	refs := 0
	if sh.git != nil {
		refs = len(sh.git.branches) + len(sh.git.remoteBranches) + len(sh.git.tags) + len(sh.git.commits)
	}
	key := strings.Join([]string{itoa(tab), query, sh.rightPanel.currentRoot, boolKey(idx.indexReady), idx.indexErr, boolKey(sh.rightPanel.showIgnored), itoa(refs)}, "\x00")
	if key == qo.key {
		return false
	}
	qo.key = key
	qo.askedAt, qo.doneAt = time.Now(), time.Time{}
	if q.qo != nil {
		q.qo.doneAt = time.Time{}
	}
	qo.gen.Add(1)
	if qo.cancel != nil {
		qo.cancel()
		qo.cancel = nil
	}
	qo.rows, qo.commits, qo.refs, qo.total, qo.note, qo.loading, qo.capped = nil, nil, nil, 0, "", false, false
	root := sh.rightPanel.currentRoot
	mark, rest := quickScopeSplit(query)
	switch {
	case mark == ">": // an action is looked for, not a place
		return true
	case mark == "/" && tab != quickTabFiles && tab != quickTabRepos: // a path: Files only
		return true
	case mark == "/":
		query = rest
	}
	switch tab {
	case quickTabFiles:
		switch {
		case query == "":
			for _, p := range sh.recentFiles {
				if rel, ok := sh.repoRel(p); ok {
					qo.rows = append(qo.rows, quickOpenRow{rel: filepath.ToSlash(rel)})
				}
			}
			qo.total = len(qo.rows)
		case idx.indexErr != "":
			qo.note = idx.indexErr
		case !idx.indexReady:
			qo.loading = true
		default:
			hits, total := filesview.MatchFiles(idx.index, query, quickOpenRows)
			for _, h := range hits {
				qo.rows = append(qo.rows, quickOpenRow{rel: h, hl: pathMatchRanges(h, query)})
			}
			qo.total = total
		}
	case quickTabText:
		if len([]rune(query)) < filesview.MinContentQuery {
			return true
		}
		w.quickOpenRunText(sh, qo, root, query)
	case quickTabCommits:
		w.quickCommitsSync(sh, qo, query)
	case quickTabRefs:
		w.quickRefsSync(sh, qo, query)
	}
	return true
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// quickOpenRunText searches file text after a short pause; the rows of the
// last query stay until the answer lands.
func (w *Window) quickOpenRunText(sh *Shell, qo *quickOpenState, root, query string) {
	gen := qo.gen.Load()
	ctx, cancel := context.WithTimeout(context.Background(), filesview.SearchDeadline)
	qo.cancel = cancel
	qo.loading = true
	cq := filesview.ContentQuery{Pattern: query, IncludeIgnored: sh.rightPanel.showIgnored}
	apply := func(res filesview.ContentResult, err error) {
		if gen != qo.gen.Load() {
			return
		}
		qo.loading = false
		if err != nil {
			qo.note = filesSearchError(err)
			return
		}
		for _, f := range res.Files {
			for _, m := range f.Matches {
				if len(qo.rows) >= quickOpenRows {
					break
				}
				length := m.End - m.Start
				if m.Start < 0 || length < 0 {
					length = 0
				}
				qo.rows = append(qo.rows, quickOpenRow{rel: f.Path, line: m.Line, col: m.Col, length: length, text: m.Text,
					hl: textMatchRanges(m.Text, cq.Pattern)})
			}
		}
		qo.total = res.Matches
	}
	if w.win == nil {
		res, err := filesview.SearchContent(ctx, root, cq)
		cancel()
		apply(res, err)
		return
	}
	go func() {
		defer cancel()
		select {
		case <-time.After(filesSearchDebounce):
		case <-ctx.Done():
			return
		}
		res, err := filesview.SearchContent(ctx, root, cq)
		w.onUI(func() { apply(res, err) })
	}()
}

// quickOpenAbs is a row's absolute path.
func (w *Window) quickOpenAbs(sh *Shell, row quickOpenRow) string {
	return filepath.Join(sh.rightPanel.currentRoot, filepath.FromSlash(row.rel))
}

// quickOpenAct opens a row in the Files view: the file, or the line a text
// hit points at.
func (w *Window) quickOpenAct(sh *Shell, row quickOpenRow) {
	w.quick.open = false
	abs := filepath.Join(sh.rightPanel.currentRoot, filepath.FromSlash(row.rel))
	if row.line > 0 {
		sh.revealFileAt(abs, row.line-1, row.col, row.length)
		return
	}
	sh.revealFile(abs)
}

// quickOpenPreview reads what the selected row shows, off the UI lane.
func (w *Window) quickOpenPreview(sh *Shell, qo *quickOpenState, row *quickOpenRow) {
	if row == nil {
		qo.prevAsk, qo.prev, qo.prevNote = "", nil, ""
		return
	}
	ask := row.rel + "\x00" + itoa(row.line)
	if ask == qo.prevAsk {
		return
	}
	qo.prevAsk, qo.prev, qo.prevNote = ask, nil, ""
	gen := qo.prevGen.Add(1)
	abs := filepath.Join(sh.rightPanel.currentRoot, filepath.FromSlash(row.rel))
	line := row.line - 1
	name := filepath.Base(abs)
	type loaded struct {
		buf  *editor.Buffer
		note string
	}
	load := func() loaded {
		f, err := os.Open(abs)
		if err != nil {
			return loaded{note: tNow("Can't read this file")}
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, quickPreviewCap))
		if err != nil {
			return loaded{note: tNow("Can't read this file")}
		}
		if filesview.IsBinary(data) {
			return loaded{note: tNow("Binary file")}
		}
		b := editor.NewBuffer(strings.ToValidUTF8(string(data), "\uFFFD"))
		b.SetLanguage(editor.LanguageFor(name))
		return loaded{buf: b}
	}
	apply := func(l loaded) {
		if gen != qo.prevGen.Load() {
			return
		}
		qo.prevNote = l.note
		if l.buf == nil {
			return
		}
		st := &editor.State{Buffer: l.buf, ReadOnly: true, NoActiveLine: true, Label: name}
		if line > 0 {
			st.GoTo(editor.Pos{Line: min(line, max(l.buf.LineCount()-1, 0))})
		}
		qo.prev = st
	}
	if w.win == nil {
		apply(load())
		return
	}
	go func() {
		l := load()
		w.onUI(func() { apply(l) })
	}()
}

// quickOpenBody is the Files / Text tab: the query field, the rows and the
// preview of the selected one.
func (w *Window) quickOpenBody(c *ui.Context, q *quickLaunch, k *gorexColors) {
	t := c.Theme()
	sh := w.activeShell()
	if sh == nil {
		ui.Text(c, T(c, "Open a repository first")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
		return
	}
	placeholder := tNow("Go to file")
	if q.tab == quickTabText {
		placeholder = tNow("Find in files")
	}
	field := quickSearchBox(c, q, T(c, "Quick open"), placeholder)
	w.quickOpenSync(sh, q)
	qo := q.qo
	if w.quickScopeBar(c, q) {
		return
	}
	if field.Changed() {
		q.sel, q.reveal = 0, true
	}
	if w.quickScopeShortcuts(field); q.tab != quickTabFiles && q.tab != quickTabText {
		return
	}
	n := len(qo.rows)
	if field.Shortcut(0, ui.KeyDown) {
		q.sel, q.reveal = min(q.sel+1, max(n-1, 0)), true
	}
	if field.Shortcut(0, ui.KeyUp) {
		q.sel, q.reveal = max(q.sel-1, 0), true
	}
	q.sel = clamp(q.sel, 0, max(n-1, 0))
	if n > 0 {
		switch {
		case field.Shortcut(ui.Super, ui.KeyEnter):
			w.quick.open = false
			sh.locateFile(w.quickOpenAbs(sh, qo.rows[q.sel]))
			return
		case field.Shortcut(ui.Alt, ui.KeyEnter):
			w.quick.open = false
			sh.openExternalPathParent(w.quickOpenAbs(sh, qo.rows[q.sel]))
			return
		}
	}
	if field.Submitted() && n > 0 {
		w.quickOpenAct(sh, qo.rows[q.sel])
		return
	}
	windowW, _ := c.Size()
	showPreview := windowW <= 0 || windowW >= 720
	listH := quickListHeight(c)
	var selected *quickOpenRow
	if n > 0 && showPreview {
		selected = &qo.rows[q.sel]
	}
	w.quickOpenPreview(sh, qo, selected)
	reveal := q.reveal
	q.reveal = false

	msg := ""
	switch {
	case qo.note != "":
		msg = qo.note
	case qo.loading:
		msg = tNow("Searching…")
	case n == 0 && strings.TrimSpace(q.query) == "" && q.tab == quickTabFiles:
		msg = tNow("No files opened yet — type to search")
	case n == 0 && q.tab == quickTabText && len([]rune(strings.TrimSpace(q.query))) < filesview.MinContentQuery:
		msg = tNow("Type at least two characters")
	case n == 0:
		msg = tNow("No matches")
	}
	if reveal && n > 0 {
		qo.list.ScrollIntoView(q.sel)
	}
	count := n
	if msg != "" {
		count++
	}

	ui.Row(c).FillWidth().Gap(Spacing().M).Children(func() {
		list := ui.List(c, &qo.list, count, func(i int) {
			if i < n {
				row := w.quickOpenRowView(c, k, &qo.rows[i], i == q.sel, i)
				if row.Clicked() {
					q.sel = i
					w.quickOpenAct(sh, qo.rows[i])
				}
				return
			}
			ui.Text(c, msg).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
		}).Height(listH)
		if showPreview {
			list.Width(quickListWidth).Shrink(0)
		} else {
			list.Grow(1).MinWidth(0)
		}
		if showPreview {
			quickFilePreview(c, qo, listH)
		}
	})
	status := ""
	if qo.total > n {
		status = tNowf("Showing {0} of {1}", itoa(n), itoa(qo.total))
	}
	sheetFooter(c, true, []string{T(c, "↵ open"), T(c, "⌘↵ locate in Files"), T(c, "⌥↵ Finder"), T(c, "↑↓ move"), T(c, "esc close")}, func() {
		ui.Text(c, status).FontSize(Typography().Caption).TextColor(t.TextMuted)
	})
}

// quickOpenRowView is one result: the file glyph, the name, the folder and,
// for a text hit, the line number and the matching line.
func (w *Window) quickOpenRowView(c *ui.Context, k *gorexColors, row *quickOpenRow, selected bool, i int) ui.Element {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	mark := searchMarkColor(t)
	name := filepath.Base(row.rel)
	dir := ""
	if d := filepath.Dir(row.rel); d != "." {
		dir = d
	}
	var el ui.Element
	ui.Box(c).Children(func() {
		el = ui.ButtonBase(c.Key("qo:"+itoa(i))).FillWidth().MinHeight(32).Radius(Radius().Row).
			Padding(4, 10).Gap(8).AlignItems(ui.Center).Label(name)
		paintRowTint(el, tokens, selected, Radius().Row)
		el.Children(func() {
			ui.Icon(c, iconFile).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				if row.line > 0 {
					// a text hit: where it is (path:line) over the line itself
					ui.Row(c).Gap(0).AlignItems(ui.Center).PassThrough().Children(func() {
						ui.Text(c, row.rel).Font(gdCodeFont()).FontSize(Typography().Caption).TextColor(t.TextMuted).
							SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).PassThrough()
						ui.Text(c, ":"+itoa(row.line)).Font(gdCodeFont()).FontSize(Typography().Caption).FontWeight(WeightSemibold).
							TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
					})
					if len(row.hl) > 0 {
						ui.RichText(c, markedSpans(row.text, 0, len(row.text), row.hl, mark)...).Font(gdCodeFont()).
							FontSize(Typography().BodySmall).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
					} else {
						ui.Text(c, row.text).Font(gdCodeFont()).FontSize(Typography().BodySmall).
							SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
					}
					return
				}
				// a file: its name over its folder (the design's two-line row)
				if cut := len(row.rel) - len(name); len(row.hl) > 0 {
					ui.RichText(c, markedSpans(row.rel, cut, len(row.rel), row.hl, mark)...).
						FontSize(Typography().Section).FontWeight(WeightMedium).SingleLine().Shrink(0).PassThrough()
				} else {
					ui.Text(c, name).FontSize(Typography().Section).FontWeight(WeightMedium).SingleLine().Shrink(0).PassThrough()
				}
				if dir != "" {
					if len(row.hl) > 0 {
						ui.RichText(c, markedSpans(row.rel, 0, len(dir), row.hl, mark)...).FontSize(Typography().Caption).
							TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
					} else {
						ui.Text(c, dir).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().
							Ellipsis("…").MinWidth(0).PassThrough()
					}
				}
			})
		})
	})
	return el
}

// quickFilePreview is the right-hand box of a file or text hit: the file read
// by quickOpenPreview, opened on the hit's line.
func quickFilePreview(c *ui.Context, qo *quickOpenState, listH float32) {
	t := c.Theme()
	ui.Box(c).Grow(1).MinWidth(0).Height(listH).Radius(Radius().Row).
		BorderWidth(1).BorderColor(designTokens(t.Dark).BorderSubtle).Children(func() {
		switch {
		case qo.prev != nil:
			qo.prev.Theme = codeEditorTheme(t)
			editor.View(c, qo.prev).FillWidth().Grow(1).MinHeight(0)
		case qo.prevNote != "":
			ui.Text(c, qo.prevNote).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().M)
		}
	})
}
