package nativeui

/**
 * [INPUT]: shortcut_registry.go 的登记表（shortcutDefs / accel / shortcutOwner / accelFromChord）、window_dialogs.go 的设置页框架、ds_components.go 的 settingsGroup / row、tooltip.go 的 tipKeycaps
 * [OUTPUT]: Settings → Shortcuts 页（shortcutsGroups：每组一个 settingsGroup，一行一个动作，行尾是键帽按钮——点它进入录制，按下新组合即改；⌫ 清掉、esc 取消；改过的行有 Reset；固定的行写 Fixed；页底 Restore Defaults）、shortcutRecorder（录制状态）、Window.recordChord（一个组合落到这一行：已被占用则拒绝并说是谁、否则写偏好）、Window.captureMenuChord（菜单项的快捷键在录制时抢先触发：AppKit 先把已绑的键交给菜单，视图收不到，所以菜单点击在录制时就是"按下了这个组合"）、Window.setShortcut / resetShortcuts
 * [POS]: 全局快捷键的配置面；改的只是 settings.json 里的 general.shortcuts，菜单栏随之重装（window_menu.go 的 menuState.keys）。不接受没有 ⌘ / ⌃ 的组合（那是打字），不接受 macOS 保留键与已被别的动作占用的组合
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"maps"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

// shortcutRecorder is the page's recording state: which action is waiting for
// a chord, and why the last chord was refused.
type shortcutRecorder struct {
	id  string
	msg string
}

// chordKeys are the keys a chord may end in.
var chordKeys = func() []ui.Key {
	var keys []ui.Key
	for k := ui.KeyA; k <= ui.KeyZ; k++ {
		keys = append(keys, k)
	}
	for k := ui.Key0; k <= ui.Key9; k++ {
		keys = append(keys, k)
	}
	for _, k := range accelPunct {
		keys = append(keys, k)
	}
	return append(keys, ui.KeyEnter)
}()

// chordMods are the modifier sets a global key may use: Command or Control,
// with any of Option and Shift.
var chordMods = func() []ui.Modifiers {
	var out []ui.Modifiers
	for m := ui.Modifiers(1); m < 16; m++ {
		if m&(ui.Super|ui.Ctrl) != 0 {
			out = append(out, m)
		}
	}
	return out
}()

// shortcutsGroups is the page: one group per category, one row per action.
func (w *Window) shortcutsGroups(c *ui.Context, cfg settings.Settings) {
	for _, group := range shortcutGroups {
		var rows []settingsRow
		for _, d := range shortcutDefs {
			if d.group != group {
				continue
			}
			note := ""
			switch {
			case d.fixed:
				note = T(c, "macOS owns this key; it cannot be changed.")
			case w.keyRec.id == d.id:
				note = w.keyRec.msg
				if note == "" {
					note = T(c, "Press the new keys with ⌘ or ⌃. ⌫ clears the key, esc cancels.")
				}
			}
			rows = append(rows, row(T(c, d.title), note, func() { w.shortcutControl(c, d, cfg) }))
		}
		settingsGroup(c, T(c, group), rows...)
	}
	if len(cfg.General.Shortcuts) > 0 {
		settingsGroup(c, "", row(T(c, "Restore default shortcuts"), T(c, "Every action goes back to the key it came with."), func() {
			if compactButton(c, T(c, "Restore Defaults")).Clicked() {
				w.keyRec = shortcutRecorder{}
				w.resetShortcuts()
			}
		}))
	}
}

// shortcutControl is a row's trailing control: the key as caps (a button that
// starts recording), and Reset when the user changed it.
func (w *Window) shortcutControl(c *ui.Context, d shortcutDef, cfg settings.Settings) {
	t := c.Theme()
	r := designRoles(t.Dark)
	tokens := designTokens(t.Dark)
	recording := w.keyRec.id == d.id
	_, changed := cfg.General.Shortcuts[d.id]
	ui.Row(c).Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
		if changed && !d.fixed && !recording {
			if compactButton(c, T(c, "Reset")).Label(T(c, "Reset")).Clicked() {
				w.setShortcut(d.id, "")
			}
		}
		caps := acceleratorKeycaps(accel(d.id))
		if d.fixed {
			ui.Box(c).Height(26).Padding(0, 8).Center().Radius(Radius().Row).Background(tokens.Panel).
				Border(1, tokens.BorderSubtle).Children(func() {
				tipKeycaps(c, caps, t.Dark, t.Text)
			})
			return
		}
		key := ui.ButtonBase(c.Key("shortcut:"+d.id)).Height(26).MinWidth(96).Padding(0, 8).Center().Radius(Radius().Row).
			Background(r.Raised).Border(1, tokens.BorderSubtle).KeepFocus().Label(T(c, d.title))
		if recording {
			key.Background(r.AccentSoft).Border(1, t.Accent)
		} else {
			paintRowTint(key, tokens, false, Radius().Row)
		}
		key.Children(func() {
			switch {
			case recording:
				ui.Text(c, T(c, "Press keys…")).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).
					TextColor(r.AccentText).SingleLine().PassThrough()
			case len(caps) == 0:
				ui.Text(c, T(c, "Not set")).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().PassThrough()
			default:
				tipKeycaps(c, caps, t.Dark, t.Text)
			}
		})
		if recording {
			key.Focus()
			w.listenForChord(c, key)
		} else if key.Clicked() {
			w.keyRec = shortcutRecorder{id: d.id}
		}
	})
}

// listenForChord reads the keys pressed while the recording button holds the
// focus: a chord is assigned, ⌫ clears, esc cancels.
func (w *Window) listenForChord(c *ui.Context, key ui.Element) {
	id := w.keyRec.id
	if key.Shortcut(0, ui.KeyEscape) {
		w.keyRec = shortcutRecorder{}
		return
	}
	if key.Shortcut(0, ui.KeyBackspace) || key.Shortcut(0, ui.KeyDelete) {
		w.keyRec = shortcutRecorder{}
		w.setShortcut(id, shortcutNone)
		return
	}
	for _, mods := range chordMods {
		for _, k := range chordKeys {
			if key.Shortcut(mods, k) {
				if chord, ok := accelFromChord(mods, k); ok {
					w.recordChord(chord)
				}
				return
			}
		}
	}
}

// recordChord gives the chord to the action being recorded unless something
// else already holds it; then it says who, and keeps listening.
func (w *Window) recordChord(chord string) {
	id := w.keyRec.id
	if id == "" {
		return
	}
	chord = canonAccel(chord)
	if chord == "" {
		return
	}
	if owner := shortcutOwner(chord, id); owner != "" {
		caps := ""
		for _, k := range acceleratorKeycaps(chord) {
			caps += k
		}
		w.keyRec.msg = tNowf("{0} is already used by {1}. Choose another, or clear that one first.", caps, owner)
		return
	}
	w.keyRec = shortcutRecorder{}
	w.setShortcut(id, chord)
}

// captureMenuChord is the menu bar's side of recording. AppKit hands a key a
// menu item already carries to the menu, never to the view, so while a row
// waits for a chord a menu click that came from a key is that chord. It
// reports whether it took the click (the item's own action must not run).
func (w *Window) captureMenuChord(accelerator string) bool {
	if w.keyRec.id == "" {
		return false
	}
	if accelerator == "" {
		w.keyRec = shortcutRecorder{} // a mouse click on an item without a key: stop recording, let it run
		return false
	}
	w.recordChord(accelerator)
	return true
}

// setShortcut stores the chord of an action; "" puts it back to its default,
// shortcutNone leaves it without a key.
func (w *Window) setShortcut(id, value string) {
	def := shortcutDefaults[id]
	w.change(func(v *settings.Settings) {
		m := maps.Clone(v.General.Shortcuts)
		if m == nil {
			m = map[string]string{}
		}
		switch {
		case value == "" || canonAccel(value) == canonAccel(def.def) && value != shortcutNone:
			delete(m, id)
		case value == shortcutNone && def.def == "":
			delete(m, id)
		default:
			m[id] = value
		}
		if len(m) == 0 {
			m = nil
		}
		v.General.Shortcuts = m
	})
}

// resetShortcuts puts every action back to its default key.
func (w *Window) resetShortcuts() {
	w.change(func(v *settings.Settings) { v.General.Shortcuts = nil })
}
