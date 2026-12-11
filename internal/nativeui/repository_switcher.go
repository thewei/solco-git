package nativeui

/**
 * [INPUT]: window.go 的仓库清单与 selectRepository、window_menu.go 的 ⌃⇥ / ⌃⇧⇥ 菜单项（AppKit 只把这个键给菜单）、quick_launch.go 的 quickRows（名字、分支、改动、↑↓、草稿点）、mygo/ui 的 Context.Modifiers / WindowActive / Shortcut / AnimationFrame、ui.Overlay
 * [OUTPUT]: 对外提供 ⌃⇥ 仓库切换浮层——Window.switcherStep（菜单项调用：第一次按开浮层并把高亮放到「上一个用过的」，之后每按一次移动一格）、Window.switcherFrame（每帧开头：Esc 取消、↑↓ 移动、松开 ⌃ 或窗口失焦则提交/取消）、Window.switcherDraw（帧末：按下满 switcherDelay 才画，居中列表，高亮行 + 相对访问时间）、switcherOrder（最近使用顺序：当前仓库第一，其余按离开时间新→旧，没离开过的按清单顺序殿后）
 * [POS]: 解决「⌃⇥ 不知道会切到谁」：按住 ⌃ 期间只移动高亮不切换，松开才切换；快敲快放（浮层还没画）直接切到「上一个」。⇧⌘] / ⇧⌘[ 仍按清单顺序即时切换，不经此浮层。松开 ⌃ 靠每帧读 c.Modifiers()（同 hint_overlay.go），菜单项吞键期间也是如此
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"log/slog"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// switcherDelay keeps a quick tap of ⌃⇥ from flashing the list: the panel
	// is drawn only when ⌃ has been held this long.
	switcherDelay = 150 * time.Millisecond
	// switcherRows is how many rows show before the list scrolls.
	switcherRows = 10

	switcherWidth  = float32(460)
	switcherRowH   = float32(34)
	switcherTimeW  = float32(34)
	switcherTopGap = float32(96)
)

// repositorySwitcher is one ⌃⇥ session: from the first press until ⌃ is let go.
type repositorySwitcher struct {
	open   bool
	order  []int     // repository ids, most recently used first
	sel    int       // index into order
	seenAt time.Time // the first frame that saw the session (the delay counts from it)
	reveal bool      // scroll the highlight into view, once
	drawn  bool      // the list reached the screen (the log says so when it closes)
}

// switcherOrder is the repositories as ⌃⇥ walks them: the one in front, then
// the others by when they were left, newest first; a repository not yet left
// this run comes after those, in list order.
func (w *Window) switcherOrder() []int {
	ws := slices.Clone(w.repositories)
	front := -1
	if w.active >= 0 && w.active < len(w.repositories) {
		front = w.repositories[w.active].id
	}
	slices.SortStableFunc(ws, func(a, b *repository) int {
		switch {
		case a.id == front:
			return -1
		case b.id == front:
			return 1
		}
		return b.visited.Compare(a.visited)
	})
	ids := make([]int, len(ws))
	for i, r := range ws {
		ids[i] = r.id
	}
	return ids
}

// switcherStep is a ⌃⇥ (delta 1) or ⌃⇧⇥ (-1) press. The first one opens the
// session on the previous repository (the next-to-last used for ⇧); each
// further one moves the highlight, wrapping. Nothing switches until ⌃ is let go.
func (w *Window) switcherStep(delta int) {
	s := &w.switcher
	if len(w.repositories) < 2 || w.hasProtectedModal() || w.quick.open || w.settingsOpen {
		return
	}
	if !s.open {
		*s = repositorySwitcher{open: true, order: w.switcherOrder()}
		slog.Info("switcher opened", "repositories", len(s.order))
	}
	n := len(s.order)
	s.sel = ((s.sel+delta)%n + n) % n
	s.reveal = true
}

// switcherCancel ends the session and leaves the front repository alone.
func (w *Window) switcherCancel(reason string) {
	slog.Info("switcher closed", "reason", reason, "drawn", w.switcher.drawn)
	w.switcher = repositorySwitcher{}
}

// switcherCommit ends the session and brings the highlighted repository to the front.
func (w *Window) switcherCommit() {
	s := w.switcher
	w.switcherCancel("released")
	if s.sel < 0 || s.sel >= len(s.order) {
		return
	}
	if i := w.indexOfID(s.order[s.sel]); i >= 0 {
		w.selectRepository(i)
	}
}

// switcherFrame is the session's input, at the start of a frame: ⌃ let go
// commits, Esc or a window that lost the keyboard cancels, ↑ ↓ move.
func (w *Window) switcherFrame(c *ui.Context) {
	s := &w.switcher
	if !s.open {
		return
	}
	switch {
	case len(w.repositories) < 2 || !c.WindowActive() || w.hasProtectedModal() || w.quick.open || w.settingsOpen:
		w.switcherCancel("blocked")
	case c.Shortcut(0, ui.KeyEscape):
		w.switcherCancel("escape")
	case c.Modifiers()&ui.Ctrl == 0:
		w.switcherCommit()
	default:
		if s.seenAt.IsZero() {
			s.seenAt = c.Now()
		}
		if c.Shortcut(0, ui.KeyDown) {
			w.switcherStep(1)
		}
		if c.Shortcut(0, ui.KeyUp) {
			w.switcherStep(-1)
		}
		c.AnimationFrame() // ⌃'s release is read per frame; the delay needs one too
	}
}

// switcherDraw paints the list above everything, once ⌃ has been held for
// switcherDelay. It takes the pointer (a click on a row switches to it) but
// not the keyboard.
func (w *Window) switcherDraw(c *ui.Context) {
	s := &w.switcher
	if !s.open || s.seenAt.IsZero() || c.Now().Sub(s.seenAt) < switcherDelay {
		return
	}
	s.drawn = true
	t := c.Theme()
	r := designRoles(t.Dark)
	tokens := designTokens(t.Dark)
	open, _ := w.quickRows()
	byID := map[int]quickItem{}
	for _, item := range open {
		byID[item.RepositoryID] = item
	}
	width := switcherWidth
	windowW, _ := c.Size()
	if windowW > 0 {
		width = min(width, max(windowW-64, 280))
	}
	reveal := s.reveal
	s.reveal = false
	now := timeNow()
	ui.Overlay(c, func() {
		panel := ui.Column(c.Key("switcher")).Absolute().Top(switcherTopGap).Width(width).Padding(6).Gap(4).
			Radius(12).Background(r.Raised).Border(1, r.LineStrong).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.35))
		if windowW > 0 {
			panel.Left((windowW - width) / 2)
		}
		panel.Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(switcherRowH*switcherRows + 1).Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					for i, id := range s.order {
						item, ok := byID[id]
						if !ok {
							continue
						}
						row := w.switcherRow(c, tokens, item, i == s.sel, now)
						if reveal && i == s.sel {
							row.ScrollIntoView()
						}
						if row.Clicked() {
							s.sel = i
							w.switcherCommit()
							return
						}
					}
				})
			})
			ui.Row(c).FillWidth().Padding(2, 8, 2).Gap(Spacing().M).AlignItems(ui.Center).Children(func() {
				for _, hint := range []string{T(c, "⇥ next"), T(c, "⇧⇥ previous"), T(c, "esc cancel")} {
					ui.Text(c, hint).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().PassThrough()
				}
			})
		})
	})
}

// switcherRow is one repository: glyph, name, branch, its pending work, and at
// the right end a check for the one in front or how long ago it was left.
func (w *Window) switcherRow(c *ui.Context, tokens DesignTokens, item quickItem, selected bool, now time.Time) ui.Element {
	t := c.Theme()
	var row ui.Element
	ui.Box(c).Children(func() {
		row = ui.ButtonBase(c.Key("switcher:"+itoa(item.RepositoryID))).FillWidth().Height(switcherRowH).
			Radius(Radius().Row).Padding(0, 10).Gap(8).AlignItems(ui.Center).Label(item.Name)
		paintRowTint(row, tokens, selected, Radius().Row)
		row.Children(func() {
			ui.Icon(c, iconFolder).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
			weight := WeightMedium
			if selected {
				weight = WeightSemibold
			}
			ui.Text(c, item.Name).FontSize(Typography().Section).FontWeight(weight).TextColor(t.Text).
				SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).PassThrough()
			ui.Text(c, item.Branch).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().
				Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
			if item.Changed > 0 {
				ui.Text(c, Tf(c, "{0} changed", itoa(item.Changed))).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if item.Ahead > 0 {
				ui.Text(c, "↑"+itoa(item.Ahead)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.Accent).SingleLine().Shrink(0).PassThrough()
			}
			if item.Behind > 0 {
				ui.Text(c, "↓"+itoa(item.Behind)).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
			if item.Dirty {
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Shrink(0).PassThrough().
					Background(tokens.StatusColor(ToneWarning, t.Dark))
			}
			ui.Box(c).Width(switcherTimeW).Shrink(0).PassThrough().Children(func() {
				if item.Current {
					ui.Icon(c, iconCheck).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.Accent).PassThrough()
					return
				}
				if ws := w.repositoryByID(item.RepositoryID); ws != nil {
					ui.Text(c, agentAgo(ws.visited, now)).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().PassThrough()
				}
			})
		})
	})
	return row
}

// repositoryByID is the repository with this id, nil when it is gone.
func (w *Window) repositoryByID(id int) *repository {
	if i := w.indexOfID(id); i >= 0 {
		return w.repositories[i]
	}
	return nil
}
