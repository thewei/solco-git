// Package settings is Solco Git's own preference store: a few Git workbench
// cosmetics and the window's restorable state (the repositories). It keeps
// its own file under the app's user-data directory and imports nothing from
// Solco (2026-11-07 decision, item 4).
//
// [INPUT]: MyGo's per-app user-data directory.
// [OUTPUT]: Settings / Store / FileStore / MemoryStore, plus the cosmetics the Git workbench reads (Auto-fetch, Split diff, hidden refs, folded merges, ref-tree folds, Hide Stashes).
// [POS]: persistence only; Git truth stays in solco-gitkit and the repository itself.
package settings

import (
	"context"
	"math"
	"sync"
)

// CurrentSchemaVersion is bumped when a field changes meaning.
const CurrentSchemaVersion = 1

// Settings is the whole persisted document.
type Settings struct {
	SchemaVersion int               `json:"schema_version"`
	General       GeneralSettings   `json:"general"`
	Workbench     WorkbenchSettings `json:"workbench"`
	Window        WindowSettings    `json:"window"`
	// AI is AI Commit's non-secret configuration (2026-12-07 UI v2). The API
	// key is never in this document: it lives in the macOS Keychain.
	AI AISettings `json:"ai,omitempty"`
}

// GeneralSettings are the app-level switches.
type GeneralSettings struct {
	// Appearance is "system" (follow macOS, the default), "light" or "dark".
	Appearance string `json:"appearance"`
	// RestoreWindow keeps the last window bounds between launches.
	RestoreWindow bool `json:"restore_window"`
	// Density configures the sidebar spacing: "compact", "default", "comfortable".
	Density string `json:"density,omitempty"`
	// HighContrast ("Increase contrast") swaps the muted separators and text
	// for stronger ones, for the whole app.
	HighContrast bool `json:"high_contrast,omitempty"`
	// Opacity is the window shell opacity in [0.50, 1.00]; 0 means 1.00 (opaque).
	Opacity float64 `json:"opacity,omitempty"`
	// Language is "" (follow the system language, the default), "en",
	// "zh-Hans" or "zh-Hant"; an unknown value is read as "" (2026-12-07 UI v2).
	Language string `json:"language,omitempty"`
	// Shortcuts maps a shortcut action ("view.changes") to the accelerator the
	// user chose for it ("CmdOrCtrl+Alt+1"), or "none" for no shortcut at all.
	// Absent = the app's default. Only key chords, never content
	// (2026-12-09 Settings → Shortcuts).
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
}

// EffectiveOpacity returns the window shell opacity, clamped to [0.50, 1.00].
func (g GeneralSettings) EffectiveOpacity() float64 {
	if math.IsNaN(g.Opacity) || math.IsInf(g.Opacity, 0) || g.Opacity <= 0 || g.Opacity >= 1.0 {
		return 1.0
	}
	if g.Opacity < 0.50 {
		return 0.50
	}
	return g.Opacity
}

