package nativeui

/**
 * [INPUT]: shell.go 的 Shell.wtRemove / git.runner / applyOnUI；solco-gitkit 的 InspectWorktreeRemoval、RemoveWorktreeAs；git_operations.go 的 runGitOp；MyGo 的 ui.AlertDialogWith（破坏性按钮不抢默认焦点）。
 * [OUTPUT]: openWorktreeRemove（先读这个 worktree 会丢什么，再开对话框）、worktreeRemoveDialog（干净：Remove；有改动：Stash & Remove（默认）/ Discard & Remove（破坏性））、worktreeRemovePrompt（对话框正文与按钮，纯函数，可测）。
 * [POS]: 取代 Remove Worktree 的通用确认框：旧框承诺 “Git refuses if it has uncommitted changes”，随后 Git 真的拒绝，用户只拿到一句 “use --force”。现在先预检，说清会丢什么，给一条可恢复的出路（stash，含未跟踪）；只有 Discard 会丢数据，且不是默认。
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// worktreeRemoveState is the open Remove Worktree dialog, bound to the
// repository it was opened for.
type worktreeRemoveState struct {
	open bool
	root string
	info gitworkbench.WorktreeRemoval
}

// worktreeRemoveFilesShown is how many changed files the dialog names.
const worktreeRemoveFilesShown = 5

// openWorktreeRemove reads what removing the work tree at path would lose and
// then opens the dialog; a read that fails is a toast, not a dialog.
func (s *Shell) openWorktreeRemove(path string) {
	if s.git == nil || s.git.root == "" || s.git.runner == nil {
		return
	}
	root, runner := s.git.root, s.git.runner
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		info, err := runner.InspectWorktreeRemoval(ctx, root, path)
		s.applyOnUI(func() {
			if s.git == nil || s.git.root != root {
				return
			}
			if err != nil {
				s.pendingToast = tNowf("Remove Worktree failed: {0}", gitFailureText(err))
				return
			}
			s.wtRemove = worktreeRemoveState{open: true, root: root, info: info}
		})
	}()
}

// worktreeRemovePrompt is the dialog's title, body and buttons for what a
// removal would lose. modes[i] is what button i does (Cancel is always 0).
func worktreeRemovePrompt(info gitworkbench.WorktreeRemoval) (title, message string, buttons []ui.AlertButton, modes []gitworkbench.WorktreeRemoveMode) {
	title = tNowf("Remove Worktree “{0}”?", filepath.Base(info.Path))
	var b strings.Builder
	b.WriteString(tNowf("Deletes the folder {0}.", info.Path))
	switch {
	case info.Detached && info.OnlyHere:
		b.WriteString("\n\n" + tNowf("It is detached at {0}, a commit no branch, remote or tag reaches. Once the folder is gone it can only be found in the reflog.", shortHash(info.Head)))
	case info.Detached:
		b.WriteString("\n\n" + tNowf("It is detached at {0}, which is already on a branch: no commit is lost.", shortHash(info.Head)))
	default:
		b.WriteString(" " + tNow("The branch it had checked out stays."))
	}
	buttons = []ui.AlertButton{{Label: tNow("Cancel")}}
	modes = []gitworkbench.WorktreeRemoveMode{gitworkbench.WorktreeRemoveClean}
	if !info.Dirty() {
		buttons = append(buttons, ui.AlertButton{Label: tNow("Remove")})
		modes = append(modes, gitworkbench.WorktreeRemoveClean)
		return title, b.String(), buttons, modes
	}
	b.WriteString("\n\n" + worktreeChangeSummary(info))
	b.WriteString("\n\n" + tNow("Stash saves all of them, untracked files included, in this repository's stash. Discard deletes them for good."))
	buttons = append(buttons, ui.AlertButton{Label: tNow("Stash & Remove")}, ui.AlertButton{Label: tNow("Discard & Remove"), Destructive: true})
	modes = append(modes, gitworkbench.WorktreeRemoveStash, gitworkbench.WorktreeRemoveDiscard)
	return title, b.String(), buttons, modes
}

// worktreeChangeSummary counts the uncommitted work and names the first files.
func worktreeChangeSummary(info gitworkbench.WorktreeRemoval) string {
	total := info.Modified + info.Untracked
	var parts []string
	if info.Modified > 0 {
		parts = append(parts, tNowf("{0} modified", itoa(info.Modified)))
	}
	if info.Untracked > 0 {
		parts = append(parts, tNowf("{0} untracked", itoa(info.Untracked)))
	}
	out := tNowf("It has {0:uncommitted change|uncommitted changes} ({1})", total, strings.Join(parts, ", "))
	if len(info.Files) == 0 {
		return out + "."
	}
	shown := info.Files
	if len(shown) > worktreeRemoveFilesShown {
		shown = shown[:worktreeRemoveFilesShown]
	}
	names := make([]string, len(shown))
	for i, f := range shown {
		names[i] = f.Path
	}
	out += ": " + strings.Join(names, ", ")
	if rest := total - len(shown); rest > 0 {
		out += tNowf(" and {0} more", itoa(rest))
	}
	return out + "."
}

// worktreeRemoveDialog draws the open dialog and runs the chosen removal.
func (s *Shell) worktreeRemoveDialog(c *ui.Context) {
	if !s.wtRemove.open {
		return
	}
	if s.git == nil || s.git.root != s.wtRemove.root {
		s.wtRemove = worktreeRemoveState{}
		return
	}
	title, message, buttons, modes := worktreeRemovePrompt(s.wtRemove.info)
	got := ui.AlertDialogWith(c, &s.wtRemove.open, title, message, buttons...)
	if got <= 0 || got >= len(modes) {
		return
	}
	info, mode := s.wtRemove.info, modes[got]
	s.wtRemove = worktreeRemoveState{}
	s.removeWorktree(info, mode)
}

// removeWorktree runs the removal as the one Git operation it is.
func (s *Shell) removeWorktree(info gitworkbench.WorktreeRemoval, mode gitworkbench.WorktreeRemoveMode) {
	s.runGitOp("Remove Worktree", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.RemoveWorktreeAs(ctx, root, info.Path, mode); err != nil {
			return "", err
		}
		name := filepath.Base(info.Path)
		if mode == gitworkbench.WorktreeRemoveStash && info.Dirty() {
			return tNowf("Stashed {0:change|changes} and removed worktree {1}", info.Modified+info.Untracked, name), nil
		}
		return tNowf("Removed worktree {0}", name), nil
	})
}
