package nativeui

import (
	"cmp"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// sidebarFilesView renders staged/unstaged file lists in the UPPER CENTER
// Git pane. The left sidebar manages repository references independently.
func (s *Shell) sidebarFilesView(c *ui.Context) {
	t := c.Theme()
	pal := gdPaletteFor(t)

	snap := s.gdActiveSnapshot()
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		s.gitListHead(c, &headerSearch{
			Query: &s.changes.filter, Open: &s.changesSearchOpen, Label: tNow("Filter files"), Button: tNow("Search files"),
			Changed: func() {
				s.changesTree = nil
				s.git.gdRowsDirty = true
			},
			Pulse: func(c *ui.Context, f ui.Element) { s.findGlow(c, f, "changes") },
			Down:  func(*ui.Context) { s.findHandoff("changes") },
		}, 10, func() {
			s.changesSummary(c, snap)
		})

		if s.git.root == "" {
			ui.Column(c).Grow(1).Center().Padding(16).Children(func() {
				ui.Text(c, T(c, "No Git repository")).FontSize(Typography().Body).TextColor(t.TextMuted)
			})
			return
		}
		if snap == nil {
			ui.Column(c).Grow(1).Center().Padding(16).Gap(6).Children(func() {
				if s.git.refreshing {
					ui.Spinner(c).Size(16, 16)
				}
				ui.Text(c, T(c, "Reading changes…")).FontSize(Typography().Body).TextColor(t.TextMuted)
			})
			return
		}

		// A clean tree keeps both sections, empty: the layout does not change
		// because there is nothing to act on, the center says "Working tree
		// clean" (2026-11-16).
		if len(snap.Files) == 0 {
			s.cleanSections(c)
			return
		}
		unstagedFiles, stagedFiles := s.splitSections(snap)
		unstagedRows := s.sectionRows(unstagedFiles)
		stagedRows := s.sectionRows(stagedFiles)
		// Files leave a pane as they are staged, unstaged or filtered away;
		// a choice keyed by a path the pane no longer shows must not quietly
		// feed the pane's action.
		pruneChoice(&s.unstagedChoice, unstagedFiles)
		pruneChoice(&s.stagedChoice, stagedFiles)

		lists := ui.Column(c).Grow(1).MinHeight(0)
		lists.Children(func() {
			// The Unstaged pane (untracked files included) takes the space
			// above the divider. The pane action targets the Cmd/Shift
			// selection when there is one, else the whole pane.
			s.gdSectionHeader(c, T(c, "Unstaged"), len(unstagedFiles), &s.unstagedOpen,
				paneActionLabel(&s.unstagedChoice, T(c, "Stage all"), T(c, "Stage selected")), gdActionPaths(&s.unstagedChoice, unstagedFiles), s.stageFiles)
			if s.unstagedOpen && len(unstagedRows) > 0 {
				s.gdChangedTreeList(c, pal, unstagedRows, &s.unstagedList, &s.unstagedSelected,
					&s.unstagedChoice, gdViewUnstaged, s.changes.filter, func(row gitworkbench.FlatRow) { s.changesClickSide(row, gdViewUnstaged) })
			}

			if s.unstagedOpen && s.stagedOpen && len(stagedFiles) > 0 && len(unstagedFiles) > 0 {
				s.gdPaneDivider(c)
			}

			// The Staged pane sits below the divider at the dragged height.
			s.gdSectionHeader(c, T(c, "Staged"), len(stagedFiles), &s.stagedOpen,
				paneActionLabel(&s.stagedChoice, T(c, "Unstage all"), T(c, "Unstage selected")), gdActionPaths(&s.stagedChoice, stagedFiles), s.unstageFiles)
			if s.stagedOpen && len(stagedRows) > 0 {
				list := s.gdChangedTreeList(c, pal, stagedRows, &s.stagedList, &s.stagedSelected,
					&s.stagedChoice, gdViewStaged, s.changes.filter, func(row gitworkbench.FlatRow) { s.changesClickSide(row, gdViewStaged) })
				if s.unstagedOpen && len(unstagedFiles) > 0 {
					// Basis, not Height: the list's Grow(1) gave it a 0% basis that
					// Height does not override, so both lists shared the room equally
					// and the divider moved nothing (2026-11-08 run).
					list.Basis(s.stagedListHeight(lists.Bounds().H, len(stagedRows))).Grow(0)
				} else {
					list.Grow(1).MinHeight(0)
				}
			}
		})
	})
}

