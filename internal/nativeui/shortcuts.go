package nativeui

/**
 * [INPUT]: shortcut_registry.go 的登记表
 * [OUTPUT]: 对外提供 acceleratorKeycaps（把加速键拼成 ⌃⌥⇧⌘ 顺序的键帽）；加速键本身在 shortcut_registry.go 的登记表里（accel(id)，菜单栏与工具提示读同一份）
 * [POS]: 菜单与窗口级键位的单一来源：菜单里列出的键就是绑定的键；窗口内快捷键只有菜单给不了的那一个（⌘B）；列表里的单字母键（f p P z ? / j k …）不在这里而在 keymap.go——它们不能做菜单加速键，否则会在输入框里抢走打字（2026-11-16 决定）。⌃Tab / ⌃⇧Tab 不能放这里：AppKit 在内容视图收到按键之前就把它们当作 key-view 循环吞掉（2026-11-08 探针实测），只有菜单项的加速键拦得住，而且必须是可见项（Hidden 项的键位不触发，同日实机实测）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import "strings"

// The key bindings themselves are the table in shortcut_registry.go (accel(id));
// ⌃Tab and ⌃⇧Tab are fixed there: AppKit eats them as the key-view loop before
// the content view's keyDown runs (a bare NSView probe, 2026-11-08, saw
// performKeyEquivalent and no keyDown), so they are View menu items too — the
// one place an AppKit app can catch them (Terminal's and Safari's Control-Tab
// are menu items).

// acceleratorKeycaps spells a menu accelerator as keycaps in the macOS order
// (⌃⌥⇧⌘ then the key).
func acceleratorKeycaps(accelerator string) []string {
	if accelerator == "" {
		return nil // an action the user left without a key
	}
	parts := strings.Split(accelerator, "+")
	key := parts[len(parts)-1]
	var caps []string
	for _, modifier := range []struct{ name, cap string }{
		{"Ctrl", "⌃"}, {"Alt", "⌥"}, {"Shift", "⇧"}, {"CmdOrCtrl", "⌘"}, {"Cmd", "⌘"},
	} {
		for _, part := range parts[:len(parts)-1] {
			if part == modifier.name {
				caps = append(caps, modifier.cap)
			}
		}
	}
	switch key {
	case "Tab":
		key = "⇥"
	case "Enter":
		key = "↩"
	}
	return append(caps, strings.ToUpper(key))
}
