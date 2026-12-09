package nativeui

import (
	"github.com/egoist/mygo/ui"
)

// Readable column widths. A page's content never stretches past its cap: a
// wide window grows equal margins on both sides instead of long lines or a
// one-sided gap. The caps live here, once.
const (
	// formColumnWidth bounds Settings pages, inspectors and the commit form.
	formColumnWidth = settingsContentMaxWidth
	// listColumnWidth bounds list pages (Sessions): rows need more room than
	// a form to carry their metrics column.
	listColumnWidth float32 = 1040
)

// contentColumn lays body out in a column at most maxWidth wide, centered in
// whatever width the page has. A narrower page simply fills it.
func contentColumn(c *ui.Context, maxWidth float32, body func()) {
	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(maxWidth).Children(body)
	})
}

// segmentedTrack dresses the track of a ui.SegmentedBase in ui.Segmented's own
// look — surface fill, 1px outline, concentric radii, segments stretched to
// the track's height — and segmentFace one of its segments: the chosen one a
// chip raised from the track (the page color on the light theme's white track,
// the pressed surface on the dark one — what ui.Segmented itself paints), the
// hovered one a wash. A segmented control whose segments are icons or counts
// (ui.Segmented takes labels only) is built from these two, so every segmented
// control in the app shares one face and one height; segmentedControl is the
// labels-only one.
func segmentedTrack(c *ui.Context, tabs ui.SegmentedParts, label string) {
	t := c.Theme()
	tabs.Track.Label(label).AlignItems(ui.Stretch).Shrink(0).Padding(t.Space(0.5)).Gap(t.Space(0.5)).
		Radius(t.Radius).Background(segmentTrackFill(t)).Border(1, t.Border)
}

// segmentTrackFill is the groove the chosen chip is raised from. On the dark
// theme it is the surface; on the light one a white track under a page-colored
// chip was two near-identical whites (2026-12-09, user report: the chosen tab
// "is too close to the others"), so the groove is a step grayer and the chip
// white.
func segmentTrackFill(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface
	}
	return ui.Hex("#e9e9ed")
}

// segmentChip is the chosen segment's face over segmentTrackFill: white with a
// soft shadow on light paper, the pressed surface on dark.
func segmentChip(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.SurfacePressed
	}
	return t.Surface
}

func segmentFace(c *ui.Context, tabs ui.SegmentedParts, i int, chosen bool, label string) ui.Element {
	return segmentFacePadded(c, tabs, i, chosen, label, c.Theme().Space(3))
}

// segmentFacePadded is segmentFace with the segment's horizontal padding named,
// for a switch whose segments carry a count beside the label and need the
// narrower end of the same face.
func segmentFacePadded(c *ui.Context, tabs ui.SegmentedParts, i int, chosen bool, label string, padX float32) ui.Element {
	return segmentFaceBox(c, tabs, i, chosen, label, c.Theme().Space(1), padX)
}

// segmentFaceIcon is the face of an icon-only segment: the same chip, a step
// shorter, so a pair of icons beside a card header does not crowd the card
// (the Split | Unified switch above the diff, 2026-12-09 user report).
func segmentFaceIcon(c *ui.Context, tabs ui.SegmentedParts, i int, chosen bool, label string) ui.Element {
	t := c.Theme()
	return segmentFaceBox(c, tabs, i, chosen, label, t.Space(0.5), t.Space(3))
}

// segmentFaceBox is the one face; the named variants above only choose its
// padding.
func segmentFaceBox(c *ui.Context, tabs ui.SegmentedParts, i int, chosen bool, label string, padY, padX float32) ui.Element {
	t := c.Theme()
	seg := tabs.Segment(i).Padding(padY, padX).Gap(Spacing().S).
		Radius(t.Radius - t.Space(0.5)).AlignItems(ui.Center).Label(label)
	switch {
	case chosen:
		seg.Background(segmentChip(t)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, segmentChipShadow(t)))
	case seg.Hovered():
		seg.Background(segmentHoverFill(t))
	}
	return seg
}

