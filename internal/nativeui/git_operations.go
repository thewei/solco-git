package nativeui

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitOpTimeout bounds one working-tree operation.
const gitOpTimeout = gitworkbench.MutateTimeout

// gitNetworkTimeout bounds one explicit fetch/pull/push: the Runner's own
// network budget. The 30s working-tree budget must not parent these —
// Runner.run only tightens a parent deadline, never extends one — so the
// old shared 30s parent killed every push that took longer than half a
// minute, and large pushes could then never land again (each failure left
// the pile, and the payload, bigger).
const gitNetworkTimeout = gitworkbench.NetworkTimeout

// dirtySafeOps are the operations that never write a tracked file in the
// working tree (they move refs, remotes, the index or stash entries only), so
// unsaved edits need no question before them. Every other operation asks.
var dirtySafeOps = map[string]bool{
	"Fetch": true, "Push": true, "Push Tag": true, "Stage": true, "Unstage": true,
	"Set Upstream": true, "Unset Upstream": true, "Create Tag": true, "Delete Tag": true,
	"Delete Remote Tag": true, "Delete Remote Branch": true, "Delete Branch": true,
	"Rename Branch": true, "Rename Remote": true, "Remove Remote": true, "Add Remote": true,
	"Edit Remote": true, "Rename Stash": true, "Drop Stash": true, "Drop All Stashes": true,
	"Add Worktree": true, "Remove Worktree": true,
}

// recoverableOps are destructive operations backed by Recovery points; their
// completion toast offers a one-click Recovery… action.
var recoverableOps = map[string]bool{
	"Discard":          true,
	"Delete":           true,
	"Delete Branch":    true,
	"Drop Stash":       true,
	"Drop All Stashes": true,
}

// runGitOp runs one repository mutation off the UI lane and reports the
// outcome as a toast; successful ops refresh the snapshot.
func (s *Shell) runGitOp(name string, run func(ctx context.Context, root string) (string, error)) {
	s.runGitOpBudget(name, gitOpTimeout, run)
}

// runGitNetworkOp is runGitOp under the network budget, for Fetch/Pull/Push.
func (s *Shell) runGitNetworkOp(name string, run func(ctx context.Context, root string) (string, error)) {
	s.runGitOpBudget(name, gitNetworkTimeout, run)
}

func (s *Shell) runGitOpBudget(name string, budget time.Duration, run func(ctx context.Context, root string) (string, error)) {
	s.runGitOpFlow(name, budget, run, false)
}

