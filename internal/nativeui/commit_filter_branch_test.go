package nativeui

/**
 * [INPUT]: commit_filter_branch.go、commits_filter_bar.go 的 Branch 弹层、真实临时仓库（两个分支加一个标签）、headless ui.Tester
 * [OUTPUT]: Branch 下拉的合同：弹层列出本地分支 / 标签；输入过滤后 ↵ 取第一条匹配，列表就是那条引用的历史；点标签读标签的历史；选范围行清掉引用；Filters 弹层勾 Current branch only 也清掉引用；列表头与 chip 用短名；shortRefName
 * [POS]: 2026-12-09 Branch 下拉（gitkit v0.5.0 的 CommitFilter.Ref）的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// branchFixture is work (c1..c3) with a side branch one commit ahead (s1) and
// the tag v1 on c2.
func branchFixture(t *testing.T) string {
	t.Helper()
	root := historyRepo(t, "cfilter-ref", 3)
	gitRun(t, root, "tag", "v1", "HEAD~1")
	gitRun(t, root, "checkout", "-q", "-b", "side")
	writeFile(t, root+"/side.txt", "s\n")
	gitRun(t, root, "add", ".")
	gitRun(t, root, "commit", "-q", "-m", "s1")
	gitRun(t, root, "checkout", "-q", "work")
	return root
}

func TestShortRefNameDropsTheNamespace(t *testing.T) {
	for in, want := range map[string]string{
		"refs/heads/feat/x": "feat/x", "refs/remotes/origin/main": "origin/main", "refs/tags/v1": "v1", "main": "main",
	} {
		if got := shortRefName(in); got != want {
			t.Errorf("shortRefName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBranchPillReadsOneBranchsHistory(t *testing.T) {
	root := branchFixture(t)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the refs", func() bool { settle(tt, pump, 1); return len(sh.git.branches) == 2 && len(sh.git.tags) == 1 })
	if err := tt.Click("Branch"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	for _, want := range []string{"All branches", "Current branch only", "work", "side", "v1"} {
		if !tt.HasText(want) {
			t.Errorf("the Branch popover lists %q: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "commit-filter-branch-picker", tt)
	tt.Type("side")
	settle(tt, pump, 1)
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading && sh.commitFilterOn() })
	if got := sh.gitMore.cfilter.applied.Ref; got != "refs/heads/side" {
		t.Fatalf("Enter applies the first match, applied Ref %q", got)
	}
	if got := filterSubjects(sh); got != "s1,c3,c2,c1" {
		t.Errorf("side's history = %q", got)
	}
	if !tt.HasText("side") || len(sh.commitFilterChips()) != 1 || sh.commitFilterChips()[0].text != "side" {
		t.Errorf("the pill and the chip say side: %+v", sh.commitFilterChips())
	}

	// A tag reads the tag's history.
	sh.setCommitFilterField(func(f *commitFilterState) { f.ref = "refs/tags/v1" })
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading })
	if got := filterSubjects(sh); got != "c2,c1" {
		t.Errorf("the tag's history = %q", got)
	}

	// A scope row takes the ref off.
	sh.setCommitFilterField(func(f *commitFilterState) { f.currentOnly, f.ref = true, "" })
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading })
	if a := sh.gitMore.cfilter.applied; a.Ref != "" || !a.CurrentBranchOnly {
		t.Errorf("a scope replaces the ref: %+v", a)
	}
	if got := filterSubjects(sh); got != "c3,c2,c1" {
		t.Errorf("current branch only = %q", got)
	}
}

func TestBranchPillScopeRowsApplyTheScope(t *testing.T) {
	root := branchFixture(t)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the refs", func() bool { settle(tt, pump, 1); return len(sh.git.branches) == 2 })
	if err := tt.Click("Branch"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if err := tt.Click("Current branch only"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading && sh.commitFilterOn() })
	if a := sh.gitMore.cfilter.applied; !a.CurrentBranchOnly || a.Ref != "" {
		t.Errorf("the scope row applies current-branch-only: %+v", a)
	}
}

func TestADroppedBranchChipClearsTheRef(t *testing.T) {
	root := branchFixture(t)
	sh, pump, tt := historyShell(t, root)
	sh.setCommitFilterField(func(f *commitFilterState) { f.ref = "refs/heads/side" })
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading && sh.commitFilterOn() })
	sh.dropCommitFilterPart("branch")
	settle(tt, pump, 2)
	if sh.commitFilterOn() {
		t.Errorf("dropping the only criterion clears the filter: %+v", sh.gitMore.cfilter.applied)
	}
}
