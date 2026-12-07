package nativeui

import (
	"context"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/filesview"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// filesToolView renders the Files tree from background directory snapshots
// only — ListDirect never runs during render (GWB-003). The shared project
// header above it (root path, refresh) lives in the sidebar.
func (s *Shell) filesToolView(c *ui.Context) {
	root := s.rightPanel.currentRoot
	if root == "" {
		emptyState(c, T(c, "No folder"), T(c, "Open a repository to browse its files."))
		return
	}
	s.requestIgnoreSet()
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		if s.filesSearch.open {
			s.filesSearchOptions(c)
		}
		s.filesTreeToolbar(c)
		if s.filesSearchOn() {
			s.filesSearchResults(c, root)
			return
		}
		if s.filesGit.changedOnly {
			s.renderChangedTreeList(c, s.filesChangeMarks().tree)
			return
		}
		s.renderDirectoryList(c, root)
	})
}

// filesTreeToolbar is the tree's compact action strip: creation at the
// tree root and the ignored-visibility toggle.
func (s *Shell) filesTreeToolbar(c *ui.Context) {
	k := gorexColorsOf(c.Theme().Dark)
	ui.Row(c).FillWidth().Padding(4, sidebarGutter).Gap(4).AlignItems(ui.Center).Children(func() {
		s.filesScopeTabs(c, s.filesChangeMarks().count)
		ui.Spacer(c)
		// The ellipsis follows the context-menu twins (HIG: buttons that
		// open a naming dialog advertise it) — F160. The buttons are the
		// shared dense icon button (2026-10-14): its on state is the same
		// neutral chip every toggle wears, not a private accent tint.
		if gorexIconButton(c, k, iconFilePlus, T(c, "New File…"), T(c, "New File…"), false, gorexPaneBtn, gorexPaneGlyph).Clicked() {
			s.filesNewFile(s.rightPanel.currentRoot)
		}
		if gorexIconButton(c, k, iconFolderPlus, T(c, "New Folder…"), T(c, "New Folder…"), false, gorexPaneBtn, gorexPaneGlyph).Clicked() {
			s.filesNewFolder(s.rightPanel.currentRoot)
		}
		if gorexIconButton(c, k, iconEyeOff, T(c, "Show ignored files"), T(c, "Show ignored files"),
			s.rightPanel.showIgnored, gorexPaneBtn, gorexPaneGlyph).Clicked() {
			s.rightPanel.showIgnored = !s.rightPanel.showIgnored
			// The search follows the toggle: what it may look into changed.
			s.filesSearchChanged()
		}
	})
}

// refreshFiles drops the cached snapshots, the ignore set, and every
// in-flight read (a generation bump invalidates them; clearing loadingDirs
// keeps their abandoned slots from blocking reloads), then rereads the
// root — a new .gitignore must re-arm the git lookup too.
func (s *Shell) refreshFiles() {
	s.rightPanel.filesGen.Add(1)
	s.rightPanel.cachedDirEntries = make(map[string][]filesview.Entry)
	s.rightPanel.loadingDirs = make(map[string]bool)
	s.rightPanel.dirErrors = make(map[string]string)
	s.rightPanel.ignoredRoot = ""
	s.rightPanel.ignoredSet = filesview.NewIgnoreSet(nil)
	s.filesSearchInvalidate()
	if root := s.rightPanel.currentRoot; root != "" {
		s.requestDirectory(root)
	}
}

// refreshFilesQuiet re-lists every directory the tree already shows and swaps
// each listing in when it lands. Unlike refreshFiles it drops nothing first —
// no cache, no generation bump, no in-flight read — so the tree never blanks
// or loses its place: the focus and the beat use it, ⌘R keeps the hard one.
func (s *Shell) refreshFilesQuiet() {
	st := &s.rightPanel
	root := st.currentRoot
	if root == "" {
		return
	}
	if st.loadingDirs == nil {
		st.loadingDirs = make(map[string]bool)
	}
	gen := st.filesGen.Load()
	for dir := range st.cachedDirEntries {
		if st.loadingDirs[dir] {
			continue
		}
		if s.win == nil { // headless: synchronous, like requestDirectory
			if entries, err := filesview.ListDirect(dir, root); err == nil && st.currentRoot == root {
				st.cachedDirEntries[dir] = entries
			}
			continue
		}
		s.beginDirectoryLoad(dir, root, gen)
	}
}