// runGitOpFlow is the one runner. retried marks a run that already went
// through "Stash and reapply", whose refusal is not offered that way again.
func (s *Shell) runGitOpFlow(name string, budget time.Duration, run func(ctx context.Context, root string) (string, error), retried bool) {
	if s.git == nil || s.git.root == "" {
		return
	}
	// A Git write that may rewrite files in the working tree waits for the
	// open file's unsaved edits to be settled (2026-11-13 decision, rule 2).
	if !retried && !dirtySafeOps[name] && s.fileDirty() {
		s.guardDirty(strings.ToLower(tNow(name)), func() { s.runGitOpFlow(name, budget, run, retried) })
		return
	}
	if s.git.opBusy {
		// The buttons dim while an op runs, but a click can still land
		// (stale frame, menu entry). Swallowing it silently is what made
		// Push feel dead; say what is happening instead.
		s.pendingToast = tNow("Another Git operation is still running.")
		return
	}
	root := s.git.root
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	s.git.opBusy = true
	s.git.opName = name
	s.git.opCancel = cancel
	slog.Info("git op start", "op", name)
	go func() {
		defer cancel()
		started := time.Now()
		notice, err := run(ctx, root)
		var conflictPaths []string
		var mergePaused bool
		if err != nil && integrationOps[name] {
			probeCtx, probeCancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
			st, serr := s.git.runner.SequencerState(probeCtx, root)
			probeCancel()
			if serr == nil && st.Active() && st.Unmerged > 0 {
				conflictPaths, mergePaused = st.UnmergedPaths, true
			} else if ge, ok := gitworkbench.GitError(err); ok && len(ge.Paths) > 0 {
				conflictPaths = ge.Paths
			}
		}
		slog.Info("git op done", "op", name, "duration_ms", time.Since(started).Milliseconds(), "ok", err == nil, "err_class", gitErrClass(err))
		offerAutostash := !retried && autostashOps[name] && gitworkbench.LocalChangesBlocked(err)
		s.applyOnUI(func() {
			if s.git == nil || s.git.root != root {
				return
			}
			s.git.opBusy = false
			s.git.opName = ""
			s.git.opCancel = nil
			switch {
			case err != nil && errors.Is(err, context.Canceled):
				s.pendingToast = tNowf("{0} cancelled", tNow(name))
			case err != nil && offerAutostash && len(conflictPaths) == 0 && !mergePaused:
				// Local changes stand in the way: say so, and offer Fork's
				// "Stash and reapply" as the way through.
				s.openGitNotice(name, err, checkoutBlockedPaths(err), false)
				s.offerAutostash(name, budget, run)
			case err != nil && integrationOps[name]:
				s.openGitNotice(name, err, conflictPaths, mergePaused)
			case err != nil && checkoutOps[name] && len(checkoutBlockedPaths(err)) > 0:
				s.openGitNotice(name, err, checkoutBlockedPaths(err), false)
			case err != nil:
				s.pendingToast = tNowf("{0} failed: {1}", tNow(name), gitFailureText(err))
				// A raw git exit line tells a user nothing here; the one
				// refusal a sync button can produce on purpose deserves its
				// own sentence (device E2E 2026-11-03).
				if name == "Pull" && s.git.upstream.OK && s.git.upstream.Ahead > 0 && s.git.upstream.Behind > 0 {
					s.pendingToast = tNowf("Pull failed: local and {0} have diverged — merge or rebase first", s.git.upstream.Branch)
				}
				if name == "Revert Commit" || name == "Merge Commit" || name == "Cherry-pick Commit" {
					s.pendingToast += tNow(" If conflicts occurred, open Local Changes to resolve or abort the operation.")
				}
				// A failed Git mutation can leave MERGE_HEAD/REVERT_HEAD and
				// conflict markers: the re-read below shows them rather than a
				// stale clean state from before the attempted operation.
			case notice != "":
				s.pendingToast = notice
				if recoverableOps[name] {
					s.pendingToastAction = "Recovery…"
					s.pendingToastRun = s.openRecoverySheet
				}
			}
			s.git.cache.Invalidate(root)
			s.checkFetchedAt(true)
			s.git.preflight = nil
			s.ensureGitSnapshot(true)
			s.loadBranches()
		})
	}()
}

// gitErrClass names the coarse failure class for logs without echoing any
// stderr text (remote URLs and ref names stay out of the log).
func gitErrClass(err error) string {
	if err == nil {
		return ""
	}
	if ge, ok := gitworkbench.GitError(err); ok {
		return string(ge.Class)
	}
	return "error"
}

// gitFailureText is the one sentence a failed Git operation shows: Git's own
// reason read from its output (rejected, sign-in, network, remote hook …),
// else the domain's refusal text, else the first error line. "exit status 1"
// alone told a user nothing (device E2E 2026-11-03: Push "did not pass").
func gitFailureText(err error) string {
	if reason := gitworkbench.Explain(err); reason != "" {
		return reason
	}
	if ge, ok := gitworkbench.GitError(err); ok && ge.Stderr == "" {
		if inner := errors.Unwrap(ge); inner != nil {
			return strings.TrimSpace(inner.Error())
		}
	}
	return firstErrLine(err)
}

func firstErrLine(err error) string {
	line := err.Error()
	if i := strings.IndexByte(line, '\n'); i > 0 {
		line = line[:i]
	}
	if runes := []rune(line); len(runes) > 200 {
		line = string(runes[:200]) + "…"
	}
	return strings.TrimSpace(line)
}

// stageFiles moves the worktree changes of paths into the index.
func (s *Shell) stageFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	s.runGitOp("Stage", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.Stage(ctx, root, paths); err != nil {
			return "", err
		}
		return tNowf("Staged {0:file|files}", len(paths)), nil
	})
}

// ignoreItems is the LazyGit pair on an untracked file's menu: a rule in the
// repository's .gitignore, or one only this clone sees (info/exclude). A
// tracked file has neither: ignoring it would not untrack it.
func (s *Shell) ignoreItems(m *ui.Menu, cf *gitworkbench.ChangeFile) {
	if s.gdReviewingCommit() || !cf.Untracked {
		return
	}
	s.ignoreMenuItems(m, cf.Path)
}

