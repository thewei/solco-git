package nativeui

/**
 * [INPUT]: quick_launch.go 的 quickLaunch（tab / query）、quick_open.go 的 quickOpenState（kids 与各来源的行数）、ds_components.go 的 segmentedTrack / segmentFacePadded、tooltip.go 的 tipKeycaps
 * [OUTPUT]: 搜索中心的输入框与范围条（2026-12-07 设计稿 app-search）：quickSearchBox（输入框 + 空时右端的 esc 键帽）、quickScopeBar（输入框下的范围分段 All · Commits · Branches & tags · Files · Code · Repos，每段的命中数是 neutralCountBadge 角标（每段留足角标的高度，有无数字条带都不变高），右侧语法提示 # commit / @ author）、quickScopeCounts（命中数的来源：All 标签里四个来源都已知，其它标签只知道自己这一个）、quickNextScope（⇥ / ⇧⇥ 轮换范围）、quickResultsLine（底栏右端的 "N results"）
 * [POS]: 三个搜索体（All / Commits+Refs / Files+Code）和 Repos 体共用；输入框在上、范围条在下，与设计稿同序；提示只写已实现的语法（# 与 @），"/ path" 与 "> action" 不在这里画
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// quickScopeNames are the scope tabs in order; the index is the tab id.
func quickScopeNames() [6]string {
	return [6]string{tNow("All"), tNow("Commits"), tNow("Branches & tags"), tNow("Files"), tNow("Code"), tNow("Repos")}
}

// quickScopeCounts is the hit count of each scope tab and whether it is known.
// On All the four sources are all in step, so every count is; on another tab
// only its own is, and All, the sum, is not.
func (q *quickLaunch) quickScopeCounts() (n [6]int, known [6]bool) {
	if q.qo == nil {
		return
	}
	if q.tab == quickTabAll {
		sum := 0
		for kid, tab := range quickKidTabs {
			k := q.qo.kids[kid]
			if k == nil || k.loading {
				continue
			}
			n[tab] = max(k.total, k.quickCount(tab))
			known[tab] = true
			sum += n[tab]
		}
		n[quickTabAll], known[quickTabAll] = sum, true
		return
	}
	if q.tab < quickTabRepos && !q.qo.loading {
		n[q.tab] = max(q.qo.total, q.qo.quickCount(q.tab))
		known[q.tab] = true
	}
	return
}

// quickSearchBox is the palette's query field, with the esc keycap at its right
// end while it is empty (the design's field). It returns the field.
func quickSearchBox(c *ui.Context, q *quickLaunch, label, placeholder string) ui.Element {
	t := c.Theme()
	var field ui.Element
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		field = searchField(c, &q.query).Grow(1).MinWidth(0).AutoFocus().Label(label).Placeholder(placeholder)
		if q.refocus {
			q.refocus = false
			field.Focus()
		}
		if q.hashHit() {
			// left of the field's own clear button
			ui.Row(c.Key("quick-hash")).Absolute().Right(36).Top(0).Bottom(0).AlignItems(ui.Center).PassThrough().Children(func() {
				statusPill(c, T(c, "hash prefix"), ToneInfo)
			})
		} else if q.query == "" {
			ui.Row(c.Key("quick-esc")).Absolute().Right(10).Top(0).Bottom(0).AlignItems(ui.Center).PassThrough().Children(func() {
				tipKeycaps(c, []string{"esc"}, t.Dark, t.Text)
			})
		}
	})
	return field
}

// quickScopeBar is the scope switch under the query field and the syntax hints
// at its right. It reports whether the scope changed (the caller draws the next
// frame with the new tab).
func (w *Window) quickScopeBar(c *ui.Context, q *quickLaunch) bool {
	t := c.Theme()
	names := quickScopeNames()
	counts, known := q.quickScopeCounts()
	chosen := q.tab
	changed := false
	ui.Row(c).FillWidth().Gap(Spacing().M).AlignItems(ui.Center).Children(func() {
		tabs := ui.SegmentedBase(c, &chosen, len(names))
		segmentedTrack(c, tabs, T(c, "Quick open"))
		tabs.Track.Children(func() {
			for i, name := range names {
				// The badge is 16 high: every tab holds that much, with or
				// without a number, so the strip never changes height.
				segmentFacePadded(c, tabs, i, i == chosen, name, t.Space(2)).MinHeight(16 + 2*t.Space(1)).Children(func() {
					ui.Text(c, name).SingleLine()
					if known[i] {
						neutralCountBadge(c, itoa(counts[i]))
					}
				})
			}
		})
		if tabs.Track.Changed() {
			changed = true
		}
		ui.Spacer(c)
		hint := func(mark, word string) {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, mark).Font(gdCodeFont()).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.TextMuted)
				ui.Text(c, word).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine()
			})
		}
		hint("#", T(c, "commit"))
		hint("@", T(c, "author"))
		hint("/", T(c, "path"))
		hint(">", T(c, "action"))
	})
	if changed && chosen != q.tab {
		q.tab, q.sel, q.reveal = chosen, 0, false // the query stays: the same words, another place to look
		return true
	}
	return false
}

// quickNextScope cycles the scope for ⇥ (and ⇧⇥ backwards), keeping the query.
func (w *Window) quickNextScope(field ui.Element) {
	q := &w.quick
	step := 0
	switch {
	case field.Shortcut(0, ui.KeyTab):
		step = 1
	case field.Shortcut(ui.Shift, ui.KeyTab):
		step = -1
	}
	if step == 0 || w.activeShell() == nil {
		return
	}
	if q.tab == quickTabRepos {
		q.tab, q.sel, q.reveal = quickTabAll, 0, false
		return
	}
	q.tab, q.sel, q.reveal = (q.tab+step+quickTabRepos)%quickTabRepos, 0, false
}

// quickResultsLine is the footer's right end: how many results the scope has.
func quickResultsLine(q *quickLaunch) string {
	n, known := q.quickScopeCounts()
	if !known[q.tab] {
		return ""
	}
	line := tNowf("{0:result|results}", n[q.tab])
	if took, ok := q.qo.answeredIn(); ok {
		line += tNowf(" · {0} ms", int(took.Milliseconds()))
	}
	return line
}

// quickHashPrefix is whether a query reads as the start of a commit hash: four
// to forty hex digits and nothing else.
func quickHashPrefix(query string) bool {
	q := strings.TrimSpace(query)
	if len(q) < 4 || len(q) > 40 {
		return false
	}
	for _, r := range q {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

// hashHit is whether the query is a hash prefix that some commit starts with.
func (q *quickLaunch) hashHit() bool {
	if q.qo == nil || q.tab == quickTabRepos || !quickHashPrefix(q.query) {
		return false
	}
	states := []*quickOpenState{q.qo}
	if q.tab == quickTabAll {
		states = q.qo.kids[:]
	}
	for _, k := range states {
		if k == nil {
			continue
		}
		for _, row := range k.commits {
			if row.exact {
				return true
			}
		}
	}
	return false
}

// quickHashHint is the line under a hash-prefix result.
func quickHashHint(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(6).Padding(10, 16).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, T(c, "A hash prefix goes straight to the commit. Type more characters to narrow it.")).
			FontSize(Typography().Caption).TextColor(t.TextMuted)
	})
}
