package nativeui

/**
 * [INPUT]: hint_overlay.go、shortcut_registry.go、真实临时仓库、headless ui.Tester（HoldModifiers / Advance）
 * [OUTPUT]: 按住 ⌘ 提示层的合同：按住不满 hintDelay 不亮；满了亮出侧栏三行与各工具钮的键帽；松开即灭；按住的修饰键必须恰好等于该键的修饰键；用户改过的键，提示显示改后的
 * [POS]: 「按住 ⌘ 就知道后面按哪个键」的回归防线（2026-12-09 用户要求）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

// hintCaps counts the single-glyph keycap texts the layer draws: the chips are
// the only place a lone "⌘" is on screen (the tooltips and the title search
// spell the chord as one string).
func hintCaps(tt *ui.Tester, glyph string) int {
	n := 0
	for _, s := range tt.Texts() {
		if s == glyph {
			n++
		}
	}
	return n
}

func hintWindow(t *testing.T) (*ui.Tester, *uiPump, *Window) {
	t.Helper()
	t.Cleanup(func() { applyShortcuts(nil) })
	root := gitFixture(t, "hints")
	w, pump := newTestWindow(t)
	openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, false)
	settle(tt, pump, 3)
	return tt, pump, w
}

// Holding ⌘ is not enough on its own: a quick ⌘C must not flash the layer.
// After hintDelay the keys of Changes, Commits and Files show beside their
// rows, and letting go removes them in the very next frame.
func TestHoldingCommandShowsTheViewKeysAfterADelay(t *testing.T) {
	tt, pump, _ := hintWindow(t)
	if n := hintCaps(tt, "⌘"); n != 0 {
		t.Fatalf("%d hint chips before any key is held", n)
	}

	tt.HoldModifiers(ui.Super)
	settle2(tt, pump, 100*time.Millisecond)
	if n := hintCaps(tt, "⌘"); n != 0 {
		t.Fatalf("%d hint chips after 100ms, want none before %v", n, hintDelay)
	}

	settle2(tt, pump, 600*time.Millisecond)
	// The three views plus the toolbar's ⌘-keys: at least the three rows.
	if n := hintCaps(tt, "⌘"); n < len(sidebarViews) {
		t.Fatalf("%d ⌘ chips after the delay, want at least %d: %q", n, len(sidebarViews), tt.Texts())
	}
	for _, key := range []string{"1", "2", "3"} {
		if !slices.Contains(tt.Texts(), key) {
			t.Errorf("no %q keycap while ⌘ is held: %q", key, tt.Texts())
		}
	}
	saveEvidence(t, "hints-command-light", tt)

	tt.HoldModifiers(0)
	settle2(tt, pump, 50*time.Millisecond)
	if n := hintCaps(tt, "⌘"); n != 0 {
		t.Errorf("%d hint chips after ⌘ was released", n)
	}
}

// The layer shows the keys that need exactly the held modifiers: ⌃ brings the
// Control chords (the terminal toggle by default), not the ⌘ ones.
func TestHintsMatchTheHeldModifiers(t *testing.T) {
	tt, pump, _ := hintWindow(t)
	tt.HoldModifiers(ui.Ctrl)
	settle2(tt, pump, time.Second)
	if n := hintCaps(tt, "⌘"); n != 0 {
		t.Errorf("%d ⌘ chips while only ⌃ is held", n)
	}
	if n := hintCaps(tt, "⌃"); n == 0 {
		t.Errorf("no ⌃ chip while ⌃ is held: %q", tt.Texts())
	}
}

// A key the user changed in Settings is the key the layer shows, and it shows
// up under the modifiers of the new chord: Changes moved to ⌥⌘1 is hinted
// while ⌘⌥ is held and not while ⌘ alone is.
func TestHintsFollowTheUsersKeys(t *testing.T) {
	tt, pump, w := hintWindow(t)
	w.change(func(s *settings.Settings) {
		s.General.Shortcuts = map[string]string{actChanges: "CmdOrCtrl+Alt+1"}
	})
	settle(tt, pump, 2)

	tt.HoldModifiers(ui.Super)
	settle2(tt, pump, time.Second)
	withCmd := hintCaps(tt, "⌘")

	tt.HoldModifiers(ui.Super | ui.Alt)
	settle2(tt, pump, time.Second)
	if n := hintCaps(tt, "⌥"); n != 1 {
		t.Fatalf("%d ⌥ chips with ⌘⌥ held, want the one moved Changes key: %q", n, tt.Texts())
	}
	if withCmd < len(sidebarViews)-1 {
		t.Errorf("only %d ⌘ chips with ⌘ held; Commits and Files should still show", withCmd)
	}
	saveEvidence(t, "hints-command-option-light", tt)
}

// The layer is a visual aid only: it must not cover the rows it points at, so
// a click on a hinted row still lands.
func TestHintsLetClicksThrough(t *testing.T) {
	tt, pump, w := hintWindow(t)
	tt.HoldModifiers(ui.Super)
	settle2(tt, pump, time.Second)
	a, ok := tt.AccessByRole(ui.RoleRadio, "Commits")
	if !ok {
		t.Fatal("no Commits row")
	}
	tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
	settle(tt, pump, 2)
	if got := w.activeShell().currentView(); got != viewCommits {
		t.Errorf("the view is %s after clicking the hinted Commits row, want %s", got, viewCommits)
	}
}

// settle2 advances the clock by d (in one step: the tester's clock is fake) and
// renders two frames.
func settle2(tt *ui.Tester, pump *uiPump, d time.Duration) {
	tt.Advance(d)
	pump.drain()
	tt.Frame()
	tt.Frame()
}
