package nativeui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// gorexColors is the shared surface palette, in light and dark windows.
type gorexColors struct {
	// cardPaper is the pane card's opaque surface; cardBorder its hairline.
	cardPaper, cardBorder ui.Color
	// cardTranslucent is the pane-card paper when the terminal background
	// itself is transparent (Settings → Terminal): a see-through fill that
	// lets what is behind the window read through the undrawn terminal
	// background.
	cardTranslucent ui.Color

	text, textMuted, textFaint, iconMuted ui.Color
	hover, pressed                        ui.Color

	// tabActive fills a selected icon chip (the surface switch).
	tabActive ui.Color
}

var gorexLightColors = gorexColors{
	cardPaper:       designRoles(false).Surface,
	cardTranslucent: ui.RGBA(255, 255, 255, 0.58),
	cardBorder:      ui.RGBA(0, 0, 0, 0.08),

	text:      ui.Hex("#1d1d1f"),
	textMuted: ui.Hex("#636366"),
	textFaint: ui.Hex("#8e8e93"),
	iconMuted: ui.Hex("#8a8a8f"),
	hover:     ui.RGBA(0, 0, 0, 0.05),
	pressed:   ui.RGBA(0, 0, 0, 0.1),

	// A black wash, not white paper: the light Content is #fcfcfc since the 2026-11-07
	// redesign and a white chip no longer reads on it (toggle_face_test.go).
	tabActive: ui.RGBA(0, 0, 0, 0.08),
}

var gorexDarkColors = gorexColors{
	cardPaper:       designRoles(true).Surface,
	cardTranslucent: ui.RGBA(33, 33, 33, 0.6),
	cardBorder:      ui.RGBA(255, 255, 255, 0.07),

	text:      ui.Hex("#ececee"),
	textMuted: ui.Hex("#8b8c92"),
	textFaint: ui.Hex("#8e8e93"),
	iconMuted: ui.Hex("#8b8c92"),
	hover:     ui.RGBA(255, 255, 255, 0.06),
	pressed:   ui.RGBA(255, 255, 255, 0.11),

	tabActive: ui.RGBA(255, 255, 255, 0.10),
}

// Increase contrast keeps every surface and strengthens what is drawn on it:
// the card's hairline and the secondary text and icon tones.
var (
	gorexLightHighContrast = func() gorexColors {
		k := gorexLightColors
		k.cardBorder = ui.RGBA(0, 0, 0, 0.35)
		k.textMuted, k.textFaint, k.iconMuted = ui.Hex("#3f3f46"), ui.Hex("#52525b"), ui.Hex("#52525b")
		return k
	}()
	gorexDarkHighContrast = func() gorexColors {
		k := gorexDarkColors
		k.cardBorder = ui.RGBA(255, 255, 255, 0.35)
		k.textMuted, k.textFaint, k.iconMuted = ui.Hex("#d4d4d8"), ui.Hex("#b0b0b8"), ui.Hex("#c4c4cc")
		return k
	}()
)

func gorexColorsOf(dark bool) *gorexColors {
	switch {
	case dark && highContrast.Load():
		return &gorexDarkHighContrast
	case dark:
		return &gorexDarkColors
	case highContrast.Load():
		return &gorexLightHighContrast
	}
	return &gorexLightColors
}

// Metrics of the gorex surfaces. gorexGap is the reference code's single
// spacing unit (its `gap`): the gutter between cards AND around them —
// every other spacing here derives from it.
const (
	gorexGap     = 8
	gorexCardR   = 12 // Radius().Card: pane cards and grouped panels share it
	gorexHeaderH = 34
	// Toolbar buttons are gorexIconBtn with a gorexIconGlyph glyph; the
	// denser pane-header and find-bar buttons use the smaller pair, and the
	// actions that appear inside a hovered list or tree row the smallest.
	gorexIconBtn   = 28
	gorexIconGlyph = 16
	gorexPaneBtn   = 24
	gorexPaneGlyph = 14
	gorexRowBtn    = 20
	gorexRowGlyph  = 12
	// Each card frame insets half the gutter, so adjacent cards keep a
	// full gorexGap between them; the canvas padding adds the other half,
	// completing the edge gutter (edges land on exactly gorexGap too).
	gorexFrameInset = gorexGap / 2
	gorexCardsPad   = gorexGap / 2

	// Split-divider drag gestures dispatch pane.resize in ratio points.
	// Gestures below the floor keep accumulating instead of spamming the
	// daemon with invisible nudges; a single dispatch never exceeds the
	// cap (the daemon itself clamps ratios to [0.1, 0.9]).
	resizeGestureFloor = float32(0.005)
	resizeDispatchCap  = float32(0.8)
)

