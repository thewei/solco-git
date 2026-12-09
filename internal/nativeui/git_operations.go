package nativeui

/**
 * [INPUT]: gitworkbench.Runner 的工作树 / 远程 / 储藏操作、dialogs 的 openConfirm、applyOnUI（回 UI 线程）
 * [OUTPUT]: 工作树操作的唯一执行口（runGitOp / runGitNetworkOp / runGitStep：忙锁、未保存编辑的询问、可恢复点、失败文案与分类日志）以及暂存 / 取消暂存 / 丢弃 / 忽略 / 拉取 / 推送 / 储藏 / 删分支这些直接操作；历史与分支类确认见 git_branch_confirms.go，确认后的执行见 git_confirm_run.go，审阅来源切换见 git_review_load.go
 * [POS]: 2026-12-09 拆分后 410 行（原 899）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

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

// runGitStep is runGitOp for an operation that either fails or succeeds: do
// is the Git call, done the line the toast says after it.
func (s *Shell) runGitStep(name string, do func(ctx context.Context, root string) error, done string) {
	s.runGitOp(name, func(ctx context.Context, root string) (string, error) {
		if err := do(ctx, root); err != nil {
			return "", err
		}
		return done, nil
	})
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
	if !s.gitReady() {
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
	s.runGitStep("Stage", func(ctx context.Context, root string) error { return s.git.runner.Stage(ctx, root, paths) },
		tNowf("Staged {0:file|files}", len(paths)))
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
	s.runGitStep("Unstage", func(ctx context.Context, root string) error {
		return s.git.runner.Unstage(ctx, root, noHead, paths)
	}, tNowf("Unstaged {0:file|files}", len(paths)))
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
	s.runGitStep("Stash", func(ctx context.Context, root string) error { return s.git.runner.StashPush(ctx, root, "") },
		tNow("Changes stashed"))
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
	s.runGitStep("Stash Pop", func(ctx context.Context, root string) error { return s.git.runner.StashPop(ctx, root, ref) },
		tNow("Stash applied"))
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

// amendPrefill loads HEAD's message into the Commit surface for an amend.
func (s *Shell) amendPrefill() {
	if !s.gitReady() {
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
