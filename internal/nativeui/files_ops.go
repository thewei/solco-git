package nativeui

import (
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/platform"
	"github.com/thewei/solco-gitkit/filesview"
)

// filesQuickLook opens macOS Quick Look on a file; a variable so a test can
// watch it instead of launching the viewer.
var filesQuickLook = func(path string) {
	if err := platform.QuickLook(path); err != nil {
		slog.Warn("quick look failed", "err_class", errClass(err))
	}
}

// filesNewFile opens the shared text dialog to create a file in dir (the
// tree root or a folder row's absolute path).
func (s *Shell) filesNewFile(dir string) {
	if s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.openTextDialog("files-new-file", dir, tNow("New File"), tNow("Name"), "")
	s.dialogAction = "Create"
}

// filesNewFolder opens the shared text dialog to create a folder in dir.
func (s *Shell) filesNewFolder(dir string) {
	if s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.openTextDialog("files-new-dir", dir, tNow("New Folder"), tNow("Name"), "")
	s.dialogAction = "Create"
}

// filesRename opens the shared text dialog renaming path in place.
func (s *Shell) filesRename(path, current string) {
	if s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.openTextDialog("files-rename", path, tNow("Rename"), tNow("Name"), current)
	s.dialogAction = "Rename"
}

// filesDelete routes through the shared destructive confirm; the confirm
// never default-focuses the destructive button (F69).
func (s *Shell) filesDelete(path string, isDir bool) {
	if s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	name := filepath.Base(path)
	message := tNow("The file will be permanently deleted.")
	if isDir {
		message = tNow("The folder and everything inside it will be permanently deleted.")
	}
	s.openConfirm("files-delete", path, tNowf("Delete “{0}”?", name), message)
}

// filesRowMenu is a tree row's right-click menu: creation inside folders,
// rename/delete, and the read-only helpers.
func (s *Shell) filesRowMenu(m *ui.Menu, e filesview.Entry) {
	isDir := e.IsDir && !e.IsSymlink
	if isDir {
		if m.Item(tNow("New File…")).Chosen() {
			s.filesNewFile(e.Path)
		}
		if m.Item(tNow("New Folder…")).Chosen() {
			s.filesNewFolder(e.Path)
		}
		m.Separator()
	}
	if m.Item(tNow("Rename…")).Chosen() {
		s.filesRename(e.Path, e.Name)
	}
	if m.Item(tNow("Delete…")).Chosen() {
		s.filesDelete(e.Path, isDir)
	}
	if rel := s.untrackedRel(e.Path); rel != "" && !isDir {
		s.ignoreMenuItems(m, rel)
	}
	m.Separator()
	s.filesPathItems(m, e.Path, !e.IsDir && !e.TargetDir)
}

