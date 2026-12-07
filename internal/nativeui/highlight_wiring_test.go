package nativeui

/**
 * [INPUT]: highlight.go 的 rangesWithin / hashMatchRanges、真实临时仓库、headless ui.Tester
 * [OUTPUT]: 全站高亮的接线合同：一个范围能被裁给「名字 + 扩展名」「文件夹 + 文件名」两段文字；哈希前缀只标前缀；提交列表 / 侧栏引用树 / 提交内文件树 / 分支切换器的过滤词都画成搜索色（像素级：清除过滤后标记消失）
 * [POS]: 2026-12-07 搜索中心的防线；匹配规则在 highlight.go，这里只钉"各处都把它接上了"
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRangesWithinSlicesAndShifts(t *testing.T) {
	rs := [][2]int{{2, 5}, {8, 12}}
	if got := rangesWithin(rs, 0, 4); len(got) != 1 || got[0] != [2]int{2, 4} {
		t.Errorf("clipped at the end: %v", got)
	}
	if got := rangesWithin(rs, 4, 10); len(got) != 2 || got[0] != [2]int{0, 1} || got[1] != [2]int{4, 6} {
		t.Errorf("clipped at both ends and shifted to the piece: %v", got)
	}
	if got := rangesWithin(rs, 5, 8); got != nil {
		t.Errorf("a gap holds nothing: %v", got)
	}
}

func TestHashMatchRangesMarkOnlyThePrefix(t *testing.T) {
	hash := "abcdef0123456789"
	if got := hashMatchRanges(hash, "abcdef0", " ABC "); len(got) != 1 || got[0] != [2]int{0, 3} {
		t.Errorf("a prefix typed in any case: %v", got)
	}
	if got := hashMatchRanges(hash, "abcdef0", "bcd"); got != nil {
		t.Errorf("a middle slice is not a hash prefix: %v", got)
	}
	if got := hashMatchRanges(hash, "abcdef0", "abcdef0123"); len(got) != 1 || got[0] != [2]int{0, 7} {
		t.Errorf("the mark stops at the short hash: %v", got)
	}
	if got := hashMatchRanges(hash, "abcdef0", ""); got != nil {
		t.Errorf("no query marks nothing: %v", got)
	}
}

func TestFileNameMarksFollowTheStemAndTheExtension(t *testing.T) {
	name := "main_test.go"
	marks := nameMatchRanges(name, "test.go")
	stem, ext := splitFileExt(name)
	a, b := rangesWithin(marks, 0, len(stem)), rangesWithin(marks, len(stem), len(name))
	if len(a) != 1 || stem[a[0][0]:a[0][1]] != "test" {
		t.Errorf("the stem keeps its hit: %v of %q", a, stem)
	}
	if len(b) != 1 || ext[b[0][0]:b[0][1]] != ext {
		t.Errorf("the extension keeps its hit: %v of %q", b, ext)
	}
}

// paintedMarks is how much of the window is drawn in the search colour.
func paintedMarks(w *Window, pump *uiPump, tt *ui.Tester) int {
	settle(tt, pump, 3)
	return markPixels(tt.Image())
}

func TestCommitListMarksTheFilterHit(t *testing.T) {
	w, pump, sh, tt, _ := quickGraphShell(t)
	sh.showView(viewCommits)
	before := paintedMarks(w, pump, tt)
	sh.gitCommitFilter = "add"
	after := paintedMarks(w, pump, tt)
	if after <= before {
		t.Errorf("the filter word is painted in the list: %d marked pixels before, %d after", before, after)
	}
	sh.gitCommitFilter = ""
	if again := paintedMarks(w, pump, tt); again != before {
		t.Errorf("clearing the filter clears the marks: %d, want %d", again, before)
	}
}

func TestSidebarRefFilterMarksTheName(t *testing.T) {
	w, pump, sh, tt, _ := quickGraphShell(t)
	before := paintedMarks(w, pump, tt)
	sh.gitRefsFilter = "feat"
	after := paintedMarks(w, pump, tt)
	if after <= before {
		t.Errorf("the filter word is painted in the sidebar: %d marked pixels before, %d after", before, after)
	}
}

func TestCommitFilesFilterMarksTheFileName(t *testing.T) {
	w, pump, sh, tt, root := quickGraphShell(t)
	sh.showView(viewCommits)
	sh.reviewCommit(gitRun(t, root, "rev-parse", "HEAD"))
	pump.until(t, "the commit's files", func() bool {
		settle(tt, pump, 1)
		return sh.git.commitSnap != nil && len(sh.git.commitSnap.Files) > 0
	})
	before := paintedMarks(w, pump, tt)
	sh.gitCommitFilesFilter = "util"
	after := paintedMarks(w, pump, tt)
	if after <= before {
		t.Errorf("the filter word is painted in the file tree: %d marked pixels before, %d after", before, after)
	}
}

func TestBranchSwitcherFilterMarksTheName(t *testing.T) {
	w, pump, sh, tt, _ := quickGraphShell(t)
	sh.branchMenuOpen = true
	before := paintedMarks(w, pump, tt)
	sh.branchFilter = "feat"
	after := paintedMarks(w, pump, tt)
	if after <= before {
		t.Errorf("the filter word is painted in the switcher: %d marked pixels before, %d after", before, after)
	}
}