// requestDirectory schedules a background directory read (GWB-003): the
// snapshot lands through guarded apply; render only ever reads cachedDirEntries.
func (s *Shell) requestDirectory(dir string) {
	if s.rightPanel.loadingDirs == nil {
		s.rightPanel.loadingDirs = make(map[string]bool)
	}
	if s.rightPanel.loadingDirs[dir] {
		return
	}
	s.rightPanel.loadingDirs[dir] = true
	root := s.rightPanel.currentRoot
	if s.win == nil {
		// Headless (tests): resolve synchronously so no real async lane
		// races the single-frame renderer. Production (win != nil) always
		// takes beginDirectoryLoad below — render never blocks on IO there.
		entries, err := filesview.ListDirect(dir, root)
		delete(s.rightPanel.loadingDirs, dir)
		if s.rightPanel.currentRoot != root {
			return
		}
		if err != nil {
			if s.rightPanel.dirErrors == nil {
				s.rightPanel.dirErrors = make(map[string]string)
			}
			s.rightPanel.dirErrors[dir] = tNow("Can't read folder")
			return
		}
		delete(s.rightPanel.dirErrors, dir)
		s.rightPanel.cachedDirEntries[dir] = entries
		return
	}
	// One generation per root, not per directory: expanding siblings
	// concurrently must not invalidate one another's completed reads.
	s.beginDirectoryLoad(dir, root, s.rightPanel.filesGen.Load())
}

// beginDirectoryLoad is the production lane: mark in-flight, read in the
// background, apply through the guarded UI update (GWB-003).
func (s *Shell) beginDirectoryLoad(dir, root string, gen uint64) {
	if s.rightPanel.loadingDirs == nil {
		s.rightPanel.loadingDirs = map[string]bool{}
	}
	s.rightPanel.loadingDirs[dir] = true
	go func() {
		entries, err := filesview.ListDirect(dir, root)
		s.applyGuarded(s.rightPanel.filesGen.Load, gen, func() {
			delete(s.rightPanel.loadingDirs, dir)
			// Apply only when root and directory context still match.
			if s.rightPanel.currentRoot != root {
				return
			}
			if err != nil {
				if s.rightPanel.dirErrors == nil {
					s.rightPanel.dirErrors = map[string]string{}
				}
				s.rightPanel.dirErrors[dir] = tNow("Can't read folder")
				return
			}
			delete(s.rightPanel.dirErrors, dir)
			s.rightPanel.cachedDirEntries[dir] = entries
		})
	}()
}

// requestIgnoreSet loads the git-owned ignored paths for the root once.
// The fixed-name set applies immediately; the git set merges in when the
// lookup lands. A non-repository settles with its error and no re-spam.
func (s *Shell) requestIgnoreSet() {
	st := &s.rightPanel
	root := st.currentRoot
	if root == "" || st.ignoredRoot == root {
		return
	}
	st.ignoredRoot = root
	gen := st.filesGen.Load()
	apply := func(paths []string) {
		if st.currentRoot != root || gen != st.filesGen.Load() {
			return
		}
		st.ignoredSet = filesview.NewIgnoreSet(paths)
		// The selection predates the set: an entry picked during the
		// lookup window may now be hidden — drop it (unless dirty) and clear the preview.
		if sel := st.selectedFilePath; sel != "" && !st.showIgnored && !s.fileDirty() {
			if rel, err := filepath.Rel(root, sel); err == nil {
				if st.ignoredSet.Ignored(filepath.Base(sel), rel) {
					st.selectedFilePath = ""
					s.clearNativeFilesPreview()
				}
			}
		}
	}
	if s.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		paths, err := filesview.GitIgnorePaths(ctx, root)
		if err == nil {
			apply(paths)
		}
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		paths, err := filesview.GitIgnorePaths(ctx, root)
		s.applyGuarded(s.rightPanel.filesGen.Load, gen, func() {
			if err != nil {
				return // keep the fixed-name set; never toast a probe failure
			}
			apply(paths)
		})
	}()
}