// segmentChipShadow is the chip's lift: stronger on light paper, where the
// chip's edge is all that sets it apart.
func segmentChipShadow(t *ui.Theme) float32 {
	if t.Dark {
		return 0.12
	}
	return 0.22
}

// segmentHoverFill is the wash under the pointer on an unchosen segment: a
// translucent ink, so it reads on the groove in both themes.
func segmentHoverFill(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.SurfaceHover
	}
	return ui.RGBA(0, 0, 0, 0.06)
}

// The sidebar has no fill of its own — the window's vibrancy shows through it —
// so what sits on it cannot wear segmentedTrack's opaque face: a white box in
// the light window and a dark slab in the dark one (2026-11-08, user report: the
// view tabs "do not blend into the translucent sidebar"). Controls there take
// the sidebar's own washes instead — SidebarSelect for the chosen segment, as a
// selected row reads, SidebarHover under the pointer — and the muted tone made
// for text on material. materialFace is the one place those are chosen; the
// two-way switches add a hairline track, the view tabs none.
//
//	materialSegmentedTrack + materialSegmentFacePadded: a labeled switch
//	materialNavTrack + materialNavRow: the view rows (frame.go)
func materialFace(c *ui.Context, seg ui.Element, chosen bool) ui.Color {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	ink := sidebarMuted(t)
	switch {
	case seg.Pressed():
		seg.Background(tokens.SidebarSelectStrong)
		ink = t.Text
	case chosen:
		seg.Background(tokens.SidebarSelect)
		ink = t.Text
	case seg.Hovered():
		seg.Background(tokens.SidebarHover)
		ink = t.Text
	}
	seg.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	return ink
}

// materialSegmentedTrack is segmentedTrack for a switch on the sidebar: no fill,
// the line made for material as its outline.
func materialSegmentedTrack(c *ui.Context, tabs ui.SegmentedParts, label string) {
	t := c.Theme()
	tabs.Track.Label(label).AlignItems(ui.Stretch).Shrink(0).Padding(t.Space(0.5)).Gap(t.Space(0.5)).
		Radius(t.Radius).Border(1, designTokens(t.Dark).BorderSubtle)
}

// materialSegmentFacePadded is segmentFacePadded for a switch on the sidebar;
// it returns the segment and the ink for its content.
func materialSegmentFacePadded(c *ui.Context, tabs ui.SegmentedParts, i int, chosen bool, label string, padX float32) (ui.Element, ui.Color) {
	t := c.Theme()
	seg := tabs.Segment(i).Padding(t.Space(1), padX).Gap(Spacing().S).
		Radius(t.Radius - t.Space(0.5)).AlignItems(ui.Center).Label(label)
	ink := materialFace(c, seg, chosen)
	if chosen && !t.Dark && !seg.Pressed() {
		// On the light sidebar the chosen segment's 6% wash is the hover
		// wash's twin (5%); the strong wash (11%) is still a wash — not paper,
		// the sidebar has none — and reads as chosen.
		seg.Background(designTokens(false).SidebarSelectStrong)
	}
	return seg, ink
}

// materialNavGroup is a column of materialNavRows: a radio group on the
// material with nothing of its own — the chosen row carries the wash.
func materialNavGroup(c *ui.Context, label string, rows func()) ui.Element {
	return ui.RadioGroup(c, rows).Label(label).Gap(Spacing().XXS).AlignItems(ui.Stretch).Shrink(0)
}

// materialNavRow is one row of a materialNavGroup choosing i into *selected: as
// tall and as cornered as the sidebar's tree rows, glyph and name from the left
// edge; it returns the row and the ink for its content. The caller fills it.
func materialNavRow(c *ui.Context, selected *int, i int, label string, height float32) (ui.Element, ui.Color) {
	row := ui.RadioBase(c, selected, i).Height(height).Padding(0, 8).Gap(Spacing().S).
		Radius(treeRowRadius).AlignItems(ui.Center).Label(label)
	return row, materialFace(c, row, *selected == i)
}

