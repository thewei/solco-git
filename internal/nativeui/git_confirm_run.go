package nativeui

/**
 * [INPUT]: git_operations.go 的 runGitOp / runGitStep（工作树操作的唯一执行口）、openConfirm 传来的 (kind, target)、gitworkbench.Runner 的各项写操作
 * [OUTPUT]: Shell.runGitConfirm：确认框点了确认之后，按 kind 执行对应的 Git 操作（kind 与 target 的约定由各 openConfirm 调用点决定，多个路径 / 多个字段用 \x00 与 \x01 分隔）
 * [POS]: 2026-12-09 从 git_operations.go 拆出（899 行 > 800）；"调一次 Runner、成功就说一句"的重复写法收成 runGitStep，表里每个 case 只剩操作本身与提示
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"strings"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

// runGitConfirm carries out a confirmed operation.
func (s *Shell) runGitConfirm(kind, target string) {
	var r *gitworkbench.Runner
	if s.git != nil {
		r = s.git.runner
	}
	step := func(name string, do func(ctx context.Context, root string) error, done string) {
		s.runGitStep(name, do, done)
	}
	switch kind {
	case "git-switch-branch":
		s.switchBranch(target)
	case "git-discard":
		paths := splitPathsTarget(target)
		step("Discard", func(ctx context.Context, root string) error { return r.Discard(ctx, root, paths) },
			tNowf("Discarded changes in {0:file|files}", len(paths)))
	case "git-delete-untracked":
		paths := splitPathsTarget(target)
		step("Delete", func(_ context.Context, root string) error { return r.DeleteUntracked(root, paths) },
			tNowf("Deleted {0:file|files}", len(paths)))
	case "git-discard-mixed":
		trackedPart, untrackedPart, _ := strings.Cut(target, "\x01")
		tracked, untracked := splitPathsTarget(trackedPart), splitPathsTarget(untrackedPart)
		step("Discard", func(ctx context.Context, root string) error {
			if len(tracked) > 0 {
				if err := r.Discard(ctx, root, tracked); err != nil {
					return err
				}
			}
			if len(untracked) > 0 {
				return r.DeleteUntracked(root, untracked)
			}
			return nil
		}, tNowf("Discarded {0:file|files} and deleted {1:file|files}", len(tracked), len(untracked)))
	case "git-delete-branch":
		step("Delete Branch", func(ctx context.Context, root string) error { return r.DeleteBranch(ctx, root, target) },
			tNowf("Deleted branch {0}", target))
	case "git-drop-stash":
		step("Drop Stash", func(ctx context.Context, root string) error { return r.StashDrop(ctx, root, target) },
			tNowf("Dropped {0}", target))
	case "git-merge-ff":
		step("Fast-forward Merge", func(ctx context.Context, root string) error { return r.MergeFastForward(ctx, root, target) },
			tNowf("Fast-forwarded current branch to {0}", target))
	case "git-merge-no-ff":
		step("Merge Commit", func(ctx context.Context, root string) error { return r.MergeNoFastForward(ctx, root, target) },
			tNowf("Merged branch {0}", target))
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
		step("Remove Remote", func(ctx context.Context, root string) error { return r.RemoveRemote(ctx, root, target) },
			tNowf("Removed remote {0}", target))
	case "git-rebase":
		step("Rebase", func(ctx context.Context, root string) error { return r.RebaseOnto(ctx, root, target) },
			tNowf("Rebased current branch onto {0}", target))
	case "git-fixup":
		step("Fixup Commit", func(ctx context.Context, root string) error { return r.CreateFixup(ctx, root, target) },
			tNowf("Created a fixup! commit for {0}", shortHash(target)))
	case "git-squash-fixups":
		s.runGitOp("Squash Fixups", func(ctx context.Context, root string) (string, error) {
			n, err := r.SquashFixups(ctx, root, target)
			if err != nil {
				return "", err
			}
			return tNowf("Folded {0:fixup commit|fixup commits}", n), nil
		})
	case "git-rebase-from":
		branch, hash, _ := strings.Cut(target, "\x00")
		step("Rebase", func(ctx context.Context, root string) error { return r.RebaseOntoFrom(ctx, root, branch, hash) },
			tNowf("Moved the commits after {0} onto {1}", shortHash(hash), branch))
	case "git-cherry-pick":
		step("Cherry-pick Commit", func(ctx context.Context, root string) error { return r.CherryPickCommit(ctx, root, target) },
			tNowf("Cherry-picked {0}", shortHash(target)))
	case "git-sequencer-abort":
		step("Abort "+target, func(ctx context.Context, root string) error {
			return r.FinishSequencer(ctx, root, gitworkbench.SequencerKind(target), true)
		}, tNowf("Aborted {0}", tNow(target)))
	case "git-revert-commit":
		step("Revert Commit", func(ctx context.Context, root string) error { return r.RevertCommit(ctx, root, target) },
			tNowf("Reverted commit {0}", shortHash(target)))
	case confirmUndo:
		s.runReplay(false, target)
	case confirmRedo:
		s.runReplay(true, target)
	case "git-undo-commit":
		step("Undo Commit", func(ctx context.Context, root string) error { return r.UndoLastCommit(ctx, root) },
			tNow("Last commit undone (changes kept staged)"))
	case "git-merge-squash":
		step("Squash Merge", func(ctx context.Context, root string) error { return r.MergeSquash(ctx, root, target) },
			tNowf("Squashed {0} into the working tree — review and Commit", target))
	case "git-checkout-detached":
		step("Check Out Commit", func(ctx context.Context, root string) error { return r.CheckoutDetached(ctx, root, target) },
			tNowf("HEAD is detached at {0}", shortHash(target)))
	case "git-restore-file":
		hash, path, _ := strings.Cut(target, "\x00")
		step("Restore File", func(ctx context.Context, root string) error { return r.RestoreFile(ctx, root, hash, path) },
			tNowf("Restored {0} from {1}", path, shortHash(hash)))
	case "git-delete-remote-tag":
		remote, name, _ := strings.Cut(target, "\x00")
		s.runGitNetworkOp("Delete Remote Tag", func(ctx context.Context, root string) (string, error) {
			if err := r.DeleteRemoteTag(ctx, root, remote, name); err != nil {
				return "", err
			}
			return tNowf("Deleted {0} on {1}", name, remote), nil
		})
	case "git-stash-clear":
		step("Drop All Stashes", func(ctx context.Context, root string) error { return r.StashClear(ctx, root) },
			tNow("Dropped all stashes"))
	case "git-remove-submodule":
		step("Remove Submodule", func(ctx context.Context, root string) error { return r.RemoveSubmodule(ctx, root, target) },
			tNowf("Removed submodule {0} — Commit to record it", target))
	case "git-delete-tag":
		step("Delete Tag", func(ctx context.Context, root string) error { return r.DeleteTag(ctx, root, target) },
			tNowf("Deleted tag {0}", target))
	}
}
