package nativeui

/**
 * [INPUT]: find_flow.go、sidebar.go 的 Commits 列表、changes_panel.go 的 Changes 列表、frame.go 的 Files 树搜索、真实临时仓库、headless ui.Tester 的按键
 * [OUTPUT]: ⌘F 键盘流的合同：⌘F 把键盘交给当前视图的搜索框（输入就进框里）并启动脉冲；框里 ↓ 把键盘交给列表并落在第一行；框里按 Esc 清空；侧栏收起时 Changes / Files 的 ⌘F 先把它展开；搜索面板开着时 ⌘F 不动页面
 * [POS]: 2026-12-09 用户报告"⌘F 没反应、没聚焦、没动画、搜完不能用上下键"的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCmdFFocusesTheCommitSearchAndDownEntersTheList(t *testing.T) {
	// The keyboard cursor hands back to the review once the follow timer has
	// read the commit (keymap_nav.go); on a slow machine that happens between
	// the key and the check. Holding the timer keeps the cursor to be seen.
	was := commitFollowWait
	commitFollowWait = time.Hour
	t.Cleanup(func() { commitFollowWait = was })
	root := gitFixture(t, "find-commits")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	sh.showView(viewCommits)
	pump.until(t, "commits", func() bool { return len(sh.git.commits) >= 3 })
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)

	tt.Key(ui.Super, ui.KeyF)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	saveEvidence(t, "find-glow", tt)
	if sh.find.pulseKey != "commits" || sh.find.pulseAt.IsZero() {
		t.Fatalf("⌘F starts the commit search's pulse: %+v", sh.find)
	}
	tt.Type("Add")
	settle(tt, pump, 2)
	if sh.gitCommitFilter != "Add" {
		t.Fatalf("typing after ⌘F goes into the search field, got %q", sh.gitCommitFilter)
	}

	tt.Key(0, ui.KeyDown)
	settle(tt, pump, 3)
	if sh.commitKbd.cursor == "" {
		t.Fatal("↓ in the search field did not hand the keyboard to the commit list")
	}
	first := sh.commitKbd.cursor
	tt.Key(0, ui.KeyDown)
	settle(tt, pump, 3)
	if sh.commitKbd.cursor == "" || (len(sh.filteredCommits()) > 1 && sh.commitKbd.cursor == first) {
		t.Errorf("↓ in the list moves on: cursor %q after %q", sh.commitKbd.cursor, first)
	}
}

func TestCmdFOpensTheChangesFilterEvenWithTheSidebarShut(t *testing.T) {
	root := gitFixture(t, "find-changes")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	pump.until(t, "the changes", func() bool { settle(tt, pump, 1); return len(sh.git.gdFiles) > 0 })

	w.toggleSidebar()
	settle(tt, pump, 2)
	if !w.sidebarCollapsed {
		t.Fatal("setup: the sidebar should be shut")
	}
	tt.Key(ui.Super, ui.KeyF)
	settle(tt, pump, 3)
	if w.sidebarCollapsed {
		t.Error("⌘F opens a shut sidebar: the field it focuses must be seen")
	}
	tt.Type("READ")
	settle(tt, pump, 2)
	if sh.changes.filter != "READ" {
		t.Fatalf("typing after ⌘F goes into the file filter, got %q", sh.changes.filter)
	}
	tt.Key(0, ui.KeyDown)
	settle(tt, pump, 3)
	if sh.unstagedSelected != 0 {
		t.Errorf("↓ in the filter lands on the first row, selected=%d", sh.unstagedSelected)
	}
}

func TestCmdFSearchesTheFileTreeInFiles(t *testing.T) {
	_, pump, sh, tt, _ := previewShell(t, nil)
	tt.Key(ui.Super, ui.KeyF)
	settle(tt, pump, 3)
	if !sh.filesSearch.open || sh.find.pulseKey != "files" {
		t.Fatalf("⌘F in Files opens the tree search: open=%v pulse=%q", sh.filesSearch.open, sh.find.pulseKey)
	}
	tt.Type("READ")
	settle(tt, pump, 2)
	if sh.filesSearch.query != "READ" {
		t.Errorf("typing goes into the tree search, got %q", sh.filesSearch.query)
	}
}

func TestCmdFLeavesThePageAloneWhileTheSearchPaletteIsOpen(t *testing.T) {
	_, pump, sh, tt, _ := previewShell(t, nil)
	sh.w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Key(ui.Super, ui.KeyF)
	settle(tt, pump, 2)
	if sh.filesSearch.open || sh.find.pulseKey != "" {
		t.Errorf("⌘F behind the palette must not open the page's search: open=%v pulse=%q", sh.filesSearch.open, sh.find.pulseKey)
	}
}

// TestCmdPAfterCmdFTakesTheKeyboard is the 2026-12-09 report: ⌘F focuses the
// page's search, ⌘P opens the palette, and typing still went to (or was lost
// with) the field behind it until the popup was clicked.
func TestCmdPAfterCmdFTakesTheKeyboard(t *testing.T) {
	_, pump, sh, tt, _ := previewShell(t, nil)
	tt.Key(ui.Super, ui.KeyF)
	settle(tt, pump, 3)
	if !sh.filesSearch.open {
		t.Fatal("setup: ⌘F should have opened the tree search")
	}
	sh.w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("READ")
	settle(tt, pump, 2)
	if sh.w.quick.query != "READ" {
		t.Fatalf("typing after ⌘F ⌘P goes into the palette, got %q (page search %q)", sh.w.quick.query, sh.filesSearch.query)
	}
}

func TestCmdPAfterCmdFInEveryView(t *testing.T) {
	for _, view := range []viewKind{viewChanges, viewCommits, viewFiles} {
		for _, gap := range []time.Duration{0, 40 * time.Millisecond, 600 * time.Millisecond} {
			root := gitFixture(t, "find-p")
			w, pump := newTestWindow(t)
			sh := openAndLoad(t, w, pump, root)
			sh.showView(view)
			pump.until(t, "commits", func() bool { return len(sh.git.commits) >= 3 })
			tt := newTester(w, 1280, 800, true)
			settle(tt, pump, 3)
			tt.Key(ui.Super, ui.KeyF)
			tt.Frame()
			tt.Advance(gap)
			tt.Frame()
			w.openQuickTab(quickTabAll)
			tt.Frame()
			tt.Type("READ")
			settle(tt, pump, 2)
			if w.quick.query != "READ" {
				t.Errorf("view %s gap %v: palette query %q, commit filter %q, changes filter %q, files search %q", view, gap, w.quick.query, sh.gitCommitFilter, sh.changes.filter, sh.filesSearch.query)
			}
		}
	}
}

// ⌘F only raises a flag; the field takes the keyboard in the next frame it is
// built. A ⌘P that lands before that frame (the menu route runs on the update
// lane, not in a frame) puts both claims into one frame: the palette's
// autofocus and the page field's Focus. The palette must win.
func TestCmdPInTheSameFrameAsCmdFTakesTheKeyboard(t *testing.T) {
	for _, view := range []viewKind{viewChanges, viewCommits, viewFiles} {
		root := gitFixture(t, "find-same-frame")
		w, pump := newTestWindow(t)
		sh := openAndLoad(t, w, pump, root)
		sh.showView(view)
		pump.until(t, "commits", func() bool { return len(sh.git.commits) >= 3 })
		tt := newTester(w, 1280, 800, true)
		settle(tt, pump, 3)
		sh.findHere()
		w.openQuickTab(quickTabAll)
		tt.Frame()
		tt.Type("READ")
		settle(tt, pump, 2)
		if w.quick.query != "READ" {
			t.Errorf("view %s: palette query %q, commit filter %q, changes filter %q, files search %q",
				view, w.quick.query, sh.gitCommitFilter, sh.changes.filter, sh.filesSearch.query)
		}
	}
}

// The palette's keyboard must not depend on the frame it opened in: after a
// click on bare panel and a window blur / focus round trip the next keystroke
// still lands in the query field. A guard on the headless engine, which does
// not lose the focus here with or without quickLaunch.refocus; the real
// window's loss (2026-12-09 report) was not reproduced.
func TestPaletteKeepsTheKeyboardAfterAClickOnBarePanel(t *testing.T) {
	_, pump, sh, tt, _ := previewShell(t, nil)
	sh.w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	hint, ok := tt.Find("commit")
	if !ok {
		t.Skip("the scope hint is not on screen")
	}
	tt.ClickAt(hint.X+hint.W/2, hint.Y+hint.H/2)
	settle(tt, pump, 2)
	tt.SetFocused(false)
	settle(tt, pump, 1)
	tt.SetFocused(true)
	settle(tt, pump, 1)
	tt.Type("READ")
	settle(tt, pump, 2)
	if sh.w.quick.query != "READ" {
		t.Fatalf("typing after a click on the panel went nowhere: query %q", sh.w.quick.query)
	}
}
