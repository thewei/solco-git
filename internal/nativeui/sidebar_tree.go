package nativeui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// One grid for every sidebar hierarchy. A row reads
//
//	[pad][indent × level][chevron slot][gap][glyph][gap][title]
//
// Leaves keep the chevron slot blank, so siblings share one title column; a
// section header uses the same slot + gap before its title, so a first-level
// glyph sits exactly under the section's title and a first-level folder
// chevron under the section chevron. The guide of each ancestor runs through
// the middle of that ancestor's chevron slot.
const (
	// sidebarGutter is the left/right inset shared by the header, switch,
	// filter and tree of the Git and Files sidebars, so their edges line up.
	sidebarGutter float32 = 8

	treeRowPad   float32 = 6
	treeChevronW float32 = 12
	treeGlyphGap float32 = 4
	treeGlyphW   float32 = 16
	treeTitleGap float32 = 5

	// A Repository row's meta columns (components.go): the branch, then the
	// pane tally, in fixed-width boxes so rows line up.
	treeBranchColW float32 = 72
	treeCountColW  float32 = 16
	// treeCountSlotW is a section header's right-hand slot: the count pill at
	// rest, the hover action under the pointer.
	treeCountSlotW float32 = 30
	treeMetaGap    float32 = 4

	// treeRowRadius is the corner of every selectable sidebar row: tree rows,
	// Changes rows and the commit list.
	treeRowRadius float32 = 4
)

func treeChevronX(level int) float32 { return treeRowPad + float32(level)*TreeIndentWidth }

// treeGlyphX is the left edge of a row's glyph at level. At level 0 it is
// also where a section title starts.
func treeGlyphX(level int) float32 { return treeChevronX(level) + treeChevronW + treeGlyphGap }

// treeGuideX is where the guide of ancestor level k runs.
func treeGuideX(k int) float32 { return treeChevronX(k) + treeChevronW/2 }

// treeRowHeight is the one density token behind the Git and Files trees:
// compact 24 / default 28 / comfortable 32 DIP — two tighter than the
// Repository rows, whose marks carry a state dot.
func (s *Shell) treeRowHeight() float32 { return s.sidebarRowHeight() - 2 }

// treeGuides paints the vertical guide of every ancestor level behind a row.
// Rows stack without gaps, so the lines read as one continuous rule.
func treeGuides(row ui.Element, level int, color ui.Color) {
	treeGuidesHover(row, level, color, ui.Transparent, 0)
}

// treeGuidesHover paints the hover wash (when hoverFill is non-transparent and
// the pointer is over row) and ancestor tree guides in a single paint callback,
// avoiding build-time row.Hovered() window rebuilds.
func treeGuidesHover(row ui.Element, level int, lineColor, hoverFill ui.Color, radius float32) {
	if level <= 0 && hoverFill == ui.Transparent {
		return
	}
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if hoverFill != ui.Transparent && row.Valid() && row.Hovered() {
			p.Fill(r, hoverFill, radius)
		}
		for k := 0; k < level; k++ {
			x := r.X + treeGuideX(k)
			p.Line(x, r.Y, x, r.Y+r.H, 1, lineColor)
		}
	})
}

// treeChevron fills the fixed chevron slot: a disclosure chevron for folders
// and sections, blank for leaves.
func treeChevron(c *ui.Context, folder, expanded bool, color ui.Color) {
	slot := ui.Box(c).Size(treeChevronW, treeChevronW).Center().Shrink(0).PassThrough()
	if !folder {
		return
	}
	slot.Children(func() {
		ic := ui.Icon(c, iconChevronDown).FontSize(10).TextColor(color)
		target := float32(0)
		if !expanded {
			target = -90
		}
		ic.Rotate(ic.Animate("rot", target, motionRow))
	})
}