// untrackedRel is the repository-relative path of an absolute one when the
// Git snapshot lists it as untracked, else "": a tracked or already ignored
// file has nothing to add to an ignore file.
func (s *Shell) untrackedRel(abs string) string {
	snap := s.gitSnapshot()
	if s.git == nil || snap == nil || s.git.root == "" {
		return ""
	}
	rel, err := filepath.Rel(s.git.root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	rel = filepath.ToSlash(rel)
	for _, f := range snap.Files {
		if f.Untracked && f.Path == rel {
			return rel
		}
	}
	return ""
}

// filesPathItems are the read-only helpers of one file or folder: Quick Look
// (a file has something to look at), Copy Path, Reveal in Finder. The tree
// row's right-click menu, the title bar's Actions menu (for the file open in
// the preview) and the right-click of the preview's body all show them from
// here.
func (s *Shell) filesPathItems(m *ui.Menu, path string, file bool) {
	if file && m.Item(tNow("Quick Look")).Chosen() {
		filesQuickLook(path)
	}
	if m.Item(tNow("Copy Path")).Chosen() {
		s.copyToClipboard(path)
	}
	if m.Item(tNow("Reveal in Finder")).Chosen() {
		s.openExternalPathParent(path)
	}
}

// filesDialogLive guards dialog submits: the Files dialogs render every
// frame regardless of route, so a dialog carried off /files (⌘[, ⌘K, tray)
// must not act on the frozen root. The git dialogs guard the same way by
// repository root.
func (s *Shell) filesDialogLive() bool {
	if !s.filesView {
		s.pendingToast = tNow("The Files view closed. Reopen the action there.")
		return false
	}
	return true
}

// runFilesMutation executes a dialog-backed create/rename. The dialog
// target (creation parent, renamed entry) is an absolute path captured when
// the dialog opened; it must still live under the tree root.
func (s *Shell) runFilesMutation(kind, target, value string) {
	root := s.rightPanel.currentRoot
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if !s.filesDialogLive() {
		return
	}
	if !s.filesTargetInRoot(target) {
		s.pendingToast = tNow("The folder changed. Try again in the new folder.")
		return
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return
	}
	switch kind {
	case "files-new-file":
		s.runFilesOp("create file", func() (string, error) {
			return filesview.CreateFile(root, rel, value)
		}, target, "")
	case "files-new-dir":
		s.runFilesOp("create folder", func() (string, error) {
			return filesview.CreateDir(root, rel, value)
		}, target, "")
	case "files-rename":
		if filepath.Base(target) == value {
			return // nothing to do; close quietly
		}
		if s.editUnder(target) && s.fileDirty() {
			s.pendingToast = tNowf("Save or discard the edits in “{0}” first.", filepath.Base(s.edit.path))
			return
		}
		parent := filepath.Dir(target)
		s.runFilesOp("rename", func() (string, error) {
			return filesview.Rename(root, rel, value)
		}, parent, target)
	}
}

// runFilesDelete executes a confirmed delete in the background — removing a
// large folder must not hold the UI lane.
func (s *Shell) runFilesDelete(target string) {
	if !s.filesDialogLive() {
		return
	}
	root := s.rightPanel.currentRoot
	if !s.filesTargetInRoot(target) {
		s.pendingToast = tNow("The folder changed. Try again in the new folder.")
		return
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return
	}
	if s.editUnder(target) && s.fileDirty() {
		s.pendingToast = tNowf("Save or discard the edits in “{0}” first.", filepath.Base(s.edit.path))
		return
	}
	name := filepath.Base(target)
	s.status = tNowf("Deleting “{0}”…", name)
	s.runFilesOp("delete", func() (string, error) {
		_, err := filesview.Delete(root, rel)
		return "", err // deleted: no path survives for the selection to follow
	}, filepath.Dir(target), target)
}

// filesTargetInRoot reports whether an absolute dialog target still sits
// under the tree root (literal containment; symlink guards live in the
// filesview domain).
func (s *Shell) filesTargetInRoot(target string) bool {
	root := s.rightPanel.currentRoot
	if root == "" || target == "" {
		return false
	}
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// runFilesOp is the single execution channel: run the domain operation off
// the UI lane, then invalidate caches, refresh the affected directory,
// migrate/clear the selection, and surface failures as a bounded toast.
// oldPath is set for rename (selection follows the new name) and delete
// (selection inside the removed path clears).
func (s *Shell) runFilesOp(op string, run func() (string, error), refreshDir, oldPath string) {
	root := s.rightPanel.currentRoot
	gen := s.rightPanel.filesGen.Load()
	apply := func(newPath string, err error) {
		// The status clears even when the tree moved on: the operation
		// finished (or was abandoned) either way.
		if strings.HasPrefix(s.status, "Deleting “") {
			s.status = ""
		}
		if gen != s.rightPanel.filesGen.Load() {
			return
		}
		if s.rightPanel.currentRoot != root {
			return // the tree moved on; nothing to refresh
		}
		if err != nil {
			slog.Warn("files op failed", "op", op, "err_class", errClass(err))
			s.pendingToast = err.Error()
			return
		}
		slog.Info("files op done", "op", op)
		s.migrateFilesSelection(oldPath, newPath)
		s.invalidateFilesTree(refreshDir, oldPath)
		s.filesSearchInvalidate()
		// The operation may have changed ignore semantics (a new
		// .gitignore, a now-matching *.log, a deleted ignore file):
		// re-arm the git lookup for the next render.
		s.rightPanel.ignoredRoot = ""
		s.requestDirectory(refreshDir)
	}
	if s.win == nil {
		// Headless (tests): run inline like requestDirectory.
		newPath, err := run()
		apply(newPath, err)
		return
	}
	go func() {
		newPath, err := run()
		s.applyOnWindow(func() { apply(newPath, err) })
	}()
}

// migrateFilesSelection keeps the preview coherent across mutations: a
// renamed selection follows its file and re-plans (a new extension can
// change its flavor and language); a selection inside a removed path
// clears. The preview bridge hears both.
func (s *Shell) migrateFilesSelection(oldPath, newPath string) {
	st := &s.rightPanel
	if st.selectedFilePath == "" || oldPath == "" {
		return
	}
	switch {
	case st.selectedFilePath == oldPath && newPath != "":
		st.selectedFilePath = newPath
		s.planFilePreview(newPath)
	case st.selectedFilePath == oldPath || strings.HasPrefix(st.selectedFilePath, oldPath+string(filepath.Separator)):
		st.selectedFilePath = ""
		s.clearNativeFilesPreview()
	}
}

// invalidateFilesTree drops cached snapshots under refreshDir and, for a
// removed/renamed-away path, every expanded or cached descendant.
func (s *Shell) invalidateFilesTree(dir, removed string) {
	st := &s.rightPanel
	delete(st.cachedDirEntries, dir)
	delete(st.dirErrors, dir)
	if removed == "" {
		return
	}
	prefix := removed + string(filepath.Separator)
	for path := range st.cachedDirEntries {
		if path == removed || strings.HasPrefix(path, prefix) {
			delete(st.cachedDirEntries, path)
		}
	}
	for path := range st.dirErrors {
		if path == removed || strings.HasPrefix(path, prefix) {
			delete(st.dirErrors, path)
		}
	}
	for path := range st.expandedDirs {
		if path == removed || strings.HasPrefix(path, prefix) {
			delete(st.expandedDirs, path)
		}
	}
}
