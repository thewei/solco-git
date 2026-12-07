package nativeui

/**
 * [INPUT]: quick_open.go 的 quickOpenState / quickOpenSync / quickLaunch 浮层、highlight.go 的命中范围、solco-gitkit 的 Runner.SearchCommits / CommitMessage、s.git 里已读入的分支 / 远程分支 / 标签 / 提交、git_graph_refs.go 的 locateRef / revealCommit、git_commit_chips.go 的 revealInSidebar
 * [OUTPUT]: 搜索中心的 Commits 与 Branches & tags 两个标签（2026-12-07 设计稿 app-search）：Commits 由 Git 自己在整个图谱里按说明（逐词）/ 作者 / 哈希前缀找（"#abc" 只按哈希、"@ann" 只按作者；空输入列已读入的最新提交），Branches & tags 在已读入的本地分支、远程分支、标签里按名字找（子序列兜底，当前分支排最前）；每一处命中都在它被找到的地方高亮（哈希、说明、作者、分支名）；右侧预览：提交显示作者 / 时间 / 完整说明（命中高亮）、引用显示种类、完整名与它指向的提交（作者 / 时间 / 说明，后台读）；↵ 在 Commits 里选中该提交、在引用上定位到它指向的提交并在侧栏展开该行；↑↓ 选、esc 关
 * [POS]: 与 Files / Code 同一个浮层、同一个 quickOpenState（切标签保留输入）；匹配与排序的规则在 gitkit（提交）和这里（引用），渲染只做"命中在哪里"；提交数超过上限时如实说"最新 N 条"，不假装是全部
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

const (
	quickCommitLimit  = 100 // matches asked of Git
	quickCommitLatest = 40  // loaded commits listed for an empty query
	quickRefRows      = 80
)

// quickCommitRow is one commit hit with where each part of the query matched.
type quickCommitRow struct {
	c         gitworkbench.CommitInfo
	subjectHL [][2]int
	authorHL  [][2]int
	hashHL    [][2]int // in c.Short
	exact     bool     // the query is a hash prefix and this commit's hash starts with it
}

// quickRefRow is one branch, remote branch or tag.
type quickRefRow struct {
	name, full string // full is the tree name (origin/main for a remote)
	scope      string // local, remote or tag
	section    string // the sidebar group it lives in
	head       string // short hash of the tip, when known
	current    bool
	hl         [][2]int // where the query matched in name
}

// refFull is the full ref name locateRef wants.
func (r quickRefRow) refFull() string {
	switch r.scope {
	case "remote":
		return gitworkbench.RefRemotesPrefix + r.full
	case "tag":
		return gitworkbench.RefTagsPrefix + r.full
	}
	return gitworkbench.RefHeadsPrefix + r.full
}

// quickQueryWords is the query without the # / @ scope marker.
func quickQueryWords(query string) string {
	q := strings.TrimSpace(query)
	if strings.HasPrefix(q, "#") || strings.HasPrefix(q, "@") {
		return strings.TrimSpace(q[1:])
	}
	return q
}

// quickCommitRowFor marks where query matched in a commit's hash, subject and
// author (a "#" or "@" scope only marks its own part).
func quickCommitRowFor(cm gitworkbench.CommitInfo, query string) quickCommitRow {
	row := quickCommitRow{c: cm}
	words := quickQueryWords(query)
	if words == "" {
		return row
	}
	q := strings.TrimSpace(query)
	if !strings.HasPrefix(q, "@") {
		if lower := strings.ToLower(words); strings.HasPrefix(cm.Hash, lower) {
			row.hashHL = [][2]int{{0, min(len(lower), len(cm.Short))}}
			row.exact = quickHashPrefix(words)
		}
	}
	if !strings.HasPrefix(q, "#") {
		if !strings.HasPrefix(q, "@") {
			row.subjectHL = tokenMatchRanges(cm.Subject, words)
		}
		row.authorHL = textMatchRanges(cm.Author, words)
	}
	return row
}

// quickCommitsSync fills the Commits tab: the loaded latest commits for an
// empty query, otherwise what Git finds in the whole history after a pause.
func (w *Window) quickCommitsSync(sh *Shell, qo *quickOpenState, query string) {
	g := sh.git
	if g == nil || g.runner == nil || g.root == "" {
		qo.note = tNow("No Git repository here")
		return
	}
	if strings.TrimSpace(query) == "" {
		for i, cm := range g.commits {
			if i >= quickCommitLatest {
				break
			}
			qo.commits = append(qo.commits, quickCommitRow{c: cm})
		}
		qo.total = len(qo.commits)
		return
	}
	gen := qo.gen.Load()
	ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
	qo.cancel = cancel
	qo.loading = true
	runner, root, hidden := g.runner, g.root, slices.Clone(sh.graphHiddenList())
	apply := func(cs []gitworkbench.CommitInfo, err error) {
		if gen != qo.gen.Load() {
			return
		}
		qo.loading = false
		if err != nil {
			qo.note = gitFailureText(err)
			return
		}
		for _, cm := range cs {
			qo.commits = append(qo.commits, quickCommitRowFor(cm, query))
		}
		qo.total = len(cs)
		qo.capped = len(cs) >= quickCommitLimit
	}
	run := func() ([]gitworkbench.CommitInfo, error) {
		return runner.SearchCommits(ctx, root, query, hidden, quickCommitLimit)
	}
	if w.win == nil {
		cs, err := run()
		cancel()
		apply(cs, err)
		return
	}
	go func() {
		defer cancel()
		select {
		case <-time.After(filesSearchDebounce):
		case <-ctx.Done():
			return
		}
		cs, err := run()
		w.onUI(func() { apply(cs, err) })
	}()
}

// refMatch ranks name for a query: every word must occur in it, as a prefix (0),
// a substring (1) or, failing that, a subsequence (2). ranges are the marks.
func refMatch(name, query string) (rank int, ranges [][2]int, ok bool) {
	lower := strings.ToLower(name)
	if len(lower) != len(name) {
		return 0, nil, strings.TrimSpace(query) == ""
	}
	rank = 0
	for i, w := range strings.Fields(strings.ToLower(query)) {
		switch at := strings.Index(lower, w); {
		case at == 0 && i == 0:
			ranges = append(ranges, [2]int{0, len(w)})
		case at >= 0:
			rank = max(rank, 1)
			ranges = append(ranges, [2]int{at, at + len(w)})
		default:
			sub := subsequenceRanges(w, lower, 0)
			if sub == nil {
				return 0, nil, false
			}
			rank = 2
			ranges = append(ranges, sub...)
		}
	}
	return rank, mergeRanges(ranges), true
}

// quickRefsSync lists the branches, remote branches and tags that answer the
// query, the checked-out branch first.
func (w *Window) quickRefsSync(sh *Shell, qo *quickOpenState, query string) {
	g := sh.git
	if g == nil {
		qo.note = tNow("No Git repository here")
		return
	}
	type scored struct {
		row  quickRefRow
		rank int
	}
	var hits []scored
	add := func(row quickRefRow) {
		rank, ranges, ok := refMatch(row.full, query)
		if !ok {
			return
		}
		row.hl = ranges
		if row.current {
			rank = -1
		}
		hits = append(hits, scored{row, rank})
	}
	for _, b := range g.branches {
		add(quickRefRow{name: b.Name, full: b.Name, scope: "local", section: "Branches", head: b.HeadShort, current: b.Current})
	}
	for _, b := range g.remoteBranches {
		add(quickRefRow{name: b.Remote + "/" + b.Name, full: b.Remote + "/" + b.Name, scope: "remote", section: "Remotes", head: b.HeadShort})
	}
	for _, tg := range g.tags {
		add(quickRefRow{name: tg.Name, full: tg.Name, scope: "tag", section: "Tags"})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].rank < hits[j].rank })
	qo.total = len(hits)
	for i, h := range hits {
		if i >= quickRefRows {
			break
		}
		qo.refs = append(qo.refs, h.row)
	}
}

// quickCount is how many rows the current tab lists.
func (qo *quickOpenState) quickCount(tab int) int {
	switch tab {
	case quickTabCommits:
		return len(qo.commits)
	case quickTabRefs:
		return len(qo.refs)
	}
	return len(qo.rows)
}

// quickActCommit selects the commit in the Commits view.
func (w *Window) quickActCommit(sh *Shell, row quickCommitRow) {
	w.quick.open = false
	sh.showView(viewCommits)
	sh.revealCommit(row.c.Hash)
}

// quickActRef shows the ref's row in the sidebar and selects the commit it
// points at.
func (w *Window) quickActRef(sh *Shell, row quickRefRow) {
	w.quick.open = false
	sh.showView(viewCommits)
	sh.revealInSidebar(gitRefTarget(row.section, row.scope, row.full))
	sh.locateRef(row.refFull())
}

// quickLoadMessage reads the selected commit's whole message and its changed
// files off the UI lane.
func (w *Window) quickLoadMessage(sh *Shell, qo *quickOpenState, row *quickCommitRow) {
	if row == nil || sh.git == nil || sh.git.runner == nil {
		qo.msgAsk, qo.msg, qo.files = "", "", nil
		return
	}
	if row.c.Hash == qo.msgAsk {
		return
	}
	qo.msgAsk, qo.msg, qo.files = row.c.Hash, "", nil
	gen := qo.msgGen.Add(1)
	runner, root, hash := sh.git.runner, sh.git.root, row.c.Hash
	apply := func(msg string, files []gitworkbench.ChangeFile) {
		if gen == qo.msgGen.Load() {
			qo.msg, qo.files = msg, files
		}
	}
	read := func() (string, []gitworkbench.ChangeFile) {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		msg, err := runner.CommitMessage(ctx, root, hash)
		if err != nil {
			return "", nil
		}
		var files []gitworkbench.ChangeFile
		if snap, err := runner.CommitSnapshot(ctx, root, hash); err == nil && snap != nil {
			// The preview lists names and statuses; the patches stay behind.
			for _, f := range snap.Files {
				f.Patch, f.Hunks, f.StagedHunks, f.UnstagedHunks = nil, nil, nil, nil
				files = append(files, f)
			}
		}
		return msg, files
	}
	if w.win == nil {
		apply(read())
		return
	}
	go func() {
		msg, files := read()
		w.onUI(func() { apply(msg, files) })
	}()
}

// quickLoadTip reads the commit the selected branch or tag points at, off the
// UI lane; the preview shows it under the ref's name.
func (w *Window) quickLoadTip(sh *Shell, qo *quickOpenState, row *quickRefRow) {
	if row == nil || sh.git == nil || sh.git.runner == nil {
		qo.tipAsk, qo.tip = "", nil
		return
	}
	ask := row.refFull()
	if ask == qo.tipAsk {
		return
	}
	qo.tipAsk, qo.tip = ask, nil
	gen := qo.tipGen.Add(1)
	runner, root := sh.git.runner, sh.git.root
	apply := func(cm *gitworkbench.CommitInfo) {
		if gen == qo.tipGen.Load() {
			qo.tip = cm
		}
	}
	read := func() *gitworkbench.CommitInfo {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		cm, err := runner.CommitByHash(ctx, root, ask)
		if err != nil {
			return nil
		}
		return cm
	}
	if w.win == nil {
		apply(read())
		return
	}
	go func() {
		cm := read()
		w.onUI(func() { apply(cm) })
	}()
}

// quickGraphBody is the Commits and the Branches & tags tab: the query field,
// the rows and the preview of the selected one.
func (w *Window) quickGraphBody(c *ui.Context, q *quickLaunch, k *gorexColors) {
	t := c.Theme()
	sh := w.activeShell()
	if sh == nil {
		ui.Text(c, T(c, "Open a repository first")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
		return
	}
	commits := q.tab == quickTabCommits
	placeholder := tNow("Search commits: words, #hash or @author")
	if !commits {
		placeholder = tNow("Search branches and tags")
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
	if w.quickScopeShortcuts(field); q.tab != quickTabCommits && q.tab != quickTabRefs {
		return
	}
	n := qo.quickCount(q.tab)
	if field.Shortcut(0, ui.KeyDown) {
		q.sel, q.reveal = min(q.sel+1, max(n-1, 0)), true
	}
	if field.Shortcut(0, ui.KeyUp) {
		q.sel, q.reveal = max(q.sel-1, 0), true
	}
	q.sel = clamp(q.sel, 0, max(n-1, 0))
	act := func(i int) {
		if commits {
			w.quickActCommit(sh, qo.commits[i])
		} else {
			w.quickActRef(sh, qo.refs[i])
		}
	}
	if field.Submitted() && n > 0 {
		act(q.sel)
		return
	}
	windowW, windowH := c.Size()
	showPreview := windowW <= 0 || windowW >= 720
	listH := float32(switcherListMaxHeight + 120)
	if windowH > 0 {
		listH = clampF(windowH-200, 180, switcherListMaxHeight+120)
	}
	var selected *quickCommitRow
	if commits && n > 0 && showPreview {
		selected = &qo.commits[q.sel]
	}
	w.quickLoadMessage(sh, qo, selected)
	var selectedRef *quickRefRow
	if !commits && n > 0 && showPreview {
		selectedRef = &qo.refs[q.sel]
	}
	w.quickLoadTip(sh, qo, selectedRef)
	reveal := q.reveal
	q.reveal = false

	hashHint := commits && q.hashHit()
	msg := ""
	switch {
	case qo.note != "":
		msg = qo.note
	case qo.loading:
		msg = tNow("Searching…")
	case n == 0 && commits && strings.TrimSpace(q.query) == "":
		msg = tNow("No commits loaded yet")
	case n == 0:
		msg = tNow("No matches")
	}
	if reveal && n > 0 {
		qo.list.ScrollTo(q.sel, ui.Center)
	}
	count := n
	hashIdx := -1
	if hashHint {
		hashIdx = count
		count++
	}
	if msg != "" {
		count++
	}

	ui.Row(c).FillWidth().Gap(Spacing().M).Children(func() {
		list := ui.List(c, &qo.list, count, func(i int) {
			if i < n {
				var row ui.Element
				if commits {
					row = w.quickCommitRowView(c, &qo.commits[i], i == q.sel, i)
				} else {
					row = w.quickRefRowView(c, &qo.refs[i], i == q.sel, i)
				}
				if row.Clicked() {
					q.sel = i
					act(i)
				}
				return
			}
			if i == hashIdx {
				quickHashHint(c)
				return
			}
			ui.Text(c, msg).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
		}).Height(listH)
		if showPreview {
			list.Width(440).Shrink(0)
		} else {
			list.Grow(1).MinWidth(0)
		}
		if showPreview {
			ui.Column(c).Grow(1).MinWidth(0).Height(listH).Radius(Radius().Row).Padding(Spacing().M).Gap(Spacing().S).
				BorderWidth(1).BorderColor(designTokens(t.Dark).BorderSubtle).Children(func() {
				switch {
				case selected != nil:
					w.quickCommitPreview(c, qo, selected, q.query)
				case !commits && n > 0:
					quickRefPreview(c, qo, &qo.refs[q.sel])
				}
			})
		}
	})
	status := ""
	switch {
	case commits && strings.TrimSpace(q.query) == "" && n > 0:
		status = tNowf("The latest {0} loaded commits", itoa(n))
	case commits && qo.capped:
		status = tNowf("The newest {0} matches", itoa(n))
	case !commits && qo.total > n:
		status = tNowf("Showing {0} of {1}", itoa(n), itoa(qo.total))
	}
	hint := T(c, "↵ show in Commits")
	sheetFooter(c, true, []string{hint, T(c, "↑↓ move"), T(c, "esc close")}, func() {
		ui.Text(c, status).FontSize(Typography().Caption).TextColor(t.TextMuted)
	})
}

// quickRowButton is the shared shell of a result row.
func quickRowButton(c *ui.Context, key, label string, selected bool, body func(t *ui.Theme)) ui.Element {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	var el ui.Element
	ui.Box(c).Children(func() {
		el = ui.ButtonBase(c.Key(key)).FillWidth().MinHeight(32).Radius(Radius().Row).
			Padding(4, 10).Gap(8).AlignItems(ui.Center).Label(label)
		if tint, ok := rowTint(tokens, selected, el.Hovered()); ok {
			el.Background(tint)
		}
		el.Children(func() { body(t) })
	})
	return el
}

// quickCommitRowView is a commit hit: the hash and subject with the matches
// marked, then who and when.
func (w *Window) quickCommitRowView(c *ui.Context, row *quickCommitRow, selected bool, i int) ui.Element {
	return quickRowButton(c, "qc:"+itoa(i), row.c.Subject, selected, func(t *ui.Theme) {
		mark := searchMarkColor(t)
		ui.Icon(c, iconCommit).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
		ui.RichText(c, markedSpans(row.c.Short, 0, len(row.c.Short), row.hashHL, mark)...).Font(gdCodeFont()).
			FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
		ui.RichText(c, markedSpans(row.c.Subject, 0, len(row.c.Subject), row.subjectHL, mark)...).
			FontSize(Typography().Section).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
		if row.exact {
			statusPill(c, T(c, "exact"), ToneInfo)
		}
		ui.RichText(c, markedSpans(row.c.Author, 0, len(row.c.Author), row.authorHL, mark)...).
			FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MaxWidth(110).PassThrough()
		ui.Text(c, gdRelativeTime(c.Locale(), row.c.Time)).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
	})
}

// quickRefRowView is a branch or tag hit: its glyph, the name with the matches
// marked, a "current" note for the checked-out branch and the tip's hash.
func (w *Window) quickRefRowView(c *ui.Context, row *quickRefRow, selected bool, i int) ui.Element {
	return quickRowButton(c, "qr:"+itoa(i), row.name, selected, func(t *ui.Theme) {
		mark := searchMarkColor(t)
		glyph := iconBranch
		switch row.scope {
		case "remote":
			glyph = iconCloud
		case "tag":
			glyph = iconTag
		}
		ui.Icon(c, glyph).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
		name := ui.RichText(c, markedSpans(row.name, 0, len(row.name), row.hl, mark)...).FontSize(Typography().Section).
			SingleLine().Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
		if row.current {
			name.FontWeight(WeightSemibold)
			ui.Text(c, T(c, "current")).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.Accent).SingleLine().Shrink(0).PassThrough()
		}
		if row.head != "" {
			ui.Text(c, row.head).Font(gdCodeFont()).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
		}
	})
}

// quickCommitPreview is the selected commit: who, when, the subject and the
// rest of the message, every match marked.
func (w *Window) quickCommitPreview(c *ui.Context, qo *quickOpenState, row *quickCommitRow, query string) {
	t := c.Theme()
	mark := searchMarkColor(t)
	words := quickQueryWords(query)
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.RichText(c, markedSpans(row.c.Author, 0, len(row.c.Author), row.authorHL, mark)...).FontSize(Typography().Body).
			FontWeight(WeightSemibold).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		ui.Text(c, "· "+gdCommitTime(row.c.Time)).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().Shrink(0)
		ui.Spacer(c)
		ui.RichText(c, markedSpans(row.c.Short, 0, len(row.c.Short), row.hashHL, mark)...).Font(gdCodeFont()).
			FontSize(Typography().BodySmall).TextColor(t.Accent).SingleLine().Shrink(0)
	})
	ui.RichText(c, markedSpans(row.c.Subject, 0, len(row.c.Subject), row.subjectHL, mark)...).
		FontSize(Typography().Heading).FontWeight(WeightSemibold)
	body := ""
	if _, rest, ok := strings.Cut(qo.msg, "\n"); ok {
		body = strings.TrimSpace(rest)
	}
	if body != "" {
		var ranges [][2]int
		if !strings.HasPrefix(strings.TrimSpace(query), "#") && !strings.HasPrefix(strings.TrimSpace(query), "@") {
			ranges = tokenMatchRanges(body, words)
		}
		ui.RichText(c, markedSpans(body, 0, len(body), ranges, mark)...).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
	}
	w.quickCommitFiles(c, qo, query)
	ui.Spacer(c)
	sh := w.activeShell()
	ui.Row(c).Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
		if compactPrimaryButton(c, T(c, "Show in Commits")+"  ↩").Clicked() && sh != nil {
			w.quickActCommit(sh, *row)
		}
		if compactButton(c, T(c, "Copy hash")).Clicked() && sh != nil {
			sh.copyTextToClipboard(row.c.Hash)
		}
	})
}

// quickCommitFileRows is how many of a commit's files the preview lists.
const quickCommitFileRows = 6

// quickCommitFiles is the preview's "N files" list: the status, the name with
// the query marked, and the folder after it.
func (w *Window) quickCommitFiles(c *ui.Context, qo *quickOpenState, query string) {
	if len(qo.files) == 0 {
		return
	}
	t := c.Theme()
	pal := gdPaletteFor(t)
	mark := searchMarkColor(t)
	words := quickQueryWords(query)
	ui.Text(c, strings.ToUpper(tNowf("{0:file|files}", len(qo.files)))).FontSize(Typography().Caption).FontWeight(WeightSemibold).
		TextColor(t.TextMuted).Height(secHeadHeight - 2)
	for i, f := range qo.files {
		if i == quickCommitFileRows {
			ui.Text(c, Tf(c, "and {0} more", len(qo.files)-i)).FontSize(Typography().Caption).TextColor(t.TextMuted)
			break
		}
		letter := gdStatusLetter(&f)
		ink := gdStatusLetterColor(f.Status, pal, t)
		dir, name := "", f.Path
		if j := strings.LastIndex(f.Path, "/"); j >= 0 {
			dir, name = f.Path[:j+1], f.Path[j+1:]
		}
		ui.Row(c).FillWidth().Height(26).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(16, 16).Shrink(0).Center().Radius(4).Background(ink.Alpha(0.16)).Children(func() {
				ui.Text(c, letter).Font(gdCodeFont()).FontSize(10).FontWeight(WeightSemibold).TextColor(ink)
			})
			ui.RichText(c, markedSpans(name, 0, len(name), tokenMatchRanges(name, words), mark)...).FontSize(Typography().BodySmall).
				FontWeight(WeightMedium).SingleLine().Ellipsis("…").Shrink(0)
			ui.Text(c, dir).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		})
	}
}

// quickRefPreview is the selected branch or tag: what it is and its full name.
func quickRefPreview(c *ui.Context, qo *quickOpenState, row *quickRefRow) {
	t := c.Theme()
	kind := T(c, "Branch")
	switch row.scope {
	case "remote":
		kind = T(c, "Remote branch")
	case "tag":
		kind = T(c, "Tag")
	}
	ui.Text(c, kind).FontSize(Typography().Caption).TextColor(t.TextMuted)
	ui.Text(c, row.name).FontSize(Typography().Heading).FontWeight(WeightSemibold)
	ui.Text(c, row.refFull()).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
	if tip := qo.tip; tip != nil && qo.tipAsk == row.refFull() {
		ui.Divider(c)
		ui.Text(c, Tf(c, "Points at {0}", tip.Short)).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
		ui.Text(c, tip.Subject).FontSize(Typography().Section).FontWeight(WeightSemibold)
		ui.Text(c, tip.Author+" · "+gdCommitTime(tip.Time)).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
	} else if row.head != "" {
		ui.Text(c, Tf(c, "Points at {0}", row.head)).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
	}
}
