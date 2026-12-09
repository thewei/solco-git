package nativeui

/**
 * [INPUT]: 依赖 shell.go 的 Shell 与 git/files 状态、window.go 的 Window（标签条宿主）
 * [OUTPUT]: 对外提供 Shell.arrive（标签来到最前时对齐 Git 上下文）、pollGit（前台标签的后台刷新节拍）、commitDraftPresent/gitBusy（关闭确认读的两个事实）、revealFile（外部链接在 Files 里定位文件）、selectChangedFile（外部链接在 Changes 里选中改动文件，不跳到 Files；首读前到达的链接由 applyGitSnapshot 在首读落地后滚到该卡）、Close（标签关闭时放掉计时器与预览服务）
 * [POS]: 一个标签作为窗口成员的生命周期接缝；不含任何 Git 行为（那些在复制来的 git_*.go 里）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"path/filepath"
	"strings"
	"time"
)

// arrive aligns the repository's Git context when it comes to the front: the root is
// read, the snapshot refreshed when due, and the Auto-fetch timer armed.
func (s *Shell) arrive() {
	s.syncGitContext()
	s.ensureGitSnapshot(false)
	s.ensureAutoFetch()
}

// pollGit is the front repository's beat: the snapshot cache decides whether a
// background refresh is due, the references are re-read every refsPollEvery,
// and the Auto-fetch timer is re-armed once a repository has been read.
func (s *Shell) pollGit() {
	if s.git == nil || s.git.root == "" {
		return
	}
	s.ensureGitSnapshot(false)
	s.ensureAutoFetch()
	// The references and the commit graph ride the same beat, slower: the
	// snapshot cache covers the changes, nothing else would notice a branch or
	// a commit made in a terminal.
	if !s.gitBusy() && !s.git.branchesLoading && timeNow().Sub(s.git.lastRefsPoll) >= refsPollEvery {
		s.loadBranches()
		if s.currentView() == viewFiles {
			s.refreshFilesQuiet()
		}
	}
}

// commitDraftPresent reports a commit message being written: in the one
// Commit editor, or in the quick bar under the diff.
func (s *Shell) commitDraftPresent() bool {
	if s.surface.current() == RepositorySurfaceCommit &&
		(strings.TrimSpace(s.surface.commit.Subject) != "" || strings.TrimSpace(s.surface.commit.Body) != "") {
		return true
	}
	return strings.TrimSpace(s.gitQuickSubject) != "" || strings.TrimSpace(s.gitQuickBody) != ""
}

// gitBusy reports a Git operation still running in this repository.
func (s *Shell) gitBusy() bool {
	return s.git != nil && (s.git.opBusy || s.git.committing || s.git.branchBusy)
}

// revealFile opens a file in the Files view, expanding its folders in the
// tree. A path outside the repository is ignored.
func (s *Shell) revealFile(file string) { s.showFile(file, s.openFilePreview) }

// locateFile is revealFile that stops short of opening: Files in front, the
// folders above the file open, its row marked and scrolled into view, the file
// open on the right (if any) left as it is. A path outside the repository is
// ignored.
func (s *Shell) locateFile(file string) {
	s.showFile(file, func(abs string) {
		st := &s.rightPanel
		s.filesGit.changedOnly = false // the row must be in the tree
		s.filesSearch.query = ""
		st.located, st.locateScroll = abs, abs
		st.locateFlash = abs
		time.AfterFunc(gitFlashFor, func() {
			s.applyOnUI(func() {
				if st.locateFlash == abs {
					st.locateFlash = ""
				}
			})
		})
	})
}

// revealFileAt is revealFile landing on a line (0-based) and column.
func (s *Shell) revealFileAt(file string, line, col, length int) {
	s.showFile(file, func(abs string) { s.openFileAt(abs, line, col, length) })
}

// showFile switches to Files, opens the folders above file and hands the
// absolute path to open.
func (s *Shell) showFile(file string, open func(abs string)) {
	abs := file
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(s.dir, file)
	}
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return
	}
	s.setView(viewFiles)
	for dir := filepath.Dir(abs); dir != s.dir && strings.HasPrefix(dir, s.dir); dir = filepath.Dir(dir) {
		s.rightPanel.expandedDirs[dir] = true
	}
	open(abs)
}

// selectChangedFile picks a file on Changes the way a click on its row does:
// selected, its folders open, its card scrolled to the top. A path outside the
// repository, or one the loaded snapshot does not list as changed, selects
// nothing; with no snapshot read yet the path is kept and the first read drops
// it again when it is not changed (GWB-183).
func (s *Shell) selectChangedFile(file string) {
	rel := file
	if filepath.IsAbs(rel) {
		r, err := filepath.Rel(s.dir, rel)
		if err != nil {
			return
		}
		rel = r
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return
	}
	if snap := s.gitSnapshot(); snap != nil {
		if _, ok := snap.ByPath(rel); !ok {
			return
		}
	}
	s.openChanges(rel)
	s.revealDiffFile(rel)
	if s.gitSnapshot() == nil && s.git != nil {
		s.git.pendingReveal = rel // no cards yet: the first read scrolls to it
	}
}

// Close lets go of what the repository started: timers, in-flight operations,
// searches, preview windows/servers, embedded WebView, terminal, and LSP.
func (s *Shell) Close() {
	s.stopTermWatch()
	if s.gitMore.autoFetchTimer != nil {
		s.gitMore.autoFetchTimer.Stop()
		s.gitMore.autoFetchTimer = nil
	}
	if s.git != nil {
		if s.git.rootCancel != nil {
			s.git.rootCancel()
			s.git.rootCancel = nil
		}
		if s.git.opCancel != nil {
			s.git.opCancel()
			s.git.opCancel = nil
		}
	}
	if s.filesSearch.cancel != nil {
		s.filesSearch.cancel()
		s.filesSearch.cancel = nil
	}
	s.commitCursorRelease()
	s.dropFilesWebview()
	s.previews.CloseAll()
	s.closeStaticPreview()
	s.closeTerminal()
	s.lspClose()
	if t := s.edit.autoTimer; t != nil {
		t.Stop()
		s.edit.autoTimer = nil
	}
}

// refreshCurrent is ⌘R: re-read what the front view shows, and the remote's
// last-fetch time with it.
func (s *Shell) refreshCurrent() {
	if s.currentView() == viewFiles {
		s.refreshFiles()
	} else {
		s.refreshGitChanges()
	}
	s.checkFetchedAt(true)
}
