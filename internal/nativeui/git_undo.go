package nativeui

/**
 * [INPUT]: shell.go（git 状态、applyOnUI、pendingToast）、dialogs.go（openConfirm / runGitConfirm）、gitworkbench.Runner.PlanReplay / Replay
 * [OUTPUT]: requestReplay（预览 → 确认 → 执行的撤销 / 重做）、replayConfirmText（确认框的标题与说明）、runReplay
 * [POS]: 2026-11-12 决定第 (3) 条 Undo / Redo 的界面一侧：Repository 菜单的 Undo / Redo Git Action（⌥⌘Z / ⇧⌥⌘Z；⌘Z / ⇧⌘Z 是 Edit 菜单的文本撤销，框架把它当编辑命令交给有焦点的输入框，视图收不到那个键，所以不用）；确认框写明将被撤销的那一个动作，确认的是它的身份串，期间别的 Git 客户端动了 HEAD 就拒绝，不撤销用户没看过的东西
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

const (
	confirmUndo = "git-replay-undo"
	confirmRedo = "git-replay-redo"
)

// requestReplay reads what an undo (or redo) would do and asks first. The plan
// is read off the UI thread; nothing is changed until the user accepts.
func (s *Shell) requestReplay(redo bool) {
	if s.git == nil || s.git.root == "" || s.hasProtectedModal() {
		return
	}
	if s.git.opBusy {
		s.pendingToast = tNow("Another Git operation is still running.")
		return
	}
	s.closeTransientModals()
	s.gitMore.replayGen++
	gen := s.gitMore.replayGen
	root, verb := s.git.root, "undo"
	if redo {
		verb = "redo"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		plan, ok, err := s.git.runner.PlanReplay(ctx, root, redo)
		s.applyOnUI(func() {
			if s.git == nil || s.git.root != root || s.git.opBusy || s.hasProtectedModal() || s.gitMore.replayGen != gen {
				return
			}
			switch {
			case err != nil:
				s.openGitNotice(verb, err, nil, false)
			case !ok:
				s.pendingToast = tNowf("Nothing to {0}.", tNow(verb))
			default:
				title, message := replayConfirmText(plan)
				kind := confirmUndo
				if redo {
					kind = confirmRedo
				}
				s.openConfirm(kind, plan.Identity, title, message)
			}
		})
	}()
}

// replayConfirmText says which action the confirmation is about and what
// accepting it does to the branch and the working tree.
func replayConfirmText(plan gitworkbench.ReplayPlan) (title, message string) {
	short := func(hash string) string {
		if len(hash) > 7 {
			return hash[:7]
		}
		return hash
	}
	what := plan.Description
	if what == "" {
		what = string(plan.Kind)
	}
	switch {
	case !plan.Redo && plan.Kind == gitworkbench.ReplayCheckout:
		return tNow("Undo Checkout?"), tNowf("{0}\n\nSwitches back to {1}.", what, plan.From)
	case plan.Redo && plan.Kind == gitworkbench.ReplayCheckout:
		return tNow("Redo Checkout?"), tNowf("{0}\n\nSwitches to {1} again.", what, plan.To)
	case !plan.Redo && plan.Kind == gitworkbench.ReplayCommit:
		return tNow("Undo Commit, Reset or Pull?"), tNowf("{0}\n\nMoves the branch back to {1}. The changes it brought in stay staged.", what, short(plan.From))
	case plan.Redo && plan.Kind == gitworkbench.ReplayCommit:
		return tNow("Redo Commit, Reset or Pull?"), tNowf("{0}\n\nResets the branch to {1}. Edits to tracked files are set aside and put back.", what, short(plan.To))
	case !plan.Redo:
		return tNow("Undo Rebase?"), tNowf("Resets the branch to {0}, where it was before the rebase. Edits to tracked files are set aside and put back.", short(plan.From))
	default:
		return tNow("Redo Rebase?"), tNowf("Resets the branch to {0}, the result of the rebase. Edits to tracked files are set aside and put back.", short(plan.To))
	}
}

// runReplay is the accepted confirmation: it replays exactly the action the
// dialog named, or refuses when HEAD has moved since.
func (s *Shell) runReplay(redo bool, identity string) {
	name := "Undo"
	if redo {
		name = "Redo"
	}
	s.runGitOp(name, func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.Replay(ctx, root, redo, identity); err != nil {
			return "", err
		}
		return tNowf("{0} done", tNow(name)), nil
	})
}