// paneCardFace expresses the shared card paper, border, and soft drop shadow
// aligned with Solco.app's workspace shell cards.
type paneCardFace struct {
	paper, border    ui.Color
	shadow           ui.Color
	shadowY, shadowB float32
}

var (
	paneShadowLight = ui.RGBA(24, 29, 40, 1)
	paneShadowDark  = ui.RGBA(0, 0, 0, 1)
)

func paneCardFaceOf(dark, selected bool) paneCardFace {
	k := gorexColorsOf(dark)
	f := paneCardFace{paper: designRoles(dark).Surface, border: ui.RGBA(0, 0, 0, 0)}
	if dark {
		f.shadow, f.shadowY, f.shadowB = paneShadowDark.Alpha(0.30), 2, 8
	} else {
		f.shadow, f.shadowY, f.shadowB = paneShadowLight.Alpha(0.07), 2, 8
	}
	if selected {
		f.border = k.cardBorder
	}
	if highContrast.Load() {
		f.border = k.cardBorder
		if selected {
			f.border = k.text.Alpha(0.5)
		}
	}
	return f
}

func (f paneCardFace) dress(card ui.Element) ui.Element {
	card.Background(f.paper).Border(1, f.border)
	if f.shadow.A > 0 {
		card.Shadow(0, f.shadowY, f.shadowB, 0, f.shadow)
	}
	return card
}

// contentGround returns the content column backdrop aligned with Solco.app:
// soft grouped grey in light mode so the white workspace card reads as raised,
// and the near-black canvas in dark mode.
func contentGround(dark bool) ui.Color {
	if !dark {
		return designRoles(false).Grouped
	}
	return designTokens(true).Content
}

// paneCardHost seats one full-size workspace card flush under the title band
// with gorexGap on the other three sides, matching Solco.app's pane cards.
func paneCardHost(c *ui.Context, label string, build func()) {
	dark := c.Theme().Dark
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(0, gorexGap, gorexGap, gorexGap).Children(func() {
		card := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Radius(gorexCardR).Clip().Label(label)
		paneCardFaceOf(dark, true).dress(card)
		card.Children(build)
	})
}

// gorexContentCard hosts one primary content surface (Diff, Chat, History,
// Files, Settings) as the flat page itself: full-bleed in the content column,
// on the canvas color. There is no floating card, border or shadow around a
// page.
func gorexContentCard(c *ui.Context, k *gorexColors, build func()) {
	ui.Column(c).Grow(1).MinWidth(0).Clip().
		Background(designTokens(c.Theme().Dark).Content).Children(build)
}

// gorexToggleFace is the one set of state faces a button wears: pressed,
// hovered and — for a toggle that is on — the quiet filled chip. Icon
// buttons, the surface switch and text toggles all take it from here, so
// "on" reads the same on every page (2026-10-14 highlight audit: toggles had
// grown a blue tint, an accent tint and this chip). List and tree rows keep
// the sidebar selection tint instead — a row is selected, a button is on.
func gorexToggleFace(b ui.Element, k *gorexColors, on bool) {
	if on {
		b.Background(k.tabActive)
	}
	pressed, hover := k.pressed, k.hover
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if !b.Valid() {
			return
		}
		rad := iconButtonRadius(min(r.W, r.H))
		switch {
		case b.Pressed():
			p.Fill(r, pressed, rad)
		case b.Hovered():
			p.Fill(r, hover, rad)
		}
	})
}

