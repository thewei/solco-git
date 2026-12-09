package nativeui

/**
 * [INPUT]: shortcut_registry.go、window_menu.go（菜单栏读 accel）、shortcuts.go 的 acceleratorKeycaps
 * [OUTPUT]: 登记表的合同：默认键两两不撞也不撞保留键；加速键与（修饰键, 键）互转不丢信息；applyShortcuts 丢掉未知 / 固定 / 非法 / 保留 / 撞车的改键、保留合法的；"none" 让动作无键；菜单栏项带上改后的键
 * [POS]: 改键的安全网——错的改键写进 settings.json 也不会让两个动作抢同一个键、不会盖住 macOS 的键
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

func TestDefaultShortcutsAreUniqueAndFree(t *testing.T) {
	applyShortcuts(nil)
	seen := map[string]string{}
	for _, d := range shortcutDefs {
		if d.def == "" || d.fixed { // fixed keys (⌃⇥) are not chords the recorder can produce
			continue
		}
		if _, _, ok := parseAccel(d.def); !ok {
			t.Errorf("%s: default %q does not parse", d.id, d.def)
			continue
		}
		chord := canonAccel(d.def)
		if chord == "" {
			t.Errorf("%s: default %q has no canonical form", d.id, d.def)
		}
		if other, dup := seen[chord]; dup {
			t.Errorf("%s and %s both default to %s", d.id, other, chord)
		}
		seen[chord] = d.id
		if name, reserved := reservedChords[chord]; reserved {
			t.Errorf("%s defaults to %s, which is macOS's %s", d.id, chord, name)
		}
	}
}

func TestAcceleratorsRoundTripThroughChords(t *testing.T) {
	for _, d := range shortcutDefs {
		mods, key, ok := parseAccel(d.def)
		if !ok || d.fixed {
			continue
		}
		back, ok := accelFromChord(mods, key)
		if !ok {
			t.Errorf("%s: %q has no chord form", d.id, d.def)
			continue
		}
		if canonAccel(back) != canonAccel(d.def) {
			t.Errorf("%s: %q round-trips to %q", d.id, d.def, back)
		}
	}
	// A chord without ⌘ or ⌃ is typing, not a shortcut.
	if _, ok := accelFromChord(ui.Alt, ui.KeyA); ok {
		t.Error("⌥A was accepted as a global shortcut")
	}
	if _, ok := accelFromChord(0, ui.KeyA); ok {
		t.Error("a bare A was accepted as a global shortcut")
	}
}

func TestApplyShortcutsKeepsOnlyTheSafeOnes(t *testing.T) {
	t.Cleanup(func() { applyShortcuts(nil) })
	applyShortcuts(map[string]string{
		actChanges:       "CmdOrCtrl+Alt+1", // fine
		actCommits:       "CmdOrCtrl+Q",     // macOS's Quit
		actFiles:         "CmdOrCtrl+Alt+1", // already taken by Changes' new key
		actBack:          "none",            // no key at all
		actNextCtrlTab:   "CmdOrCtrl+9",     // fixed: not the user's to change
		actRefresh:       "banana",          // not an accelerator
		"no.such.thing":  "CmdOrCtrl+Alt+9", // unknown action
		actToggleSidebar: "Alt+B",           // no ⌘ / ⌃
	})
	if got := accel(actChanges); got != "CmdOrCtrl+Alt+1" {
		t.Errorf("Changes = %q, want the user's key", got)
	}
	if got := accel(actCommits); got != "CmdOrCtrl+2" {
		t.Errorf("Commits = %q, a reserved key must be refused", got)
	}
	if got := accel(actFiles); got != "CmdOrCtrl+3" {
		t.Errorf("Files = %q, a duplicate of another override must be refused", got)
	}
	if got := accel(actBack); got != "" {
		t.Errorf("Back = %q, want no key", got)
	}
	if got := accel(actNextCtrlTab); got != "Ctrl+Tab" {
		t.Errorf("⌃Tab = %q, fixed keys do not change", got)
	}
	if got := accel(actRefresh); got != "CmdOrCtrl+R" {
		t.Errorf("Refresh = %q, junk must fall back to the default", got)
	}
	if got := accel(actToggleSidebar); got != "CmdOrCtrl+B" {
		t.Errorf("Toggle Sidebar = %q, a chord without ⌘ / ⌃ must be refused", got)
	}
	// A key one action gave up is free for another, and the owner is named.
	if owner := shortcutOwner("CmdOrCtrl+Alt+1", actFiles); owner == "" {
		t.Error("the chord Changes now holds is reported free")
	}
	if owner := shortcutOwner("CmdOrCtrl+1", actFiles); owner != "" {
		t.Errorf("⌘1 was released by Changes but %q still owns it", owner)
	}
	if shortcutSignature() == "" {
		t.Error("an overridden table has an empty signature, so the menu would not rebuild")
	}
}

func TestTheMenuCarriesTheUsersKeys(t *testing.T) {
	t.Cleanup(func() { applyShortcuts(nil) })
	w, _ := newTestWindow(t)
	w.change(func(s *settings.Settings) { s.General.Shortcuts = map[string]string{actGoToFile: "CmdOrCtrl+Alt+P"} })
	if got := accel(actGoToFile); got != "CmdOrCtrl+Alt+P" {
		t.Fatalf("the change did not reach the table: %q", got)
	}
	found := false
	for _, m := range w.MenuBar().Items() {
		for _, item := range m.Submenu {
			if item.Label == "Search…" {
				found = true
				if item.Accelerator != "CmdOrCtrl+Alt+P" {
					t.Errorf("the Search… menu item carries %q", item.Accelerator)
				}
			}
		}
	}
	if !found {
		t.Fatal("no Search… item in the menu bar")
	}
}
