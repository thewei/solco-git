package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// changesPanelState is the Changes tool's presentation state (filter,
// footer totals are derived).
type changesPanelState struct {
	filter string
	// hideUntracked leaves untracked files out of the list and the diff cards
	// (a session choice: tracked changes only).
	hideUntracked bool
}

// gdChangedTreeList renders one Godiff-style changed-file tree list over the
// given state (the Right Panel tool and the Diff-mode sidebar panes each
// hold their own list state over the same tree data). onClick receives the
// activated row. choice, when not nil, lets Cmd-click and Shift-click choose
// several rows, held by path in the caller's selection.
func (s *Shell) gdChangedTreeList(c *ui.Context, pal *gdPalette, rows []gitworkbench.FlatRow, state *ui.ListState, selected *int, choice *ui.Selection[string], pane gdViewSide, filter string, onClick func(gitworkbench.FlatRow)) ui.Element {
	if choice != nil {
		// Rows identified by path: the choice and the list's place follow
		// their files as rows come and go.
		state.Key = func(i int) any {
			if i >= 0 && i < len(rows) {
				return rows[i].Node.Path
			}
			return i
		}
		state.Selection = choice
		// Press a row and drag over others to choose them, as the pointer
		// passes (MyGo's own list behaviour: Shift-click's range, Cmd adds,
		// the edge scrolls). A plain press still chooses and opens that row.
		state.DragSelect = true
	}
	// MyGo paints a chosen row in the theme's accent (opaque blue while the
	// list has focus), which sat far brighter than the neutral selection the
	// Commits list wears (user report 2026-11-03). The list is built under a
	// theme whose accent is clear, so the row's own SidebarSelect/Strong tint
	// (renderChangesRow) is the only face; every other control is built
	// outside this block and keeps the real accent.
	real := c.Theme()
	quiet := *real
	quiet.Accent, quiet.AccentText = ui.RGBA(0, 0, 0, 0), real.Text
	c.SetTheme(&quiet)
	list := ui.List(c, state, len(rows), func(i int) {
		if i < 0 || i >= len(rows) {
			return
		}
		s.renderChangesRow(c, pal, rows[i], state, pane, choice, filter, onClick)
	}).Grow(1).MinHeight(0).Padding(3, sidebarGutter, marqueeStrip, sidebarGutter)
	c.SetTheme(real)
	// SetTheme also resets the window root's background to the theme canvas,
	// which silently switched the sidebar's vibrancy off whenever a changes
	// list was on screen (the sidebar flashed opaque on every commit click,
	// user report 2026-11-03). Put back what Shell.View sets.
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	// A plain click opens the file: the list replaced the choice with that
	// one row. Choice-growing clicks (Cmd, Shift) stay preview-free.
	if changed := list.Changed(); changed && *selected >= 0 && *selected < len(rows) {
		row := rows[*selected]
		if !row.Node.Dir && (choice == nil || (choice.Len() == 1 && choice.Has(row.Node.Path))) {
			onClick(row)
		}
	}
	s.changesKeys(list, rows, state, selected, choice, onClick)
	if choice != nil {
		s.changesMarquee(c, list, rows, state, choice)
	}
	s.enterDiffFrom(list, state)
	s.restoreListFocus(c, state)
	s.keyScope = &changesScope{pane: pane, rows: rows, selected: *selected, choice: choice}
	s.keymapPass(list, keysChanges)
	s.keyScope = nil
	// ↓ or Enter in the filter field above: the keyboard moves in, onto the first row.
	handoff := "changes"
	if pane == gdViewCombined {
		handoff = "commitfiles"
	}
	if len(rows) > 0 && s.findTakeHandoff(handoff) && state.Focus(c) {
		s.changesStepTo(rows, state, selected, choice, onClick, 0)
	}
	return list
}

