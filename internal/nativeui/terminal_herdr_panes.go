package nativeui

/**
 * [INPUT]: terminal_herdr.go 的 herdrTab / herdrPane（一个 Herdr tab 的多个 pane，每个 pane 一个 attach 客户端）、herdr 包的 Split / ClosePane / Layout 树、terminal_drawer.go 的 askTerminal / doTerminal
 * [OUTPUT]: Terminal 的分屏（设计稿 tpane / vline）：向右 / 向下拆分当前 pane（--cwd 用当前 pane 的文件夹、--env SHELL）、关 pane（有前台进程先问，最后一个 pane = 关 tab）、缩放 pane（只在本 App 内，不改 Herdr 的缩放）、pane 头（图标、名字、进程 / 文件夹、缩放、关闭）、按 Herdr 的 layout 树画嵌套的横 / 竖分栏（占比 = Herdr 的 ratio）、点哪个 pane 键盘就在哪个 pane
 * [POS]: 只有 Herdr 引擎有分屏；本地标签没有（按钮置灰并说明）。拆分后立刻在本地把树改好（Graft），不等下一次轮询，轮询的 layout 只在 pane 集合对得上时才采用。拖分栏线调比例（拖动中本地立即跟手，松手时用 `herdr pane resize` 把同一条边移同样的量，Herdr 回的 layout 再接管；双击回到一半；拖动中与松手后 1.5 s 内不采用轮询的 layout）；缩放仍只在本 App 内
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/herdr"
)

// canSplit is whether the tab in front can be split: a Herdr tab, attached.
func (s *Shell) canSplit() bool {
	cur := s.term.cur()
	return cur != nil && cur.hx != nil && !cur.connecting && cur.hx.ap() != nil && s.term.shown()
}

// splitTerminal is Split Right / Split Down: a new pane next to the one that has
// the keyboard, in its folder, running the shell chosen in Settings.
func (s *Shell) splitTerminal(direction string) {
	d := &s.term
	x := d.cur()
	if !s.canSplit() || s.w == nil {
		return
	}
	base, dir, env := x.hx.ap(), x.liveDir(), s.herdrEnv()
	var (
		fresh herdr.Pane
		err   error
	)
	s.herdrAsync(func(ctx context.Context) {
		var c *herdr.Client
		if c, err = s.w.herdrClient(ctx); err == nil {
			fresh, err = c.Split(ctx, base.id, direction, dir, env...)
		}
	}, func() {
		if x.closed || !s.hasSession(x) {
			return
		}
		if err != nil {
			slog.Warn("herdr split failed", "err_class", errClass(err))
			d.note = tNow("Couldn't split the pane.")
			return
		}
		d.note = ""
		hx := x.hx
		p := hx.pane(fresh.ID)
		if p == nil { // (the poll may have found it already)
			p = newHerdrPane(fresh)
			hx.panes = append(hx.panes, p)
		}
		hx.tree = hx.layoutTree().Graft(base.id, direction, fresh.ID)
		hx.zoomed = ""
		s.attachHerdr(x)
		s.focusPane(x, p)
		x.focus = true
		d.busyAt = time.Time{} // read the real layout soon
	})
}

// zoomPane shows pane p alone, or — when it is the one shown alone — all again.
func (s *Shell) zoomPane(x *termSession, p *herdrPane) {
	if x.hx.zoomed == p.id {
		x.hx.zoomed = ""
	} else {
		x.hx.zoomed = p.id
	}
	s.focusPane(x, p)
	x.focus = true
}

// askClosePane is a pane's ×: the sheet first when a command runs in it; the
// last pane of a tab is the tab's own close.
func (s *Shell) askClosePane(x *termSession, p *herdrPane) {
	d := &s.term
	if len(x.hx.panes) == 1 {
		s.askTerminal("close", x.id)
		return
	}
	if s.paneBusy(p) {
		d.ask, d.askID, d.askPane = "pane", x.id, p.id
		return
	}
	s.closeHerdrPane(x, p.id)
}

// paneBusy asks Herdr whether a command runs in the pane (when the user acts,
// never per frame).
func (s *Shell) paneBusy(p *herdrPane) bool {
	if s.w == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	c, err := s.w.herdrClient(ctx)
	if err != nil {
		return false
	}
	busy, _ := c.Busy(ctx, p.id)
	return busy
}

// closeHerdrPane ends the Herdr pane (and what runs in it) and takes it off the
// tab at once.
func (s *Shell) closeHerdrPane(x *termSession, id string) {
	p := x.hx.pane(id)
	if p == nil {
		return
	}
	if len(x.hx.panes) == 1 {
		s.doTerminal("close", x.id)
		return
	}
	s.herdrAsync(func(ctx context.Context) {
		if c, err := s.w.herdrClient(ctx); err == nil {
			if err := c.ClosePane(ctx, id); err != nil {
				slog.Warn("herdr pane close failed", "err_class", errClass(err))
			}
		}
	}, func() {})
	s.dropPane(x, p)
}

// herdrPanes draws the tab's panes as Herdr split them: a nested row / column
// per split, one pane alone when it is zoomed.
func (s *Shell) herdrPanes(c *ui.Context, x *termSession) {
	hx := x.hx
	if hx.zoomed != "" {
		if p := hx.pane(hx.zoomed); p != nil {
			s.herdrPaneView(c, x, p, true)
			return
		}
		hx.zoomed = ""
	}
	if hx.tree == nil || len(hx.tree.Panes()) != len(hx.panes) {
		hx.tree = hx.layoutTree() // a tree of our own to drag the shares of
	}
	s.herdrNode(c, x, hx.tree, "0")
}

// herdrNode draws one node of the split tree; path names it (the keys of its
// children), so the terminals' views keep their state while the tree changes.
func (s *Shell) herdrNode(c *ui.Context, x *termSession, n *herdr.Node, path string) {
	switch {
	case n == nil:
	case n.A == nil:
		if p := x.hx.pane(n.Pane); p != nil {
			s.herdrPaneView(c, x, p, false)
		}
	default:
		t := c.Theme()
		tokens := s.tokens(t.Dark)
		ratio := clampF(float32(n.Ratio), 0.1, 0.9)
		side := n.Direction == "right"
		key := c.Key("hx-split:" + strconv.Itoa(x.id) + ":" + path)
		var box ui.Element
		if side {
			box = ui.Row(key)
		} else {
			box = ui.Column(key)
		}
		room := box.Bounds().H
		if side {
			room = box.Bounds().W
		}
		box.FillWidth().Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			first := ui.Column(c.Key("hx-a:" + strconv.Itoa(x.id) + ":" + path)).Basis(0).Grow(ratio).MinWidth(0).MinHeight(0)
			second := ui.Column(c.Key("hx-b:" + strconv.Itoa(x.id) + ":" + path)).Basis(0).Grow(1 - ratio).MinWidth(0).MinHeight(0)
			if side {
				first.FillHeight()
				second.FillHeight()
			} else {
				first.FillWidth()
				second.FillWidth()
			}
			first.Children(func() { s.herdrNode(c, x, n.A, path+"a") })
			s.herdrSplitHandle(c, x, n, path, side, room, tokens)
			second.Children(func() { s.herdrNode(c, x, n.B, path+"b") })
		})
	}
}

// paneHandleHit is the grip's width between two panes: the line itself is one
// point, the rest is room for the pointer.
const paneHandleHit float32 = 7

// herdrSplitHandle is the line between two panes and its drag: the share follows
// the pointer at once (in the tree we draw), and on letting go Herdr is asked to
// move the same edge by the same amount, so the next reading agrees. A double
// click puts the edge back in the middle.
func (s *Shell) herdrSplitHandle(c *ui.Context, x *termSession, n *herdr.Node, path string, side bool, room float32, tokens DesignTokens) {
	hx := x.hx
	label := T(c, "Resize terminal panes")
	hit := ui.Box(c.Key("hx-line:" + strconv.Itoa(x.id) + ":" + path)).Shrink(0).Center().Label(label)
	if side {
		hit.Width(paneHandleHit).FillHeight().Cursor(ui.CursorResizeEW)
	} else {
		hit.Height(paneHandleHit).FillWidth().Cursor(ui.CursorResizeNS)
	}
	ink := tokens.BorderSubtle
	if hit.Hovered() || hit.Pressed() {
		ink = designRoles(c.Theme().Dark).LineStrong
	}
	hit.Children(func() {
		line := ui.Box(c).Background(ink).PassThrough()
		if side {
			line.Width(1).FillHeight()
		} else {
			line.Height(1).FillWidth()
		}
	})
	dx, dy, held := hit.Dragged()
	delta := dy
	if side {
		delta = dx
	}
	switch {
	case hit.DoubleClicked():
		s.resizePanes(x, n, 0.5)
	case held:
		if hx.dragNode != n {
			hx.dragNode, hx.dragFrom = n, n.Ratio
		}
		if room > 0 {
			n.Ratio = float64(clampF(float32(n.Ratio)+delta/room, 0.1, 0.9))
		}
	case hx.dragNode == n:
		hx.dragNode = nil
		s.resizePanes(x, n, n.Ratio)
		return
	}
}

// resizePanes asks Herdr to move n's edge from the share it had when the drag
// began (or the one it has now, for a click) to share. What Herdr answers is
// the layout the tab then takes.
func (s *Shell) resizePanes(x *termSession, n *herdr.Node, share float64) {
	hx := x.hx
	from := hx.dragFrom
	if hx.dragNode == nil && from == 0 {
		from = n.Ratio
	}
	pane, direction := n.EdgePane(), "right"
	grow := share >= from
	switch {
	case n.Direction == "right" && !grow:
		direction = "left"
	case n.Direction == "down" && grow:
		direction = "down"
	case n.Direction == "down":
		direction = "up"
	}
	amount := share - from
	if amount < 0 {
		amount = -amount
	}
	n.Ratio = share
	hx.dragFrom = 0
	if pane == "" || amount < 0.004 || s.w == nil {
		return
	}
	hx.holdUntil = time.Now().Add(1500 * time.Millisecond)
	var (
		lay herdr.Layout
		err error
	)
	s.herdrAsync(func(ctx context.Context) {
		var c *herdr.Client
		if c, err = s.w.herdrClient(ctx); err == nil {
			lay, err = c.Resize(ctx, pane, direction, amount)
		}
	}, func() {
		if x.closed || !s.hasSession(x) {
			return
		}
		if err != nil {
			slog.Warn("herdr resize failed", "err_class", errClass(err))
		}
		hx.holdUntil = time.Time{}
		hx.useLayout(lay)
	})
}

// herdrPaneView is one pane: its header, and its terminal under it.
func (s *Shell) herdrPaneView(c *ui.Context, x *termSession, p *herdrPane, alone bool) {
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	many := len(x.hx.panes) > 1
	active := x.hx.ap() == p
	key := strconv.Itoa(x.id) + ":" + p.id
	ui.Column(c.Key("hx-pane:" + key)).FillWidth().FillHeight().Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		if many {
			s.herdrPaneHead(c, x, p, active, alone, tokens, k)
		}
		switch {
		case p.t != nil:
			ui.Box(c.Key("hx-slot:" + key)).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
				view := terminal.View(c.Key("hx-view:"+key), p.t).Fill()
				switch {
				case active && x.focus:
					view.AutoFocus()
					x.focus = false
				case view.Focused() && !active:
					s.focusPane(x, p) // a click in a pane brings the keyboard to it
				}
			})
		case p.exited:
			ui.Text(c, T(c, "Disconnected from Herdr")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S, 12)
		}
		if many && active {
			// the design's focus ring: an accent line round the pane that has the keyboard
			ui.Box(c.Key("hx-ring:"+key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
				Border(1.5, tokens.StatusColor(ToneInfo, t.Dark).Alpha(0.55))
		}
	})
}

// herdrPaneHead is the strip over a pane: icon, name, what runs, zoom, close.
func (s *Shell) herdrPaneHead(c *ui.Context, x *termSession, p *herdrPane, active, alone bool, tokens DesignTokens, k *gorexColors) {
	t := c.Theme()
	key := strconv.Itoa(x.id) + ":" + p.id
	head := ui.Row(c.Key("hx-head:"+key)).FillWidth().Height(24).Shrink(0).Padding(0, 6, 0, 10).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tokens.BorderSubtle)
	ink := t.TextMuted.Alpha(0.75) // the design's "faint": the pane without the keyboard
	if active {
		ink = t.TextMuted
	}
	head.Children(func() {
		ui.Icon(c, iconTerminal).Size(12, 12).TextColor(ink).Shrink(0)
		name := p.name(s.shellBase())
		ui.Text(c, name).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).MaxWidth(160).Shrink(0)
		ui.Text(c, s.paneProcess(p, x, name)).FontSize(Typography().Caption).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		ui.Spacer(c)
		if p.busy {
			ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(ToneWarning, t.Dark)).Shrink(0)
		}
		zoomLabel := T(c, "Zoom pane")
		if alone {
			zoomLabel = T(c, "Show all panes")
		}
		if gorexIconButton(c.Key("hx-zoom:"+key), k, iconZoom, zoomLabel, zoomLabel, alone, 20, 11).Clicked() {
			s.zoomPane(x, p)
		}
		if gorexIconButton(c.Key("hx-close:"+key), k, iconClose, T(c, "Close pane"), T(c, "Close pane"), false, 20, 11).Clicked() {
			s.askClosePane(x, p)
		}
	})
}

// paneProcess is the header's second line: the command that runs, or the shell
// and the folder it is in.
func (s *Shell) paneProcess(p *herdrPane, x *termSession, name string) string {
	if p.busy && p.proc != "" {
		return p.proc
	}
	dir := p.cwd
	if dir == "" {
		dir = x.dir
	}
	if name == s.shellBase() { // the name already says the shell
		return tildePath(dir)
	}
	return s.shellBase() + " · " + tildePath(dir)
}
