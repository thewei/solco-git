package nativeui

/**
 * [INPUT]: commit_review_cache.go 的 commitReaderFor / commitCache / commitLanded、gd_state.go 的 gdSetFiles、s.git 的审阅状态（source / commitHash / commitSnap / gdFiles …）
 * [OUTPUT]: 审阅来源的切换：reviewCommit / reviewCommitAs / compareTwoCommits 都走 reviewCommitVs（一个提交单看、与工作区比、与另一提交比），命中缓存同步显示，否则后台读后落地（showCommitParts）；reviewLocalChanges 回到工作树；resetReview 是换来源时清空审阅状态的唯一写法
 * [POS]: 2026-12-09 从 git_operations.go 拆出（899 行 > 800）；两处各写一遍的"清空审阅"收成 resetReview
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"github.com/egoist/mygo/ui"
)

// resetReview empties what the review shows, for a new source (a commit, a
// comparison, or the local changes): the snapshot and message, the file rows
// and their list, and the find state.
func (s *Shell) resetReview() {
	g := s.git
	g.commitSnap = nil
	g.commitMeta, g.commitBody = nil, ""
	g.gdFiles = nil
	g.gdFilesFor = nil
	g.gdRows = nil
	g.gdRowsDirty = true
	g.gdList = ui.ListState{}
	g.gdCurrent = 0
	g.gdFinding, g.gdQuery = false, ""
}

// reviewCommit switches the review to one commit's diff (All Commits).
func (s *Shell) reviewCommit(hash string) { s.reviewCommitAs(hash, false) }

// reviewCommitAs reads one commit's diff; compare reads it against the working
// tree instead (the commit's right-click "Compare to Local Changes").
func (s *Shell) reviewCommitAs(hash string, compare bool) {
	s.reviewCommitVs(hash, compare, "")
}

// compareTwoCommits reviews what changes from base to hash.
func (s *Shell) compareTwoCommits(base, hash string) {
	s.reviewCommitVs(hash, true, base)
}

// reviewCommitVs is the one review loader: the commit alone, against the
// work tree (compare), or against another commit (compare with a base).
func (s *Shell) reviewCommitVs(hash string, compare bool, base string) {
	if !s.gitReady() || hash == "" {
		return
	}
	if s.git.source == gdSourceCommit && s.git.commitHash == hash && s.git.compare == compare && s.git.pairBase == base {
		return
	}
	s.git.compare = compare
	s.git.pairBase = base
	if s.patch.commit != hash {
		s.clearPatchSelection()
	}
	root := s.git.root
	s.git.source = gdSourceCommit
	s.git.commitHash = hash
	s.gitCommitBodyOpen = false
	s.resetReview()
	s.git.gdSelFile, s.git.gdSelHunk = -1, -1
	s.git.gdMatches, s.git.gdMatchesFor = nil, ""
	s.git.gdHScroll = map[string]float32{}
	s.git.gdFileMatches = map[int]bool{}

	// Commits do not change: a plain review (not a comparison) read before is
	// shown at once, one being read ahead is waited for, and what the keyboard
	// will want next is read behind it.
	cacheable := !compare && base == ""
	if cacheable {
		if p, ok := s.commitCache.get(root, hash); ok {
			s.showCommitParts(hash, true, p)
			return
		}
		if s.commitCache.inflight[commitCacheKey(root, hash)] {
			s.prefetchAhead(hash)
			return // commitLanded shows it
		}
	}
	read := s.commitReaderFor(hash, compare, base)
	go func() {
		p := read(root, hash)
		s.applyOnUI(func() {
			if cacheable && p.err == nil && p.snap != nil {
				s.commitCache.put(root, hash, p) // kept even if the user has moved on
			}
			if s.git == nil || s.git.root != root || s.git.source != gdSourceCommit ||
				s.git.commitHash != hash || s.git.compare != compare || s.git.pairBase != base {
				return
			}
			s.showCommitParts(hash, cacheable, p)
		})
	}()
}

// showCommitParts puts a finished read on screen (or, for a failed one, says
// so and goes back to the local changes); a plain commit also starts the reads
// ahead.
func (s *Shell) showCommitParts(hash string, plain bool, p commitParts) {
	if p.err != nil {
		s.pendingToast = tNowf("Could not read commit: {0}", firstErrLine(p.err))
		s.reviewLocalChanges()
		return
	}
	s.git.commitSnap = p.snap
	s.git.commitMeta = p.meta
	s.git.commitBody = p.body
	s.gdSetFiles()
	if plain {
		s.prefetchAhead(hash)
	}
}

// reviewLocalChanges switches the review back to the worktree (and refreshes
// it, since it may have moved while a commit was up).
func (s *Shell) reviewLocalChanges() {
	if s.git == nil {
		return
	}
	// A commit-card Back or an operation fallback must switch both the
	// navigator and review source, not leave All Commits selected above
	// a mutable working-tree Diff.
	s.commitsMode = false
	if s.git.source == gdSourceWorktree {
		return
	}
	s.git.source = gdSourceWorktree
	s.git.compare = false
	s.git.pairBase = ""
	s.resetReview()
	s.ensureGitSnapshot(true)
}

// gdReviewingCommit reports whether the surface shows a commit's diff.
func (s *Shell) gdReviewingCommit() bool {
	return s.git != nil && s.git.source == gdSourceCommit
}
