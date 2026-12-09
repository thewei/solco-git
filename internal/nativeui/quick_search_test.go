package nativeui

/**
 * [INPUT]: quick_search.go、quick_open.go、真实临时仓库（三个提交、feature / release/2026 分支、v1.0 标签）、headless ui.Tester
 * [OUTPUT]: 搜索中心 Commits 与 Branches & tags 标签的合同：空输入列已读入的最新提交；说明逐词命中并标出命中位置、"#哈希前缀"只按哈希、"@作者"只按作者、"#"里写说明不命中；右侧预览读出完整说明；↵ 选中该提交并切到 Commits；引用按名字（前缀 / 子序列）找、当前分支排最前、含标签与远程之外的分支；↵ 在侧栏展开该行并选中它指向的提交
 * [POS]: 2026-12-07 搜索中心的防线；匹配规则在 quick_commit_search.go，这里只钉"面板把它接对了"
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func quickGraphShell(t *testing.T) (*Window, *uiPump, *Shell, *ui.Tester, string) {
	t.Helper()
	root := gitFixture(t, "quick-graph")
	gitRun(t, root, "tag", "v1.0", "main~1")
	gitRun(t, root, "branch", "release/2026")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, false)
	sh.showView(viewChanges)
	settle(tt, pump, 3)
	pump.until(t, "the commits and refs", func() bool {
		settle(tt, pump, 1)
		return sh.git != nil && len(sh.git.commits) >= 3 && len(sh.git.tags) > 0 && len(sh.git.branches) >= 3
	})
	return w, pump, sh, tt, root
}

func commitSubjects(qo *quickOpenState) []string {
	var out []string
	for _, r := range qo.commits {
		out = append(out, r.c.Subject)
	}
	return out
}

func refNames(qo *quickOpenState) []string {
	var out []string
	for _, r := range qo.refs {
		out = append(out, r.name)
	}
	return out
}

func TestQuickCommitsFindsByWordHashAndAuthorAndMarksTheMatch(t *testing.T) {
	w, pump, sh, tt, root := quickGraphShell(t)
	w.openQuickTab(quickTabCommits)
	settle(tt, pump, 3)
	qo := w.quick.qo
	if got := commitSubjects(qo); len(got) != 3 || got[0] != "Document Add" {
		t.Fatalf("an empty query lists the loaded commits, newest first: %q", got)
	}
	if !tt.HasText("The latest 3 loaded commits") {
		t.Errorf("the empty list says what it is: %q", tt.Texts())
	}

	tt.Type("DOCUMENT add")
	settle(tt, pump, 4)
	if got := commitSubjects(qo); len(got) != 1 || got[0] != "Document Add" {
		t.Fatalf("every word, any case: %q", got)
	}
	if hl := qo.commits[0].subjectHL; len(hl) != 2 || hl[0] != [2]int{0, 8} || hl[1] != [2]int{9, 12} {
		t.Errorf("each word is marked where it sits: %v", hl)
	}
	pump.until(t, "the message of the selected commit", func() bool { settle(tt, pump, 1); return strings.Contains(qo.msg, "Document Add") })
	saveEvidence(t, "quick-commits", tt)

	want := gitRun(t, root, "rev-parse", "HEAD")
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "the commit is selected in Commits", func() bool {
		settle(tt, pump, 1)
		return sh.gdReviewingCommit() && sh.git.commitHash == want
	})
	if w.quick.open || !sh.commitsMode {
		t.Errorf("↵ closes the palette and shows Commits: open=%v commits=%v", w.quick.open, sh.commitsMode)
	}
}

func TestQuickCommitsScopesAreHonoured(t *testing.T) {
	w, pump, _, tt, root := quickGraphShell(t)
	w.openQuickTab(quickTabCommits)
	settle(tt, pump, 3)
	qo := w.quick.qo
	short := gitRun(t, root, "rev-parse", "--short=7", "HEAD")

	tt.Type("#" + short)
	settle(tt, pump, 4)
	if got := commitSubjects(qo); len(got) != 1 || got[0] != "Document Add" {
		t.Fatalf("a hash prefix finds its commit: %q", got)
	}
	if hl := qo.commits[0].hashHL; len(hl) != 1 || hl[0] != [2]int{0, 7} {
		t.Errorf("the hash is marked: %v", hl)
	}
	if len(qo.commits[0].subjectHL) != 0 {
		t.Errorf("# marks only the hash: %v", qo.commits[0].subjectHL)
	}

	openQuickFresh(w, quickTabCommits)
	settle(tt, pump, 3)
	qo = w.quick.qo
	tt.Type("@test")
	settle(tt, pump, 4)
	if len(qo.commits) != 3 || len(qo.commits[0].authorHL) != 1 || qo.commits[0].authorHL[0] != [2]int{0, 4} {
		t.Fatalf("@ finds by author and marks it: %d rows, %v", len(qo.commits), qo.commits)
	}

	openQuickFresh(w, quickTabCommits)
	settle(tt, pump, 3)
	qo = w.quick.qo
	tt.Type("#document")
	settle(tt, pump, 4)
	if len(qo.commits) != 0 || !tt.HasText("No matches") {
		t.Errorf("a word under # is not a hash: %q %q", commitSubjects(qo), tt.Texts())
	}
}

func TestQuickRefsFindsBranchesAndTagsAndLocatesTheTip(t *testing.T) {
	w, pump, sh, tt, root := quickGraphShell(t)
	w.openQuickTab(quickTabRefs)
	settle(tt, pump, 3)
	qo := w.quick.qo
	got := refNames(qo)
	if len(got) != 4 || got[0] != "main" {
		t.Fatalf("every branch and tag, the checked-out one first: %q", got)
	}
	if !qo.refs[0].current {
		t.Error("main is marked current")
	}

	tt.Type("rel")
	settle(tt, pump, 3)
	if got := refNames(qo); len(got) != 1 || got[0] != "release/2026" || qo.refs[0].hl[0] != [2]int{0, 3} {
		t.Fatalf("a prefix finds the branch and marks it: %q %v", got, qo.refs)
	}

	openQuickFresh(w, quickTabRefs)
	settle(tt, pump, 3)
	qo = w.quick.qo
	tt.Type("ftr")
	settle(tt, pump, 3)
	if got := refNames(qo); len(got) != 1 || got[0] != "feature" {
		t.Fatalf("letters in order still find it: %q", got)
	}

	openQuickFresh(w, quickTabRefs)
	settle(tt, pump, 3)
	qo = w.quick.qo
	tt.Type("v1")
	settle(tt, pump, 3)
	if got := refNames(qo); len(got) != 1 || got[0] != "v1.0" || qo.refs[0].scope != "tag" {
		t.Fatalf("tags are found too: %q", got)
	}
	pump.until(t, "the tag's tip commit", func() bool {
		settle(tt, pump, 1)
		return qo.tip != nil && qo.tip.Subject == "Add main"
	})
	if !tt.HasText("Add main") {
		t.Errorf("the preview names the commit the tag points at: %q", tt.Texts())
	}
	saveEvidence(t, "quick-refs", tt)
	want := gitRun(t, root, "rev-parse", "v1.0^{commit}")
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "the tag's commit is selected in Commits", func() bool {
		settle(tt, pump, 1)
		return sh.gdReviewingCommit() && sh.git.commitHash == want
	})
	if w.quick.open || !strings.Contains(sh.gitRefsSelected, "v1.0") {
		t.Errorf("↵ closes the palette and selects the tag's row: open=%v selected=%q", w.quick.open, sh.gitRefsSelected)
	}
}

func TestQuickSearchTabsKeepTheQueryAcrossTheNewTabs(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	w.openQuickTab(quickTabFiles)
	settle(tt, pump, 3)
	tt.Type("main")
	settle(tt, pump, 3)
	if err := tt.Click("Commits"); err != nil {
		t.Fatalf("no Commits tab: %v", err)
	}
	settle(tt, pump, 4)
	if w.quick.tab != quickTabCommits || w.quick.query != "main" {
		t.Fatalf("switching keeps the words: tab=%d query=%q", w.quick.tab, w.quick.query)
	}
	// "main" is in the subject of one commit and the branch that sits on another.
	got := commitSubjects(w.quick.qo)
	if len(got) != 2 || !slices.Contains(got, "Add main") || !slices.Contains(got, "Document Add") {
		t.Errorf("the same words, another place to look: %q", got)
	}
}