// The widths of the center under which the Commits list drops its author and
// then its age column.
const (
	gitCommitsShowAuthor float32 = 760
	// gitCommitsShowAuthorName is the width from which the author's name
	// shows beside the avatar; gitCommitsAuthorWide gives a long name more.
	gitCommitsShowAuthorName float32 = 900
	gitCommitsAuthorWide     float32 = 1100
	gitCommitsShowAge        float32 = 600
)

// commitsPane is the Commits pane: the history of HEAD, filtered by the
// search field, each row opening the commit's diff in the review.
func (s *Shell) commitsPane(c *ui.Context, pal *gdPalette) {
	t := c.Theme()

	// A search reads the whole window; otherwise folded merges leave their
	// merged-in branch out of both the list and the graph.
	view := s.commitView()
	fold, foldedCounts := view.fold, view.counts
	entries := view.shown
	filtering := strings.TrimSpace(s.gitCommitFilter) != "" || s.commitFilterOn()
	layout := s.commitsLayout(c)
	sorted := layout.sort.Active()
	if filtering || sorted {
		entries = s.sortedFilteredCommits(layout.sort)
	}
	// A search or a sort breaks the neighbour relation the graph draws.
	flat := filtering || sorted
	if s.gdReviewingCommit() {
		s.commitsSelected = -1
		for i, cm := range entries {
			if cm.Hash == s.git.commitHash {
				s.commitsSelected = i
			}
		}
	}

	// The graph column hugs the lanes the history uses; a filtered list shows
	// dots only, since its rows are no longer neighbours.
	graphByHash := view.graphs
	focused := s.commitsList.FocusWithin(c)
	hiddenRefs := s.graphHiddenSet()
	chipIndex := s.newGitChipIndex()
	s.consumeLocate(entries)
	if s.git.commitsLoading && len(entries) == 0 {
		ui.Column(c).Grow(1).Center().Padding(16).Children(func() {
			ui.Spinner(c).Size(16, 16)
		})
		return
	}
	// Keyed before the list is built: the entries may have grown or shrunk
	// since the last frame (fold, unfold, search), and a stale key function
	// would give the new rows no key.
	s.commitsList.Key = func(i int) any {
		if i >= 0 && i < len(entries) {
			return entries[i].Hash
		}
		return nil
	}
	// Reaching the end reads the next page: the list is as long as the history.
	s.commitsList.NearEnd = commitsNearEnd
	s.commitsList.EndReached = func(int) {
		if s.commitsAutoLoads() {
			s.loadMoreCommits()
		}
	}
	list := ui.List(c, &s.commitsList, len(entries), func(i int) {
		if i < 0 || i >= len(entries) {
			return
		}
		cm := entries[i]
		current := s.commitCursorHash() == cm.Hash
		// Padding carries no vertical inset on purpose: the graph glyph is
		// the row's pitch, and rows must tile edge to edge for the lane
		// wires to run unbroken (the compact All Commits list, 2026-10-14).
		row := ui.Row(c).Gap(commitRowGap).Padding(0, 8).Radius(treeRowRadius).AlignItems(ui.Center).MinWidth(0)
		// The hash is a quiet monospace: orange already means the checked-out
		// branch's chip, and one colour should not say both (2026-11-16).
		muted, ref := t.TextMuted, t.TextMuted
		// halo is the row's own paper, wash included: the graph rings its
		// dot and its lines with it.
		halo := t.Background
		// A commit the checked-out branch does not contain (another branch's
		// work, not merged in) rests in the muted colour, Fork-style.
		unmerged := view.merged != nil && !view.merged[cm.Hash]
		subjectColor := t.Text
		if unmerged {
			subjectColor, ref = t.TextMuted, t.TextMuted
		}
		switch {
		case s.git.flashHash == cm.Hash:
			// The commit a sidebar click just located.
			row.Background(pal.match).TextColor(t.Text)
			halo = pal.match.Over(t.Background)
			muted, ref = t.TextMuted, t.Text
		case s.commitChosen(cm.Hash):
			// the ⌘ / ⇧ choice a history rewrite acts on
			row.Background(designTokens(t.Dark).SidebarSelectStrong).TextColor(t.Text)
			halo = designTokens(t.Dark).SidebarSelectStrong.Over(t.Background)
			muted, ref = t.TextMuted, t.Text
		case current && focused:
			row.Background(designTokens(t.Dark).SidebarSelectStrong).TextColor(t.Text)
			halo = designTokens(t.Dark).SidebarSelectStrong.Over(t.Background)
			muted, ref = t.TextMuted, t.Text
		case current:
			// Unfocused selection shares the sidebar's token so the same
			// "this row is selected" tint reads identically across the
			// tree, the commits list and the changes tree (F155).
			row.Background(designTokens(t.Dark).SidebarSelect)
			halo = designTokens(t.Dark).SidebarSelect.Over(t.Background)
		case row.Hovered():
			row.Background(designTokens(t.Dark).SidebarHover)
			halo = designTokens(t.Dark).SidebarHover.Over(t.Background)
			s.hoverCommit(cm.Hash) // read ahead once the pointer rests here
		}
		if row.Clicked() {
			s.commitCursorRelease()
			if s.pickCommit(entries, cm.Hash, row.ClickModifiers()) {
				s.reviewCommit(cm.Hash)
			}
		}
		if row.DoubleClicked() {
			s.checkoutCommitRow(cm)
		}
		// Long commit subjects preserve the full metadata in the tooltip.
		tip := cm.Subject + "\n" + cm.Author + " · " + gdCommitTime(cm.Time) + "\n" + cm.Hash
		if unmerged {
			tip += tNow("\nNot merged into the current branch")
		}
		tipped(c, row, tip)
		row.ContextMenu(func(m *ui.Menu) {
			if chosen := s.commitChoiceHashes(s.git.commits); len(chosen) > 1 && s.commitChosen(cm.Hash) {
				s.commitBatchMenu(m, chosen)
				return
			}
			if m.Item(T(c, "Cherry-pick Commit…")).Chosen() {
				s.confirmCherryPickCommit(cm.Hash, cm.Subject)
			}
			if m.Item(T(c, "Revert Commit…")).Chosen() {
				s.confirmRevertCommit(cm.Hash, cm.Subject)
			}
			m.Separator()
			if m.Item(T(c, "Interactive Rebase Onto Here…")).Disabled(s.git.opBusy).Chosen() {
				s.openRebaseSheet(cm.Hash, cm.Short)
			}
			s.rebaseFromMenu(m, cm)
			s.commitRewriteMenu(m, cm)
			m.Submenu(T(c, "Reset Current Branch to Here"), func(sub *ui.Menu) {
				for _, mode := range []gitworkbench.ResetMode{gitworkbench.ResetSoft, gitworkbench.ResetMixed, gitworkbench.ResetHard} {
					if sub.Item(resetModeText[mode][0] + "…").Disabled(s.git.opBusy).Chosen() {
						s.confirmResetTo(cm.Hash, cm.Subject, mode)
					}
				}
			})
			m.Separator()
			if m.Item(T(c, "Compare to Local Changes")).Chosen() {
				s.compareToWorktree(cm.Hash)
			}
			if m.Item(T(c, "Save as Patch…")).Chosen() {
				s.savePatch(cm.Hash, cm.Subject)
			}
			m.Separator()
			if m.Item(T(c, "New Branch Here…")).Disabled(s.git.opBusy).Chosen() {
				s.openCreateAt("git-create-branch-at", cm.Hash)
			}
			if m.Item(T(c, "New Tag Here…")).Disabled(s.git.opBusy).Chosen() {
				s.openTagDialog(cm.Hash)
			}
			if m.Item(T(c, "Check Out This Commit…")).Disabled(s.git.opBusy).Chosen() {
				s.confirmCheckoutCommit(cm.Hash, cm.Subject)
			}
			m.Separator()
			s.commitLinkItems(m, cm.Hash)
			if m.Item(T(c, "Copy Commit Hash")).Chosen() {
				s.copyToClipboard(cm.Hash)
			}
			if m.Item(T(c, "Copy Subject")).Chosen() {
				s.copyToClipboard(cm.Subject)
			}
		})
		row.Children(func() {
			graph := graphByHash[cm.Hash]
			graphW := gitGraphRowWidth(graph, view.lanes)
			if flat {
				graphW = gitGraphDotsWidth(view.lanes, 1)
			}
			gitGraphGlyph(c, graph, view.lanes, graphW, halo, flat)
			gitCommitChips(c, chipIndex.chips(cm, hiddenRefs), ref, chipActions{
				// A chip opens its commit and shows where its ref lives in
				// the sidebar.
				click: func(chip gitChip) {
					s.reviewCommit(cmp.Or(chip.review, cm.Hash))
					s.revealInSidebar(chip.target)
				},
				// Double click switches to that ref; right click is the ref's
				// own menu, the one the sidebar's row of it has.
				double: func(chip gitChip) { s.chipRefAction(chip, cm.Hash, cm.Subject) },
				menu:   func(m *ui.Menu, chip gitChip) { s.chipRefMenu(c, m, chip) },
			})
			gitCommitSubject(c, cm.Subject, subjectColor, tokenMatchRanges(cm.Subject, s.gitCommitFilter))
			if !flat && fold.foldable(cm.Hash) {
				s.foldToggle(c, cm.Hash, foldedCounts[cm.Hash])
			}
			// The right-hand columns are the table's: widths the user dragged,
			// hidden ones left out, author and age dropping first when narrow.
			for _, col := range commitsTable.Cols {
				if col.Flex || !layout.shown(col) {
					continue
				}
				w := layout.width(col)
				switch col.ID {
				case "author":
					// Below the width for a name the column is the avatar alone
					// (the name in its tip) instead of a clipped "Ada Lovela…".
					named := commitAuthorNamed(w)
					tipped(c, ui.Row(c).Width(w).Shrink(0).Gap(5).AlignItems(ui.Center), cm.Author).Children(func() {
						authorAvatar(c, cm.Author, commitAvatarSize)
						if named {
							highlightedText(c, cm.Author, textMatchRanges(cm.Author, s.gitCommitFilter)).FontSize(Typography().BodySmall).TextColor(muted).Grow(1).MinWidth(0)
						}
					})
				case "hash":
					highlightedText(c, cm.Short, hashMatchRanges(cm.Hash, cm.Short, s.gitCommitFilter)).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(ref).Width(w).Shrink(0)
				case "date":
					ui.Row(c).Width(w).Shrink(0).Children(func() { commitTimeText(c, cm.Time, Typography().BodySmall, muted) })
				}
			}
		})
	}).Grow(1).MinHeight(0).Padding(4, 8).
		// Focusable so a click or Tab hands the list the keys (keymap_nav.go); the
		// selected row is its cursor, so the list draws no ring of its own.
		Focusable().FocusRing(false)
	list.Children(func() {
		if len(entries) == 0 {
			quietNote(c, T(c, "No matching commits"))
		}
	})
	s.commitKeys(list, entries)
	if len(entries) > 0 && s.findTakeHandoff("commits") && s.commitsList.Focus(c) {
		s.commitMoveTo(entries, 0, 0)
	}
	s.commitsFooter(c, filtering, sorted)
	s.enterDiffFrom(list, &s.commitsList)
	s.restoreListFocus(c, &s.commitsList)
	s.keymapPass(list, keysCommits)
}

