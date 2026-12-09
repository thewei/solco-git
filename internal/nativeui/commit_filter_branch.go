package nativeui

/**
 * [INPUT]: shell.go 的 commitPillOpen / commitPillText / commitPillSel、git_service.go 的 branches / remoteBranches / tags（侧栏已读入的引用，不另起进程）、commit_filter_picker.go 的 matchPickOptions / commitPickOption、commits_filter_bar.go 的 commitFilterPill、gitworkbench.CommitFilter.Ref（solco-gitkit v0.5.0）
 * [OUTPUT]: Commits 列表头 Branch 下拉（2026-12-09）：弹层 = 筛选输入 + 两个范围行（All branches / Current branch only，常驻在最上）+ 引用候选（本地分支，当前分支在前；远程分支；标签），↑↓ 走、↵ 取所选（没走过就取第一条匹配）、点一行直接应用；选一条引用 = 只读它的历史（Ref），范围行清掉 Ref；shortRefName（refs/heads/ 等前缀去掉后显示）
 * [POS]: 取代只有两个范围的菜单；候选只来自已读入的引用，Git 一侧（FilterCommits）仍是唯一的判官——Ref 不是提交时由 gitkit 拒绝并在列表头说明
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// branchPickOption is one ref the Branch picker offers; ref is the full name.
type branchPickOption struct {
	label, ref string
	glyph      *ui.SVG
}

// shortRefName is a ref as a person says it: without refs/heads/, refs/remotes/
// or refs/tags/.
func shortRefName(ref string) string {
	for _, p := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		if rest, ok := strings.CutPrefix(ref, p); ok {
			return rest
		}
	}
	return ref
}

// commitBranchOptions lists the refs the sidebar has read: the current branch
// first, then the other local branches, the remote ones and the tags.
func (s *Shell) commitBranchOptions() []branchPickOption {
	if s.git == nil {
		return nil
	}
	var out []branchPickOption
	for _, b := range s.git.branches {
		if b.Current {
			out = append(out, branchPickOption{b.Name, "refs/heads/" + b.Name, iconBranch})
		}
	}
	for _, b := range s.git.branches {
		if !b.Current {
			out = append(out, branchPickOption{b.Name, "refs/heads/" + b.Name, iconBranch})
		}
	}
	for _, b := range s.git.remoteBranches {
		name := b.Remote + "/" + b.Name
		out = append(out, branchPickOption{name, "refs/remotes/" + name, iconCloud})
	}
	for _, tag := range s.git.tags {
		out = append(out, branchPickOption{tag.Name, "refs/tags/" + tag.Name, iconTag})
	}
	return out
}

// matchBranchOptions filters the refs by the typed words, in the order of
// matchPickOptions (prefix hits first), at most limit.
func matchBranchOptions(opts []branchPickOption, query string, limit int) []branchPickOption {
	flat := make([]commitPickOption, len(opts))
	at := map[string]int{}
	for i, o := range opts {
		flat[i] = commitPickOption{value: o.label}
		if _, dup := at[o.label]; !dup {
			at[o.label] = i
		}
	}
	var out []branchPickOption
	for _, hit := range matchPickOptions(flat, query, limit) {
		out = append(out, opts[at[hit.value]])
	}
	return out
}

// commitBranchPill is the Branch drop-down of the Commits head: what the
// history reads — every branch, the current one, or a single ref.
func (s *Shell) commitBranchPill(c *ui.Context, a gitworkbench.CommitFilter) {
	value := T(c, "All")
	switch {
	case a.Ref != "":
		value = shortRefName(a.Ref)
	case a.CurrentBranchOnly:
		value = T(c, "Current")
	}
	open := s.commitPillOpen == "branch"
	pill := commitFilterPill(c, "git-commit-branch", iconBranch, T(c, "Branch"), value, a.Ref != "" || a.CurrentBranchOnly, T(c, "Which branches the history reads"))
	if pill.Clicked() {
		if open {
			s.commitPillOpen = ""
		} else {
			s.commitPillOpen, s.commitPillText, s.commitPillSel = "branch", "", -1
		}
		open = s.commitPillOpen == "branch"
	}
	if !open {
		return
	}
	shown := true
	ui.Popover(c, pill, &shown, func() {
		sp := Spacing()
		ui.Column(c).Width(300).Padding(sp.M).Gap(sp.S).Children(func() {
			s.commitBranchPicker(c, a)
		})
	})
	if !shown {
		s.commitPillOpen = ""
	}
}

// commitBranchPicker is the popover's body. Row 0 and 1 are the scopes, the
// rest the matching refs; the arrows walk all of them.
func (s *Shell) commitBranchPicker(c *ui.Context, a gitworkbench.CommitFilter) {
	t := c.Theme()
	sp := Spacing()
	refs := matchBranchOptions(s.commitBranchOptions(), s.commitPillText, commitPickRows)
	rows := 2 + len(refs)
	input := textField(c.Key("git-commit-branch-field"), &s.commitPillText).FillWidth().AutoFocus().
		Label(T(c, "Filter branches")).Placeholder(T(c, "Branch, remote branch or tag"))
	if input.Changed() {
		s.commitPillSel = -1
	}
	reveal := false
	switch {
	case input.Shortcut(0, ui.KeyDown):
		s.commitPillSel, reveal = min(s.commitPillSel+1, rows-1), true
	case input.Shortcut(0, ui.KeyUp):
		s.commitPillSel, reveal = max(s.commitPillSel-1, -1), true
	}
	s.commitPillSel = min(s.commitPillSel, rows-1)

	pick := -1 // the row to apply
	if input.Submitted() {
		switch {
		case s.commitPillSel >= 0:
			pick = s.commitPillSel
		case len(refs) > 0:
			pick = 2
		}
	}
	ui.Scroll(c).FillWidth().MaxHeight(260).Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			scope := func(i int, label string, on bool) {
				shown := label
				if on {
					shown += "  ✓"
				}
				row := crumbItemRow(c.Key("git-commit-branch-scope:"+label), iconBranch, shown, i == s.commitPillSel, nil)
				if reveal && i == s.commitPillSel {
					row.ScrollIntoView()
				}
				if row.Clicked() {
					pick = i
				}
			}
			scope(0, T(c, "All branches"), a.Ref == "" && !a.CurrentBranchOnly)
			scope(1, T(c, "Current branch only"), a.Ref == "" && a.CurrentBranchOnly)
			for i, o := range refs {
				row := crumbItemRow(c.Key("git-commit-branch-opt:"+o.ref), o.glyph, o.label, i+2 == s.commitPillSel,
					textMatchRanges(o.label, s.commitPillText))
				if reveal && i+2 == s.commitPillSel {
					row.ScrollIntoView()
				}
				if row.Clicked() {
					pick = i + 2
				}
			}
			if len(refs) == 0 {
				note := tNow("No branches read yet")
				if strings.TrimSpace(s.commitPillText) != "" {
					note = tNow("No branch, remote branch or tag matches")
				}
				ui.Text(c, note).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(sp.S)
			}
		})
	})
	if pick < 0 {
		return
	}
	s.commitPillOpen = ""
	switch {
	case pick == 0:
		s.setCommitFilterField(func(f *commitFilterState) { f.currentOnly, f.ref = false, "" })
	case pick == 1:
		s.setCommitFilterField(func(f *commitFilterState) { f.currentOnly, f.ref = true, "" })
	default:
		ref := refs[pick-2].ref
		s.setCommitFilterField(func(f *commitFilterState) { f.currentOnly, f.ref = false, ref })
	}
}