// WorkbenchSettings are the cosmetics the Git workbench remembers. Git itself
// decides what each one means; the client only stores the choice.
type WorkbenchSettings struct {
	// AutoFetchMinutes, when 5/15/30/60, fetches the open repository's remote
	// that often in the background. 0 = off (default). Fetch only: never
	// merges or pushes.
	AutoFetchMinutes int `json:"auto_fetch_minutes,omitempty"`
	// NoFetchOnFocus turns off the quiet fetch that runs when the window gains
	// focus and the last fetch is more than ten minutes old. Stored the other
	// way round so the default is on (2026-11-16 decision).
	NoFetchOnFocus bool `json:"no_fetch_on_focus,omitempty"`
	// SplitDiff persists the unified/split diff layout choice.
	SplitDiff bool `json:"split_diff,omitempty"`
	// GraphHidden maps a repository root to the full ref names the user hid
	// from the Commits graph (the sidebar eye).
	GraphHidden map[string][]string `json:"graph_hidden,omitempty"`
	// GraphFolded maps a repository root to the merge commits (full hashes)
	// whose merged-in branch the Commits graph folds away.
	GraphFolded map[string][]string `json:"graph_folded,omitempty"`
	// TreeFolds maps a repository root to the sidebar ref-tree rows and
	// sections the user folded or opened away from the defaults (true = folded).
	TreeFolds map[string]map[string]bool `json:"tree_folds,omitempty"`
	// HideStashes drops the stash chips from the Commits list.
	HideStashes bool `json:"hide_stashes,omitempty"`
	// HideMovedLines turns the diff's moved-line highlight off (it is on by
	// default, so the switch is stored the other way round).
	HideMovedLines bool `json:"hide_moved_lines,omitempty"`
	// TerminalInSolco sends Open Terminal to Solco (where Herdr owns the
	// terminal) instead of this app's own drawer; stored this way round so the
	// default is the drawer (2026-11-13 decision, item 5).
	TerminalInSolco bool `json:"terminal_in_solco,omitempty"`
	// TerminalLocal keeps this app's terminal tabs on local shells even when
	// Herdr is installed; stored this way round so the default is Herdr when it
	// is found, and a local shell when it is not (2026-12-07 decision).
	TerminalLocal bool `json:"terminal_local,omitempty"`
	// HerdrNoReuse stops matching a repository to the Herdr workspace opened
	// in its folder; stored the other way round so reuse is the default.
	HerdrNoReuse bool `json:"herdr_no_reuse,omitempty"`
	// HerdrAskFirst asks before creating a workspace when Herdr has none for
	// the folder; the default is to create one named after the folder.
	HerdrAskFirst bool `json:"herdr_ask_first,omitempty"`
	// ShellPath is the shell terminal tabs run; "" is the login shell
	// ($SHELL, then /bin/zsh). Checked to be an executable file when set.
	ShellPath string `json:"shell_path,omitempty"`
	// ShellStartLast starts a new terminal tab in the folder the tab in front
	// is in instead of the repository root; stored this way round so the
	// default is the repository root.
	ShellStartLast bool `json:"shell_start_last,omitempty"`
	// OpenInTerminal is the terminal app the Open in… menu puts first and calls
	// the default ("" = the system's Terminal). OpenInEditor is the editor
	// there ("" = the first installed one). A name that is not installed any
	// more is ignored, not an error (2026-12-09).
	OpenInTerminal string `json:"open_in_terminal,omitempty"`
	OpenInEditor   string `json:"open_in_editor,omitempty"`
	// Terminal appearance & behavior cosmetics (2026-12-08 terminal audit).
	// Zero values resolve to the tuned defaults (follow-window Gorex palette,
	// monospace+Nerd Font stack, 13 pt, 1.2 line height, block cursor, blink on).
	TerminalTheme        string  `json:"terminal_theme,omitempty"`
	TerminalFontFamily   string  `json:"terminal_font_family,omitempty"`
	TerminalFontSize     float64 `json:"terminal_font_size,omitempty"`
	TerminalLineHeight   float64 `json:"terminal_line_height,omitempty"`
	TerminalCursorStyle  string  `json:"terminal_cursor_style,omitempty"`
	TerminalNoBlink      bool    `json:"terminal_no_blink,omitempty"`
	TerminalOptionAsAlt  bool    `json:"terminal_option_as_alt,omitempty"`
	TerminalCopyOnSelect bool    `json:"terminal_copy_on_select,omitempty"`
	// FormatOnSave formats the open file through its language server before ⌘S
	// and the Save button write it. Off by default: formatting only happens
	// when the user chose it (2026-11-13 decision, item 4).
	FormatOnSave bool `json:"format_on_save,omitempty"`
	// AutoSave writes the open file one second after typing stops, never while
	// a Git operation is running. Off by default (2026-11-13 decision, item 1).
	AutoSave bool `json:"auto_save,omitempty"`
	// Tables maps a table's name ("commits", "reflog") to its dragged column
	// widths, sort and hidden columns; absent = the table's defaults
	// (2026-12-07 UI v2). It holds no content, only column ids and sizes.
	Tables map[string]TableSettings `json:"tables,omitempty"`
}

// AISettings configures AI Commit: which OpenAI-compatible endpoint drafts the
// message, what may be sent and in what style. Everything off or empty is the
// default, so nothing leaves the machine until the user turns it on; options
// whose natural default is "on" are stored the other way round so a missing
// key reads as the default. The key itself is not here (see Package aicommit).
type AISettings struct {
	// Enabled switches the feature on. Off by default.
	Enabled bool `json:"enabled,omitempty"`
	// Preset names the provider the endpoint and model were filled from:
	// "openai" (the default), "deepseek", "openrouter", "ollama" or "custom".
	Preset string `json:"preset,omitempty"`
	// Endpoint is an OpenAI-compatible base URL ("https://api.openai.com/v1");
	// "/chat/completions" is added.
	Endpoint string `json:"endpoint,omitempty"`
	Model    string `json:"model,omitempty"`
	// Scope is how much of the change is sent: "names" (paths and counts
	// only), "staged" (the staged diff, the default) or "all" (staged and
	// unstaged tracked changes).
	Scope string `json:"scope,omitempty"`
	// Excludes are the name patterns never sent, on top of the built-in list
	// of keys and credentials; nil = the defaults (".env*", "*.pem", "id_*",
	// "*secret*"), an empty non-nil slice = none beyond the built-ins.
	Excludes []string `json:"excludes,omitempty"`
	// Format is "conventional" (the default), "plain" or "rules" (Rules only).
	Format string `json:"format,omitempty"`
	// Language is "" (follow the app language), "en", "zh-Hans" or "zh-Hant".
	Language string `json:"language,omitempty"`
	// NoBody drops the description: the message is a subject alone.
	NoBody bool `json:"no_body,omitempty"`
	// NoExamples stops sending the last five commit subjects as style examples.
	NoExamples bool `json:"no_examples,omitempty"`
	// Rules is the user's own style text, used with Format "rules" and added
	// to the others.
	Rules string `json:"rules,omitempty"`
	// NoPreviewFirst skips the "what is sent" sheet before the first request
	// of a session.
	NoPreviewFirst bool `json:"no_preview_first,omitempty"`
}