// gdRelativeTime writes how long ago t was in the language loc, in the short
// form a column holds: "just now", "5m ago", "3d ago" / "刚刚", "5分钟前".
func gdRelativeTime(loc string, t time.Time) string {
	d := timeNow().Sub(t)
	if d < time.Minute {
		return appCatalog.Format(loc, "time.justNow", nil)
	}
	value, unit := 0, i18n.RelativeYear
	switch {
	case d < time.Hour:
		value, unit = int(d/time.Minute), i18n.RelativeMinute
	case d < 24*time.Hour:
		value, unit = int(d/time.Hour), i18n.RelativeHour
	case d < 30*24*time.Hour:
		value, unit = int(d/(24*time.Hour)), i18n.RelativeDay
	case d < 365*24*time.Hour:
		value, unit = int(d/(30*24*time.Hour)), i18n.RelativeMonth
	default:
		value = int(d / (365 * 24 * time.Hour))
	}
	if loc == "" {
		loc = "en"
	}
	return i18n.FormatRelativeTime(loc, -float64(value), unit, i18n.RelativeTimeOptions{Style: i18n.RelativeNarrow})
}

// splitSections partitions the snapshot's files into the unstaged pane
// (worktree changes and untracked files) and the staged pane.
func (s *Shell) splitSections(snap *gitworkbench.ChangesSnapshot) (unstaged, staged []gitworkbench.ChangeFile) {
	for i := range snap.Files {
		cf := snap.Files[i]
		switch {
		case cf.Untracked:
			if !s.changes.hideUntracked {
				unstaged = append(unstaged, cf)
			}
		default:
			if cf.Unstaged {
				unstaged = append(unstaged, cf)
			}
			if cf.Staged {
				staged = append(staged, cf)
			}
		}
	}
	return unstaged, staged
}

