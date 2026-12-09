package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

/**
 * [INPUT]: 依赖 changes_panel.go 的 gdChangedTreeList（每帧交来列表元素、行与选择集）与 renderChangesRow（报每一行的框），MyGo 的 Element.Dragged / PointerPosition / Bounds、ui.Overlay、ListState.ScrollIntoView
 * [OUTPUT]: changesMarquee、(*Shell).changesMarquee：从列表的空白处（行与行下方的空地、左右边距）按下并拖动，拖出一个橡皮筋矩形，矩形盖到的行即被选中；Cmd 起手则在原有选择之上追加；指针靠近列表上下沿时列表跟着滚
 * [POS]: Staged / Unstaged / 提交文件三个列表的框选补足：MyGo 的 DragSelect 只能从某一行起手，行又铺满整列，所以空白处按下什么也不会发生；这里补上起手和那个看得见的矩形，选择仍然写进同一个 ui.Selection，其余（Space 暂存、右键菜单、文件夹含子项）不用改
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

const (
	// marqueeStrip is the blank strip left under a list's last row, so a long
	// list scrolled to its end still has space to press in and draw a band from.
	marqueeStrip float32 = 14
	// marqueeSlop is how far, in DIPs, the pointer must move from the press
	// before it is a drag: a plain click on blank space chooses nothing.
	marqueeSlop float32 = 4
	// marqueeEdge is how near the list's top or bottom edge the pointer scrolls
	// it, one row per marqueeStep.
	marqueeEdge float32 = 28
	marqueeStep         = 45 * time.Millisecond
)

// changesMarquee is one list's rubber band: the rows' boxes of the last frame,
// and the drag in progress.
type changesMarquee struct {
	rects, cur map[string]ui.Rect // row path -> window box (cur fills while rows build)

	on, active, add bool
	sx, sy          float32 // where the press began, in the window
	anchor          int     // the row the press began on; -1 above them all, len(rows) below
	ref             int     // the row whose edge the rectangle's start hangs on
	refBottom       bool
	off             float32 // the press' distance from that edge, so the start follows a scroll
	base            []string
	lo, hi          int // the rows last chosen; lo > hi for none
	stepped         time.Time
}

type marqueeBox struct {
	i           int
	top, bottom float32
	left, right float32
	path        string
}

func (s *Shell) marqueeOf(state *ui.ListState) *changesMarquee {
	if s.marquees == nil {
		s.marquees = map[*ui.ListState]*changesMarquee{}
	}
	m := s.marquees[state]
	if m == nil {
		m = &changesMarquee{cur: map[string]ui.Rect{}, lo: 1, hi: 0}
		s.marquees[state] = m
	}
	return m
}

// marqueeNote is a row reporting its box (the last frame's, window DIPs).
func (s *Shell) marqueeNote(state *ui.ListState, path string, box ui.Rect) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	s.marqueeOf(state).cur[path] = box
}

// boxes lists the rows that have a box, top to bottom.
func (m *changesMarquee) boxes(rows []gitworkbench.FlatRow) []marqueeBox {
	var out []marqueeBox
	for i, row := range rows {
		if r, ok := m.rects[row.Node.Path]; ok {
			out = append(out, marqueeBox{i: i, top: r.Y, bottom: r.Y + r.H, left: r.X, right: r.X + r.W, path: row.Node.Path})
		}
	}
	return out
}

// slotAt names the row at window height y: its index; -1 above the first row
// and n below the last, that is, the blank space round them. A point above or
// below the rows built (the list scrolled) is the nearest row built.
func slotAt(boxes []marqueeBox, n int, y float32) int {
	if len(boxes) == 0 {
		return -2
	}
	first, last := boxes[0], boxes[len(boxes)-1]
	switch {
	case y < first.top:
		if first.i == 0 {
			return -1
		}
		return first.i
	case y >= last.bottom:
		if last.i >= n-1 {
			return n
		}
		return last.i
	}
	at := first.i
	for _, b := range boxes {
		if y < b.top {
			break // in the gap above b: the row before
		}
		at = b.i
	}
	return at
}

// changesMarquee runs the rubber band of one changes list for this frame.
// list is the list element: a press that no row took (blank space) is its own.
func (s *Shell) changesMarquee(c *ui.Context, list ui.Element, rows []gitworkbench.FlatRow, state *ui.ListState, choice *ui.Selection[string]) {
	m := s.marqueeOf(state)
	if len(m.cur) > 0 {
		m.rects, m.cur = m.cur, map[string]ui.Rect{}
	}
	_, _, held := list.Dragged()
	if !held || len(rows) == 0 {
		m.on, m.active = false, false
		return
	}
	px, py, _ := list.PointerPosition()
	lb := list.Bounds()
	wx, wy := lb.X+px, lb.Y+py
	boxes := m.boxes(rows)
	n := len(rows)
	if !m.on {
		m.on, m.active = true, false
		m.sx, m.sy = wx, wy
		m.add = c.Modifiers()&ui.Cmd != 0
	}
	if !m.active {
		if abs32(wx-m.sx)+abs32(wy-m.sy) < marqueeSlop {
			return
		}
		slot := slotAt(boxes, n, m.sy)
		if slot == -2 {
			return
		}
		m.active, m.anchor, m.lo, m.hi = true, slot, 1, 0
		switch {
		case slot < 0:
			m.ref, m.refBottom = 0, false
		case slot >= n:
			m.ref, m.refBottom = n-1, true
		default:
			m.ref, m.refBottom = slot, false
		}
		if r, ok := m.rects[rows[m.ref].Node.Path]; ok {
			if m.refBottom {
				m.off = m.sy - (r.Y + r.H)
			} else {
				m.off = m.sy - r.Y
			}
		}
		m.base = m.base[:0]
		if m.add {
			for p := range choice.All() {
				m.base = append(m.base, p)
			}
		}
		state.Focus(c)
	}
	c.AnimationFrame()

	// The rows the rectangle covers: from the row it began on to the one under
	// the pointer (the rows run the whole width, so height is all that decides).
	if to := slotAt(boxes, n, wy); to != -2 {
		lo, hi := min(m.anchor, to), max(m.anchor, to)
		lo, hi = max(lo, 0), min(hi, n-1)
		if lo != m.lo || hi != m.hi {
			m.lo, m.hi = lo, hi
			choice.Clear()
			for _, p := range m.base {
				choice.Add(p)
			}
			for i := lo; i <= hi; i++ {
				choice.Add(rows[i].Node.Path)
			}
		}
	}

	// Near the list's top or bottom edge, it scrolls a row at a time.
	if len(boxes) > 0 && timeSince(m.stepped) > marqueeStep {
		switch {
		case wy < lb.Y+marqueeEdge && boxes[0].i > 0:
			state.ScrollIntoView(boxes[0].i - 1)
			m.stepped = timeNow()
		case wy > lb.Y+lb.H-marqueeEdge && boxes[len(boxes)-1].i < n-1:
			state.ScrollIntoView(boxes[len(boxes)-1].i + 1)
			m.stepped = timeNow()
		}
	}

	// The rectangle: its start hangs on the row it began at, so it stays with
	// the rows as the list scrolls; its end is the pointer.
	ay := lb.Y
	if r, ok := m.rects[rows[m.ref].Node.Path]; ok {
		ay = r.Y + m.off
		if m.refBottom {
			ay = r.Y + r.H + m.off
		}
	} else if len(boxes) > 0 && m.ref > boxes[len(boxes)-1].i {
		ay = lb.Y + lb.H
	}
	x0, x1 := clampSpan(m.sx, wx, lb.X, lb.X+lb.W)
	y0, y1 := clampSpan(ay, wy, lb.Y, lb.Y+lb.H)
	if x1-x0 < 1 || y1-y0 < 1 {
		return
	}
	accent := c.Theme().Accent
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(x0).Top(y0).Size(x1-x0, y1-y0).Radius(2).
			Background(accent.Alpha(0.14)).Border(1, accent.Alpha(0.6)).PassThrough()
	})
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// clampSpan orders a and b and keeps them within [lo, hi].
func clampSpan(a, b, lo, hi float32) (float32, float32) {
	if a > b {
		a, b = b, a
	}
	return min(max(a, lo), hi), min(max(b, lo), hi)
}
