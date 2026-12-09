package nativeui

/**
 * [INPUT]: git_operations.go 的 openConfirm / runGitOp、gitworkbench 的分支 / 提交 / sequencer 状态（s.git.*）
 * [OUTPUT]: 历史与分支类操作的确认入口（合并、变基、cherry-pick、revert、撤销提交、sequencer 继续 / 中止、删标签、加 worktree）：只负责检查前提并弹出确认；确认后的执行在 git_confirm_run.go
 * [POS]: 2026-12-09 从 git_operations.go 拆出（899 行 > 800）；"有仓库 / 目标不是当前分支 / 是完整哈希"三种开场检查收成 gitReady / gitOtherBranch / gitCommitTarget
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitReady is whether a repository is open: the check every operation starts
// with.
func (s *Shell) gitReady() bool { return s.git != nil && s.git.root != "" }

// gitOtherBranch is gitReady and a named branch that is not the one checked
// out (merging or rebasing onto itself is no operation).
func (s *Shell) gitOtherBranch(target string) bool {
	return s.gitReady() && target != "" && target != s.currentBranchName()
}

// gitCommitTarget is gitReady and an exact (not abbreviated) commit hash.
func (s *Shell) gitCommitTarget(hash string) bool {
	return s.gitReady() && gitworkbenchFullHash(hash)
}

// confirmMergeBranch only offers a non-rewriting, fast-forward-only merge.
// A divergent target cannot create a surprise merge commit through this path.
func (s *Shell) confirmMergeBranch(target string) {
	if !s.gitOtherBranch(target) {
		return
	}
	s.openConfirm("git-merge-ff", target, tNowf("Fast-Forward Merge “{0}”?", target),
		tNowf("Moves the current branch forward to {0}. Refused if the branches have diverged or the working tree is dirty.", target))
}

// openMergeDialog lets one branch-menu action explain both strategies
// before the user reaches a transaction confirmation.
func (s *Shell) openMergeDialog(target string) {
	if !s.gitOtherBranch(target) || s.git.opBusy || s.hasProtectedModal() {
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
	if !s.gitOtherBranch(target) {
		return
	}
	s.openConfirm("git-merge-no-ff", target, tNowf("Create Merge Commit With “{0}”?", target),
		tNowf("Merges {0} into the current branch. If files conflict, resolve them in Local Changes, then continue or abort.", target))
}

// confirmRebaseOnto replays the current branch on top of target. A rebase that
// stops on conflicts is cancelled by the Runner, so this confirm may promise
// that nothing is left half-done.
func (s *Shell) confirmRebaseOnto(target string) {
	if !s.gitOtherBranch(target) || s.git.opBusy {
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
	if !s.gitCommitTarget(cm.Hash) || s.git.opBusy {
		return
	}
	s.openConfirm("git-rebase-from", target+"\x00"+cm.Hash, tNowf("Move Commits Onto “{0}”?", target),
		tNowf("Replays the commits after “{0}” on top of {1} and rewrites them. That commit and everything before it are left out of this branch (Undo, ⌥⌘Z, brings them back). If anything conflicts, the rebase is cancelled and nothing changes. Requires a clean working tree.", cm.Subject, target))
}

func (s *Shell) confirmCherryPickCommit(hash, subject string) {
	if !s.gitCommitTarget(hash) {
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
	s.runGitStep("Continue "+string(kind), func(ctx context.Context, root string) error {
		return s.git.runner.FinishSequencer(ctx, root, kind, false)
	}, tNowf("Completed {0}", tNow(string(kind))))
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
	if !s.gitCommitTarget(hash) {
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
	s.runGitStep("Add Worktree", func(ctx context.Context, root string) error { return s.git.runner.AddWorktree(ctx, root, path) },
		tNowf("Worktree added at {0}", path))
}