// sectionRows builds the collapsible tree rows of one pane, honoring the
// shared filter and directory-collapse state.
func (s *Shell) sectionRows(files []gitworkbench.ChangeFile) []gitworkbench.FlatRow {
	tree := gitworkbench.FilterTree(gitworkbench.BuildTree(files, true), s.changes.filter)
	return gitworkbench.Flatten(tree, s.git.collapsedDirs)
}

// panePaths lists a pane's file paths in snapshot order.
func panePaths(files []gitworkbench.ChangeFile) []string {
	paths := make([]string, 0, len(files))
	for _, cf := range files {
		paths = append(paths, cf.Path)
	}
	return paths
}

// pruneChoice drops chosen paths the pane no longer shows, so a staged,
// unstaged or filtered-away file cannot linger in its old pane's choice. A
// chosen folder stays while it is a folder of the pane, but only beside other
// rows: a folder alone in the choice is the click that opened or closed it,
// not a choice (2026-11-18), so the pane's Stage button keeps meaning "the
// whole pane" after one.
func pruneChoice(choice *ui.Selection[string], files []gitworkbench.ChangeFile) {
	if choice.Len() == 0 {
		return
	}
	shown := make(map[string]bool, len(files))
	dirs := make(map[string]bool)
	for _, cf := range files {
		shown[cf.Path] = true
		for dir := path.Dir(cf.Path); dir != "." && dir != "/" && !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	for key := range choice.All() {
		if !shown[key] && !dirs[key] {
			choice.Remove(key)
		}
	}
	if choice.Len() == 1 {
		for key := range choice.All() {
			if !shown[key] {
				choice.Clear()
			}
		}
	}
}

// choiceFiles resolves a pane's choice to the files it acts on, in the pane's
// order: a chosen file stands for itself, a chosen folder for every file of
// the pane under it. files is the pane's file list.
func choiceFiles(choice *ui.Selection[string], files []gitworkbench.ChangeFile) []string {
	paths := make([]string, 0, choice.Len())
	for _, cf := range files {
		if choice.Has(cf.Path) || underChosenFolder(choice, cf.Path) {
			paths = append(paths, cf.Path)
		}
	}
	return paths
}

// underChosenFolder reports a folder above file in the choice.
func underChosenFolder(choice *ui.Selection[string], file string) bool {
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if choice.Has(dir) {
			return true
		}
	}
	return false
}

