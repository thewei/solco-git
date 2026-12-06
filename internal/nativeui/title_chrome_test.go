package nativeui

/**
 * [INPUT]: sync_capsule.go、title_search.go、window_view.go 的标题带、真实临时仓库、headless ui.Tester
 * [OUTPUT]: 2026-12-06 界面优化 S1 的合同：同步三键是一个胶囊（Fetch、Pull、Push 在同一行、同一个外框里，顺序固定，计数带方向箭头）；标题带中央有 ⌘P 搜索框，点它与按 ⌘P 一样打开快开的 Files 标签，并落在分支与工具之间
 * [POS]: 变异检查：把胶囊拆回三颗独立按钮 / 去掉中央搜索框 / 让搜索框不接 openQuickTab，对应测试必红
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"
)

func TestSyncCountTextCarriesItsDirection(t *testing.T) {
	cases := []struct {
		arrow string
		count int
		want  string
	}{
		{"↓", 0, ""}, {"↑", -1, ""}, {"↓", 3, "↓3"}, {"↑", 12, "↑12"},
	}
	for _, tc := range cases {
		if got := syncCountText(tc.arrow, tc.count); got != tc.want {
			t.Errorf("syncCountText(%q, %d) = %q, want %q", tc.arrow, tc.count, got, tc.want)
		}
	}
}

func TestSyncIsOneCapsuleInTheBand(t *testing.T) {
	_, pump, _, tt, _ := quickShell(t)
	settle(tt, pump, 3)
	capsule, ok := tt.Find("Sync")
	if !ok {
		t.Fatalf("the band has no sync capsule: %q", tt.Texts())
	}
	fetch, ok := tt.Find("Fetch")
	if !ok {
		t.Fatalf("Fetch is not in the band: %q", tt.Texts())
	}
	if fetch.X < capsule.X || fetch.X+fetch.W > capsule.X+capsule.W || fetch.Y < capsule.Y || fetch.Y+fetch.H > capsule.Y+capsule.H {
		t.Errorf("Fetch lies outside the capsule: capsule %v, Fetch %v", capsule, fetch)
	}
	for _, name := range []string{"Pull", "Push"} {
		seg, ok := tt.Find(name)
		if !ok {
			continue // a repository with no upstream may omit them
		}
		if seg.Y != fetch.Y {
			t.Errorf("%s is not on Fetch's line: %v vs %v", name, seg, fetch)
		}
		if seg.X < capsule.X || seg.X+seg.W > capsule.X+capsule.W {
			t.Errorf("%s lies outside the capsule: capsule %v, %s %v", name, capsule, name, seg)
		}
		if seg.X < fetch.X+fetch.W {
			t.Errorf("%s must come after Fetch: %v vs %v", name, seg, fetch)
		}
	}
	saveEvidence(t, "band-capsule", tt)
}

func TestTitleSearchOpensQuickOpenFiles(t *testing.T) {
	w, pump, _, tt, _ := quickShell(t)
	box, ok := tt.Find("Go to file")
	if !ok {
		t.Fatalf("the band has no search box: %q", tt.Texts())
	}
	fetch, _ := tt.Find("Fetch")
	branchEnd := float32(0)
	if chip, ok := tt.Find("Switch branch"); ok {
		branchEnd = chip.X + chip.W
	}
	if box.X < branchEnd {
		t.Errorf("the search box overlaps the branch chip: box %v, chip ends at %v", box, branchEnd)
	}
	if box.X+box.W > fetch.X {
		t.Errorf("the search box reaches into the tools: box %v, Fetch %v", box, fetch)
	}
	if w.quick.open {
		t.Fatal("Quick Open is open before the click")
	}
	if err := tt.Click("Go to file"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 4)
	if !w.quick.open || w.quick.tab != quickTabFiles {
		t.Errorf("the box must open Quick Open on Files: open=%v tab=%d", w.quick.open, w.quick.tab)
	}
}

func TestDiffHeadSummaryTracksTheReview(t *testing.T) {
	cases := []struct {
		files, viewed int
		want          string
	}{
		{0, 0, "No changes"}, {1, 0, "1 file changed"}, {4, 0, "4 files changed"},
		{4, 1, "4 files changed · 1 viewed"}, {2, 5, "2 files changed · 2 viewed"},
	}
	for _, tc := range cases {
		if got := diffHeadSummary(tc.files, tc.viewed); got != tc.want {
			t.Errorf("diffHeadSummary(%d, %d) = %q, want %q", tc.files, tc.viewed, got, tc.want)
		}
	}
}

// Settings shows one page at a time; the left navigation switches it, and a
// setting is never "below the first screen".
func TestSettingsLeftNavSwitchesPages(t *testing.T) {
	w, pump := newTestWindow(t)
	openAndLoad(t, w, pump, gitFixture(t, "settings-nav"))
	tt := newTester(w, 1280, 800, true)
	w.openSettings()
	settle(tt, pump, 3)
	if !tt.HasText("Add Repository…") || tt.HasText("Increase contrast") {
		t.Fatalf("the first page is Repositories only: %q", tt.Texts())
	}
	for _, tc := range []struct{ nav, shown, hidden string }{
		{"Appearance", "Increase contrast", "Add Repository…"},
		{"Editor", "Format on save", "Increase contrast"},
		{"Terminal", "Where Open Terminal goes", "Format on save"},
		{"Window & Git", "Auto-fetch", "Where Open Terminal goes"},
	} {
		if err := tt.Click(tc.nav); err != nil {
			t.Fatalf("click %s: %v", tc.nav, err)
		}
		settle(tt, pump, 3)
		if !tt.HasText(tc.shown) || tt.HasText(tc.hidden) {
			t.Errorf("%s page: want %q shown and %q hidden: %q", tc.nav, tc.shown, tc.hidden, tt.Texts())
		}
	}
	saveEvidence(t, "settings-nav", tt)
}
