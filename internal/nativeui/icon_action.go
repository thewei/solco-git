package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// iconDoneFor is how long a pressed copy action shows its check.
const iconDoneFor = time.Second

// iconDoneState remembers the icon action pressed last and until when its
// check shows.
type iconDoneState struct {
	key   string
	until time.Time
}

type iconActionStyle struct {
	emphasis bool
	busy     bool
	done     bool
}

// iconAction is a compact borderless icon button whose tooltip carries its
// accessible label and full verb.
func iconAction(c *ui.Context, svg *ui.SVG, tip string) ui.Element {
	return iconActionFace(c, svg, tip, iconActionStyle{})
}

// iconActionEmphasis is iconAction in the accent color for a primary move.
func iconActionEmphasis(c *ui.Context, svg *ui.SVG, tip string) ui.Element {
	return iconActionFace(c, svg, tip, iconActionStyle{emphasis: true})
}

func iconActionFace(c *ui.Context, svg *ui.SVG, tip string, st iconActionStyle) ui.Element {
	t := c.Theme()
	k := gorexColorsOf(t.Dark)
	size := Controls().CompactHeight
	b := ui.Box(c).Size(size, size).Center().Radius(iconButtonRadius(size)).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip).
		Focusable().KeepFocus()
	tipped(c, b, tip)
	gorexToggleFace(b, k, false)
	b.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	pressFeedback(b)
	col := k.iconMuted
	switch {
	case st.done:
		col = designTokens(t.Dark).StatusColor(ToneSuccess, t.Dark)
	case st.emphasis:
		col = t.Accent
	case b.Hovered():
		col = k.text
	}
	b.Children(func() {
		switch {
		case st.busy:
			ui.Spinner(c).Size(gorexPaneGlyph-2, gorexPaneGlyph-2)
		case st.done:
			ui.Icon(c, iconCheck).Size(gorexPaneGlyph, gorexPaneGlyph).TextColor(col)
		default:
			ui.Icon(c, svg).Size(gorexPaneGlyph, gorexPaneGlyph).TextColor(col)
		}
	})
	return b
}

// copyAction is a Copy icon button that turns into a green check for a second
// after being clicked, giving in-place confirmation right under the pointer.
func (s *Shell) copyAction(c *ui.Context, key, tip string) bool {
	done := s.iconDone.key == key && time.Now().Before(s.iconDone.until)
	if !iconActionFace(c, iconCopy, tip, iconActionStyle{done: done}).Clicked() {
		return false
	}
	s.iconDone = iconDoneState{key: key, until: time.Now().Add(iconDoneFor)}
	time.AfterFunc(iconDoneFor+50*time.Millisecond, func() {
		if s.win != nil {
			s.win.Update(func() {})
		}
	})
	return true
}

// iconCountPrimary is an accent icon+count button (e.g. Push N commits) that
// swaps its glyph for a spinner while busy.
func iconCountPrimary(c *ui.Context, svg *ui.SVG, count int, tip string, busy bool) ui.Element {
	t := c.Theme()
	b := ui.Row(c).Height(Controls().CompactHeight).Padding(0, Spacing().M).Gap(Spacing().XS).AlignItems(ui.Center).Justify(ui.Center).
		Radius(Radius().Control).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip).Focusable().KeepFocus()
	tipped(c, b, tip)
	b.Background(t.Accent)
	pressed, hover, rad := t.AccentPressed, t.AccentHover, Radius().Control
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if !b.Valid() {
			return
		}
		switch {
		case b.Pressed():
			p.Fill(r, pressed, rad)
		case b.Hovered():
			p.Fill(r, hover, rad)
		}
	})
	b.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	pressFeedback(b)
	ink := ui.RGBA(255, 255, 255, 1)
	b.Children(func() {
		if busy {
			ui.Spinner(c).Size(gorexPaneGlyph-2, gorexPaneGlyph-2)
		} else {
			ui.Icon(c, svg).Size(gorexPaneGlyph, gorexPaneGlyph).TextColor(ink)
		}
		if count > 0 {
			ui.Text(c, itoa(count)).FontSize(Typography().Micro).FontWeight(WeightSemibold).TextColor(ink)
		}
	})
	return b.Disabled(busy)
}