// gdActionPaths returns the paths a pane's Stage/Unstage action targets:
// the files of the selection (a chosen folder counts its files) when there
// is one, else every file of the pane.
func gdActionPaths(choice *ui.Selection[string], files []gitworkbench.ChangeFile) []string {
	if choice.Len() == 0 {
		return panePaths(files)
	}
	return choiceFiles(choice, files)
}

// paneActionLabel is the pane button's word: it acts on the selection when
// there is one, else on the whole pane.
func paneActionLabel(choice *ui.Selection[string], all, selected string) string {
	if choice.Len() > 0 {
		return selected
	}
	return all
}

// gdSectionHeader is one pane's title row: the shared tree header (chevron,
// semibold title, count) with the pane's Stage/Unstage action kept visible at
// its right edge.
func (s *Shell) gdSectionHeader(c *ui.Context, title string, count int, open *bool, actionLabel string, paths []string, action func([]string)) {
	ghost := title == T(c, "Staged") // the design: Stage all is outlined, Unstage all is quiet
	spec := sidebarSectionSpec{Key: "changes:" + title, Title: title, Count: count, Closed: !*open}
	if count > 0 && !s.git.opBusy {
		spec.Trailing = func() {
			if paneAction(c, actionLabel, Tf(c, "{0} ({1:file|files})", actionLabel, len(paths)), ghost).Clicked() {
				action(paths)
			}
		}
	}
	if _, clicked := s.sidebarSectionHeader(c, spec); clicked {
		*open = !*open
	}
}