// settingsRow is one line of a settingsGroup: an optional lead (an icon or
// brand mark), the label with an optional quiet note, then the trailing
// control. An attached row continues the row above it, with no divider.
type settingsRow struct {
	lead        func()
	label, note string
	control     func()
	attached    bool
}

// row builds a settingsRow.
func row(label, note string, control func()) settingsRow {
	return settingsRow{label: label, note: note, control: control}
}

// captionedField puts a visible caption above a dialog's input and, when
// given, a muted hint under it. A placeholder vanishes the moment the user
// types, so it cannot be the only thing that says what a field is for.
func captionedField(c *ui.Context, caption, hint string, field func()) {
	ui.Column(c).Gap(Spacing().XS).Children(func() {
		ui.Text(c, caption).FontSize(Typography().BodySmall).FontWeight(WeightMedium)
		field()
		if hint != "" {
			ui.Text(c, hint).FontSize(Typography().Caption).TextColor(c.Theme().TextMuted)
		}
	})
}

// quietNote is a list's "nothing here" line and busyNote its "still reading"
// line: one size, one colour and one inset for every Git list and dialog, so
// an empty or loading state reads the same wherever it appears.
func quietNote(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(Typography().Body).TextColor(c.Theme().TextMuted).Padding(12)
}

func busyNote(c *ui.Context, text string) {
	ui.Row(c).Gap(8).Padding(12).AlignItems(ui.Center).Children(func() {
		ui.Spinner(c).Size(14, 14)
		ui.Text(c, text).FontSize(Typography().Body).TextColor(c.Theme().TextMuted)
	})
}

// compactButton is the secondary action of dense surfaces — Git toolbars,
// list rows, popover menus: a regular Button at the footnote size. Surfaces
// never restate that size on a Button; the dense tier changes here, once.
func compactButton(c *ui.Context, label string) ui.Element {
	return regularButton(c, label).FontSize(Typography().Micro).Height(Controls().CompactHeight)
}

// compactPrimaryButton is compactButton's accent-filled form.
func compactPrimaryButton(c *ui.Context, label string) ui.Element {
	return regularPrimaryButton(c, label).FontSize(Typography().Micro).Height(Controls().CompactHeight)
}

// emptyState is the shared nothing-here state. An action, when given, is the
// way out (a button under the text).
func emptyState(c *ui.Context, title, detail string, action ...func()) {
	t := c.Theme()
	typ := Typography()
	sp := Spacing()
	// The side inset keeps a wrapping detail off the edges of a narrow column
	// (the right panel's card); a wide center never notices it.
	ui.Column(c).Grow(1).Center().Gap(sp.XS).Padding(0, sp.L).Children(func() {
		ui.Text(c, title).FontWeight(WeightSemibold)
		if detail != "" {
			ui.Text(c, detail).FontSize(typ.BodySmall).TextColor(t.TextMuted)
		}
		for _, build := range action {
			ui.Box(c).Height(sp.XS).Shrink(0).PassThrough() // the button sits a step apart from the text
			build()
		}
	})
}