// ignoreMenuItems are the two entries for one repository-relative path.
func (s *Shell) ignoreMenuItems(m *ui.Menu, rel string) {
	m.Separator()
	if m.Item(tNow("Add to .gitignore")).Chosen() {
		s.ignorePaths([]string{rel}, gitworkbench.IgnoreInRepository)
	}
	if m.Item(tNow("Add to .git/info/exclude")).Chosen() {
		s.ignorePaths([]string{rel}, gitworkbench.IgnoreLocally)
	}
}

func (s *Shell) ignorePaths(paths []string, scope gitworkbench.IgnoreScope) {
	where := ".gitignore"
	if scope == gitworkbench.IgnoreLocally {
		where = ".git/info/exclude"
	}
	s.runGitOp("Ignore", func(ctx context.Context, root string) (string, error) {
		n, err := s.git.runner.IgnorePaths(ctx, root, paths, scope)
		if err != nil {
			return "", err
		}
		s.applyOnUI(s.refreshFiles)
		if n == 0 {
			return tNowf("Already in {0}", where), nil
		}
		return tNowf("Added {0:file|files} to {1}", n, where), nil
	})
}

// unstageFiles moves the index changes of paths back to the worktree.
func (s *Shell) unstageFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	noHead := s.git.snapshot != nil && s.git.snapshot.NoHead
	s.runGitOp("Unstage", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.Unstage(ctx, root, noHead, paths); err != nil {
			return "", err
		}
		return tNowf("Unstaged {0:file|files}", len(paths)), nil
	})
}

// discardChanges throws away worktree changes after the confirm dialog.
// kind "git-discard" carries tracked paths, "git-delete-untracked" carries
// untracked files (deleted; both keep a recovery point, see git_recovery.go).
func (s *Shell) discardChanges(paths []string) {
	tracked, untracked := s.splitTrackedUntracked(paths)
	switch {
	case len(tracked) > 0 && len(untracked) > 0:
		s.openConfirm("git-discard-mixed", joinPathsTarget(tracked)+"\x01"+joinPathsTarget(untracked),
			tNowf("Discard {0:file|files} & Delete {1:file|files}?", len(tracked), len(untracked)),
			tNow("Tracked changes are discarded and untracked files are deleted. Solco Git keeps a recovery point: Repository ▸ Recovery… puts them back."))
	case len(tracked) > 0:
		s.openConfirm("git-discard", joinPathsTarget(tracked),
			tNowf("Discard Changes in {0:file|files}?", len(tracked)),
			tNow("Solco Git keeps a recovery point: Repository ▸ Recovery… puts the edits back."))
	case len(untracked) > 0:
		s.openConfirm("git-delete-untracked", joinPathsTarget(untracked),
			tNowf("Delete {0:file|files}?", len(untracked)),
			tNow("Solco Git keeps a recovery point: Repository ▸ Recovery… puts the files back."))
	}
}

func (s *Shell) fetchRepo() {
	s.runGitNetworkOp("Fetch", func(ctx context.Context, root string) (string, error) {
		remote := s.git.runner.DefaultRemote(ctx, root)
		if err := s.git.runner.Fetch(ctx, root, remote); err != nil {
			return "", err
		}
		return tNowf("Fetched {0}", remote), nil
	})
}

// pullRepo is the header Pull: fast-forward only. The branch's own upstream
// decides where it pulls from — the first remote and the same-named branch
// are only the guess for a branch that has none (pullWith).
func (s *Shell) pullRepo() { s.pullWith(gitworkbench.PullFastForward, "Pull") }

func (s *Shell) pushRepo() {
	s.runGitNetworkOp("Push", func(ctx context.Context, root string) (string, error) {
		remote := s.git.runner.DefaultRemote(ctx, root)
		branch := s.git.runner.CurrentBranch(ctx, root)
		if branch == "" {
			return "", errGitOp("detached HEAD: check out a branch first")
		}
		setUpstream := !s.git.upstream.OK
		theirs := branch
		if up := s.git.upstream; up.OK && up.Remote != "" {
			remote, theirs = up.Remote, up.Branch
		}
		if err := s.git.runner.PushTo(ctx, root, remote, branch, theirs, setUpstream); err != nil {
			return "", err
		}
		notice := tNowf("Pushed {0}/{1}", remote, theirs)
		if setUpstream {
			notice += tNow(" (tracking set)")
		}
		return notice, nil
	})
}