// changesKeys is J / K on a changed-file list: the walk MyGo's list already
// does for ↑ / ↓, step by step, with the same outcome — the row chosen alone
// and its file opened (2026-11-16).
func (s *Shell) changesKeys(list ui.Element, rows []gitworkbench.FlatRow, state *ui.ListState, selected *int, choice *ui.Selection[string], onClick func(gitworkbench.FlatRow)) {
	if len(rows) == 0 {
		return
	}
	step := 0
	switch {
	case list.Shortcut(0, ui.KeyJ):
		step = 1
	case list.Shortcut(0, ui.KeyK):
		step = -1
	}
	if step == 0 {
		return
	}
	to := min(max(*selected+step, 0), len(rows)-1)
	if *selected < 0 {
		to = 0
	}
	s.changesStepTo(rows, state, selected, choice, onClick, to)
}

// changesStepTo puts the cursor on rows[to]: the row chosen alone and, for a
// file, opened — what a click does, whichever key brought it there.
func (s *Shell) changesStepTo(rows []gitworkbench.FlatRow, state *ui.ListState, selected *int, choice *ui.Selection[string], onClick func(gitworkbench.FlatRow), to int) {
	*selected = to
	state.ScrollIntoView(to)
	if row := rows[to]; !row.Node.Dir {
		if choice != nil {
			choice.Clear()
			choice.Add(row.Node.Path)
		}
		onClick(row)
	}
}

// currentChangesTree builds (or reuses) the filtered changed-path tree.
func (s *Shell) currentChangesTree(snap *gitworkbench.ChangesSnapshot) *gitworkbench.TreeNode {
	if s.changesTree != nil {
		return s.changesTree
	}
	tree := gitworkbench.BuildTree(snap.Files, true)
	s.changesTree = gitworkbench.FilterTree(tree, s.changes.filter)
	return s.changesTree
}