// sidebarTreeSpec describes one row of a sidebar hierarchy.
type sidebarTreeSpec struct {
	Key      string
	Title    string
	Marks    [][2]int // where the search matched in Title (byte ranges), drawn as the one search highlight
	Label    string   // accessibility label; the title when empty
	Tooltip  string
	Level    int
	Folder   bool
	Expanded bool
	Glyph    *ui.SVG
	// Current marks the checked-out branch or the open file: bright title and
	// the neutral selection face (SidebarSelect).
	Current bool
	// Selected is the row's selection face — the one every navigation list
	// wears (SidebarSelect); on a Deliberate row it is the stronger one.
	Selected bool
	// Located marks a row the tree points at without having opened it (⌘↵ in
	// quick open): the stronger face, so it reads apart from the open file's
	// softer one. The open file keeps its own face when it is the located one.
	Located bool
	// Flashing is a located row's first moment: the find colour, as a located
	// commit wears it, before it settles into the Located face.
	Flashing bool
	// Action is the row's one hover icon at the trailing edge; its slot is
	// reserved while set, so the title never moves under the pointer.
	Action *treeRowAction
	// ActionSticky keeps the Action visible without the pointer: a state the
	// row must show on its own (a ref hidden from the graph).
	ActionSticky bool
	// Dim mutes the title (symlinks).
	Dim bool
	// Trailing draws content at the row's right edge.
	Trailing func()
	// TrailingOnDemand draws Trailing only while the row is hovered or
	// selected, so the title keeps the whole width the rest of the time.
	TrailingOnDemand bool
	// Motion lets rows grow in and fade out as a folder opens and closes
	// (Files tree); rows that appear with their whole parent never animate.
	Motion bool
	// Menu is the row's context menu.
	Menu func(*ui.Menu)
	// Nav is the list's keyboard model; nil leaves the row to the mouse.
	Nav *listNav
	// Deliberate makes a leaf row two-step: a click only selects it (OnSelect;
	// Selected wears the face, current branch included) and the row's click
	// comes back true for a double click or Enter alone — for rows whose
	// action must not fire by accident (switching a branch). Folders keep
	// folding on one click.
	Deliberate bool
	OnSelect   func()
}

// treeRowRingInset puts a row's keyboard focus ring inside its edge: the
// sidebar's scroll clips whatever goes past it, and the selection wash a
// focused row also wears is the same grey as a selected one, so the ring is
// what says where the keyboard is (2026-11-16 decision).
const treeRowRingInset float32 = -2

// sidebarTreeRow draws one row of the grid and returns it with whether it was
// clicked. clicked also reports the keyboard's activation (o, l and h on a
// row whose fold state asks for it), so a tree answers the mouse and the keys
// in one place; Enter and Space already are clicks. Git references, Files and
// Hosts share it, so alignment, density, tints and guides cannot drift apart.
// The row holding the keyboard focus — the list's cursor — wears the
// selection face once the keyboard has used it.
func (s *Shell) sidebarTreeRow(c *ui.Context, spec sidebarTreeSpec) (ui.Element, bool) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	label := spec.Label
	if label == "" {
		label = spec.Title
	}
	row := tipped(c, ui.ButtonBase(c.Key(spec.Key)).FillWidth().MinWidth(0).Height(s.treeRowHeight()).
		Padding(0, treeRowPad).Radius(treeRowRadius).FocusRing(true).FocusRingOffset(treeRowRingInset).AlignItems(ui.Center).
		Label(label), spec.Tooltip)
	glyph := t.TextMuted
	switch {
	case spec.Deliberate && spec.Selected:
		// The row a click only selected wears the stronger face, so it reads
		// apart from the current row's softer one when both are on screen.
		row.Background(tokens.SidebarSelectStrong)
		if spec.Current {
			row.TextColor(t.Text)
			glyph = t.Text
		}
	case spec.Flashing:
		row.Background(gdPaletteFor(t).match).TextColor(t.Text)
		glyph = t.Text
	case spec.Located && !spec.Current:
		row.Background(tokens.SidebarSelectStrong)
	case spec.Current:
		// The checked-out branch / open file: full-brightness title and glyph
		// on the neutral selection face — a check mark alone was too faint to
		// find in a long list.
		row.TextColor(t.Text).Background(tokens.SidebarSelect)
		glyph = t.Text
	case spec.Selected, spec.Nav.showsCursor(row):
		row.Background(tokens.SidebarSelect)
	default:
		treeGuidesHover(row, spec.Level, tokens.TreeLine, t.SurfaceHover, treeRowRadius)
		goto guidesDone
	}
	treeGuides(row, spec.Level, tokens.TreeLine)
