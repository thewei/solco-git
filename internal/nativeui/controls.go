package nativeui

import "github.com/egoist/mygo/ui"

// regularButton is the outline button of the regular tier.
func regularButton(c *ui.Context, label string) ui.Element {
	return pressFeedback(ui.Button(c, label))
}

// regularPrimaryButton is regularButton's accent-filled form. MyGo gives a
// primary no border, which makes it two points shorter than the button beside
// it; nova's carries one, transparent, and so does this.
func regularPrimaryButton(c *ui.Context, label string) ui.Element {
	return pressFeedback(ui.PrimaryButton(c, label).Border(1, ui.Transparent))
}

// textField is the single-line text input.
func textField(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value)
}

// textArea is the multi-line text input.
func textArea(c *ui.Context, value *string) ui.Element {
	return ui.TextArea(c, value)
}

// searchField is the field for searching and filtering: a magnifier, the text
// and a clear button around a text input.
func searchField(c *ui.Context, query *string) ui.Element {
	return ui.SearchField(c, query)
}

// selectField is the drop-down choosing one of options.
func selectField(c *ui.Context, selected *string, options []string) ui.Element {
	return ui.Select(c, selected, options)
}

// segmentedControl is the switch between a few views, labels only; icons and
// counts take segmentedTrack/segmentFace around ui.SegmentedBase directly.
// Both wear ui.Segmented's own look, which TestSegmentedControlMatchesTheOfficialFace
// pins pixel for pixel. A segment is named by its text, as ui.Segmented's are,
// so it takes no label of its own.
func segmentedControl(c *ui.Context, selected *int, labels ...string) ui.Element {
	tabs := ui.SegmentedBase(c, selected, len(labels))
	segmentedTrack(c, tabs, "")
	tabs.Track.Children(func() {
		for i, label := range labels {
			segmentFace(c, tabs, i, i == *selected, "").Children(func() {
				ui.Text(c, label).SingleLine()
			})
		}
	})
	return tabs.Track
}

// switchOffMix is how far the off track moves from the theme's border toward
// its text: MyGo's own 0.15 leaves a pale grey pill under a white knob, which
// light paper cannot tell from the page (2026-12-09, user report). The mix is
// pinned by TestSwitchTrackKeepsItsContrast in both themes.
func switchOffMix(dark bool) float32 {
	if dark {
		return 0.32
	}
	return 0.5
}

// switchTrack is the track's color at pos (0 off, 1 on): the off tone above,
// sliding to the accent as the knob travels.
func switchTrack(t *ui.Theme, pos float32) ui.Color {
	off := t.Border.Mix(t.Text, switchOffMix(t.Dark))
	if pos <= 0 {
		return off
	}
	return off.Mix(t.Accent, pos)
}

// switchControl is the on/off switch: ui.SwitchBase (focus, keyboard and the
// switch role stay the framework's) in ui.Switch's size and motion, with a
// track dark enough to read on light paper. The knob is white in both themes.
func switchControl(c *ui.Context, on *bool) ui.Element {
	t := c.Theme()
	target := float32(0)
	if *on {
		target = 1
	}
	sw := ui.SwitchBase(c, on).Size(t.Space(9), t.Space(5)).Radius(t.Space(2.5))
	pos := sw.Animate("knob", target, motionColor)
	sw.Background(switchTrack(t, pos))
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		in := t.Space(0.5)
		d := r.H - 2*in
		knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
		p.Shadow(knob, d/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25))
		p.Fill(knob, ui.RGB(255, 255, 255), d/2)
	})
	return sw
}
