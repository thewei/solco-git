package nativeui

/**
 * [INPUT]: datatable.go 的 tableSpec / tableLayout / tableHeader、git_service.go 的 commits 与 commitTotal（Git 数出来的真实总数）、gitworkbench.CommitInfo
 * [OUTPUT]: commitsTable（Commits 表的列：主题 / 作者 / 提交 / 日期）、sortCommits（只排已载入的行，稳定）、commitsSummary（头部计数，如实：「12 条匹配 · 已载 400 / 共 5,321」）、commitsFooterNote（还有没载入的才出现）、commitsSortNote（排序条的说明）、Shell.commitsTableHead（列头 + 排序说明条）、commitsAutoLoads（无限加载只在没有搜索 / 排序时）
 * [POS]: 2026-12-07 UI v2：Commits 是第一个数据表。排序只作用于已载入的行并在条上明说（用户定的口径）；排序时图谱关掉（相邻行不再相邻）；总条数来自 rev-list --count，超过 MaxGraphLimit 的部分如实写出，不假装能载入
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// commitsNearEnd is how many rows before the last start loading the next page.
const commitsNearEnd = 40

// commitsTable names the Commits list's columns. The subject column holds the
// graph, the ref chips and the subject; the others are right-anchored.
var commitsTable = tableSpec{Name: "commits", Cols: []tableColumn{
	{ID: "subject", Title: "Subject", TitleKey: "commits.col.subject", Flex: true, Sortable: true},
	{ID: "author", Title: "Author", TitleKey: "commits.col.author", Width: commitAuthorColW, Min: 40, Max: 260, Sortable: true, Optional: true,
		ShowFrom: gitCommitsShowAuthor, Auto: commitAuthorAuto},
	{ID: "hash", Title: "Commit", TitleKey: "commits.col.commit", Width: commitHashColW, Min: 56, Max: 120, Optional: true},
	{ID: "date", Title: "Date", TitleKey: "commits.col.date", Width: commitDateColW, Min: 48, Max: 140, Sortable: true, Optional: true,
		ShowFrom: gitCommitsShowAge},
}}

// commitAuthorAuto is the author column's own width until the user drags it:
// the avatar alone on a narrow center, the name from gitCommitsShowAuthorName,
// a longer one on a wide center.
func commitAuthorAuto(contentW float32) float32 {
	switch {
	case contentW < gitCommitsShowAuthorName:
		return commitAvatarSize
	case contentW >= gitCommitsAuthorWide:
		return commitAuthorWideW
	}
	return commitAuthorColW
}

// commitAuthorNamed is whether an author column of width w has room for the
// name beside the avatar (otherwise the avatar stands alone, the name in its tip).
func commitAuthorNamed(w float32) bool { return w >= 72 }

// sortCommits returns the rows ordered by the sort, a copy: the source is
// never reordered. Ties keep the source's order. An inactive sort returns the
// rows as they are.
func sortCommits(rows []gitworkbench.CommitInfo, by tableSort) []gitworkbench.CommitInfo {
	if !by.Active() {
		return rows
	}
	out := slices.Clone(rows)
	var compare func(a, b gitworkbench.CommitInfo) int
	switch by.ID {
	case "subject":
		compare = func(a, b gitworkbench.CommitInfo) int {
			return cmp.Compare(strings.ToLower(a.Subject), strings.ToLower(b.Subject))
		}
	case "author":
		compare = func(a, b gitworkbench.CommitInfo) int {
			return cmp.Compare(strings.ToLower(a.Author), strings.ToLower(b.Author))
		}
	case "date":
		compare = func(a, b gitworkbench.CommitInfo) int { return a.Time.Compare(b.Time) }
	default:
		return rows
	}
	slices.SortStableFunc(out, func(a, b gitworkbench.CommitInfo) int {
		if by.Desc {
			return compare(b, a)
		}
		return compare(a, b)
	})
	return out
}

// commitsSummary is the head's count, and it never claims more than it knows.
// loaded is the commits read, total the graph's real size (0 = not read yet),
// matches the rows a text search left (-1 = no search). loc is the language.
func commitsSummary(loc string, loaded, total, matches int) string {
	say := func(key string, kv ...any) string { return appCatalog.Format(loc, key, msgArgs(kv)) }
	whole := say("commits.summary", "count", loaded)
	if total > loaded {
		whole = say("commits.summary.partial", "loaded", loaded, "total", total)
	}
	switch {
	case matches < 0:
		return whole
	case total > loaded:
		return say("commits.summary.matchesLoaded", "matches", matches, "loaded", loaded)
	}
	return say("commits.summary.matches", "matches", matches, "whole", say("commits.summary", "count", loaded))
}

// commitsFooterNote is the line under the list, only while commits remain
// unloaded: how many, and the limit when it is the reason.
func commitsFooterNote(loc string, loaded, total int) string {
	if total <= loaded {
		return ""
	}
	if loaded >= gitworkbench.MaxGraphLimit {
		return appCatalog.Format(loc, "commits.footer.capped", msgArgs([]any{"loaded", loaded, "total", total, "max", gitworkbench.MaxGraphLimit}))
	}
	return appCatalog.Format(loc, "commits.footer", msgArgs([]any{"loaded", loaded, "total", total}))
}

// commitsSortNote explains what a sort covers: only the commits read so far.
// column is the sorted column's title as the head shows it.
func commitsSortNote(loc, column string, desc bool, loaded, total int) string {
	arrow := "↑"
	if desc {
		arrow = "↓"
	}
	if total > loaded {
		return appCatalog.Format(loc, "commits.sort.notePartial", msgArgs([]any{"column", column, "arrow", arrow, "loaded", loaded, "total", total}))
	}
	return appCatalog.Format(loc, "commits.sort.note", msgArgs([]any{"column", column, "arrow", arrow}))
}

// commitsAutoLoads is whether reaching the end of the list reads the next page:
// not while a search or a sort is showing a subset or a reordering of what is
// loaded (it would chase rows that may never come).
func (s *Shell) commitsAutoLoads() bool {
	if s.git == nil {
		return false
	}
	return strings.TrimSpace(s.gitCommitFilter) == "" && !s.commitFilterOn() && !s.tableLayout(commitsTable, 0).sort.Active()
}

// commitsLayout is the Commits table as this frame draws it.
func (s *Shell) commitsLayout(c *ui.Context) tableLayout {
	windowW, _ := c.Size()
	return s.tableLayout(commitsTable, s.gitCenterWidth(windowW))
}

// commitsTableHead is the column head, and under it, while sorted, the bar
// that says what the sort covers.
func (s *Shell) commitsTableHead(c *ui.Context) {
	t := c.Theme()
	l := s.commitsLayout(c)
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		s.tableHeader(c, l, commitRowInset, commitRowGap)
		if !l.sort.Active() {
			return
		}
		col, _ := commitsTable.col(l.sort.ID)
		ui.Row(c).FillWidth().Shrink(0).Padding(4, commitRowInset).Gap(8).AlignItems(ui.Center).
			Background(designRoles(t.Dark).Accent.Alpha(0.08)).Children(func() {
			ui.Text(c, commitsSortNote(c.Locale(), columnTitle(c, col), l.sort.Desc, len(s.git.commits), s.git.commitTotal)).
				FontSize(Typography().Caption).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if sectionTextAction(c, tr(c, "commits.sort.clear"), tr(c, "commits.sort.clearTip")).Clicked() {
				s.setTableSort(commitsTable.Name, tableSort{})
			}
		})
	})
}

// commitsFooter is the line under the list while commits remain unloaded: how
// many, a spinner while the next page reads, and, where reaching the end does
// not read it (a search or a sort is showing), a button that does.
func (s *Shell) commitsFooter(c *ui.Context, filtering, sorted bool) {
	t := c.Theme()
	note := commitsFooterNote(c.Locale(), len(s.git.commits), s.git.commitTotal)
	if note == "" && !s.git.commitsLoading {
		return
	}
	if note == "" {
		note = tr(c, "commits.footer.loading")
	}
	canMore := len(s.git.commits) < gitworkbench.MaxGraphLimit
	ui.Row(c).FillWidth().Shrink(0).Padding(4, 10).Gap(8).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(designTokens(t.Dark).BorderSubtle).Children(func() {
		ui.Text(c, note).FontSize(Typography().Caption).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		switch {
		case s.git.commitsLoading:
			ui.Spinner(c).Size(12, 12)
		case canMore && (filtering || sorted):
			if compactButton(c, tr(c, "commits.loadMore")).Clicked() {
				s.loadMoreCommits()
			}
		}
	})
}