// TableSettings is one data table's remembered layout.
type TableSettings struct {
	// Widths maps a column id to its dragged width in points.
	Widths map[string]int `json:"widths,omitempty"`
	// SortColumn is the column id the table is sorted by; "" = the source's
	// own order.
	SortColumn string `json:"sort_column,omitempty"`
	SortDesc   bool   `json:"sort_desc,omitempty"`
	// Hidden lists the column ids the user turned off.
	Hidden []string `json:"hidden,omitempty"`
}

// IsZero reports a table with nothing remembered (reset returns to it).
func (t TableSettings) IsZero() bool {
	return len(t.Widths) == 0 && t.SortColumn == "" && !t.SortDesc && len(t.Hidden) == 0
}

// WindowSettings is the window's restorable state: the repositories the user
// keeps — the ones the title band's pull-down lists — and which one was in
// front, plus the repositories opened before (the welcome page and Quick
// Launch list them).
type WindowSettings struct {
	// Repositories are in the order the pull-down lists them: the user's order,
	// new ones last.
	Repositories []RepositorySettings `json:"repositories,omitempty"`
	// Workspaces is what builds before the 2026-11-16 rename called that same
	// list, and Tabs what the builds with a tab strip called it; Migrate folds
	// them into Repositories, and a save writes only Repositories.
	Workspaces []RepositorySettings `json:"workspaces,omitempty"`
	Tabs       []RepositorySettings `json:"tabs,omitempty"`
	Active     int                  `json:"active,omitempty"`
	// Recent holds repository roots, newest first, capped at RecentMax.
	Recent []string `json:"recent,omitempty"`
	// SidebarWidth is the sidebar's dragged width; 0 keeps the default.
	SidebarWidth int `json:"sidebar_width,omitempty"`
	// Panes are the sizes the user dragged the resizable seams to; a zero
	// field keeps that seam's default (2026-11-14 UX decision).
	Panes PaneSizes `json:"panes,omitempty"`
}

// PaneSizes are the dragged sizes of the resizable regions, in points. They are
// window-wide: a repository that opens takes them; they hold no content.
type PaneSizes struct {
	// StagedHeight is the Staged list's height in Changes.
	StagedHeight int `json:"staged_height,omitempty"`
	// HistoryHeight is the commit list's height above the review in Commits.
	HistoryHeight int `json:"history_height,omitempty"`
	// FileNavWidth is the changed-file navigator's width beside the diff.
	FileNavWidth int `json:"file_nav_width,omitempty"`
	// TerminalHeight is the terminal drawer's height.
	TerminalHeight int `json:"terminal_height,omitempty"`
}

// Migrate folds the keys an older build wrote into the current one: the
// "workspaces" list of the builds before the rename to "repositories", and the
// "tabs" list of the tab-strip era. A document that already has repositories is
// not overridden (the newer key wins, then the older one). It is idempotent.
func (w *WindowSettings) Migrate() {
	if len(w.Repositories) == 0 {
		switch {
		case len(w.Workspaces) > 0:
			w.Repositories = w.Workspaces
		case len(w.Tabs) > 0:
			w.Repositories = w.Tabs
		}
	}
	w.Workspaces, w.Tabs = nil, nil
}

// RecentMax bounds Window.Recent.
const RecentMax = 12

// RepositorySettings is one repository of the window. Root is the repository's top-level
// directory; View is "changes", "commits" or "files".
type RepositorySettings struct {
	Root string `json:"root"`
	View string `json:"view,omitempty"`
}

// Default is the document of a first launch.
func Default() Settings {
	return Settings{
		SchemaVersion: CurrentSchemaVersion,
		General:       GeneralSettings{Appearance: "system", RestoreWindow: true},
	}
}

// Store loads and saves the document.
type Store interface {
	Load(context.Context) (Settings, error)
	Save(context.Context, Settings) error
}

// MemoryStore is for tests; production persistence uses FileStore.
type MemoryStore struct {
	mu       sync.RWMutex
	settings Settings
}

// NewMemoryStore starts a store holding initial.
func NewMemoryStore(initial Settings) *MemoryStore { return &MemoryStore{settings: initial} }

// Load returns the held document.
func (s *MemoryStore) Load(ctx context.Context) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings, nil
}

// Save replaces the held document.
func (s *MemoryStore) Save(ctx context.Context, value Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings = value
	s.mu.Unlock()
	return nil
}