// renderChangesRow draws one compact tree row on the shared sidebar grid:
// chevron slot · icon · name · hover action · +N -N · status letter
// (GWB-141..143). Folders and files of one level share their icon and name
// columns, and guides run through the ancestors' chevron slots.
// state is the owning list, for the focused-selection tint. choice is the
// pane's multi-selection, whose rows tint like an extended selection.
func (s *Shell) renderChangesRow(c *ui.Context, pal *gdPalette, row gitworkbench.FlatRow, state *ui.ListState, pane gdViewSide, choice *ui.Selection[string], filter string, onClick func(gitworkbench.FlatRow)) {
	t := c.Theme()
	node := row.Node

	chosen := false
	if choice != nil && !node.Dir && node.File != nil {
		chosen = choice.Has(node.Path) || underChosenFolder(choice, node.Path)
	} else if choice != nil && node.Dir && choice.Len() > 1 {
		// A folder is chosen only beside other rows: alone it is a click on
		// its disclosure (pruneChoice).
		chosen = choice.Has(node.Path) || underChosenFolder(choice, node.Path)
	}
	selected := false
	if !node.Dir && node.File != nil {
		selected = node.Path == s.surface.diff.SelectedPath
	}
	focused := state.FocusWithin(c)

	r := ui.Row(c).Height(s.treeRowHeight()).Padding(0, treeRowPad, 0, treeRowPad).AlignItems(ui.Center).Radius(treeRowRadius).MinWidth(0)
	textColor := t.Text
	muted := t.TextMuted
	switch {
	case chosen && focused:
		r.Background(designTokens(t.Dark).SidebarSelectStrong)
		textColor = t.Text
		muted = t.TextMuted
	case chosen:
		r.Background(designTokens(t.Dark).SidebarSelect)
	case selected && focused:
		r.Background(designTokens(t.Dark).SidebarSelectStrong)
		textColor = t.Text
		muted = t.TextMuted
	case selected:
		r.Background(designTokens(t.Dark).SidebarSelect)
	default:
		treeGuidesHover(r, row.Depth, designTokens(t.Dark).TreeLine, designTokens(t.Dark).SidebarHover, treeRowRadius)
		goto rowPainted
	}
	treeGuides(r, row.Depth, designTokens(t.Dark).TreeLine)
rowPainted:
	if timeSince(s.git.dirOpenedAt) < changesDirGrowWindow {
		r.Transition(changesRowGrow)
	} else {
		r.Transition(rowFade)
	}
	r.TextColor(textColor).Children(func() {
		if row.Depth > 0 {
			ui.Box(c).Width(float32(row.Depth) * TreeIndentWidth).Shrink(0).PassThrough()
		}
		treeChevron(c, node.Dir, !s.git.collapsedDirs[node.Path], muted)
		ui.Box(c).Width(treeGlyphGap).Shrink(0).PassThrough()
		if node.Dir {
			ui.Icon(c, iconFolder).FontSize(treeGlyphW).TextColor(muted).Shrink(0)
			ui.Box(c).Width(treeTitleGap).Shrink(0).PassThrough()
			tipped(c, highlightedText(c, node.Name, nameMatchRanges(node.Name, filter)).FontSize(Typography().Body).FontWeight(WeightMedium).Grow(1).Shrink(1).MinWidth(0), node.Path)
			if !s.gdReviewingCommit() && (pane == gdViewUnstaged || pane == gdViewStaged) {
				paths := gitDirectoryPaths(s.gitSnapshot(), node.Path, pane)
				if len(paths) > 0 {
					glyph, verb, action := iconPlus, "Stage", s.stageFiles
					if pane == gdViewStaged {
						glyph, verb, action = iconMinus, "Unstage", s.unstageFiles
					}
					button := gorexIconButton(c, gorexColorsOf(t.Dark), glyph, Tf(c, "{0} folder {1}", T(c, verb), node.Path),
						Tf(c, "{0} {1} ({2:file|files})", T(c, verb), node.Path, len(paths)), false, gorexRowBtn, gorexRowGlyph).Shrink(0)
					if !r.Hovered() && !button.Hovered() {
						button.Opacity(0)
					}
					button.Disabled(s.git.opBusy)
					if button.Clicked() {
						action(paths)
					}
				}
			}
			return
		}
		cf := *node.File
		viewed := s.git.gdViewed[cf.Path] != "" && s.git.gdViewed[cf.Path] == cf.Fingerprint
		// A small tinted tile in the glyph's place (the design's .st badge): the
		// status reads as a mark at a glance, the letter is the accessible detail.
		letter := gdStatusLetterColor(cf.Status, pal, t)
		if viewed {
			letter = t.TextMuted
		}
		ui.Box(c).Size(16, 16).Shrink(0).Radius(treeRowRadius).Background(letter.Alpha(0.16)).Center().Children(func() {
			ui.Text(c, gdStatusLetter(&cf)).Font(gdCodeFont()).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).
				TextColor(letter).PassThrough()
		})
		ui.Box(c).Width(treeTitleGap).Shrink(0).PassThrough()
		// Full path on hover (F113): the 250px pane truncates names so
		// service_index.go and service_index_test.go read as the same row.
		name := fileNameLabel(c, node.Name, node.Path, nameMatchRanges(node.Name, filter))
		if viewed && !(selected && focused) {
			name.TextColor(t.TextMuted)
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
			// The per-file Stage/Unstage button shows while the row is hovered,
			// as Fork's +/- does; which one depends on the pane.
			if action, glyph, verb := s.gdRowAction(&cf, pane); action != nil {
				b := gorexIconButton(c, gorexColorsOf(t.Dark), glyph, verb+" "+cf.Path, verb, false, gorexRowBtn, gorexRowGlyph).Shrink(0)
				if !r.Hovered() && !b.Hovered() {
					b.Opacity(0)
				}
				if b.Clicked() {
					action([]string{cf.Path})
				}
			}
			if gdCountable(&cf) && (cf.Additions > 0 || cf.Deletions > 0) {
				tipped(c, ui.Text(c, gdStatText(cf.Additions, cf.Deletions, gdCompact, "-")).
					Font(gdCodeFont()).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).TextColor(muted).Shrink(0), gdLines(cf.Additions, "added")+", "+gdLines(cf.Deletions, "removed"))
				gdStatBar(c, pal, cf.Additions, cf.Deletions)
			}
		})
	})
	if choice != nil {
		s.marqueeNote(state, node.Path, r.Bounds())
	}
	// Directory disclosure is independent of List.Changed: selecting the
	// same directory twice does not change selection, so the old handler
	// could never reliably reopen a collapsed folder. RowClicked, not
	// Clicked: Clicked made the folder's own element take the press, so a drag
	// that began on a folder never reached the list's DragSelect (2026-12-09);
	// RowClicked leaves the press to the row, which chooses, drags and
	// extends, and reports the plain click that discloses.
	if node.Dir && r.RowClicked() {
		onClick(row)
	}
	if node.Dir && !s.gdReviewingCommit() && (pane == gdViewUnstaged || pane == gdViewStaged) {
		paths := gitDirectoryPaths(s.gitSnapshot(), node.Path, pane)
		r.ContextMenu(func(m *ui.Menu) {
			s.selectionItems(m, pane, choice, node.Path)
			if choice != nil && m.Item(T(c, "Select All Files in Folder")).Disabled(len(paths) == 0).Chosen() {
				for _, path := range paths {
					choice.Add(path)
				}
			}
			if pane == gdViewUnstaged && m.Item(Tf(c, "Stage Folder ({0} Files)", itoa(len(paths)))).Disabled(len(paths) == 0 || s.git.opBusy).Chosen() {
				s.stageFiles(paths)
			}
			if pane == gdViewStaged && m.Item(Tf(c, "Unstage Folder ({0} Files)", itoa(len(paths)))).Disabled(len(paths) == 0 || s.git.opBusy).Chosen() {
				s.unstageFiles(paths)
			}
		})
	}
	if !node.Dir && node.File != nil {
		cf := *node.File
		r.ContextMenu(func(m *ui.Menu) {
			s.selectionItems(m, pane, choice, cf.Path)
			s.gdRowContextMenu(m, &cf)
		})
	}
}

