package nativeui

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

/**
 * [INPUT]: gitworkbench.FilterCommits（Git 一侧的路径 / 日期 / 范围查询）、提交列表头（git_review_split.go）、文字搜索（git_list_head.go）
 * [OUTPUT]: 提交列表头里的 Filters 按钮与弹层（Path 是输入加下拉，候选同 Author / Path 小弹层，见 commit_filter_picker.go）、每个生效条件一颗可点掉的 chip（commitFilterChips / dropCommitFilterPart）（Path、Since、Until、Current branch only、单条引用 Ref）、已应用的结果 commits、baseCommits（文字搜索作用的底表）、clear / reload；筛选中的列表只画圆点（行不再相邻），摘要写明 “N of …”，头部有一键清除
 * [POS]: 2026-11-12 决定第 (14) 条的界面；文字搜索仍在已读入的窗口里筛，Filters 是 Git 的查询，两者叠加
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

// commitFilterState is the Filters popover and what Git last answered. The
// edit fields are what the popover shows; applied is what the list was read
// with — typing changes nothing until Apply.
type commitFilterState struct {
	open               bool
	path, since, until string
	pathSel            int // the Path field's candidate the arrows are on (-1: the typed text)
	author             string
	currentOnly        bool
	ref                string // one ref's history (full name); wins over currentOnly
	applied            gitworkbench.CommitFilter
	commits            []gitworkbench.CommitInfo
	loading            bool
	err                string
	gen                uint64
}

// load copies what is applied into the edit fields.
func (f *commitFilterState) load() {
	a := f.applied
	f.path, f.since, f.until, f.author, f.currentOnly, f.ref = a.Path, a.Since, a.Until, a.Author, a.CurrentBranchOnly, a.Ref
	f.pathSel = -1
}

// commitFilterOn says whether the list is the answer of a Git-side filter.
func (s *Shell) commitFilterOn() bool { return s.gitMore.cfilter.applied.Active() }

// baseCommits is the list the text search works on: the Git-side filter's
// answer when one is applied, else the graph's commits.
func (s *Shell) baseCommits() []gitworkbench.CommitInfo {
	if s.commitFilterOn() {
		return s.gitMore.cfilter.commits
	}
	return s.git.commits
}

// applyCommitFilter reads the edited filter from Git. An empty one is a clear.
func (s *Shell) applyCommitFilter() {
	f := &s.gitMore.cfilter
	next := gitworkbench.CommitFilter{
		Path: strings.TrimSpace(f.path), Since: strings.TrimSpace(f.since), Until: strings.TrimSpace(f.until),
		Author: strings.TrimSpace(f.author), CurrentBranchOnly: f.currentOnly, Ref: strings.TrimSpace(f.ref),
	}
	if !next.Active() {
		s.clearCommitFilter()
		return
	}
	f.applied = next
	s.reloadCommitFilter()
}

// reloadCommitFilter asks Git again with the applied filter (the history moved
// on, or the filter just changed). The old answer stays until the new lands.
func (s *Shell) reloadCommitFilter() {
	if s.git == nil || s.git.root == "" || !s.commitFilterOn() {
		return
	}
	f := &s.gitMore.cfilter
	q, root := f.applied, s.git.root
	q.Hidden, q.Limit = slices.Clone(s.graphHiddenList()), s.graphWindow()
	f.gen++
	gen := f.gen
	f.loading, f.err = true, ""
	runner := s.git.runner
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		commits, err := runner.FilterCommits(ctx, root, q)
		s.applyGuarded(func() uint64 { return s.gitMore.cfilter.gen }, gen, func() {
			if s.git == nil || s.git.root != root {
				return
			}
			f := &s.gitMore.cfilter
			f.loading = false
			if err != nil {
				f.err = gitFailureText(err)
				s.pendingToast = tNowf("Commit filter failed: {0}", f.err)
				return
			}
			f.commits = commits
		})
	}()
}

// clearCommitFilter drops the Git-side filter and its answer.
func (s *Shell) clearCommitFilter() {
	f := &s.gitMore.cfilter
	gen := f.gen + 1
	*f = commitFilterState{gen: gen}
}

// commitFilterButton is the Filters button of the Commits head and its popover.
func (s *Shell) commitFilterButton(c *ui.Context) {
	k := gorexColorsOf(c.Theme().Dark)
	f := &s.gitMore.cfilter
	label := tNow("Filter commits by path, date or branch")
	btn := gorexIconButton(c, k, iconFilter, T(c, "Commit filters"), label, f.open || s.commitFilterOn(), gorexPaneBtn, gorexPaneGlyph)
	if btn.Clicked() {
		f.open = !f.open
		if f.open { // the popover opens showing what is applied
			f.load()
		}
	}
	if f.open {
		ui.Popover(c, btn, &f.open, func() { s.commitFilterPanel(c) })
	}
}

func (s *Shell) commitFilterPanel(c *ui.Context) {
	t := c.Theme()
	sp := Spacing()
	f := &s.gitMore.cfilter
	ui.Column(c).Width(320).Padding(sp.M).Gap(sp.S).Children(func() {
		submit := false
		captionedField(c, T(c, "Path"), T(c, "A file or folder, relative to the repository"), func() {
			// The input with the repository's folders and files under it. A
			// candidate fills the field (the dates may still be to fill in);
			// Enter on the typed text applies.
			typed := f.path
			text, picked := s.commitPickerIn(c, "path", "panel", T(c, "Filter path"), "internal/app", commitPickState{&f.path, &f.pathSel}, 132, false)
			if picked {
				f.path = text
				if text == typed {
					submit = true
				} else {
					f.pathSel = -1
				}
			}
		})
		ui.Row(c).FillWidth().Gap(sp.S).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				captionedField(c, T(c, "Since"), "", func() {
					submit = textField(c, &f.since).Label(T(c, "Filter since")).Placeholder("YYYY-MM-DD").FillWidth().Submitted() || submit
				})
			})
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				captionedField(c, T(c, "Until"), "", func() {
					submit = textField(c, &f.until).Label(T(c, "Filter until")).Placeholder("YYYY-MM-DD").FillWidth().Submitted() || submit
				})
			})
		})
		was := f.currentOnly
		ui.Checkbox(c, &f.currentOnly, T(c, "Current branch only"))
		if f.currentOnly && !was {
			f.ref = "" // the two are alternatives: the one just chosen stands
		}
		if f.err != "" {
			ui.Text(c, f.err).FontSize(Typography().Caption).TextColor(t.Danger)
		}
		ui.Row(c).FillWidth().Gap(sp.S).Justify(ui.End).Children(func() {
			if compactButton(c, T(c, "Clear")).Disabled(!s.commitFilterOn() && f.path == "" && f.since == "" && f.until == "" && f.author == "" && f.ref == "" && !f.currentOnly).Clicked() {
				s.clearCommitFilter()
				f.open = false
			}
			if compactPrimaryButton(c, T(c, "Apply")).Clicked() {
				submit = true
			}
		})
		if submit {
			s.applyCommitFilter()
			f.open = false
		}
	})
}

// commitFilterSummary is the text that says what the list is filtered by.
func (s *Shell) commitFilterSummary() string {
	a := s.gitMore.cfilter.applied
	var parts []string
	if a.Author != "" {
		parts = append(parts, a.Author)
	}
	if a.Path != "" {
		parts = append(parts, a.Path)
	}
	switch {
	case a.Since != "" && a.Until != "":
		parts = append(parts, a.Since+" – "+a.Until)
	case a.Since != "":
		parts = append(parts, tNowf("since {0}", a.Since))
	case a.Until != "":
		parts = append(parts, tNowf("until {0}", a.Until))
	}
	switch {
	case a.Ref != "":
		parts = append(parts, shortRefName(a.Ref))
	case a.CurrentBranchOnly:
		parts = append(parts, tNow("current branch"))
	}
	return strings.Join(parts, " · ")
}

// commitFilterChip is one active criterion of the Git-side filter, as the list
// head draws it: kind names which field a click on its × drops.
type commitFilterChip struct {
	kind string // "author", "path", "dates" or "branch"
	text string
}

// commitFilterChips lists what the applied filter keeps, one chip per field:
// the path, the date range, the current-branch limit.
func (s *Shell) commitFilterChips() []commitFilterChip {
	a := s.gitMore.cfilter.applied
	var chips []commitFilterChip
	if a.Author != "" {
		chips = append(chips, commitFilterChip{"author", a.Author})
	}
	if a.Path != "" {
		chips = append(chips, commitFilterChip{"path", a.Path})
	}
	switch {
	case a.Since != "" && a.Until != "":
		chips = append(chips, commitFilterChip{"dates", a.Since + " – " + a.Until})
	case a.Since != "":
		chips = append(chips, commitFilterChip{"dates", tNowf("since {0}", a.Since)})
	case a.Until != "":
		chips = append(chips, commitFilterChip{"dates", tNowf("until {0}", a.Until)})
	}
	switch {
	case a.Ref != "":
		chips = append(chips, commitFilterChip{"branch", shortRefName(a.Ref)})
	case a.CurrentBranchOnly:
		chips = append(chips, commitFilterChip{"branch", tNow("current branch")})
	}
	return chips
}

// dropCommitFilterPart removes one criterion and asks Git again with what is
// left; dropping the last one is a clear.
func (s *Shell) dropCommitFilterPart(kind string) {
	f := &s.gitMore.cfilter
	f.load()
	switch kind {
	case "author":
		f.author = ""
	case "path":
		f.path = ""
	case "dates":
		f.since, f.until = "", ""
	case "branch":
		f.currentOnly, f.ref = false, ""
	}
	s.applyCommitFilter()
}

// commitFilterChipView draws one chip: its words and a × that drops it.
func commitFilterChipView(c *ui.Context, chip commitFilterChip) ui.Element {
	t := c.Theme()
	r := designRoles(t.Dark)
	b := tipped(c, ui.ButtonBase(c.Key("cfchip:"+chip.kind)).Height(20).Padding(0, 4, 0, 8).Gap(3).Radius(Radius().Pill).
		AlignItems(ui.Center).Shrink(1).MinWidth(0).MaxWidth(220).Background(r.AccentSoft).FocusRing(false).
		Label(Tf(c, "Remove filter {0}", chip.text)), T(c, "Remove this filter"))
	b.Children(func() {
		ui.Text(c, chip.text).FontSize(Typography().BodySmall).FontWeight(WeightMedium).TextColor(r.AccentText).
			SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).PassThrough()
		ui.Icon(c, iconClose).Size(11, 11).TextColor(r.AccentText).Shrink(0).PassThrough()
	})
	return b
}
