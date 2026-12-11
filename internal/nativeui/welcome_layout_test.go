package nativeui

/**
 * [INPUT]: welcome.go、真实临时仓库（最近列表）、headless ui.Tester
 * [OUTPUT]: 欢迎页版面合同：块在标题栏以下的区域里水平、垂直居中；各块之间有呼吸距离（图标—标题—说明—按钮—拖入提示）；有最近列表时整块仍居中、列表在按钮与拖入提示之间
 * [POS]: 2026-12-11「欢迎页没有垂直水平居中、元素之间要有呼吸感」的回归防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"math"
	"testing"

	"github.com/thewei/solco-git/internal/settings"
)

// welcomeBlock lays the page out in a 1024x640 window and returns the block's
// vertical span (icon's top to the drop hint's bottom) and the title's middle.
func welcomeBlock(t *testing.T, withRecent bool) (top, bottom, titleMid float32, hint, button float32) {
	t.Helper()
	w, pump := newTestWindow(t)
	if withRecent {
		w.change(func(s *settings.Settings) { s.Window.Recent = []string{gitFixture(t, "one"), gitFixture(t, "two")} })
	}
	tt := newTester(w, 1024, 640, false)
	settle(tt, pump, 3)
	name := "welcome-empty"
	if withRecent {
		name = "welcome-recent"
	}
	saveEvidence(t, name, tt)
	title, ok := tt.Find("Solco Git")
	foot, ok2 := tt.Find("or drop a folder here")
	open, ok3 := tt.Find("Open Repository…")
	if !ok || !ok2 || !ok3 {
		t.Fatalf("welcome texts missing: %q", tt.Texts())
	}
	// The 80 px icon and its 22 px gap sit above the title.
	return title.Y - 102, foot.Y + foot.H, title.X + title.W/2, foot.Y, open.Y + open.H
}

func TestWelcomeBlockIsCentered(t *testing.T) {
	for _, withRecent := range []bool{false, true} {
		top, bottom, titleMid, _, _ := welcomeBlock(t, withRecent)
		if mid := (top + bottom) / 2; math.Abs(float64(mid-320)) > 24 {
			t.Errorf("recent=%v: block spans y %.0f–%.0f, middle %.0f, want about 320 (centered in a 640 high window)", withRecent, top, bottom, mid)
		}
		if math.Abs(float64(titleMid-512)) > 4 {
			t.Errorf("recent=%v: title centered at x %.0f, want 512", withRecent, titleMid)
		}
	}
}

// The drop hint is not glued to the button or the list.
func TestWelcomeBlocksBreathe(t *testing.T) {
	_, _, _, hint, button := welcomeBlock(t, false)
	if hint-button < 40 {
		t.Errorf("drop hint is %.0f px under the button, want at least 40", hint-button)
	}
}
