package nativeui

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitService is the shell-side orchestration over solco-gitkit/gitworkbench: it
// owns the single Git cache, background lanes and presentation state. All
// mutable presentation state below is touched only on the UI update lane;
// background lanes deliver through guarded applies with operation-specific
// generations (P0-04): unrelated operations never cancel each other.
type gitService struct {
	runner *gitworkbench.Runner
	cache  *gitworkbench.Cache

	// fetchedAt is when the remotes were last fetched (the Fetch button's
	// tooltip says "Fetched …"); fetchedChecked throttles how often it is
	// re-read.
	fetchedAt      time.Time
	fetchedOK      bool
	fetchedChecked time.Time

	// Operation-specific async generations (P0-04).
	rootGen      atomic.Uint64
	snapshotGen  atomic.Uint64
	branchesGen  atomic.Uint64
	preflightGen atomic.Uint64
	gdLoadGen    atomic.Uint64
	graphGen     atomic.Uint64
	locateGen    atomic.Uint64
	sequencerGen atomic.Uint64

	// root binding: resolved repo root of the repository ("", not a repo).
	root             string
	rootBusy         bool
	rootResolvingCWD string
	rootOf           map[string]string // cwd -> resolved root; "" = confirmed not a repo
	rootCancel       context.CancelFunc

	// changes presentation
	snapshot       *gitworkbench.ChangesSnapshot
	refreshing     bool
	refreshPending bool

	// godiff-style review state (gd_*.go): per-file view state, the lazy
	// row model, find and j/k selection. All touched only on the UI lane.
	gdFiles     []*gdFile
	gdFilesFor  *gitworkbench.ChangesSnapshot
	gdRows      []gdRow
	gdRowsDirty bool
	gdList      ui.ListState
	gdCurrent   int
	gdSelFile   int
	gdSelHunk   int
	gdViewed    map[string]string // path -> fingerprint marked viewed
	gdHScroll   map[string]float32
	gdHover     gdHoverLine
	gdDrag      gdGutterDrag
	gdPick      gdLinePick // the changed lines picked in the gutter, for partial staging
	gdHostRef   ui.Handle  // the diff list's host, for its width in gdScrollSideways
	gdWordWrap  bool
	gdCharW     float32
	// find in diffs
	gdFinding    bool
	gdQuery      string
	gdMatches    []gdMatch
	gdMatch      int
	gdMatchesFor string
	// gdFileMatches marks the files holding a match of the find bar; those
	// show their lines even while collapsed.
	gdFileMatches map[int]bool

	// diff surface presentation
	splitLayout bool
	// collapsedDirs belongs to the changed-file tree, distinct from the Git refs tree.
	collapsedDirs map[string]bool

	// branches
	branches        []gitworkbench.Branch
	remoteBranches  []gitworkbench.RemoteBranch
	branchesLoading bool
	// refsRead is set once the first read of the references (branches, tags,
	// stashes, worktrees…) has returned for this root, successful or not.
	// Until then the sidebar says it is reading instead of listing five
	// sections at "0" that a beat later fill (2026-11-08).
	refsRead   bool
	branchBusy bool
	// upstream is the tracking state of the current branch (ahead/behind),
	// refreshed alongside the branches.
	upstream gitworkbench.UpstreamStatus
	// stashes lists the repository's stash entries for the branch menu.
	stashes        []gitworkbench.Stash
	stashesLoading bool
	// tags/worktrees are read once for the sidebar tree and its action popovers.
	tags      []gitworkbench.Tag
	worktrees []gitworkbench.Worktree
	// remotes (configured, even without fetched branches) and submodules feed
	// the Remotes dialog and the Submodules section.
	remotes    []gitworkbench.Remote
	submodules []gitworkbench.Submodule
	// commit history for the All Commits pane.
	commits        []gitworkbench.CommitInfo
	commitsLoading bool
	// graphLimit is the commits the graph window holds (0 = the default); it
	// widens when a located commit is older than the window.
	graphLimit int
	// commitTotal is how many commits the graph holds in all (Git's own count,
	// 0 = not read yet), so the list says "400 of 5,321" and means it.
	commitTotal int
	// commitView is the Commits list's projection (folds, graph lanes) of
	// commits, rebuilt only when the commits or the folds change.
	commitView *gitCommitView
	// Per-frame caches for the Commits pane and ref tree, keyed by backing
	// slice header + filter/sort inputs so steady frames allocate nothing.
	filteredCache struct {
		src   []gitworkbench.CommitInfo
		query string
		out   []gitworkbench.CommitInfo
		valid bool
	}
	sortedCache struct {
		src   []gitworkbench.CommitInfo
		by    tableSort
		out   []gitworkbench.CommitInfo
		valid bool
	}
	chipCache struct {
		stashes     []gitworkbench.Stash
		worktrees   []gitworkbench.Worktree
		branches    []gitworkbench.Branch
		hideStashes bool
		index       gitChipIndex
		valid       bool
	}
	hiddenCache struct {
		list  []string
		set   map[string]bool
		valid bool
	}
	localRefCache struct {
		src    []gitworkbench.Branch
		filter string
		roots  []*gitRefNode
		valid  bool
	}
	remoteRefCache struct {
		src    []gitworkbench.RemoteBranch
		filter string
		roots  []*gitRefNode
		valid  bool
	}
	tagRefCache struct {
		src    []gitworkbench.Tag
		filter string
		roots  []*gitRefNode
		valid  bool
	}
	// locateHash is a commit the Commits list must scroll to once it is a row;
	// flashHash is the one highlighted for a moment after that.
	locateHash string
	flashHash  string

	// gdSourceKind is what the review shows: the worktree's changes or one
	// commit's diff (the All Commits selection).
	source     gdSourceKind
	commitHash string
	commitSnap *gitworkbench.ChangesSnapshot
	// compare marks the commit review as "this commit against the working tree".
	compare bool
	// pairBase, with compare, makes the review "this commit against pairBase"
	// (the Compare the Two Commits menu item) instead of against the work tree.
	pairBase   string
	commitMeta *gitworkbench.CommitInfo
	// commitBody is the full message of the commit under review (subject,
	// blank line, body); read apart from the list, which keeps only subjects.
	commitBody string

	// Current Git sequencer facts are refreshed off the UI lane together with
	// branches. A conflict is repository state, not an ad hoc dialog flag.
	sequencer        gitworkbench.SequencerStatus
	sequencerChecked bool

	// explicit repository operations (stage/discard/stash/sync): the UI-level
	// busy flag keeps buttons single-shot; the Runner owns the real lock.
	opBusy   bool
	opName   string
	opCancel context.CancelFunc

	// commit fence
	preflight     *gitworkbench.CommitPreflight
	preflightSnap *gitworkbench.ChangesSnapshot
	committing    bool

	// meta owns the sidebar's per-repository facts cache (branch/±/files).
	meta *gitMetaService

	// lastActivationRefresh debounces window-activation refreshes: flyouts
	// and dialogs hand the key window back and forth, and each hand-back
	// looks like an activation.
	lastActivationRefresh time.Time

	// lastRefsPoll is when the references (branches, tags, graph…) were last
	// read, by any path; the beat re-reads them once refsPollEvery has passed.
	lastRefsPoll time.Time

	// lastQuietFetch is when a background fetch (the timer's or the focus's)
	// was last started, whatever came of it: an offline remote is tried once
	// per stale period, not at every focus. quietFetching keeps two from
	// running at once.
	lastQuietFetch time.Time
	quietFetching  bool

	// selected file for Changes↔Diff sync with oscillation guard
	revealPath  string
	revealAt    time.Time
	dirOpenedAt time.Time // when a Changes folder last opened: only then do new rows grow in
	// pendingReveal is a file a link named before the first read built the
	// cards; applyGitSnapshot scrolls to it once they exist.
	pendingReveal string
}