// repositoryEmptyBanner is a compact, top-aligned empty state for the
// Terminal-adjacent Chat/Diff surfaces. It uses the same layout and tokens
// everywhere, instead of a centered modal-like card in the main canvas.
func repositoryEmptyBanner(c *ui.Context, glyph *ui.SVG, title, detail string, actions func()) {
	const emptyBannerMessageBasis float32 = 200 // the least width the message keeps before the actions wrap below it
	t := c.Theme()
	tokens := designTokens(t.Dark)
	sp := Spacing()
	ui.Column(c).Grow(1).MinWidth(0).Padding(sp.XL).Children(func() {
		// Wrap + Basis: Grow alone starts the message from no width, so the
		// row never wrapped and a narrow column squeezed it into single
		// letters beside the actions. With a basis the actions drop below it.
		ui.Row(c).FillWidth().Gap(sp.L).Padding(sp.L).Wrap().
			BorderWidth(0, 0, 1, 0).BorderColor(tokens.BorderSubtle).
			AlignItems(ui.Center).Children(func() {
			ui.Icon(c, glyph).Size(18, 18).TextColor(t.TextMuted).Shrink(0)
			ui.Column(c).Grow(1).Basis(emptyBannerMessageBasis).MinWidth(0).Gap(sp.XS).Children(func() {
				ui.Text(c, title).FontSize(Typography().Section).FontWeight(WeightSemibold)
				if detail != "" {
					ui.Text(c, detail).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
				}
			})
			if actions != nil {
				ui.Row(c).Gap(sp.S).AlignItems(ui.Center).Children(actions)
			}
		})
	})
}

// statusPill is the shared semantic status badge: one vocabulary for Agent
// rows, aggregates, Titlebar Activity and future Chat.
func statusPill(c *ui.Context, text string, tone StatusTone) {
	dark := c.Theme().Dark
	tokens := designTokens(dark)
	typ := Typography()
	sp := Spacing()
	color := tokens.StatusColor(tone, dark)
	ui.Row(c).Gap(sp.XXS).AlignItems(ui.Center).
		Radius(Radius().Row).Padding(sp.XXS, sp.S).
		Background(tokens.StatusBackground(tone, dark)).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(color).Shrink(0)
		ui.Text(c, text).FontSize(typ.Micro).FontWeight(WeightSemibold).TextColor(color)
	})
}

// rowInset is the horizontal padding of a grouped row; dividers start at it.
const rowInset float32 = 14

// groupLabel is the quiet caption above a card: small, muted, medium weight.
func groupLabel(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(Typography().BodySmall).FontWeight(WeightMedium).
		TextColor(c.Theme().TextMuted).Padding(0, 0, 0, Spacing().XS)
}

// secHeadHeight is a small section label's row (the design's .sec-h).
const secHeadHeight float32 = 26

// sectionLabel is groupLabel in the design's 26-point section row.
func sectionLabel(c *ui.Context, label string) {
	ui.Row(c).FillWidth().Height(secHeadHeight).Shrink(0).AlignItems(ui.Center).Children(func() { groupLabel(c, label) })
}

// settingsGroup is the grouped list used by every settings-like surface: a
// quiet label above one rounded panel whose rows are split by inset
// hairlines, as in macOS' own Settings.
func settingsGroup(c *ui.Context, title string, rows ...settingsRow) ui.Element {
	sp := Spacing()
	tokens := designTokens(c.Theme().Dark)
	return ui.Column(c).FillWidth().Gap(sp.S).Children(func() {
		if title != "" {
			groupLabel(c, title)
		}
		ui.Column(c).FillWidth().Radius(cardRadius()).Background(tokens.Panel).
			Border(1, tokens.BorderSubtle).Clip().Children(func() {
			for i, r := range rows {
				if i > 0 && !r.attached {
					ui.Row(c).FillWidth().Height(1).Shrink(0).Children(func() {
						ui.Box(c).Width(rowInset).Shrink(0)
						ui.Box(c).Grow(1).FillHeight().Background(tokens.BorderSubtle)
					})
				}
				formRowLead(c, r.lead, r.label, r.note, r.control)
			}
		})
	})
}

// formRow is one labeled row: the label leads at regular weight, an optional
// note sits under it in muted caption type, and the control trails.
func formRow(c *ui.Context, label, detail string, control func()) {
	formRowLead(c, nil, label, detail, control)
}

