package nativeui

/**
 * [INPUT]: git_commit_filter_ui.go 的 commitFilterState / applyCommitFilter / dropCommitFilterPart / commitFilterButton、shell.go 的 gitCommitFilter / gitCommitSearchOpen（⌘F 的"聚焦"请求）、commits_table.go 的 commitsSummary、ds_components.go 的 sectionTextAction
 * [OUTPUT]: Commits 列表头（2026-12-07 设计稿 app-commits）：常驻的搜索框（空时右端 ⌘F 键帽）、Branch: All ▾ / Author ▾ / Path ▾ 三枚下拉（Branch 是菜单：All branches / Current branch only；Author 与 Path 各开一个小弹层填一个值，Enter 应用、Clear 清除）、再后是 Filters 漏斗（日期区间）、右端的计数摘要与已生效的日期 / 清除按钮
 * [POS]: 取代"放大镜按钮 + 展开的字段"的列表头；过滤仍是 Git 的查询（gitworkbench.FilterCommits：Path / Author / Since / Until / CurrentBranchOnly），文字搜索仍在已读入的窗口里筛，两者叠加
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

var iconUser = icon(`<circle cx="12" cy="8" r="4"/><path d="M4 21v-1a6 6 0 0 1 6-6h4a6 6 0 0 1 6 6v1"/>`)

// commitFilterPill is one of the head's drop-downs: glyph, "Name: value" (the
// value strong), chevron. active tints it, as a filter that is on.
func commitFilterPill(c *ui.Context, key string, glyph *ui.SVG, name, value string, active bool, tip string) ui.Element {
	t := c.Theme()
	r := designRoles(t.Dark)
	b := ui.ButtonBase(c.Key(key)).Height(Controls().RegularHeight).Padding(0, 8, 0, 10).Gap(6).Shrink(0).Radius(Radius().Control).
		AlignItems(ui.Center).Border(1, designTokens(t.Dark).BorderSubtle).Label(name)
	if active {
		b.Background(r.AccentSoft)
	} else {
		paintHoverFill(b, t.SurfaceHover, Radius().Control)
	}
	b.Children(func() {
		ink := t.TextMuted
		if active {
			ink = r.AccentText
		}
		ui.Icon(c, glyph).Size(14, 14).TextColor(ink).Shrink(0).PassThrough()
		text := name
		if value != "" {
			text += ": "
		}
		ui.Text(c, text).FontSize(Typography().Body).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
		if value != "" {
			ui.Text(c, value).FontSize(Typography().Body).FontWeight(WeightSemibold).TextColor(t.Text).SingleLine().Ellipsis("…").MaxWidth(150).PassThrough()
		}
		ui.Icon(c, iconChevronDown).Size(12, 12).TextColor(t.TextMuted).Shrink(0).PassThrough()
	})
	return tipped(c, b, tip)
}

// commitsHead is the Commits list's head: the search field, the three
// drop-downs and the summary.
func (s *Shell) commitsHead(c *ui.Context) {
	t := c.Theme()
	f := &s.gitMore.cfilter
	a := f.applied
	ui.Row(c).FillWidth().Height(sectionHeadHeight).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		// The search field, ⌘F in its right end while it is empty.
		ui.Row(c).Width(230).Shrink(0).AlignItems(ui.Center).Children(func() {
			field := searchField(c.Key("git-commit-search"), &s.gitCommitFilter).Grow(1).MinWidth(0).Height(Controls().RegularHeight).
				Label(T(c, "Search commits")).Placeholder(T(c, "Search commits"))
			if s.gitCommitSearchOpen { // ⌘F asked for the field
				s.gitCommitSearchOpen = false
				field.Focus()
			}
			s.findGlow(c, field, "commits")
			switch {
			case field.Shortcut(0, ui.KeyDown) || field.Submitted():
				s.findHandoff("commits") // the list takes the keyboard on its first row
			case field.Shortcut(0, ui.KeyEscape):
				// Esc clears the search; with nothing to clear it gives the
				// keyboard to the list.
				if s.gitCommitFilter == "" {
					s.findHandoff("commits")
				}
				s.gitCommitFilter = ""
			}
			if s.gitCommitFilter == "" {
				ui.Row(c.Key("git-commit-search-key")).Absolute().Right(8).Top(0).Bottom(0).AlignItems(ui.Center).PassThrough().Children(func() {
					tipKeycaps(c, []string{"⌘", "F"}, t.Dark, t.Text)
				})
			}
		})

		// Branch: a menu of the two scopes.
		branch := T(c, "All")
		if a.CurrentBranchOnly {
			branch = T(c, "Current")
		}
		pill := commitFilterPill(c, "git-commit-branch", iconBranch, T(c, "Branch"), branch, a.CurrentBranchOnly, T(c, "Which branches the history reads"))
		pill.Menu(func(m *ui.Menu) {
			if m.Item(T(c, "All branches")).Checked(!a.CurrentBranchOnly).Chosen() {
				s.setCommitFilterField(func(f *commitFilterState) { f.currentOnly = false })
			}
			if m.Item(T(c, "Current branch only")).Checked(a.CurrentBranchOnly).Chosen() {
				s.setCommitFilterField(func(f *commitFilterState) { f.currentOnly = true })
			}
		})

		s.commitValuePill(c, "author", iconUser, T(c, "Author"), T(c, "Filter author"), a.Author, T(c, "Name or email contains…"),
			func(f *commitFilterState) *string { return &f.author })
		s.commitValuePill(c, "path", iconFile, T(c, "Path"), T(c, "Filter path"), a.Path, "internal/app",
			func(f *commitFilterState) *string { return &f.path })

		s.commitFilterButton(c)
		ui.Spacer(c)

		summary := commitsSummary(c.Locale(), len(s.git.commits), s.git.commitTotal, -1)
		switch {
		case s.commitFilterOn():
			// Git's own filter reads its own list: its size is all that is known.
			summary = tNowf("{0:commit|commits}", len(s.filteredCommits()))
			if f.loading {
				summary = tNow("Filtering…")
			}
		case strings.TrimSpace(s.gitCommitFilter) != "":
			summary = commitsSummary(c.Locale(), len(s.git.commits), s.git.commitTotal, len(s.filteredCommits()))
		}
		ui.Text(c, summary).FontSize(Typography().Body).FontWeight(WeightMedium).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
		for _, chip := range s.commitFilterChips() {
			if chip.kind == "dates" && commitFilterChipView(c, chip).Clicked() {
				s.dropCommitFilterPart(chip.kind)
			}
		}
		if s.commitFilterOn() && sectionTextAction(c, T(c, "Clear Filters"), T(c, "Show every commit again")).Clicked() {
			s.clearCommitFilter()
		}
		if n := s.graphHiddenCount(); n > 0 {
			if sectionTextAction(c, Tf(c, "{0} hidden · Show All", itoa(n)), T(c, "Show every branch in the graph")).Clicked() {
				s.showAllInGraph()
			}
		}
	})
}

// setCommitFilterField applies the filter as it stands with one field changed.
func (s *Shell) setCommitFilterField(change func(*commitFilterState)) {
	f := &s.gitMore.cfilter
	a := f.applied
	f.path, f.since, f.until, f.author, f.currentOnly = a.Path, a.Since, a.Until, a.Author, a.CurrentBranchOnly
	change(f)
	s.applyCommitFilter()
}

// commitValuePill is a drop-down that opens a small field for one value (the
// author, the path); Enter applies, Clear takes it off.
func (s *Shell) commitValuePill(c *ui.Context, kind string, glyph *ui.SVG, name, fieldLabel, applied, placeholder string, field func(*commitFilterState) *string) {
	open := s.commitPillOpen == kind
	pill := commitFilterPill(c, "git-commit-"+kind, glyph, name, applied, applied != "", name)
	if pill.Clicked() {
		if open {
			s.commitPillOpen = ""
		} else {
			s.commitPillOpen, s.commitPillText, s.commitPillSel = kind, applied, -1
		}
		open = s.commitPillOpen == kind
	}
	if !open {
		return
	}
	shown := true
	ui.Popover(c, pill, &shown, func() {
		sp := Spacing()
		ui.Column(c).Width(300).Padding(sp.M).Gap(sp.S).Children(func() {
			// The input and the known values under it; Enter, a click on a
			// value or Apply applies.
			text, apply := s.commitPicker(c, kind, fieldLabel, placeholder, applied)
			ui.Row(c).FillWidth().Gap(sp.S).Justify(ui.End).Children(func() {
				if compactButton(c, T(c, "Clear")).Disabled(applied == "" && strings.TrimSpace(s.commitPillText) == "").Clicked() {
					s.commitPillOpen = ""
					s.setCommitFilterField(func(f *commitFilterState) { *field(f) = "" })
				}
				if compactPrimaryButton(c, T(c, "Apply")).Clicked() {
					apply = true
				}
			})
			if apply {
				text = strings.TrimSpace(text)
				s.commitPillOpen = ""
				s.setCommitFilterField(func(f *commitFilterState) { *field(f) = text })
			}
		})
	})
	if !shown {
		s.commitPillOpen = ""
	}
}