// selectionItems opens the menu of a row that is one of several chosen with
// Stage / Unstage for all of them: the rows' own items act on that row alone,
// and a menu that quietly drops the rest of the choice is a trap (2026-11-18).
func (s *Shell) selectionItems(m *ui.Menu, pane gdViewSide, choice *ui.Selection[string], row string) {
	if choice == nil || choice.Len() < 2 || s.gdReviewingCommit() || (pane != gdViewUnstaged && pane != gdViewStaged) {
		return
	}
	if !choice.Has(row) && !underChosenFolder(choice, row) {
		return
	}
	snap := s.gitSnapshot()
	if snap == nil {
		return
	}
	unstaged, staged := s.splitSections(snap)
	files, verb, action := unstaged, "Stage", s.stageFiles
	if pane == gdViewStaged {
		files, verb, action = staged, "Unstage", s.unstageFiles
	}
	paths := choiceFiles(choice, files)
	if len(paths) < 2 {
		return
	}
	if m.Item(tNowf("{0} {1:file|files}", tNow(verb), len(paths))).Disabled(s.git.opBusy).Chosen() {
		action(paths)
	}
	m.Separator()
}

// gdRowAction returns the hover action of a pane's file row: Stage in the
// unstaged pane, Unstage in the staged pane; nil in the combined tree.
func (s *Shell) gdRowAction(cf *gitworkbench.ChangeFile, pane gdViewSide) (func([]string), *ui.SVG, string) {
	if s.gdReviewingCommit() {
		return nil, nil, ""
	}
	switch pane {
	case gdViewUnstaged:
		return s.stageFiles, iconPlus, "Stage"
	case gdViewStaged:
		return s.unstageFiles, iconMinus, "Unstage"
	default:
		if cf.Unstaged {
			return s.stageFiles, iconPlus, "Stage"
		}
		if cf.Staged {
			return s.unstageFiles, iconMinus, "Unstage"
		}
		return nil, nil, ""
	}
}