// formRowLead is formRow with a leading icon or mark. The row is built
// control-first and laid out in reverse, so the control precedes its label in
// focus and reading order — the order macOS' own switch and field rows use.
func formRowLead(c *ui.Context, lead func(), label, detail string, control func()) {
	t := c.Theme()
	typ := Typography()
	sp := Spacing()
	ui.Row(c).FillWidth().MinHeight(Controls().RowHeight+8).Padding(sp.M, rowInset).Gap(sp.L).AlignItems(ui.Center).Reverse().Children(func() {
		if control != nil {
			control()
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(typ.Body)
			if detail != "" {
				ui.Text(c, detail).FontSize(typ.Caption).TextColor(t.TextMuted)
			}
		})
		if lead != nil {
			lead()
		}
	})
}

// splitAxis is the direction a split handle drags in.
type splitAxis int

const (
	// splitHorizontal is a horizontal line between a region above and one
	// below it; it drags up and down.
	splitHorizontal splitAxis = iota
	// splitVertical is a vertical line between two side-by-side regions; it
	// drags left and right.
	splitVertical
)

// splitHitWidth is a split handle's grab width (the line sits in its middle).
const splitHitWidth float32 = 8

// paintHoverFill paints a hover wash during the paint pass rather than reading
// el.Hovered() while building the view, so moving the pointer across rows or
// buttons never triggers a full window rebuild.
func paintHoverFill(el ui.Element, color ui.Color, radius float32) {
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if el.Valid() && el.Hovered() {
			p.Fill(r, color, radius)
		}
	})
}

// paintRowTint applies the selected background during build and defers the
// hover tint to the paint pass.
func paintRowTint(el ui.Element, tokens DesignTokens, selected bool, radius float32) {
	if selected {
		if tint, ok := rowTint(tokens, true, false); ok {
			el.Background(tint)
		}
		return
	}
	if tint, ok := rowTint(tokens, false, true); ok {
		paintHoverFill(el, tint, radius)
	}
}

// splitHandle is the one seam every resizable region of the app is dragged
// by: a hairline in the middle of an 8-point grab strip, resize cursor, and the
// line darkens to the muted text tone while the pointer is over it or holds it
// (2026-11-14: the five seams had grown three different strips, two line
// colours and no hover, so a user could not tell which edges move). It returns
// the drag deltas of this frame and whether the handle is held; the caller owns
// the size and its limits. A double click asks for the default size (Reset).
func splitHandle(c *ui.Context, tokens DesignTokens, axis splitAxis, label string) splitDrag {
	var strip ui.Element
	if axis == splitHorizontal {
		strip = ui.Row(c).Height(splitHitWidth).FillWidth().Cursor(ui.CursorResizeNS)
	} else {
		strip = ui.Column(c).Width(splitHitWidth).FillHeight().Cursor(ui.CursorResizeEW)
	}
	restLine := tokens.BorderSubtle
	restGrip := designRoles(c.Theme().Dark).LineStrong
	activeColor := c.Theme().TextMuted
	strip.Shrink(0).Label(label).Draw(func(p *ui.Painter, r ui.Rect) {
		line, grip := restLine, restGrip
		if strip.Valid() && (strip.Hovered() || strip.Pressed()) {
			line, grip = activeColor, activeColor
		}
		if axis == splitHorizontal {
			midY := r.Y + r.H/2
			gx := r.X + (r.W-splitGripLength)/2
			if gx > r.X {
				p.Fill(ui.Rect{X: r.X, Y: midY - 0.5, W: gx - r.X, H: 1}, line, 0)
				p.Fill(ui.Rect{X: gx + splitGripLength, Y: midY - 0.5, W: r.X + r.W - (gx + splitGripLength), H: 1}, line, 0)
			}
			p.Fill(ui.Rect{X: gx, Y: midY - splitGripThickness/2, W: splitGripLength, H: splitGripThickness}, grip, splitGripThickness/2)
		} else {
			midX := r.X + r.W/2
			gy := r.Y + (r.H-splitGripLength)/2
			if gy > r.Y {
				p.Fill(ui.Rect{X: midX - 0.5, Y: r.Y, W: 1, H: gy - r.Y}, line, 0)
				p.Fill(ui.Rect{X: midX - 0.5, Y: gy + splitGripLength, W: 1, H: r.Y + r.H - (gy + splitGripLength)}, line, 0)
			}
			p.Fill(ui.Rect{X: midX - splitGripThickness/2, Y: gy, W: splitGripThickness, H: splitGripLength}, grip, splitGripThickness/2)
		}
	})
	dx, dy, held := strip.Dragged()
	return splitDrag{DX: dx, DY: dy, Held: held, Reset: strip.DoubleClicked()}
}