func (s *Shell) stashChanges() {
	s.runGitOp("Stash", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.StashPush(ctx, root, ""); err != nil {
			return "", err
		}
		return tNow("Changes stashed"), nil
	})
}

// stashMode stashes the staged changes only, or everything while the staged
// ones stay in place.
func (s *Shell) stashMode(mode gitworkbench.StashMode) {
	s.runGitOp("Stash", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.StashPushMode(ctx, root, mode, ""); err != nil {
			return "", err
		}
		if mode == gitworkbench.StashStaged {
			return tNow("Staged changes stashed"), nil
		}
		return tNow("Changes stashed; the staged ones stay"), nil
	})
}

func (s *Shell) popStash(ref string) {
	s.runGitOp("Stash Pop", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.StashPop(ctx, root, ref); err != nil {
			return "", err
		}
		return tNow("Stash applied"), nil
	})
}

func (s *Shell) dropStash(ref string) {
	name := ref
	for _, st := range s.git.stashes {
		if st.Ref == ref {
			name = stashTitle(st.Subject)
		}
	}
	s.openConfirm("git-drop-stash", ref, tNowf("Delete Stash “{0}”?", name),
		tNow("Solco Git keeps a recovery point: Repository ▸ Recovery… puts the stash back."))
}

func (s *Shell) deleteBranch(name string) {
	s.openConfirm("git-delete-branch", name, tNowf("Delete Branch “{0}”?", name),
		tNow("Git refuses if it has unmerged commits. Repository ▸ Recovery… can make the branch again."))
}

// confirmMergeBranch only offers a non-rewriting, fast-forward-only merge.
// A divergent target cannot create a surprise merge commit through this path.
func (s *Shell) confirmMergeBranch(target string) {
	if s.git == nil || s.git.root == "" || target == "" || target == s.currentBranchName() {
		return
	}
	s.openConfirm("git-merge-ff", target, tNowf("Fast-Forward Merge “{0}”?", target),
		tNowf("Moves the current branch forward to {0}. Refused if the branches have diverged or the working tree is dirty.", target))
}

// openMergeDialog lets one branch-menu action explain both strategies
// before the user reaches a transaction confirmation.
func (s *Shell) openMergeDialog(target string) {
	if s.git == nil || s.git.root == "" || target == "" || target == s.currentBranchName() || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.mergeTarget = target
	s.mergeRepoRoot = s.git.root
	s.mergeStrategy = 0
	s.mergeDialogOpen = true
}

// confirmMergeNoFFBranch is separate from the original safe FF-only path.
// This operation may leave conflicts; Local Changes exposes resolution.
func (s *Shell) confirmMergeNoFFBranch(target string) {
	if s.git == nil || s.git.root == "" || target == "" || target == s.currentBranchName() {
		return
	}
	s.openConfirm("git-merge-no-ff", target, tNowf("Create Merge Commit With “{0}”?", target),
		tNowf("Merges {0} into the current branch. If files conflict, resolve them in Local Changes, then continue or abort.", target))
}

// confirmRebaseOnto replays the current branch on top of target. A rebase that
// stops on conflicts is cancelled by the Runner, so this confirm may promise
// that nothing is left half-done.
func (s *Shell) confirmRebaseOnto(target string) {
	if s.git == nil || s.git.root == "" || target == "" || target == s.currentBranchName() || s.git.opBusy {
		return
	}
	s.openConfirm("git-rebase", target, tNowf("Rebase Current Branch Onto “{0}”?", target),
		tNowf("Replays the current branch's commits on top of {0} and rewrites them. If anything conflicts, the rebase is cancelled and nothing changes. Requires a clean working tree.", target))
}

// rebaseFromMenu is the three-argument rebase (`--onto target commit`): the
// commits after this one move onto another local branch; this commit and
// everything before it are left out of the branch.
func (s *Shell) rebaseFromMenu(m *ui.Menu, cm gitworkbench.CommitInfo) {
	cur := s.currentBranchName()
	var targets []string
	for _, b := range s.git.branches {
		if !b.Current && b.Name != cur {
			targets = append(targets, b.Name)
		}
	}
	m.Submenu(tNow("Move Commits After This Onto"), func(sub *ui.Menu) {
		if len(targets) == 0 {
			sub.Item(tNow("No other local branch")).Disabled(true)
		}
		for _, name := range targets {
			if sub.Item(name + "…").Disabled(s.git.opBusy).Chosen() {
				s.confirmRebaseFrom(name, cm)
			}
		}
	})
}