// gapExpansion is one expanded unchanged region: numbered context lines.
type gapExpansion struct {
	lines []gitworkbench.DiffLine
}

// newGitService builds the shell-side orchestration over
// solco-gitkit/gitworkbench.
func newGitService() *gitService {
	runner := &gitworkbench.Runner{Backend: gitBackend(), Journal: true, Commands: sharedCommandLog()}
	return &gitService{
		runner:        runner,
		cache:         gitworkbench.NewCache(runner),
		rootOf:        map[string]string{},
		collapsedDirs: map[string]bool{},
		gdViewed:      map[string]string{},
		gdHScroll:     map[string]float32{},
		gdFileMatches: map[int]bool{},
		gdSelFile:     -1,
		gdSelHunk:     -1,
		meta:          newGitMetaService(),
	}
}

// applyGuarded runs fn on the UI lane when the operation's generation is
// still current. Without a window (headless tests) background lanes drop
// their results — tests seed state directly and no render can race an inline
// application — unless a test installs uiApplyOverride to observe the real
// production apply path.
func (s *Shell) applyGuarded(current func() uint64, gen uint64, fn func()) {
	guarded := func() {
		if gen != current() {
			return
		}
		fn()
	}
	if s.uiApplyOverride != nil {
		s.uiApplyOverride(guarded)
		return
	}
	if s.win == nil {
		return
	}
	s.win.Update(guarded)
}