// sheetFooter is the one foot every sheet ends with: quiet caption hints on the
// left (key hints, or a one-line summary of what the action will do), the
// actions on the right. Push, Quick Open and Quick Launch had each built their
// own row with its own padding and gap (2026-12-06 S5). inset is the row's own
// padding: zero inside a dialog that already pads, the list's 10 inside a
// panel.
func sheetFooter(c *ui.Context, inset bool, hints []string, actions func()) {
	t := c.Theme()
	row := ui.Row(c).FillWidth().Gap(Spacing().M).AlignItems(ui.Center)
	if inset {
		// The palettes' footer is one height whether or not a button sits in it,
		// so the panel does not change size from tab to tab.
		row.Padding(4, 10, 0).MinHeight(Controls().CompactHeight + 4)
	}
	row.Children(func() {
		for i, h := range hints {
			text := ui.Text(c, h).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine()
			if i == len(hints)-1 {
				text.MinWidth(0)
			}
		}
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}

// splitGripLength and splitGripThickness size the grip pill on a split handle.
const (
	splitGripLength    float32 = 28
	splitGripThickness float32 = 4
)

// splitDrag is what a split handle reports for one frame.
type splitDrag struct {
	DX, DY float32
	// Held is true while the handle is being dragged.
	Held bool
	// Reset is true on a double click: the region goes back to its default size.
	Reset bool
}

// sectionHeadHeight is the height of a list's head strip (the Changes /
// Commits list head): the design's --h-head. The terminal's tab strip has its
// own pair (termBarHeight 36, termTabHeight 28).
const sectionHeadHeight float32 = 40

// countBadge is the one pill for a number or a short count — a section's item
// count, a branch's ahead / behind, a "+3 more" overflow: 16 points high,
// round, the text in ink over a wash of the same family. Every count wears it
// (2026-11-14 UX pass: three look-alikes had drifted apart in radius, wash and
// weight).
func countBadge(c *ui.Context, text string, ink, wash ui.Color) ui.Element {
	row := ui.Row(c).Height(16).Padding(0, 6).Shrink(0).Center().Radius(Radius().Pill).Background(wash)
	row.Children(func() {
		ui.Text(c, text).FontSize(Typography().BodySmall).FontWeight(WeightMedium).TextColor(ink).SingleLine()
	})
	return row
}

// actionCountBadge is countBadge in the solid accent family: a count that is
// something to do (Pull n, Push n). The chrome's accent is otherwise kept for
// focus, primary buttons and links; this is the one deliberate exception
// (2026-12-07 UI v2, "numbers are either facts or actions").
func actionCountBadge(c *ui.Context, text string) ui.Element {
	r := designRoles(c.Theme().Dark)
	return countBadge(c, text, r.OnAccent, r.Accent)
}

// neutralCountBadge is countBadge in the muted family: the tone of a count that
// carries no judgement (items in a section, hidden rows).
func neutralCountBadge(c *ui.Context, text string) ui.Element {
	t := c.Theme()
	return countBadge(c, text, t.TextMuted.Mix(t.Text, 0.35), t.TextMuted.Alpha(0.16))
}
