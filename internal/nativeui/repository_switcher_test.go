package nativeui

/**
 * [INPUT]: repository_switcher.go、window_menu.go 的 Window 菜单项、真实临时仓库、headless ui.Tester（HoldModifiers / Advance / Key）
 * [OUTPUT]: ⌃⇥ 浮层的合同：顺序是最近使用（当前第一，其余按离开时间新→旧）；按住 ⌃ 期间只移高亮不切换，松开 ⌃ 才切到高亮项；⇧ 从最旧的一个起；一直按会循环；Esc 取消；快敲快放不画浮层却切到「上一个」；浮层满 switcherDelay 才出现，列出全部仓库；少于两个仓库、有保护性弹窗时不开
 * [POS]: 2026-12-11「⌃⇥ 切换前要看见前后是谁」的回归防线；真实按键的松开在 headless 里用 HoldModifiers 模拟，真机另行实测
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func switcherNames(w *Window, ids []int) []string {
	var names []string
	for _, id := range ids {
		names = append(names, pathBase(w.repositoryByID(id).sh.dir))
	}
	return names
}

func frontName(w *Window) string { return pathBase(w.activeShell().dir) }

// openThree leaves gamma in front, then beta (left last), then alpha.
func TestSwitcherOrderIsMostRecentlyUsed(t *testing.T) {
	w, _, _ := openThree(t)
	if got := switcherNames(w, w.switcherOrder()); !slices.Equal(got, []string{"gamma", "beta", "alpha"}) {
		t.Fatalf("order = %v, want gamma beta alpha", got)
	}
	w.selectRepository(0) // alpha to the front; gamma was left after beta
	if got := switcherNames(w, w.switcherOrder()); !slices.Equal(got, []string{"alpha", "gamma", "beta"}) {
		t.Fatalf("after going to alpha: order = %v, want alpha gamma beta", got)
	}
}

// ⌃ is held: the first ⌃⇥ only highlights the previous repository, more of them
// walk down (wrapping), and letting go of ⌃ is what switches.
func TestSwitcherSwitchesWhenControlIsReleased(t *testing.T) {
	w, pump, tt := openThree(t)
	tt.HoldModifiers(ui.Ctrl)
	w.switcherStep(1)
	settle2(tt, pump, 400*time.Millisecond)
	if frontName(w) != "gamma" || !w.switcher.open || w.switcher.sel != 1 {
		t.Fatalf("after the first ⌃⇥: front=%s open=%v sel=%d, want gamma, open, 1", frontName(w), w.switcher.open, w.switcher.sel)
	}
	texts := tt.Texts()
	for _, want := range []string{"alpha", "beta", "gamma", "⇥ next", "esc cancel"} {
		if !slices.Contains(texts, want) {
			t.Errorf("the list has no %q: %q", want, texts)
		}
	}
	saveEvidence(t, "switcher-light", tt)

	w.switcherStep(1)
	w.switcherStep(1) // wraps to the front repository again
	if w.switcher.sel != 0 {
		t.Fatalf("three steps over three repositories: sel=%d, want 0", w.switcher.sel)
	}
	w.switcherStep(-1) // the oldest
	settle2(tt, pump, 50*time.Millisecond)
	if frontName(w) != "gamma" {
		t.Fatalf("switched while ⌃ was still held: front=%s", frontName(w))
	}

	tt.HoldModifiers(0)
	settle2(tt, pump, 50*time.Millisecond)
	if frontName(w) != "alpha" || w.switcher.open {
		t.Errorf("after releasing ⌃: front=%s open=%v, want alpha and closed", frontName(w), w.switcher.open)
	}
	if slices.Contains(tt.Texts(), "esc cancel") {
		t.Error("the list is still on screen after the switch")
	}
}

func TestSwitcherShiftStartsAtTheOldestAndEscapeCancels(t *testing.T) {
	w, pump, tt := openThree(t)
	tt.HoldModifiers(ui.Ctrl | ui.Shift)
	w.switcherStep(-1)
	if w.switcher.sel != 2 {
		t.Fatalf("⌃⇧⇥ first: sel=%d, want the oldest (2)", w.switcher.sel)
	}
	settle2(tt, pump, 400*time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	settle2(tt, pump, 50*time.Millisecond)
	if w.switcher.open {
		t.Error("esc left the list open")
	}
	tt.HoldModifiers(0)
	settle2(tt, pump, 50*time.Millisecond)
	if frontName(w) != "gamma" {
		t.Errorf("a cancelled list still switched: front=%s", frontName(w))
	}
}

// A tap is over before the list would be drawn: no flash, and ⌃⇥ still goes
// to the repository used before this one.
func TestSwitcherQuickTapSwitchesWithoutDrawing(t *testing.T) {
	w, pump, tt := openThree(t)
	tt.HoldModifiers(0)
	w.switcherStep(1)
	settle2(tt, pump, 10*time.Millisecond)
	if frontName(w) != "beta" {
		t.Errorf("front=%s after a tap, want beta", frontName(w))
	}
	if slices.Contains(tt.Texts(), "esc cancel") {
		t.Error("a tap drew the list")
	}
}

func TestSwitcherWaitsOutItsDelay(t *testing.T) {
	w, pump, tt := openThree(t)
	tt.HoldModifiers(ui.Ctrl)
	w.switcherStep(1)
	settle2(tt, pump, 50*time.Millisecond)
	if slices.Contains(tt.Texts(), "esc cancel") {
		t.Errorf("the list showed before %v", switcherDelay)
	}
	settle2(tt, pump, 200*time.Millisecond)
	if !slices.Contains(tt.Texts(), "esc cancel") {
		t.Errorf("no list after %v: %q", switcherDelay, tt.Texts())
	}
}

func TestSwitcherNeedsTwoRepositories(t *testing.T) {
	w, pump := newTestWindow(t)
	openAndLoad(t, w, pump, gitFixture(t, "solo"))
	w.switcherStep(1)
	if w.switcher.open {
		t.Error("a list for one repository")
	}
}

// ⌃⇥ in the Window menu is the list's key now, not an instant step; ⇧⌘] and
// ⇧⌘[ are the ones that step at once.
func TestControlTabMenuItemsOpenTheList(t *testing.T) {
	w, pump, tt := openThree(t)
	tt.HoldModifiers(ui.Ctrl)
	window := menuNamed(w, "Window")
	next := itemNamed(window, "Show Next Repository")
	next.Click(next, nil)
	settle2(tt, pump, 50*time.Millisecond)
	if !w.switcher.open || frontName(w) != "gamma" {
		t.Errorf("⌃⇥ menu item: open=%v front=%s, want the list open and gamma still in front", w.switcher.open, frontName(w))
	}
}
