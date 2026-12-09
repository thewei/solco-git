package nativeui

/**
 * [INPUT]: settings.GeneralSettings.Shortcuts（用户的改键：动作 id → 加速键，"none" = 不绑）、mygo/ui 的 Modifiers / Key
 * [OUTPUT]: 全局快捷键的唯一登记表——shortcutDefs（动作 id、标题、分组、默认加速键、是否固定、是否窗口自己接）、accel(id)（当前生效的加速键：用户的改键，否则默认；菜单栏、提示、速查表、按住 ⌘ 的提示层都读它）、applyShortcuts（把偏好里的改键装进来，非法 / 撞车 / 固定项的改键丢掉）、parseAccel / accelFromChord / canonAccel（加速键 ⇄ 修饰键 + 键）、shortcutOwner（某个和弦已被谁占用，含 macOS 保留键）、shortcutBindingOf（窗口自己接的那几个键）
 * [POS]: 菜单加速键与窗口内快捷键原来是 shortcuts.go 里的常量，现在是登记表：动作的身份是 id，键只是表里的一列，Settings → Shortcuts 改的就是这一列；单字母键（keymap.go）不在这里——它们不能做全局键，否则会在输入框里抢走打字（2026-11-16 决定）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// shortcutNone is the stored value of an action the user left without a key.
const shortcutNone = "none"

// The actions that carry a global key. An id is stable (it is what the
// settings file stores); the title is what Settings → Shortcuts shows.
const (
	actChanges        = "view.changes"
	actCommits        = "view.commits"
	actFiles          = "view.files"
	actBack           = "go.back"
	actForward        = "go.forward"
	actNextRepository = "go.nextRepository"
	actPrevRepository = "go.prevRepository"
	actNextCtrlTab    = "go.nextCtrlTab"
	actPrevCtrlTab    = "go.prevCtrlTab"
	actToggleSidebar  = "go.toggleSidebar"
	actRefresh        = "go.refresh"
	actGoToFile       = "search.goToFile"
	actFindInFiles    = "search.findInFiles"
	actQuickLaunch    = "search.quickLaunch"
	actTerminal       = "terminal.toggle"
	actNewTerminal    = "terminal.new"
	actMaxTerminal    = "terminal.maximize"
	actSplitRight     = "terminal.splitRight"
	actSplitDown      = "terminal.splitDown"
	actAICommit       = "git.aiCommit"
	actUndoGit        = "git.undo"
	actRedoGit        = "git.redo"
	actOpen           = "file.open"
	actSave           = "file.save"
	actSaveAs         = "file.saveAs"
	actCloseWindow    = "window.close"
	actSettings       = "window.settings"
)

// shortcutDef is one action in the table.
type shortcutDef struct {
	id    string
	title string // English; shown through T
	group string // English; shown through T
	def   string // the default accelerator, "" = none by default
	// fixed keys are shown but cannot be changed: macOS owns them (⌃⇥ never
	// reaches a view, see shortcuts.go) or they are the platform's convention.
	fixed bool
	// window keys are taken by the window itself (c.Shortcut), not by a menu
	// item: a toggle must not have two ways to fire in one keystroke.
	window bool
}

// The groups, in the order the page shows them (English; shown through T).
var (
	groupViews      = N("Views")
	groupNavigation = N("Navigation")
	groupSearch     = N("Search")
	groupTerminal   = N("Terminal")
	groupRepository = N("Repository")
	groupFileWindow = N("File & Window")

	shortcutGroups = []string{groupViews, groupNavigation, groupSearch, groupTerminal, groupRepository, groupFileWindow}
)

// shortcutDefs is the table, in the order the page lists it.
var shortcutDefs = []shortcutDef{
	{id: actChanges, title: N("Changes view"), group: groupViews, def: "CmdOrCtrl+1"},
	{id: actCommits, title: N("Commits view"), group: groupViews, def: "CmdOrCtrl+2"},
	{id: actFiles, title: N("Files view"), group: groupViews, def: "CmdOrCtrl+3"},

	{id: actBack, title: N("Navigate Back"), group: groupNavigation, def: "CmdOrCtrl+["},
	{id: actForward, title: N("Navigate Forward"), group: groupNavigation, def: "CmdOrCtrl+]"},
	{id: actNextRepository, title: N("Next Repository"), group: groupNavigation, def: "CmdOrCtrl+Shift+]"},
	{id: actPrevRepository, title: N("Previous Repository"), group: groupNavigation, def: "CmdOrCtrl+Shift+["},
	{id: actNextCtrlTab, title: N("Next Repository (Control-Tab)"), group: groupNavigation, def: "Ctrl+Tab", fixed: true},
	{id: actPrevCtrlTab, title: N("Previous Repository (Control-Tab)"), group: groupNavigation, def: "Ctrl+Shift+Tab", fixed: true},
	{id: actToggleSidebar, title: N("Toggle Sidebar"), group: groupNavigation, def: "CmdOrCtrl+B", window: true},
	{id: actRefresh, title: N("Refresh current view"), group: groupNavigation, def: "CmdOrCtrl+R"},

	{id: actGoToFile, title: N("Search…"), group: groupSearch, def: "CmdOrCtrl+P"},
	{id: actFindInFiles, title: N("Find in Files…"), group: groupSearch, def: "CmdOrCtrl+Shift+F"},
	{id: actQuickLaunch, title: N("Quick Launch…"), group: groupSearch, def: "CmdOrCtrl+Shift+O"},

	{id: actTerminal, title: N("Toggle Terminal"), group: groupTerminal, def: "Ctrl+`"},
	{id: actNewTerminal, title: N("New Terminal"), group: groupTerminal, def: "Ctrl+Shift+`"},
	// The design draws both New and Maximize on ⌃⇧`; one chord cannot be two
	// commands, so Maximize is ⌘⇧↩ (the user's choice, 2026-12-07).
	{id: actMaxTerminal, title: N("Maximize Terminal"), group: groupTerminal, def: "CmdOrCtrl+Shift+Enter"},
	{id: actSplitRight, title: N("Split Terminal Right"), group: groupTerminal, def: "CmdOrCtrl+D"},
	{id: actSplitDown, title: N("Split Terminal Down"), group: groupTerminal, def: "CmdOrCtrl+Shift+D"},

	// Undo / Redo Git Action are not ⌘Z / ⇧⌘Z: those belong to the Edit menu's
	// text undo, which the framework routes to the focused field as an edit
	// command, so a key bound to them never reaches the view.
	{id: actAICommit, title: N("Generate Commit Message with AI"), group: groupRepository, def: "CmdOrCtrl+Alt+G"},
	{id: actUndoGit, title: N("Undo Git Action…"), group: groupRepository, def: "CmdOrCtrl+Alt+Z"},
	{id: actRedoGit, title: N("Redo Git Action…"), group: groupRepository, def: "CmdOrCtrl+Alt+Shift+Z"},

	{id: actOpen, title: N("Open Repository…"), group: groupFileWindow, def: "CmdOrCtrl+O"},
	{id: actSave, title: N("Save open file"), group: groupFileWindow, def: "CmdOrCtrl+S"},
	{id: actSaveAs, title: N("Save As…"), group: groupFileWindow, def: "CmdOrCtrl+Shift+S"},
	{id: actCloseWindow, title: N("Close Window"), group: groupFileWindow, def: "CmdOrCtrl+W", fixed: true},
	{id: actSettings, title: N("Settings…"), group: groupFileWindow, def: "CmdOrCtrl+,", fixed: true},
}

// reservedChords are keys macOS or the editing commands own: no action may take
// them, and a Command-held hint never claims them. (⌘F is the find every
// surface answers itself.)
var reservedChords = map[string]string{
	"CmdOrCtrl+Q":       "Quit",
	"CmdOrCtrl+H":       "Hide",
	"CmdOrCtrl+Alt+H":   "Hide Others",
	"CmdOrCtrl+M":       "Minimize",
	"CmdOrCtrl+C":       "Copy",
	"CmdOrCtrl+V":       "Paste",
	"CmdOrCtrl+X":       "Cut",
	"CmdOrCtrl+A":       "Select All",
	"CmdOrCtrl+Z":       "Undo",
	"CmdOrCtrl+Shift+Z": "Redo",
	"CmdOrCtrl+F":       "Find",
}

// shortcutOverrides is the user's changes as the window last applied them. A
// pointer to an immutable map: the menu is built on the UI thread, but a test
// or a background reader never sees a half-written one.
var shortcutOverrides atomic.Pointer[map[string]string]

// shortcutDefaults indexes the table by id.
var shortcutDefaults = func() map[string]shortcutDef {
	m := make(map[string]shortcutDef, len(shortcutDefs))
	for _, d := range shortcutDefs {
		m[d.id] = d
	}
	return m
}()

// accel is the accelerator in force for action id: the user's choice, else the
// default; "" when the action has no key.
func accel(id string) string {
	d, ok := shortcutDefaults[id]
	if !ok {
		return ""
	}
	if m := shortcutOverrides.Load(); m != nil && !d.fixed {
		if v, set := (*m)[id]; set {
			if v == shortcutNone {
				return ""
			}
			return v
		}
	}
	return d.def
}

// applyShortcuts installs the user's changes from the preferences. What cannot
// hold — an unknown or fixed action, a chord that does not parse, one macOS
// reserves, or one two actions would share (the first in the table keeps it) —
// is dropped, so a hand-edited file never leaves a key bound twice.
func applyShortcuts(raw map[string]string) {
	clean := map[string]string{}
	taken := map[string]string{} // canonical chord -> action id
	for _, d := range shortcutDefs {
		if d.fixed {
			if c := canonAccel(d.def); c != "" {
				taken[c] = d.id
			}
		}
	}
	for _, d := range shortcutDefs {
		if d.fixed {
			continue
		}
		v, set := raw[d.id]
		if !set {
			continue
		}
		if v != shortcutNone {
			c := canonAccel(v)
			if c == "" || reservedChords[c] != "" {
				continue
			}
			clean[d.id] = v
		} else {
			clean[d.id] = shortcutNone
		}
	}
	// Second pass in table order: an override that lands on a chord another
	// action holds (by default or by override) is dropped.
	for _, d := range shortcutDefs {
		c := ""
		if v, set := clean[d.id]; set {
			if v != shortcutNone {
				c = canonAccel(v)
			}
		} else if !d.fixed {
			c = canonAccel(d.def)
		} else {
			continue // fixed ones are in taken already
		}
		if c == "" {
			continue
		}
		if other, dup := taken[c]; dup && other != d.id {
			delete(clean, d.id)
			continue
		}
		taken[c] = d.id
	}
	if len(clean) == 0 {
		shortcutOverrides.Store(nil)
		return
	}
	shortcutOverrides.Store(&clean)
}

// shortcutSignature changes whenever any key in force changes: the menu bar is
// built again when it does.
func shortcutSignature() string {
	var b strings.Builder
	for _, d := range shortcutDefs {
		b.WriteString(accel(d.id))
		b.WriteByte('|')
	}
	return b.String()
}

// shortcutOwner names the action that holds the chord (canonical form), or the
// macOS command that reserves it; "" when it is free. except is an action id
// that does not count (the one being changed).
func shortcutOwner(chord, except string) string {
	if name := reservedChords[chord]; name != "" {
		return name
	}
	for _, d := range shortcutDefs {
		if d.id == except {
			continue
		}
		if canonAccel(accel(d.id)) == chord {
			return tNow(d.title)
		}
	}
	return ""
}

// shortcutBinding is a key the window takes itself.
type shortcutBinding struct {
	Modifiers ui.Modifiers
	Key       ui.Key
}

// shortcutBindingOf is the window-level binding of action id (⌘B); ok is false
// when the action has no key.
func shortcutBindingOf(id string) (shortcutBinding, bool) {
	mods, key, ok := parseAccel(accel(id))
	return shortcutBinding{Modifiers: mods, Key: key}, ok
}

// accelKeys are the single-character keys an accelerator may name, besides
// letters and digits.
var accelPunct = map[rune]ui.Key{
	'[': ui.KeyBracketLeft, ']': ui.KeyBracketRight, ',': ui.KeyComma, '.': ui.KeyPeriod,
	'/': ui.KeySlash, ';': ui.KeySemicolon, '\'': ui.KeyQuote, '\\': ui.KeyBackslash,
	'-': ui.KeyMinus, '=': ui.KeyEqual, '`': ui.KeyBackquote,
}

// parseAccel reads an accelerator ("CmdOrCtrl+Shift+O") into the modifiers and
// the key. ok is false for "" or anything it does not know.
func parseAccel(a string) (mods ui.Modifiers, key ui.Key, ok bool) {
	if a == "" {
		return 0, 0, false
	}
	parts := strings.Split(a, "+")
	// A "+" key would split into two empty parts: the key is then the last
	// non-empty token, which the table never uses; refuse it.
	for i, part := range parts {
		last := i == len(parts)-1
		switch part {
		case "CmdOrCtrl", "Cmd":
			mods |= ui.Super
		case "Ctrl":
			mods |= ui.Ctrl
		case "Alt":
			mods |= ui.Alt
		case "Shift":
			mods |= ui.Shift
		default:
			if !last {
				return 0, 0, false
			}
			k, known := accelKey(part)
			if !known {
				return 0, 0, false
			}
			key = k
		}
	}
	if key == 0 {
		return 0, 0, false
	}
	return mods, key, true
}

// accelKey names the key of an accelerator's last token.
func accelKey(token string) (ui.Key, bool) {
	switch token {
	case "Enter":
		return ui.KeyEnter, true
	case "Tab":
		return ui.KeyTab, true
	}
	runes := []rune(token)
	if len(runes) != 1 {
		return 0, false
	}
	r := runes[0]
	switch {
	case r >= 'A' && r <= 'Z':
		return ui.KeyA + ui.Key(r-'A'), true
	case r >= 'a' && r <= 'z':
		return ui.KeyA + ui.Key(r-'a'), true
	case r >= '0' && r <= '9':
		return ui.Key0 + ui.Key(r-'0'), true
	}
	k, ok := accelPunct[r]
	return k, ok
}

// accelToken is the accelerator's spelling of a key; "" for one an
// accelerator cannot carry.
func accelToken(key ui.Key) string {
	switch {
	case key == ui.KeyEnter:
		return "Enter"
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	}
	for r, k := range accelPunct {
		if k == key {
			return string(r)
		}
	}
	return ""
}

// accelFromChord spells a pressed chord as an accelerator. ok is false when it
// cannot be a global key: it needs Command or Control (a bare letter or an
// Option letter is typing), and a key the accelerator syntax cannot name.
func accelFromChord(mods ui.Modifiers, key ui.Key) (string, bool) {
	if mods&(ui.Super|ui.Ctrl) == 0 {
		return "", false
	}
	token := accelToken(key)
	if token == "" {
		return "", false
	}
	var parts []string
	if mods&ui.Super != 0 {
		parts = append(parts, "CmdOrCtrl")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return strings.Join(append(parts, token), "+"), true
}

// canonAccel is the one spelling two accelerators are compared by; "" for one
// that does not parse or cannot be a global key.
func canonAccel(a string) string {
	mods, key, ok := parseAccel(a)
	if !ok {
		return ""
	}
	s, _ := accelFromChord(mods, key)
	return s
}
