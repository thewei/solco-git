package nativeui

/**
 * [INPUT]: settings_shortcuts.go、window_dialogs.go 的 Settings 页、window_menu.go、headless ui.Tester
 * [OUTPUT]: Settings → Shortcuts 的合同：点键帽进入录制、按新组合即生效并写进偏好；撞车被拒并说出占用者；⌫ 清键、esc 取消；改过的行有 Reset、页底 Restore Defaults 全部还原；录制时菜单栏项的点击就是"按下这个组合"
 * [POS]: 「设置页面增加快捷键配置」（2026-12-09 用户要求）的回归防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func shortcutsPage(t *testing.T) (*Window, *uiPump, *ui.Tester) {
	t.Helper()
	t.Cleanup(func() { applyShortcuts(nil) })
	w, pump := newTestWindow(t)
	w.openSettings()
	w.settingsPage = settingsPageShortcuts
	tt := newTester(w, 1280, 900, false)
	settle(tt, pump, 3)
	return w, pump, tt
}

func clickRow(t *testing.T, tt *ui.Tester, pump *uiPump, name string) {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no %q button on the page: %q", name, tt.Texts())
	}
	tt.ClickAt(a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+a.Bounds.H/2)
	settle(tt, pump, 2)
}

func TestShortcutsPageRecordsANewKey(t *testing.T) {
	w, pump, tt := shortcutsPage(t)
	saveEvidence(t, "shortcuts-page-light", tt)

	clickRow(t, tt, pump, "Changes view")
	if w.keyRec.id != actChanges {
		t.Fatalf("recording %q after the click, want %q", w.keyRec.id, actChanges)
	}
	saveEvidence(t, "shortcuts-page-recording-light", tt)

	tt.Key(ui.Super|ui.Alt, ui.Key1)
	settle(tt, pump, 2)
	if w.keyRec.id != "" {
		t.Errorf("still recording %q after a chord", w.keyRec.id)
	}
	if got := accel(actChanges); got != "CmdOrCtrl+Alt+1" {
		t.Fatalf("Changes view = %q, want CmdOrCtrl+Alt+1", got)
	}
	if got := w.settings.General.Shortcuts[actChanges]; got != "CmdOrCtrl+Alt+1" {
		t.Errorf("settings hold %q", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Reset"); !ok {
		t.Error("a changed row has no Reset")
	}
	saveEvidence(t, "shortcuts-page-changed-light", tt)

	// Reset puts the default back and removes the entry from the file.
	clickRow(t, tt, pump, "Reset")
	if got := accel(actChanges); got != "CmdOrCtrl+1" {
		t.Errorf("after Reset Changes view = %q", got)
	}
	if len(w.settings.General.Shortcuts) != 0 {
		t.Errorf("settings keep %v after Reset", w.settings.General.Shortcuts)
	}
}

func TestShortcutsPageRefusesATakenKeyAndSaysWho(t *testing.T) {
	w, pump, tt := shortcutsPage(t)
	clickRow(t, tt, pump, "Changes view")
	tt.Key(ui.Super, ui.Key2) // Commits view's key
	settle(tt, pump, 2)
	if w.keyRec.id != actChanges {
		t.Fatalf("a refused chord must keep listening, recording %q", w.keyRec.id)
	}
	if got := accel(actChanges); got != "CmdOrCtrl+1" {
		t.Errorf("Changes view moved to %q", got)
	}
	if !strings.Contains(w.keyRec.msg, "Commits view") {
		t.Errorf("the refusal does not name the owner: %q", w.keyRec.msg)
	}
	found := false
	for _, s := range tt.Texts() {
		if strings.Contains(s, "Commits view") && strings.Contains(s, "already used") {
			found = true
		}
	}
	if !found {
		t.Errorf("the refusal is not on the page: %q", tt.Texts())
	}
	saveEvidence(t, "shortcuts-page-conflict-light", tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt, pump, 2)
	if w.keyRec.id != "" {
		t.Error("esc did not cancel the recording")
	}
}

func TestShortcutsPageClearsAKeyAndRestoresDefaults(t *testing.T) {
	w, pump, tt := shortcutsPage(t)
	clickRow(t, tt, pump, "Navigate Back")
	tt.Key(0, ui.KeyBackspace)
	settle(tt, pump, 2)
	if got := accel(actBack); got != "" {
		t.Fatalf("Navigate Back = %q after ⌫, want no key", got)
	}
	// The sheet scrolls: the page's foot is below the fold.
	for i := 0; i < 40; i++ {
		tt.Scroll(640, 600, 0, 400)
	}
	settle(tt, pump, 2)
	saveEvidence(t, "shortcuts-page-restore-light", tt)
	clickRow(t, tt, pump, "Restore Defaults")
	if got := accel(actBack); got != "CmdOrCtrl+[" {
		t.Errorf("Navigate Back = %q after Restore Defaults", got)
	}
	if len(w.settings.General.Shortcuts) != 0 {
		t.Errorf("settings keep %v", w.settings.General.Shortcuts)
	}
}

// AppKit gives a key a menu item carries to the menu, never to the view: while
// a row records, the menu click that key made is the chord.
func TestShortcutsRecordingTakesTheMenuItemsKey(t *testing.T) {
	w, pump, tt := shortcutsPage(t)
	clickRow(t, tt, pump, "Changes view")
	if !w.captureMenuChord("CmdOrCtrl+R") { // Refresh's key, taken
		t.Fatal("the menu click was not captured while recording")
	}
	if got := accel(actChanges); got != "CmdOrCtrl+1" {
		t.Errorf("Changes view took Refresh's key: %q", got)
	}
	if !w.captureMenuChord("CmdOrCtrl+Shift+Alt+9") {
		t.Fatal("the second menu click was not captured")
	}
	settle(tt, pump, 1)
	if got := accel(actChanges); got != "CmdOrCtrl+Alt+Shift+9" {
		t.Errorf("Changes view = %q", got)
	}
	if w.captureMenuChord("CmdOrCtrl+R") {
		t.Error("a menu click is swallowed while nothing records")
	}
}

func TestShortcutsPageDark(t *testing.T) {
	t.Cleanup(func() { applyShortcuts(nil) })
	w, pump := newTestWindow(t)
	w.openSettings()
	w.settingsPage = settingsPageShortcuts
	tt := newTester(w, 1280, 900, true)
	settle(tt, pump, 3)
	saveEvidence(t, "shortcuts-page-dark", tt)
}