guidesDone:
	if spec.Motion {
		row.Transition(treeRowMotion)
	} else {
		row.Transition(rowFade)
	}
	if spec.Menu != nil {
		row.ContextMenu(spec.Menu)
	}
	activated := spec.Nav.row(c, row, navRow{
		Key: spec.Key, Level: spec.Level, Folder: spec.Folder, Expanded: spec.Expanded,
		Pick: spec.Current || spec.Selected,
	})
	row.Children(func() {
		if spec.Level > 0 {
			ui.Box(c).Width(float32(spec.Level) * TreeIndentWidth).Shrink(0).PassThrough()
		}
		treeChevron(c, spec.Folder, spec.Expanded, t.TextMuted)
		ui.Box(c).Width(treeGlyphGap).Shrink(0).PassThrough()
		ui.Icon(c, spec.Glyph).FontSize(treeGlyphW).TextColor(glyph).Shrink(0)
		ui.Box(c).Width(treeTitleGap).Shrink(0).PassThrough()
		title := highlightedText(c, spec.Title, spec.Marks).FontSize(Typography().Body).Grow(1).MinWidth(0)
		if spec.Current {
			title.FontWeight(WeightSemibold)
		}
		if spec.Dim && !spec.Current {
			title.TextColor(t.TextMuted)
		}
		if spec.Trailing != nil && (!spec.TrailingOnDemand || row.Hovered() || spec.Selected) {
			spec.Trailing()
		}
		if spec.Action != nil {
			ui.Box(c).Size(gorexRowBtn+2, gorexRowBtn).Shrink(0).Center().Children(func() {
				if !row.Hovered() && !spec.ActionSticky {
					return
				}
				action := gorexIconButton(c, gorexColorsOf(t.Dark), spec.Action.Glyph, spec.Action.Label, spec.Action.tooltip(), false, gorexRowBtn, gorexRowGlyph)
				if action.Clicked() {
					spec.Action.Run()
				}
			})
		}
	})
	clicked := activated || row.Clicked()
	if spec.Deliberate && !spec.Folder {
		clicked = row.DoubleClicked() || (row.Focused() && row.Shortcut(0, ui.KeyEnter))
		if row.Clicked() && !clicked && spec.OnSelect != nil {
			spec.OnSelect()
		}
	}
	return row, clicked
}

// sidebarSectionSpec describes one collapsible group header of a sidebar
// hierarchy: the Git references' Branches/Tags/… and the Hosts' groups.
type sidebarSectionSpec struct {
	Key    string
	Title  string
	Count  int
	Closed bool
	// Glyph is the group's icon, the one its rows wear, drawn where a row's
	// glyph is so the title lines up with the rows' titles; nil for none.
	Glyph *ui.SVG
	// Tooltip is the full text of a clipped title (a file group's path).
	Tooltip string
	// Action is the header's one hover icon (a "+"); it takes the count's
	// slot at the right edge while the pointer is on the header. The same
	// action belongs in Menu.
	Action *treeRowAction
	// Menu is the header's context menu.
	Menu func(*ui.Menu)
	// Trailing draws content at the header's right edge, after the count, in
	// place of the hover Action's slot: the Changes panes' visible Stage and
	// Unstage (sectionTextAction).
	Trailing func()
	// Nav is the list's keyboard model; nil leaves the header to the mouse.
	Nav *listNav
	// Caption draws the header as the design's .sec-h: 26 high, the title in
	// small faint capitals, the count plain at the right edge (a zero is not drawn).
	// The reference groups use it; the Changes groups keep their own head.
	Caption bool
}

