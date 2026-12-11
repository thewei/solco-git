package nativeui

/**
 * [INPUT]: shortcut_registry.go 的 accel / parseAccel（每个目标读的是此刻生效的键，用户改过就是改过的）、mygo/ui 的 Context.Modifiers / WindowActive / Now、ui.Overlay、Element.AttachTo / Bounds
 * [OUTPUT]: 按住 ⌘（或 ⌃，可再加 ⇧ ⌥）片刻后的快捷键提示层——Window.hintsBegin（每帧开头读修饰键：按住满 hintDelay 才亮，换一组修饰键重新计时）、Window.hint（界面登记「这个元素是某个动作的入口」；只在提示亮着、且该动作的键的修饰键恰好等于按住的那组时才收）、Window.hintsDraw（帧末在 Overlay 里给每个入口套一圈强调色描边，旁边贴一枚键帽：已按住的修饰键淡，还要按的那个键实心强调色）
 * [POS]: 让人不必记键：按住 ⌘ 就看见侧栏 Changes / Commits / Files、标题带搜索、侧栏钮、刷新、Back / Forward、终端钮各自后面该按哪个键；松开即消失。提示层不改任何元素的布局、不吃指针（PassThrough），也不碰键盘；匹配规则是「按住的修饰键 = 该键的修饰键」，所以按住 ⌘⇧ 看到的是 ⇧⌘ 系的键
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// hintDelay is how long the modifier is held before the hints show: a quick
// ⌘C or ⌘P is a command, not a question about the keys.
const hintDelay = 400 * time.Millisecond

// hintPlace says where an entry's keycap sits against its element.
type hintPlace uint8

const (
	hintTrailing hintPlace = iota // inside the element, at its right end (list rows)
	hintBelow                     // under the element (toolbar buttons)
	hintAbove                     // over the element (buttons at the window's foot)
)

// hintTarget is an element the frame registered as the way in to an action.
type hintTarget struct {
	el    ui.Element
	id    string
	place hintPlace
}

// hintState is the hold: which modifiers, since when, and what registered.
type hintState struct {
	held    ui.Modifiers
	since   time.Time
	shown   bool
	targets []hintTarget
}

// hintMods are the modifiers that count as a held chord.
const hintMods = ui.Super | ui.Ctrl | ui.Alt | ui.Shift

// hintsBegin reads the modifiers at the start of a frame.
func (w *Window) hintsBegin(c *ui.Context) {
	h := &w.hints
	h.targets = h.targets[:0]
	mods := c.Modifiers() & hintMods
	if mods&(ui.Super|ui.Ctrl) == 0 || !c.WindowActive() || w.switcher.open {
		h.held, h.since, h.shown = 0, time.Time{}, false
		return
	}
	now := c.Now()
	if mods != h.held || h.since.IsZero() {
		h.held, h.since = mods, now
	}
	if now.Sub(h.since) < hintDelay {
		h.shown = false
		c.AnimationFrame() // wait out the delay without an event to wake the frame
		return
	}
	h.shown = true
}

// hint registers el as the way in to action id. Nothing happens unless the
// hints are showing and the action's key is the chord whose modifiers are held.
func (w *Window) hint(el ui.Element, id string, place hintPlace) {
	h := &w.hints
	if !h.shown {
		return
	}
	mods, _, ok := parseAccel(accel(id))
	if !ok || mods&hintMods != h.held {
		return
	}
	h.targets = append(h.targets, hintTarget{el: el, id: id, place: place})
}

// hintsDraw paints the hints of what the frame registered, above everything.
func (w *Window) hintsDraw(c *ui.Context) {
	h := &w.hints
	if !h.shown || len(h.targets) == 0 {
		return
	}
	t := c.Theme()
	r := designRoles(t.Dark)
	ui.Overlay(c, func() {
		for _, target := range h.targets {
			b := target.el.Bounds()
			if b.W <= 0 || b.H <= 0 {
				continue // not laid out yet: the next frame has it
			}
			ring := ui.Box(c.Key("hint-ring:"+target.id)).Size(b.W+4, b.H+4).Radius(Radius().Row+2).
				Background(t.Accent.Alpha(0.10)).Border(2, t.Accent).PassThrough()
			ring.AttachTo(target.el, ui.AnchorCenter, ui.AnchorCenter)

			caps := acceleratorKeycaps(accel(target.id))
			chip := ui.Row(c.Key("hint-key:"+target.id)).Height(22).Padding(0, 7).Gap(3).AlignItems(ui.Center).
				Radius(Radius().Control+2).Background(t.Accent).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.35)).PassThrough()
			switch target.place {
			case hintBelow:
				chip.AttachTo(target.el, ui.AnchorBottom, ui.AnchorTop).Margin(6, 0, 6, 0)
			case hintAbove:
				chip.AttachTo(target.el, ui.AnchorTop, ui.AnchorBottom).Margin(6, 0, 6, 0)
			default:
				chip.AttachTo(target.el, ui.AnchorRight, ui.AnchorRight).Margin(0, 8, 0, 0)
			}
			chip.Children(func() {
				for i, key := range caps {
					ink := r.OnAccent
					weight := WeightSemibold
					if i < len(caps)-1 {
						ink = r.OnAccent.Alpha(0.72) // already held
						weight = WeightMedium
					}
					ui.Text(c, key).FontSize(Typography().BodySmall).FontWeight(weight).TextColor(ink).SingleLine().PassThrough()
				}
			})
		}
	})
}
