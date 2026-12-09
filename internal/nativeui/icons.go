package nativeui

import "github.com/egoist/mygo/ui"

// iconStroke is the one stroke weight of every outline icon (24-unit grid):
// a light, SF-Symbols-like line. Heavier strokes made small glyphs read as
// clip-art, so weight is tuned here and nowhere else.
const iconStroke = "1.5"

// The three "frame" glyphs sit side by side in the title band and the diff
// toolbar, so each says a different thing at 16 px (2026-11-16, they were the
// same box with a line in three places): the side panel is a box whose rail is
// filled, Split is two equal columns, Unified is one column of two text lines
// (three merged into a block at 16 px).
const (
	iconPanelShapes   = `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/><path d="M5 4h4v16H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Z" fill="currentColor" fill-opacity="0.3" stroke="none"/>`
	iconSplitShapes   = `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M12 4v16"/>`
	iconUnifiedShapes = `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 10h10"/><path d="M7 14h6"/>`
)

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + iconStroke + `" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// The icon language follows the same light outline vocabulary as Lucide/shadcn
// while remaining self-contained in the native executable.
var (
	iconRepository   = icon(`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M8 5V3h8v2"/>`)
	iconDesktop      = icon(`<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>`)
	iconGlobe        = icon(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`)
	iconFolder       = icon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	iconFolderPlus   = icon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/><path d="M12 10v6"/><path d="M9 13h6"/>`)
	iconFolderOpen   = icon(`<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>`)
	iconTab          = icon(`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M7 9h10"/>`)
	iconMic          = icon(`<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M19 10v1a7 7 0 0 1-14 0v-1M12 18v4"/>`)
	iconShare        = icon(`<path d="M12 3v12"/><path d="m8 7 4-4 4 4"/><path d="M5 12v7a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-7"/>`)
	iconKeyboard     = icon(`<rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M7 13h.01M11 13h.01M15 13h.01M8 16h8"/>`)
	iconTerminal     = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3"/><path d="M13 15h4"/>`)
	iconChat         = icon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	iconAgent        = icon(`<circle cx="12" cy="8" r="4"/><path d="M5 21a7 7 0 0 1 14 0"/>`)
	iconActivity     = icon(`<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>`)
	iconQuota        = icon(`<path d="M3 3v18h18"/><path d="M8 17v-5"/><path d="M13 17V8"/><path d="M18 17v-3"/>`)
	iconAbout        = icon(`<path d="M12 3l2.2 4.6 5 .7-3.6 3.5.9 5-4.5-2.4-4.5 2.4.9-5L5 8.3l5-.7z"/>`)
	iconInfo         = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`)
	iconFilter       = icon(`<path d="M22 3H2l8 9.46V19l4 2v-8.54z"/>`)
	iconSearch       = icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	iconHistory      = icon(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/>`)
	iconSettings     = icon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1-2.8 2.8-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.6V21h-4v-.1a1.7 1.7 0 0 0-1-1.6 1.7 1.7 0 0 0-1.9.3l-.1.1L4.2 17l.1-.1a1.7 1.7 0 0 0 .3-1.9A1.7 1.7 0 0 0 3 14H3v-4h.1a1.7 1.7 0 0 0 1.6-1 1.7 1.7 0 0 0-.3-1.9L4.2 7 7 4.2l.1.1a1.7 1.7 0 0 0 1.9.3A1.7 1.7 0 0 0 10 3V3h4v.1a1.7 1.7 0 0 0 1 1.6 1.7 1.7 0 0 0 1.9-.3l.1-.1L19.8 7l-.1.1a1.7 1.7 0 0 0-.3 1.9A1.7 1.7 0 0 0 21 10h.1v4H21a1.7 1.7 0 0 0-1.6 1z"/>`)
	iconSparkles     = icon(`<path d="M11 3l1.9 5.1L18 10l-5.1 1.9L11 17l-1.9-5.1L4 10l5.1-1.9z"/><path d="M19 15l.7 1.8 1.8.7-1.8.7L19 20l-.7-1.8-1.8-.7 1.8-.7z"/>`)
	iconRestore      = icon(`<path d="M4 14h6v6"/><path d="M20 10h-6V4"/><path d="m14 10 7-7"/><path d="m3 21 7-7"/>`)
	iconPlus         = icon(`<path d="M12 5v14M5 12h14"/>`)
	iconEdit         = icon(`<path d="M17 3a2.85 2.85 0 0 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/><path d="m15 5 4 4"/>`)
	iconServer       = icon(`<rect x="3" y="3" width="18" height="7" rx="2"/><rect x="3" y="14" width="18" height="7" rx="2"/><path d="M7 6.5h.01"/><path d="M7 17.5h.01"/>`)
	iconLaptop       = icon(`<path d="M20 16V7a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9m16 0H4m16 0 1.28 2.55a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45L4 16"/>`)
	iconRefresh      = icon(`<path d="M20 11a8 8 0 0 0-14.8-4L3 10"/><path d="M3 4v6h6"/><path d="M4 13a8 8 0 0 0 14.8 4L21 14"/><path d="M21 20v-6h-6"/>`)
	iconSplit        = icon(iconSplitShapes)
	iconSplitDown    = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 12h18"/>`)
	iconLayoutBoard  = icon(`<path d="M4 6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path d="M4 9h8"/><path d="M12 15h8"/><path d="M12 4v16"/>`)
	iconZoom         = icon(`<path d="M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5"/>`)
	iconArrowLeft    = icon(`<path d="M19 12H5"/><path d="m12 19-7-7 7-7"/>`)
	iconArrowRight   = icon(`<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>`)
	iconChevron      = icon(`<path d="m9 18 6-6-6-6"/>`)
	iconChevronRight = icon(`<path d="m9 18 6-6-6-6"/>`)
	iconChevronLeft  = icon(`<path d="m15 18-6-6 6-6"/>`)
	iconChevronDown  = icon(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronUp    = icon(`<path d="m18 15-6-6-6 6"/>`)
	iconCloud        = icon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	iconStash        = icon(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	iconWorktree     = iconFolderOpen // a worktree is a checked-out working directory
	iconFold         = icon(`<path d="M12 22v-6"/><path d="M12 8V2"/><path d="M4 12H2"/><path d="M10 12H8"/><path d="M16 12h-2"/><path d="M22 12h-2"/><path d="m15 19-3-3-3 3"/><path d="m15 5-3 3-3-3"/>`)
	iconUnfold       = icon(`<path d="M12 22v-6"/><path d="M12 8V2"/><path d="M4 12H2"/><path d="M10 12H8"/><path d="M16 12h-2"/><path d="M22 12h-2"/><path d="m15 19-3 3-3-3"/><path d="m15 5-3-3-3 3"/>`)
	iconBranch       = icon(`<circle cx="6" cy="6" r="3"/><path d="M6 9v3a3 3 0 0 0 3 3h6"/><circle cx="18" cy="18" r="3"/><path d="M18 15V9a3 3 0 0 0-3-3"/>`)
	iconFile         = icon(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>`)
	iconFileText     = icon(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6"/><path d="M9 17h6"/>`)
	iconFilePlus     = icon(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M12 11v6"/><path d="M9 14h6"/>`)
	iconGit          = icon(`<circle cx="12" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><circle cx="18" cy="6" r="3"/><path d="M18 9v2c0 .6-.4 1-1 1H7c-.6 0-1-.4-1-1V9"/><path d="M12 12v3"/>`)
	iconPin          = icon(`<path d="M12 17v5"/><path d="M9 3h6l1 7 3 3H5l3-3 1-7Z"/>`)
	iconEyeOff       = icon(`<path d="M9.88 9.88a3 3 0 1 0 4.24 4.24"/><path d="M10.73 5.08A10.4 10.4 0 0 1 12 5c7 0 10 7 10 7a13.2 13.2 0 0 1-1.67 2.68"/><path d="M6.61 6.61A13.5 13.5 0 0 0 2 12s3 7 10 7a9.7 9.7 0 0 0 5.39-1.61"/><path d="M2 2l20 20"/>`)
	iconTrash        = icon(`<path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
	// iconActions marks every menu of secondary actions (title bar, Git
	// toolbar, session detail): shadcn's ellipsis as a bare icon button, no
	// chevron beside it (2026-10-29; it was sliders + chevron).
	iconActions = icon(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`)
	// The remote-sync trio of the Git toolbar.
	iconFetch = icon(`<path d="M12 13v8l-4-4"/><path d="m12 21 4-4"/><path d="M4.393 15.269A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.436 8.284"/>`)
	iconPull  = icon(`<path d="M12 17V3"/><path d="m6 11 6 6 6-6"/><path d="M19 21H5"/>`)
	iconPush  = icon(`<path d="m18 9-6-6-6 6"/><path d="M12 3v14"/><path d="M5 21h14"/>`)
	iconTask  = icon(`<rect x="3" y="3" width="18" height="18" rx="3"/><path d="m8 12 2.5 2.5L16 9"/>`)
	iconPanel = icon(iconPanelShapes)
	// iconPanelRight is iconPanel mirrored: the title bar's right-panel toggle.
	iconPanelRight = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M15 4v16"/><path d="M15 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4Z" fill="currentColor" fill-opacity="0.3" stroke="none"/>`)
	iconMinus      = icon(`<path d="M5 12h14"/>`)
	iconSquare     = icon(`<rect width="18" height="18" x="3" y="3" rx="2"/>`)
	// iconPlay runs the pane header's project command control: the Lucide
	// outline play triangle in the shared light stroke.
	iconPlay = icon(`<polygon points="6 3 20 12 6 21"/>`)
	// iconSort marks a list-order menu (the sidebar Agents header): Lucide's
	// arrow-up-down in the shared light stroke.
	iconSort = icon(`<path d="m21 16-4 4-4-4"/><path d="M17 20V4"/><path d="m3 8 4-4 4 4"/><path d="M7 4v16"/>`)
	// iconBolt marks the Automations view tab: a lightning bolt, the
	// scheduled-runs vocabulary, in the shared light stroke.
	iconBolt = icon(`<polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/>`)
	// iconAssistant marks an Assistant row: a small bot (lucide "bot").
	iconAssistant = icon(`<path d="M12 8V4H8"/><rect width="16" height="12" x="4" y="8" rx="2"/><path d="M2 14h2"/><path d="M20 14h2"/><path d="M15 13v2"/><path d="M9 13v2"/>`)
)