func (s *Shell) confirmRebaseFrom(target string, cm gitworkbench.CommitInfo) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || !gitworkbenchFullHash(cm.Hash) {
		return
	}
	s.openConfirm("git-rebase-from", target+"\x00"+cm.Hash, tNowf("Move Commits Onto “{0}”?", target),
		tNowf("Replays the commits after “{0}” on top of {1} and rewrites them. That commit and everything before it are left out of this branch (Undo, ⌥⌘Z, brings them back). If anything conflicts, the rebase is cancelled and nothing changes. Requires a clean working tree.", cm.Subject, target))
}

func (s *Shell) confirmCherryPickCommit(hash, subject string) {
	if s.git == nil || s.git.root == "" || !gitworkbenchFullHash(hash) {
		return
	}
	s.openConfirm("git-cherry-pick", hash, tNow("Cherry-pick Commit?"),
		tNowf("Applies {0} to the current branch. Requires a clean working tree.", subject))
}

func (s *Shell) continueSequencer() {
	if s.git == nil || !s.git.sequencerChecked || s.git.sequencer.Unmerged != 0 {
		return
	}
	kind := s.git.sequencer.Kind
	if kind == gitworkbench.SequencerNone || kind == gitworkbench.SequencerUnsupported {
		return
	}
	s.runGitOp("Continue "+string(kind), func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.FinishSequencer(ctx, root, kind, false); err != nil {
			return "", err
		}
		return tNowf("Completed {0}", tNow(string(kind))), nil
	})
}

// sequencerTitle capitalizes the sequencer kind for the confirm title, so
// dialog titles share the Title Case of the confirm family (F158).
func sequencerTitle(kind gitworkbench.SequencerKind) string {
	if kind == "" {
		return ""
	}
	s := string(kind)
	return strings.ToUpper(s[:1]) + s[1:]
}

func (s *Shell) confirmAbortSequencer() {
	if s.git == nil || !s.git.sequencerChecked {
		return
	}
	kind := s.git.sequencer.Kind
	if kind == gitworkbench.SequencerNone || kind == gitworkbench.SequencerUnsupported {
		return
	}
	s.openConfirm("git-sequencer-abort", string(kind), tNowf("Abort {0}?", tNow(sequencerTitle(kind))),
		tNow("Returns to the state before the operation. Edits made while resolving conflicts are lost."))
}

func (s *Shell) confirmRevertCommit(hash, subject string) {
	if s.git == nil || s.git.root == "" || !gitworkbenchFullHash(hash) {
		return
	}
	s.openConfirm("git-revert-commit", hash, tNow("Revert Commit?"),
		tNowf("Creates a commit that reverses: {0}. Requires a clean working tree.", subject))
}

// gitworkbenchFullHash keeps the UI's command identity exact, not the
// abbreviated display hash. The domain layer revalidates independently.
func gitworkbenchFullHash(hash string) bool {
	if len(hash) != 40 && len(hash) != 64 {
		return false
	}
	for _, ch := range hash {
		if ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F' {
			continue
		}
		return false
	}
	return true
}

func (s *Shell) undoLastCommit() {
	s.openConfirm("git-undo-commit", "", tNow("Undo Last Commit?"),
		tNow("Its changes stay staged. Nothing is discarded."))
}

// deleteTagConfirm removes a tag after confirmation.
func (s *Shell) deleteTagConfirm(name string) {
	s.openConfirm("git-delete-tag", name, tNowf("Delete Tag “{0}”?", name),
		tNow("Commits are not affected."))
}