// iconButtonRadius is the corner of an icon button this many points on a
// side: a third of it, capped at the row radius — shadcn's icon-sm and
// icon-xs both round to 8, so the 28 and 24 tiers share Radius().Row and the
// 20 row tier keeps proportionally round (2026-10-29; it was size/2.6, which
// made the 28 button 10.8). Every shared icon-button face takes its corner
// from here and nowhere else.
func iconButtonRadius(size float32) float32 {
	return min(Radius().Row, size/3)
}

// gorexIconButton is a borderless button of an icon, with a face on hover;
// label names it for screen readers and its tooltip explains it. Selected
// keeps a quiet filled face, as the surface switch's current side does.
func gorexIconButton(c *ui.Context, k *gorexColors, svg *ui.SVG, label, tooltip string, selected bool, size, iconSize float32) ui.Element {
	// A Tab stop (Enter and Space press it), but a pointer press leaves the
	// keyboard focus where it was: the commit field or search box a button
	// sits beside keeps typing (2026-11-08: the shared icon buttons were not
	// Tab stops, so refresh, search and close were mouse-only).
	b := ui.Box(c).Size(size, size).Center().Radius(iconButtonRadius(size)).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label).
		Focusable().KeepFocus()
	return gorexIconFace(c, b, k, svg, tooltip, selected, iconSize)
}

// gorexIconButtonDisabled is the icon button with nothing to do (Back with no
// history behind it): the glyph at half strength and no hover face, as
// shadcn's disabled:opacity-50. The tooltip stays, so the shortcut still
// reads where the button would have led.
func gorexIconButtonDisabled(c *ui.Context, k *gorexColors, svg *ui.SVG, label, tooltip string, size, iconSize float32) ui.Element {
	b := tipped(c, ui.Box(c).Size(size, size).Center().Radius(iconButtonRadius(size)).Role(ui.RoleButton).Label(label), tooltip)
	b.Children(func() {
		ui.Icon(c, svg).Size(iconSize, iconSize).TextColor(k.iconMuted.Alpha(0.5))
	})
	return b
}

// gorexIconFace dresses an icon button's box: tooltip, state face, and the
// glyph that darkens on hover or when on.
func gorexIconFace(c *ui.Context, b ui.Element, k *gorexColors, svg *ui.SVG, tooltip string, selected bool, iconSize float32) ui.Element {
	if tooltip != "" {
		tipped(c, b, tooltip)
	}
	gorexToggleFace(b, k, selected)
	b.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	pressFeedback(b)
	col := k.iconMuted
	if b.Hovered() || selected {
		col = k.text
	}
	b.Children(func() {
		ui.Icon(c, svg).Size(iconSize, iconSize).TextColor(col)
	})
	return b
}

// gorexTerminalThemes returns light and dark terminal palettes aligned with
// Solco.app, including full 16-color ANSI palettes (previously omitted, which
// rendered all 16 ANSI colors as pitch black #000000).
func gorexTerminalThemes() (light, dark *terminal.Theme) {
	return &terminal.Theme{
			Foreground: ui.Hex("#2a2d31"),
			Background: designRoles(false).Surface,
			Cursor:     ui.Hex("#3a3d42"),
			Selection:  ui.RGBA(46, 111, 208, 0.2),
			Palette: [16]ui.Color{
				ui.Hex("#2a2d31"), ui.Hex("#c2465a"), ui.Hex("#4e8e5f"), ui.Hex("#b07a1e"),
				ui.Hex("#2e6fd0"), ui.Hex("#9050c8"), ui.Hex("#1e8c9c"), ui.Hex("#8a8d93"),
				ui.Hex("#6e7178"), ui.Hex("#d9566b"), ui.Hex("#5ba671"), ui.Hex("#c89026"),
				ui.Hex("#4a8fe0"), ui.Hex("#a56bd8"), ui.Hex("#2ba2b3"), ui.Hex("#b5b8be"),
			},
		}, &terminal.Theme{
			Foreground: ui.Hex("#e6e6ea"),
			Background: designRoles(true).Surface,
			Cursor:     ui.Hex("#e6e6ea"),
			Selection:  ui.RGBA(108, 178, 255, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#3a3a40"), ui.Hex("#ff6b7f"), ui.Hex("#7bd88f"), ui.Hex("#e5c07b"),
				ui.Hex("#6cb2ff"), ui.Hex("#c792ea"), ui.Hex("#56d4dd"), ui.Hex("#d0d0d6"),
				ui.Hex("#6e6e78"), ui.Hex("#ff8c9c"), ui.Hex("#9be8a8"), ui.Hex("#f2d28a"),
				ui.Hex("#8ec5ff"), ui.Hex("#d7a8f2"), ui.Hex("#7fe3ea"), ui.Hex("#ffffff"),
			},
		}
}

