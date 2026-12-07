package nativeui

import "github.com/egoist/mygo/ui"

// commitSplitHeight is the composer's Commit button (the design's
// `.group.primary.block`, 32 high).
const commitSplitHeight float32 = 32

// primarySplitButton is the full-width accent button with its options segment:
// icon and label on the left (they act), a chevron on the right (it opens a
// menu), one hairline between. It returns the two segments so the caller reads
// the click and hangs the menu; disabled it keeps the accent, faded.
func primarySplitButton(c *ui.Context, key, label string, icon *ui.SVG, more, moreLabel string, disabled bool) (act, menu ui.Element) {
	r := designRoles(c.Theme().Dark)
	fade := float32(1)
	if disabled {
		fade = 0.45
	}
	row := ui.Row(c.Key(key)).FillWidth().Height(commitSplitHeight).Shrink(0).Radius(Radius().Control).Clip().Opacity(fade)
	row.Children(func() {
		segment := func(k string, el ui.Element) ui.Element {
			bg := r.Accent
			switch {
			case disabled:
			case el.Pressed():
				bg = r.AccentPressed
			case el.Hovered():
				bg = r.AccentHover
			}
			return el.Background(bg).Disabled(disabled).KeepFocus()
		}
		act = segment("act", ui.ButtonBase(c.Key(key+"-act")).Grow(1).MinWidth(0).Height(commitSplitHeight).Center().Gap(8).Label(label))
		act.Children(func() {
			ui.Icon(c, icon).Size(16, 16).TextColor(r.OnAccent).PassThrough()
			ui.Text(c, label).FontWeight(WeightSemibold).TextColor(r.OnAccent).SingleLine().Ellipsis("…").PassThrough()
		})
		ui.Box(c).Width(1).FillHeight().Background(r.OnAccent.Alpha(0.28)).Shrink(0)
		menu = segment("more", ui.ButtonBase(c.Key(key+"-more")).Width(30).Height(commitSplitHeight).Shrink(0).Center().Label(moreLabel))
		menu.Children(func() {
			ui.Icon(c, iconChevronDown).Size(14, 14).TextColor(r.OnAccent).PassThrough()
		})
	})
	return act, menu
}