// filesIgnored reports whether the tree hides this entry (render-time only:
// pure lookups, no IO).
func (s *Shell) filesIgnored(e filesview.Entry) bool {
	if s.rightPanel.showIgnored {
		return false
	}
	return s.rightPanel.ignoredSet.Ignored(e.Name, e.RelPath)
}

type filesTreeRowKind uint8

const (
	filesTreeRowEntry filesTreeRowKind = iota
	filesTreeRowError
	filesTreeRowLoading
	filesTreeRowMuted
)

type filesTreeRow struct {
	kind     filesTreeRowKind
	level    int
	dir      string
	msg      string
	entry    filesview.Entry
	isDir    bool
	expanded bool
}

func (s *Shell) collectDirectoryRows(dir string, level int, rows *[]filesTreeRow, navRows *[]navRow, keyIdx map[string]int) {
	entries, ok := s.rightPanel.cachedDirEntries[dir]
	if !ok {
		if msg := s.rightPanel.dirErrors[dir]; msg != "" {
			*rows = append(*rows, filesTreeRow{kind: filesTreeRowError, level: level, dir: dir, msg: msg})
			return
		}
		s.requestDirectory(dir)
		if s.rightPanel.loadingDirs[dir] {
			*rows = append(*rows, filesTreeRow{kind: filesTreeRowLoading, level: level})
		}
		return
	}
	switch visible := countVisible(entries, func(e filesview.Entry) bool { return s.filesIgnored(e) }); {
	case len(entries) == 0:
		*rows = append(*rows, filesTreeRow{kind: filesTreeRowMuted, level: level, msg: tNow("Empty")})
		return
	case visible == 0:
		*rows = append(*rows, filesTreeRow{kind: filesTreeRowMuted, level: level, msg: tNow("Hidden by ignore rules")})
		return
	}
	for _, e := range entries {
		if s.filesIgnored(e) {
			continue
		}
		isDir := e.IsDir && !e.IsSymlink
		isExpanded := s.rightPanel.expandedDirs[e.Path]
		key := "file:" + e.Path
		keyIdx[key] = len(*rows)
		*rows = append(*rows, filesTreeRow{kind: filesTreeRowEntry, level: level, entry: e, isDir: isDir, expanded: isExpanded})
		*navRows = append(*navRows, navRow{
			Key: key, Level: level, Folder: isDir, Expanded: isExpanded,
			Pick: !isDir && (s.rightPanel.selectedFilePath == e.Path || s.rightPanel.located == e.Path),
		})
		if isDir && isExpanded {
			s.collectDirectoryRows(e.Path, level+1, rows, navRows, keyIdx)
		}
	}
}