// addWorktree checks out a new work tree at an absolute path.
func (s *Shell) addWorktree(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	s.runGitOp("Add Worktree", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.AddWorktree(ctx, root, path); err != nil {
			return "", err
		}
		return tNowf("Worktree added at {0}", path), nil
	})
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
	if s.git == nil || s.git.root == "" || hash == "" {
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
	s.git.commitSnap = nil
	s.git.commitMeta, s.git.commitBody = nil, ""
	s.git.gdFiles = nil
	s.git.gdFilesFor = nil
	s.git.gdRows = nil
	s.git.gdRowsDirty = true
	s.git.gdList = ui.ListState{}
	s.git.gdCurrent = 0
	s.git.gdSelFile, s.git.gdSelHunk = -1, -1
	s.git.gdFinding, s.git.gdQuery = false, ""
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
	s.git.commitSnap = nil
	s.git.commitMeta, s.git.commitBody = nil, ""
	s.git.gdFiles = nil
	s.git.gdFilesFor = nil
	s.git.gdRows = nil
	s.git.gdRowsDirty = true
	s.git.gdList = ui.ListState{}
	s.git.gdCurrent = 0
	s.git.gdFinding, s.git.gdQuery = false, ""
	s.ensureGitSnapshot(true)
}

// gdReviewingCommit reports whether the surface shows a commit's diff.
func (s *Shell) gdReviewingCommit() bool {
	return s.git != nil && s.git.source == gdSourceCommit
}

func (s *Shell) runGitConfirm(kind, target string) {
	switch kind {
	case "git-switch-branch":
		s.switchBranch(target)
	case "git-discard":
		s.runGitOp("Discard", func(ctx context.Context, root string) (string, error) {
			paths := splitPathsTarget(target)
			if err := s.git.runner.Discard(ctx, root, paths); err != nil {
				return "", err
			}
			return tNowf("Discarded changes in {0:file|files}", len(paths)), nil
		})
	case "git-delete-untracked":
		s.runGitOp("Delete", func(ctx context.Context, root string) (string, error) {
			paths := splitPathsTarget(target)
			if err := s.git.runner.DeleteUntracked(root, paths); err != nil {
				return "", err
			}
			return tNowf("Deleted {0:file|files}", len(paths)), nil
		})
	case "git-discard-mixed":
		trackedPart, untrackedPart, _ := strings.Cut(target, "\x01")
		tracked := splitPathsTarget(trackedPart)
		untracked := splitPathsTarget(untrackedPart)
		s.runGitOp("Discard", func(ctx context.Context, root string) (string, error) {
			if len(tracked) > 0 {
				if err := s.git.runner.Discard(ctx, root, tracked); err != nil {
					return "", err
				}
			}
			if len(untracked) > 0 {
				if err := s.git.runner.DeleteUntracked(root, untracked); err != nil {
					return "", err
				}
			}
			return tNowf("Discarded {0:file|files} and deleted {1:file|files}", len(tracked), len(untracked)), nil
		})
	case "git-delete-branch":
		s.runGitOp("Delete Branch", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.DeleteBranch(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Deleted branch {0}", target), nil
		})
	case "git-drop-stash":
		s.runGitOp("Drop Stash", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.StashDrop(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Dropped {0}", target), nil
		})
	case "git-merge-ff":
		s.runGitOp("Fast-forward Merge", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.MergeFastForward(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Fast-forwarded current branch to {0}", target), nil
		})
	case "git-merge-no-ff":
		s.runGitOp("Merge Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.MergeNoFastForward(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Merged branch {0}", target), nil
		})
	case "git-checkout-remote":
		s.runCheckoutRemote(target)
	case "git-delete-remote-branch":
		s.runDeleteRemoteBranch(target)
	case "git-reset-soft":
		s.runReset(target, gitworkbench.ResetSoft)
	case "git-reset-mixed":
		s.runReset(target, gitworkbench.ResetMixed)
	case "git-reset-hard":
		s.runReset(target, gitworkbench.ResetHard)
	case "git-remove-remote":
		s.runGitOp("Remove Remote", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RemoveRemote(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Removed remote {0}", target), nil
		})
	case "git-rebase":
		s.runGitOp("Rebase", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RebaseOnto(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Rebased current branch onto {0}", target), nil
		})
	case "git-fixup":
		s.runGitOp("Fixup Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.CreateFixup(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Created a fixup! commit for {0}", shortHash(target)), nil
		})
	case "git-squash-fixups":
		s.runGitOp("Squash Fixups", func(ctx context.Context, root string) (string, error) {
			n, err := s.git.runner.SquashFixups(ctx, root, target)
			if err != nil {
				return "", err
			}
			return tNowf("Folded {0:fixup commit|fixup commits}", n), nil
		})
	case "git-rebase-from":
		branch, hash, _ := strings.Cut(target, "\x00")
		s.runGitOp("Rebase", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RebaseOntoFrom(ctx, root, branch, hash); err != nil {
				return "", err
			}
			return tNowf("Moved the commits after {0} onto {1}", shortHash(hash), branch), nil
		})
	case "git-cherry-pick":
		s.runGitOp("Cherry-pick Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.CherryPickCommit(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Cherry-picked {0}", shortHash(target)), nil
		})
	case "git-sequencer-abort":
		s.runGitOp("Abort "+target, func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.FinishSequencer(ctx, root, gitworkbench.SequencerKind(target), true); err != nil {
				return "", err
			}
			return tNowf("Aborted {0}", tNow(target)), nil
		})
	case "git-revert-commit":
		s.runGitOp("Revert Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RevertCommit(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Reverted commit {0}", shortHash(target)), nil
		})
	case confirmUndo:
		s.runReplay(false, target)
	case confirmRedo:
		s.runReplay(true, target)
	case "git-undo-commit":
		s.runGitOp("Undo Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.UndoLastCommit(ctx, root); err != nil {
				return "", err
			}
			return tNow("Last commit undone (changes kept staged)"), nil
		})
	case "git-merge-squash":
		s.runGitOp("Squash Merge", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.MergeSquash(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Squashed {0} into the working tree — review and Commit", target), nil
		})
	case "git-checkout-detached":
		s.runGitOp("Check Out Commit", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.CheckoutDetached(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("HEAD is detached at {0}", shortHash(target)), nil
		})
	case "git-restore-file":
		hash, path, _ := strings.Cut(target, "\x00")
		s.runGitOp("Restore File", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RestoreFile(ctx, root, hash, path); err != nil {
				return "", err
			}
			return tNowf("Restored {0} from {1}", path, shortHash(hash)), nil
		})
	case "git-delete-remote-tag":
		remote, name, _ := strings.Cut(target, "\x00")
		s.runGitNetworkOp("Delete Remote Tag", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.DeleteRemoteTag(ctx, root, remote, name); err != nil {
				return "", err
			}
			return tNowf("Deleted {0} on {1}", name, remote), nil
		})
	case "git-stash-clear":
		s.runGitOp("Drop All Stashes", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.StashClear(ctx, root); err != nil {
				return "", err
			}
			return tNow("Dropped all stashes"), nil
		})
	case "git-remove-submodule":
		s.runGitOp("Remove Submodule", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.RemoveSubmodule(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Removed submodule {0} — Commit to record it", target), nil
		})
	case "git-delete-tag":
		s.runGitOp("Delete Tag", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.DeleteTag(ctx, root, target); err != nil {
				return "", err
			}
			return tNowf("Deleted tag {0}", target), nil
		})
	}
}