// gdRowContextMenu is a tree row's right-click menu: the working-tree file
// operations, as Fork's lists offer them.
func (s *Shell) gdRowContextMenu(m *ui.Menu, cf *gitworkbench.ChangeFile) {
	commit := s.gdReviewingCommit()
	if !commit {
		if cf.Untracked {
			if m.Item(tNow("Stage")).Chosen() {
				s.stageFiles([]string{cf.Path})
			}
			if m.Item(tNow("Delete…")).Chosen() {
				s.discardChanges([]string{cf.Path})
			}
		} else {
			if cf.Unstaged {
				if m.Item(tNow("Stage")).Chosen() {
					s.stageFiles([]string{cf.Path})
				}
			}
			if cf.Staged {
				if m.Item(tNow("Unstage")).Chosen() {
					s.unstageFiles([]string{cf.Path})
				}
			}
			if m.Item(tNow("Discard Changes…")).Chosen() {
				s.discardChanges([]string{cf.Path})
			}
			m.Separator()
		}
	}
	s.ignoreItems(m, cf)
	if !commit && cf.Status != gitworkbench.StatusDeleted {
		if m.Item(tNow("Open in Editor")).Chosen() {
			s.openFileInEditor(cf.Path)
		}
	}
	s.gdFileLogItems(m, cf)
	if m.Item(tNow("Copy Path")).Chosen() {
		s.copyToClipboard(cf.Path)
	}
}

// changesClick handles row activation: dir toggles collapse, file opens the
// center diff (GWB-145).
func (s *Shell) changesClick(row gitworkbench.FlatRow) {
	if row.Node.Dir {
		s.toggleChangesDir(row.Node.Path)
		return
	}
	s.openChanges(row.Node.Path)
	// Right→center: switch to Diff and reveal the card (plan §20).
	s.revealDiffFile(row.Node.Path)
}

// changesDirGrowWindow is how long after a folder opens its new rows may grow
// in. The Changes list is virtualized, so a row built by scrolling would
// otherwise animate too; only rows born in this window are the folder's.
const changesDirGrowWindow = 300 * time.Millisecond

// changesRowGrow is treeRowMotion without the exit: a collapsed folder's rows
// leave at once (the list cannot hold a removed row open).
var changesRowGrow = ui.ElementTransition{Colors: true, Duration: motionRow, Enter: &ui.Motion{Collapse: true}}

// toggleChangesDir opens or closes a folder of the Changes tree.
func (s *Shell) toggleChangesDir(path string) {
	open := s.git.collapsedDirs[path]
	s.git.collapsedDirs[path] = !open
	if open {
		s.git.dirOpenedAt = timeNow()
	}
}

// syncChangesSelectionFromDiff expands ancestors and scrolls the selected
// tree row into view (center→right, GWB-181) — guarded against oscillation.
func (s *Shell) syncChangesSelectionFromDiff(topPath string) {
	if s.git == nil || topPath == "" || s.diffScrollGuardActive() {
		return
	}
	if topPath == s.surface.diff.SelectedPath {
		return
	}
	s.surface.diff.SelectedPath = topPath
	gitworkbench.EnsureAncestorsOpen(s.git.collapsedDirs, topPath)
	s.changesTree = nil
	if snap := s.gitSnapshot(); snap != nil {
		rows := gitworkbench.Flatten(s.currentChangesTree(snap), s.git.collapsedDirs)
		for i, row := range rows {
			if !row.Node.Dir && row.Node.Path == topPath {
				s.changesList.ScrollIntoView(i)
				break
			}
		}
	}
}

// diffScrollGuardActive suppresses center→panel sync for a short window
// after a programmatic scroll (oscillation guard, GWB-182).
func (s *Shell) diffScrollGuardActive() bool {
	return s.git != nil && timeSince(s.git.revealAt) < DiffRevealGuardWindow
}