// applyTerminalTheme configures Theme, DarkTheme and MinimumContrast on opts:
// an explicit Ghostty theme pins that palette; otherwise the Gorex light/dark
// palettes follow the window appearance automatically.
func applyTerminalTheme(opts *terminal.Options, appearance, themeName string) {
	opts.MinimumContrast = 1.3
	if themeName != "" {
		if th, err := terminal.GhosttyTheme(themeName); err == nil {
			opts.Theme, opts.DarkTheme = th, th
			return
		}
	}
	light, dark := gorexTerminalThemes()
	switch appearance {
	case "light":
		opts.Theme, opts.DarkTheme = light, light
	case "dark":
		opts.Theme, opts.DarkTheme = dark, dark
	default:
		opts.Theme, opts.DarkTheme = light, dark
	}
}

var (
	terminalThemeChoicesOnce sync.Once
	terminalThemeChoicesList []string
)

// terminalThemeChoices returns the cached list of theme choices for Settings:
// Default first, then Ghostty's bundled themes.
func terminalThemeChoices() []string {
	terminalThemeChoicesOnce.Do(func() {
		names := terminal.GhosttyThemes()
		out := make([]string, 0, len(names)+1)
		out = append(out, terminalThemeDefault)
		out = append(out, names...)
		terminalThemeChoicesList = out
	})
	return terminalThemeChoicesList
}

// terminalThemeDefault names the follow-appearance gorex palettes in the
// theme picker; the settings store keeps "".
const terminalThemeDefault = "Default (follow window)"

// terminalThemeDisplay maps a stored theme name to the picker's display
// value: the picker needs a concrete string, the store keeps "".
func terminalThemeDisplay(name string) string {
	if name == "" {
		return terminalThemeDefault
	}
	return name
}

var (
	userHomeOnce sync.Once
	userHomeDir  string
)

func cachedHomeDir() string {
	userHomeOnce.Do(func() {
		userHomeDir, _ = os.UserHomeDir()
	})
	return userHomeDir
}

// tildePath shortens an absolute path under the home directory to a ~
// form, as pane headers and path rows show it.
func tildePath(path string) string {
	if path == "" {
		return ""
	}
	home := cachedHomeDir()
	if home == "" || !filepath.IsAbs(path) {
		return path
	}
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return path
}

// middlePath shortens a long path from its middle, keeping the first folder
// and as many of the last ones as fit in max characters: the end of a path is
// what tells two repositories of the same name apart, and a line that simply
// clips at its right edge loses exactly that (2026-11-16). The result is only
// a display form; a path that fits, or has nothing in the middle, is returned
// as it is.
func middlePath(path string, max int) string {
	if len([]rune(path)) <= max {
		return path
	}
	parts := strings.Split(path, "/")
	head, rest := parts[0], parts[1:]
	if head == "" && len(parts) > 1 { // an absolute path keeps its first folder
		head, rest = "/"+parts[1], parts[2:]
	}
	if len(rest) < 3 {
		return path
	}
	// Take folders from the end while the whole still fits; the last one is
	// always kept, however long.
	take := 1
	for take < len(rest)-1 {
		next := strings.Join(rest[len(rest)-take-1:], "/")
		if len([]rune(head))+3+len([]rune(next)) > max { // 3 = "/…/", in characters
			break
		}
		take++
	}
	return head + "/…/" + strings.Join(rest[len(rest)-take:], "/")
}