// amendPrefill loads HEAD's message into the Commit surface for an amend.
func (s *Shell) amendPrefill() {
	if s.git == nil || s.git.root == "" {
		return
	}
	root := s.git.root
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		subject, body, err := s.git.runner.LastCommitMessage(ctx, root)
		s.applyOnUI(func() {
			if err != nil || s.git == nil || s.git.root != root {
				return
			}
			if strings.TrimSpace(s.surface.commit.Subject) == "" {
				s.surface.commit.Subject = subject
			}
			if strings.TrimSpace(s.surface.commit.Body) == "" {
				s.surface.commit.Body = body
			}
		})
	}()
}

// pluralFiles writes "1 file" / "N files": the one way a file count is spelled.
func pluralFiles(n int) string { return tNowf("{0:file|files}", n) }

// splitTrackedUntracked sorts paths by their snapshot status: untracked
// files delete from disk, tracked ones restore from HEAD.
func (s *Shell) splitTrackedUntracked(paths []string) (tracked, untracked []string) {
	for _, p := range paths {
		if cf, ok := s.selectedChangeFileInfo(p); ok && cf.Untracked {
			untracked = append(untracked, p)
		} else {
			tracked = append(tracked, p)
		}
	}
	return tracked, untracked
}

func joinPathsTarget(paths []string) string { return strings.Join(paths, "\x00") }

func splitPathsTarget(target string) []string {
	return strings.Split(target, "\x00")
}

type errGitOp string

func (e errGitOp) Error() string { return string(e) }