// applyOnUI runs fn on the UI lane without a generation guard (mutation
// completion paths own their busy flags instead). Same headless rule.
func (s *Shell) applyOnUI(fn func()) {
	if s.uiApplyOverride != nil {
		s.uiApplyOverride(fn)
		return
	}
	if s.win == nil {
		return
	}
	s.win.Update(fn)
}

// onUI marshals fn onto the window update lane; runs inline when no window
// exists (headless). Callers that must respect the drop-in-headless rule
// check s.win themselves before scheduling.
func (s *Shell) onUI(fn func()) {
	if s.win == nil {
		fn()
		return
	}
	s.win.Update(fn)
}

// syncGitContext rebinds the Git context to the front repository's
// root. A context change resets the diff/changes presentation (plan §6).
// The root cache distinguishes "not yet resolved" from a confirmed
// non-repository, so the first real repository always resolves (P0-03).
func (s *Shell) syncGitContext() {
	if s.git == nil {
		return
	}
	cwd := s.selectedTabCWD()
	if cwd == "" {
		if s.git.root != "" {
			s.git.root = ""
			s.resetGitContextState()
		}
		return
	}

	if root, known := s.git.rootOf[cwd]; known {
		if root == s.git.root {
			return
		}
		if s.git.rootCancel != nil {
			s.git.rootCancel()
			s.git.rootCancel = nil
		}
		s.git.rootBusy = false
		s.git.rootResolvingCWD = ""
		s.git.root = root
		s.resetGitContextState()
		if root != "" {
			s.ensureGitSnapshot(false)
			s.loadBranches()
		}
		return
	}

	// Not yet resolved. One in-flight resolution per cwd; switching cwd
	// cancels the obsolete resolution and starts a fresh one.
	if s.git.rootBusy && s.git.rootResolvingCWD == cwd {
		return
	}
	if s.git.rootCancel != nil {
		s.git.rootCancel()
		s.git.rootCancel = nil
	}
	s.git.rootBusy = true
	s.git.rootResolvingCWD = cwd
	if s.git.root != "" {
		s.git.root = ""
		s.resetGitContextState()
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.git.rootCancel = cancel
	gen := s.git.rootGen.Add(1)

	go func() {
		root, err := s.git.runner.ResolveRoot(ctx, cwd)
		if ctx.Err() != nil {
			return
		}
		s.applyGuarded(s.git.rootGen.Load, gen, func() {
			s.git.rootBusy = false
			s.git.rootResolvingCWD = ""
			if err != nil {
				// Not a repository (or Git missing): record the negative
				// result so the empty state is stable and quiet.
				if ge, ok := gitworkbench.GitError(err); !ok || ge.Class != gitworkbench.ErrNotARepo {
					slog.Debug("git root resolve failed", "err_class", gitErrClass(err))
				}
				s.git.rootOf[cwd] = ""
				if s.git.root == "" {
					return
				}
				s.git.root = ""
				s.resetGitContextState()
				return
			}
			s.git.rootOf[cwd] = root
			if s.selectedTabCWD() != cwd {
				return
			}
			s.git.root = root
			s.resetGitContextState()
			s.ensureGitSnapshot(false)
			s.loadBranches()
		})
	}()
}

// resetGitContextState clears transient presentation state on context change.
func (s *Shell) resetGitContextState() {
	s.git.snapshot = nil
	s.git.gdFiles = nil
	s.git.gdFilesFor = nil
	s.git.gdRows = nil
	s.git.gdRowsDirty = true
	s.git.gdList = ui.ListState{}
	s.git.gdCurrent = 0
	s.git.gdSelFile, s.git.gdSelHunk = -1, -1
	s.git.gdHScroll = map[string]float32{}
	s.git.gdFileMatches = map[int]bool{}
	s.git.gdFinding, s.git.gdQuery = false, ""
	s.git.gdMatches, s.git.gdMatchesFor = nil, ""
	s.git.gdMatch = 0
	s.git.branches = nil
	s.git.refsRead = false
	s.gitTreeClosed = make(map[string]bool)
	s.gitRefsFilter, s.gitRefsSearchOpen, s.gitRefsSelected = "", false, ""
	s.gitCommitFilter = ""
	s.clearCommitFilter()
	s.gitCommitFilesFilter = ""
	s.changesSearchOpen, s.gitCommitSearchOpen, s.gitCommitFilesSearchOpen = false, false, false
	s.gitQuickSubject, s.gitQuickBody, s.gitQuickAmend = "", "", false
	s.gitCommitBodyOpen = false
	s.git.remoteBranches = nil
	s.git.tags = nil
	s.git.worktrees = nil
	s.git.remotes, s.git.submodules = nil, nil
	s.git.stashes = nil
	s.git.commits, s.git.commitTotal = nil, 0
	s.commitCursorRelease()
	s.clearCommitChoice()
	s.clearPatchSelection()
	s.git.graphLimit, s.git.locateHash, s.git.flashHash = 0, "", ""
	s.git.source = gdSourceWorktree
	s.git.commitHash = ""
	s.git.commitSnap = nil
	s.git.commitMeta, s.git.commitBody = nil, ""
	s.branchFilter = ""
	s.branchMenuOpen = false
	s.gitConflictFilesExpanded = false
	s.git.sequencer = gitworkbench.SequencerStatus{}
	s.git.sequencerChecked = false
	s.git.preflight = nil
	s.git.preflightSnap = nil
	s.changesTree = nil
}

// repositoryContext derives the current RepositoryContextKey.
func (s *Shell) repositoryContext() RepositoryContextKey {
	root := ""
	if s.git != nil {
		root = s.git.root
	}
	return RepositoryContextKey{RepoRoot: root}
}

// gitRepoName returns the repository directory name for the header.
func (s *Shell) gitRepoName() string {
	if s.git == nil || s.git.root == "" {
		return ""
	}
	return filepath.Base(s.git.root)
}

// gitSnapshot returns the current change snapshot, if any.
func (s *Shell) gitSnapshot() *gitworkbench.ChangesSnapshot {
	if s.git == nil {
		return nil
	}
	return s.git.snapshot
}

// dirtyWorktree reports whether the current snapshot has any changes.
func (s *Shell) dirtyWorktree() bool {
	snap := s.gitSnapshot()
	return snap != nil && len(snap.Files) > 0
}

// selectedChangeFile returns the ChangeFile record for the diff selection.
func (s *Shell) selectedChangeFile() (gitworkbench.ChangeFile, bool) {
	if s.git == nil || s.git.snapshot == nil || s.surface.diff.SelectedPath == "" {
		return gitworkbench.ChangeFile{}, false
	}
	return s.git.snapshot.ByPath(s.surface.diff.SelectedPath)
}