// renderDirectoryList renders cached, filtered entries inside a virtualized
// ui.List so expanded repositories with thousands of files only build rows in
// view (GWB-003).
func (s *Shell) renderDirectoryList(c *ui.Context, root string) {
	var rows []filesTreeRow
	var navRows []navRow
	keyIdx := map[string]int{}
	s.collectDirectoryRows(root, 0, &rows, &navRows, keyIdx)
	if s.rightPanel.locateScroll != "" {
		if idx, ok := keyIdx["file:"+s.rightPanel.locateScroll]; ok {
			s.rightPanel.filesList.ScrollTo(idx, ui.Center)
			s.rightPanel.locateScroll = ""
		}
	}
	t := c.Theme()
	marks := s.filesChangeMarks()
	s.navVirtualList(c, &s.nav.files, &s.rightPanel.filesList, keysFiles, true, navRows, len(rows), func(key string) int {
		if idx, ok := keyIdx[key]; ok {
			return idx
		}
		return -1
	}, 4, sidebarGutter, 12, func(i int) {
		r := rows[i]
		switch r.kind {
		case filesTreeRowError:
			ui.Row(c).FillWidth().Padding(2, 0, 2, treeGlyphX(r.level)).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, r.msg).FontSize(Typography().Micro).TextColor(t.Warning).SingleLine()
				if sectionTextAction(c, T(c, "Retry"), T(c, "Try reading this folder again")).Clicked() {
					delete(s.rightPanel.dirErrors, r.dir)
					s.requestDirectory(r.dir)
				}
			})
		case filesTreeRowLoading:
			ui.Row(c).FillWidth().Padding(2, 0, 2, treeGlyphX(r.level)).Children(func() {
				ui.Spinner(c).Size(10, 10)
			})
		case filesTreeRowMuted:
			filesMutedRow(c, r.msg, r.level)
		case filesTreeRowEntry:
			e := r.entry
			glyph, kind := iconFile, "File"
			if r.isDir {
				glyph, kind = iconFolder, "Folder"
			}
			changed := marks.files[e.Path]
			dirHolds := r.isDir && marks.dirs[e.Path]
			unsaved := !r.isDir && e.Path == s.edit.path && s.fileDirty()
			_, clicked := s.sidebarTreeRow(c, sidebarTreeSpec{
				Key: "file:" + e.Path, Title: e.Name, Label: kind + " " + e.Name, Tooltip: e.Path, Level: r.level,
				Folder: r.isDir, Expanded: r.expanded, Glyph: glyph,
				Current: !r.isDir && s.rightPanel.selectedFilePath == e.Path, Dim: e.IsSymlink,
				Selected: !r.isDir && (s.rightPanel.selectedFilePath == e.Path || s.rightPanel.located == e.Path), Located: !r.isDir && s.rightPanel.located == e.Path, Flashing: !r.isDir && s.rightPanel.locateFlash == e.Path, TrailingOnDemand: changed == nil && !dirHolds && !unsaved, Motion: true,
				Nav:  &s.nav.files,
				Menu: func(m *ui.Menu) { s.filesRowMenu(m, e) },
				Trailing: func() {
					if unsaved {
						filesUnsavedDot(c)
					}
					if changed != nil {
						filesMark(c, changed)
						return
					}
					if dirHolds {
						filesDirDot(c)
						return
					}
					if !r.isDir && e.SizeBytes > 0 {
						ui.Text(c, filesview.FormatFileSize(e.SizeBytes)).
							Font(gdCodeFont()).FontSize(Typography().Micro).TextColor(t.TextMuted).Shrink(0)
					} else if e.IsSymlink {
						ui.Text(c, "→").Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Shrink(0)
					}
				},
			})
			if r.isDir {
				if clicked {
					s.rightPanel.expandedDirs[e.Path] = !r.expanded
					if !r.expanded {
						s.requestDirectory(e.Path)
					}
				}
			} else if clicked {
				s.openFilePreview(e.Path)
			}
		}
	})
}

// countVisible is a tiny filter counter so the empty states can distinguish
// a truly empty directory from one whose entries all hide.
func countVisible(entries []filesview.Entry, hidden func(filesview.Entry) bool) int {
	n := 0
	for _, e := range entries {
		if !hidden(e) {
			n++
		}
	}
	return n
}

// filesMutedRow is the tree's quiet single-line state ("Empty").
func filesMutedRow(c *ui.Context, text string, level int) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(2, 0, 2, treeGlyphX(level)).Children(func() {
		ui.Text(c, text).FontSize(Typography().Micro).TextColor(t.TextMuted)
	})
}

// copyToClipboard is shared by the dedicated Files page and other native views.
func (s *Shell) copyToClipboard(text string) { s.copyTextToClipboard(text) }