// gdPaneDivider is the draggable line between the two panes: dragging it
// hands the space to the pane above or below. Dragging down grows the
// unstaged pane above, so the staged pane below shrinks by the same delta.
// The drag starts from the height the Staged list actually has, so the line
// follows the pointer from the first pixel (2026-11-14: it used to start from
// a stored height the list never reached, and the first stretch of a drag
// moved nothing).
func (s *Shell) gdPaneDivider(c *ui.Context) {
	drag := splitHandle(c, s.tokens(c.Theme().Dark), splitHorizontal, T(c, "Resize panes"))
	switch {
	case drag.Reset:
		s.stagedPaneHeight, s.stagedPaneSized = stagedPaneDefault, false
	case drag.Held && drag.DY != 0: // a plain click on the line is not a size
		s.stagedPaneHeight = max(s.stagedPaneShown-drag.DY, 60)
		s.stagedPaneSized = true
	}
	if s.splitFinished("staged", drag) {
		s.savePaneSize("staged")
	}
}

// stagedListHeight is the Staged list's height. By default it is the stored
// one, no taller than its own rows plus the list's 3-point padding top and
// bottom, so a short list leaves the room to the Unstaged rows above. Once the
// user has dragged the divider the dragged height stands (blank space and all:
// they chose it). Either way it is held between 60 points and what leaves the
// Unstaged list 60 points and both headers, as the previous frame laid the
// column out (written back, so a drag past it leaves no dead stretch to drag
// back through). Before a first layout there is no column height and the
// stored one stands.
func (s *Shell) stagedListHeight(listsH float32, rows int) float32 {
	if listsH > 0 {
		s.stagedPaneHeight = clampF(s.stagedPaneHeight, 60, max(listsH-stagedPaneReserve, 60))
	}
	h := s.stagedPaneHeight
	if !s.stagedPaneSized {
		h = min(h, float32(rows)*s.treeRowHeight()+6)
	}
	s.stagedPaneShown = h
	return h
}

// stagedPaneDefault is the Staged list's stored height before any drag.
const stagedPaneDefault float32 = 220

// stagedPaneReserve is what the Staged list leaves the rest of the column: the
// Unstaged list's 60-point floor, the two section headers and the divider.
const stagedPaneReserve float32 = 60 + 2*30 + splitHitWidth

// clampF bounds a pane dimension.
func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// changesSummary is the list head's one summary of a changed-file list — the
// file count, the added / removed totals, "partial" when the list was cut —
// shared by the working tree's and a commit's file column so the two heads read
// the same (2026-11-14 UX pass: a commit's head said "Changed Files 6" in a
// heavier weight beside the working tree's muted "16 files +16 -0").
func (s *Shell) changesSummary(c *ui.Context, snap *gitworkbench.ChangesSnapshot) {
	if snap == nil {
		return
	}
	t := c.Theme()
	pal := gdPaletteFor(t)
	if len(snap.Files) == 0 {
		ui.Text(c, T(c, "No changes")).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine()
		return
	}
	ui.Text(c, pluralFiles(len(snap.Files))).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine()
	tipped(c, ui.Row(c).Gap(6).Shrink(0), tNowf("Total change: {0}, {1}", gdLines(snap.TotalAdditions, "added"), gdLines(snap.TotalDeletions, "removed"))).Children(func() {
		if snap.TotalAdditions > 0 {
			ui.Text(c, "+"+gdThousands(snap.TotalAdditions)).Font(gdCodeFont()).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).TextColor(pal.addText)
		}
		if snap.TotalDeletions > 0 {
			ui.Text(c, "-"+gdThousands(snap.TotalDeletions)).Font(gdCodeFont()).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).TextColor(pal.delText)
		}
	})
	if snap.Truncated {
		ui.Text(c, T(c, "partial")).FontSize(Typography().Micro).TextColor(t.TextMuted)
	}
}

// cleanSections are the two sections of a clean worktree: their headers as
// they are with changes, each with a muted line where the rows would be.
func (s *Shell) cleanSections(c *ui.Context) {
	t := c.Theme()
	note := func(text string) {
		ui.Text(c, text).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Padding(2, treeRowPad+22, 8)
	}
	s.gdSectionHeader(c, T(c, "Unstaged"), 0, &s.unstagedOpen, "", nil, nil)
	if s.unstagedOpen {
		note(T(c, "Nothing to stage"))
	}
	s.gdSectionHeader(c, T(c, "Staged"), 0, &s.stagedOpen, "", nil, nil)
	if s.stagedOpen {
		note(T(c, "Nothing staged"))
	}
}
