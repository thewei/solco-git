package nativeui

/**
 * [INPUT]: quick_open.go 的 openQuickTab / quickOpenSync、quick_launch.go 的固定尺寸、commit_review_cache.go、quick_search_test.go 的 quickGraphShell、headless ui.Tester
 * [OUTPUT]: 搜索中心与提交审阅两条"别让用户等 / 别让界面跳"的合同：⌘P 关掉再开回到上次的标签、输入与选中行（Repos 标签不回）；各标签的面板尺寸一致（切标签不再变宽变高）；读过的提交再点就是同步完成（缓存命中，不再出现"Reading commit…"）；缓存只留最近 commitCacheSize 条；预读不重复发起
 * [POS]: 2026-12-09 用户反馈 3 的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strconv"
	"testing"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

func TestQuickPaletteComesBackWhereItWasLeft(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("add")
	settle(tt, pump, 3)
	if err := tt.Click("Commits"); err != nil {
		t.Fatalf("no Commits tab: %v", err)
	}
	pump.until(t, "commits answered", func() bool {
		settle(tt, pump, 1)
		return len(w.quick.qo.commits) >= 2
	})
	w.quick.sel = 1
	want := commitSubjects(w.quick.qo)

	w.quick.open = false
	settle(tt, pump, 2)
	w.openQuickTab(quickTabAll) // ⌘P
	pump.until(t, "the rows are asked again", func() bool {
		settle(tt, pump, 1)
		return len(w.quick.qo.commits) >= 2
	})
	if !w.quick.open || w.quick.tab != quickTabCommits || w.quick.query != "add" || w.quick.sel != 1 {
		t.Fatalf("⌘P returns to the tab, the words and the row: open=%v tab=%d query=%q sel=%d", w.quick.open, w.quick.tab, w.quick.query, w.quick.sel)
	}
	if got := commitSubjects(w.quick.qo); len(got) != len(want) {
		t.Errorf("the same rows: %q vs %q", got, want)
	}

	// Repos is not a search of the repository in front: ⌘P never lands there.
	w.quick.open = false
	w.openQuickTab(quickTabRepos)
	w.quick.open = false
	w.openQuickTab(quickTabAll)
	if w.quick.tab != quickTabAll || w.quick.query != "" {
		t.Errorf("⌘P after Repos opens a fresh All: tab=%d query=%q", w.quick.tab, w.quick.query)
	}
}

func TestQuickPaletteKeepsOneSizeOnEveryTab(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	var base [2]float32
	for i, tab := range []int{quickTabAll, quickTabCommits, quickTabRefs, quickTabFiles, quickTabText, quickTabRepos} {
		w.quick.open = false
		w.openQuickTab(tab)
		w.quick.tab = tab
		settle(tt, pump, 4)
		box, ok := tt.Find("esc")
		if !ok {
			t.Fatalf("tab %d: no esc keycap in %q", tab, tt.Texts())
		}
		got := [2]float32{box.X, box.Y}
		if i == 0 {
			base = got
			continue
		}
		if got != base {
			t.Errorf("tab %d moves the panel: esc keycap at %v, All has it at %v", tab, got, base)
		}
	}
}

func TestOpenedCommitsAreRememberedAndOpenAtOnce(t *testing.T) {
	w, pump, sh, tt, _ := quickGraphShell(t)
	sh.showView(viewCommits)
	settle(tt, pump, 3)
	first := sh.git.commits[1].Hash
	sh.reviewCommitVs(first, false, "")
	pump.until(t, "the first read", func() bool {
		settle(tt, pump, 1)
		return sh.git.commitHash == first && sh.git.commitSnap != nil
	})
	if _, ok := sh.commitCache.get(sh.git.root, first); !ok {
		t.Fatal("a commit that was read is remembered")
	}
	other := sh.git.commits[0].Hash
	sh.reviewCommitVs(other, false, "")
	pump.until(t, "the other read", func() bool {
		settle(tt, pump, 1)
		return sh.git.commitHash == other && sh.git.commitSnap != nil
	})
	// Back to the first: it is shown by the call itself, no read in between.
	sh.reviewCommitVs(first, false, "")
	if sh.git.commitHash != first || sh.git.commitSnap == nil {
		t.Fatalf("a remembered commit opens synchronously: hash=%q snap=%v ", sh.git.commitHash, sh.git.commitSnap != nil)
	}
	_ = w
}

func TestCommitCacheKeepsOnlyTheNewestAndPrefetchDoesNotRepeat(t *testing.T) {
	var cc commitReadCache
	for i := range commitCacheSize + 3 {
		cc.put("/r", "h"+strconv.Itoa(i), commitParts{body: "b"})
	}
	if len(cc.parts) != commitCacheSize {
		t.Fatalf("the cache is bounded: %d entries", len(cc.parts))
	}
	if _, ok := cc.get("/r", "h0"); ok {
		t.Error("the oldest is dropped first")
	}
	if _, ok := cc.get("/r", "h"+strconv.Itoa(commitCacheSize+2)); !ok {
		t.Error("the newest stays")
	}
	if _, ok := cc.get("/other", "h"+strconv.Itoa(commitCacheSize+2)); ok {
		t.Error("another repository's commit is another entry")
	}

	w, pump, sh, tt, _ := quickGraphShell(t)
	_ = w
	sh.git.commitHash = ""
	sh.prefetchAhead(sh.git.commits[0].Hash)
	if n := len(sh.commitCache.inflight); n == 0 || n > commitPrefetchMax {
		t.Fatalf("prefetch starts between 1 and %d reads: %d", commitPrefetchMax, n)
	}
	before := len(sh.commitCache.inflight)
	sh.prefetchAhead(sh.git.commits[0].Hash)
	if len(sh.commitCache.inflight) != before {
		t.Errorf("a read already running is not started twice: %d -> %d", before, len(sh.commitCache.inflight))
	}
	pump.until(t, "prefetch lands", func() bool {
		settle(tt, pump, 1)
		return len(sh.commitCache.inflight) == 0
	})
	if _, ok := sh.commitCache.get(sh.git.root, sh.git.commits[1].Hash); !ok {
		t.Error("the neighbour below is in the cache")
	}
	var _ gitworkbench.CommitInfo
}

// openQuickFresh opens a tab the way a first ⌘P does: for tests that ask
// several unrelated questions in one window (a closed palette otherwise
// comes back with the last words in it, which is the point of it).
func openQuickFresh(w *Window, tab int) {
	w.quick.qo.stop()
	w.quick = quickLaunch{}
	w.openQuickTab(tab)
}