// sidebarSectionHeader draws one group header: chevron, semibold title and
// the count. It returns the row with whether it was clicked (mouse or
// keyboard) — the fold state and the rows beneath stay the caller's.
func (s *Shell) sidebarSectionHeader(c *ui.Context, spec sidebarSectionSpec) (ui.Element, bool) {
	t := c.Theme()
	ui.Box(c).Height(4).Shrink(0)
	headH := s.treeRowHeight()
	if spec.Caption {
		headH = secHeadHeight
	}
	row := tipped(c, ui.ButtonBase(c.Key(spec.Key)).FillWidth().Height(headH).
		Padding(0, treeRowPad).Radius(treeRowRadius).FocusRing(true).FocusRingOffset(treeRowRingInset).AlignItems(ui.Center).
		Label(Tf(c, "Toggle {0}", spec.Title)), spec.Tooltip)
	if spec.Nav.showsCursor(row) {
		row.Background(designTokens(t.Dark).SidebarSelect)
	} else {
		paintHoverFill(row, t.SurfaceHover, treeRowRadius)
	}
	row.Transition(rowFade)
	if spec.Menu != nil {
		row.ContextMenu(spec.Menu)
	}
	activated := spec.Nav.row(c, row, navRow{Key: spec.Key, Section: true, Folder: true, Expanded: !spec.Closed})
	row.Children(func() {
		treeChevron(c, true, !spec.Closed, t.TextMuted)
		ui.Box(c).Width(treeGlyphGap).Shrink(0).PassThrough()
		if spec.Glyph != nil {
			ui.Icon(c, spec.Glyph).FontSize(treeGlyphW).TextColor(t.TextMuted).Shrink(0)
			ui.Box(c).Width(treeTitleGap).Shrink(0).PassThrough()
		}
		if spec.Caption {
			ui.Text(c, strings.ToUpper(spec.Title)).FontSize(Typography().Micro).FontWeight(WeightSemibold).LetterSpacing(0.44).
				TextColor(gorexColorsOf(t.Dark).textFaint).Grow(1).MinWidth(0).SingleLine()
		} else {
			ui.Text(c, spec.Title).FontSize(Typography().Body).FontWeight(WeightSemibold).Grow(1).MinWidth(0).SingleLine()
		}
		// A non-zero count is a small pill so the header reads as the level
		// above its rows; a zero is not drawn (2026-11-14 UX pass).
		count := func() {
			if spec.Caption && spec.Count > 0 { // a zero stays unsaid (zero_stats_test)
				ui.Text(c, itoa(spec.Count)).FontSize(Typography().Micro).FontWeight(WeightSemibold).
					TextColor(gorexColorsOf(t.Dark).textFaint).SingleLine()
				return
			}
			if spec.Count == 0 {
				return // a zero says nothing: the header is the whole message
			}
			neutralCountBadge(c, itoa(spec.Count))
		}
		if spec.Trailing != nil {
			count()
			spec.Trailing()
			return
		}
		// The count ends at the row's right edge — where a row's check mark and
		// size end — and gives way to the hover action in the same slot.
		ui.Row(c).Size(treeCountSlotW, gorexRowBtn).Shrink(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			switch {
			case spec.Action == nil:
				count()
			case spec.Action.Menu != nil:
				// A menu action is one small menu button in the slot: the
				// count when the row rests, the glyph under the pointer. It
				// is keyed and built every frame, so the item chosen from
				// its popup always delivers — a hover-conditional menu's
				// element would be gone by the frame after the choice and
				// the choice would be dropped (probed 2026-11-02).
				slot := ui.ButtonBase(c.Key(spec.Key+":action")).Size(treeCountSlotW, gorexRowBtn).
					Radius(treeRowRadius).Center().FocusRing(false).Label(spec.Action.Label)
				slot.Menu(spec.Action.Menu)
				if slot.Hovered() {
					slot.Background(t.SurfaceHover)
				}
				slot.Children(func() {
					if !row.Hovered() {
						// Right-aligned like the plain headers' count: the slot
						// itself centres, which parked this count mid-slot.
						ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Children(count)
						return
					}
					ui.Icon(c, spec.Action.Glyph).FontSize(gorexRowGlyph).TextColor(t.TextMuted)
				})
			case !row.Hovered():
				count()
			default:
				add := gorexIconButton(c, gorexColorsOf(t.Dark), spec.Action.Glyph, spec.Action.Label, spec.Action.tooltip(), false, gorexRowBtn, gorexRowGlyph)
				if add.Clicked() {
					spec.Action.Run()
				}
			}
		})
	})
	return row, activated || row.Clicked()
}

// paneAction is the group head's Stage all / Unstage all (the design's
// `.group-h .btn`): outlined, or quiet for the ghost one. A Trailing of
// sidebarSectionSpec; the click is the caller's.
func paneAction(c *ui.Context, label, tooltip string, ghost bool) ui.Element {
	t := c.Theme()
	b := tipped(c, ui.ButtonBase(c.Key("pane-action:"+label)).Height(gorexPaneBtn).Padding(0, 10).Radius(Radius().Control).
		AlignItems(ui.Center).FocusRing(false).Label(label), tooltip).TextColor(t.Text)
	if ghost {
		b.TextColor(t.TextMuted)
	} else {
		b.Border(1, t.Border)
	}
	if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.Transition(rowFade)
	b.Children(func() {
		ui.Text(c, label).FontSize(Typography().BodySmall).FontWeight(WeightMedium).PassThrough()
	})
	return b
}

// sectionTextAction is a header's visible text action at the row-button tier:
// muted, the text color under the pointer. It is a Trailing of
// sidebarSectionSpec; the click is the caller's.
func sectionTextAction(c *ui.Context, label, tooltip string) ui.Element {
	t := c.Theme()
	b := tipped(c, ui.ButtonBase(c).Height(gorexRowBtn).Padding(0, 7).Radius(treeRowRadius).
		AlignItems(ui.Center).FocusRing(false).Label(label), tooltip).TextColor(t.TextMuted)
	if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Text)
	}
	b.Transition(rowFade)
	b.Children(func() {
		ui.Text(c, label).FontSize(Typography().Micro).FontWeight(WeightSemibold).PassThrough()
	})
	return b
}
