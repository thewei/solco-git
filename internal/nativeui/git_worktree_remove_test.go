package nativeui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

/**
 * [INPUT]: git_worktree_remove.go、真实临时仓库（gitFixture）里的 detached worktree、headless ui.Tester 的点击
 * [OUTPUT]: Remove Worktree 的合同：干净的 worktree 直接 Remove；有改动（含未跟踪）先说清并默认 Stash & Remove，改动进 stash 且文件夹消失；Discard & Remove 才会丢改动；detached 的提交不在任何分支上时对话框要说出来
 * [POS]: 修的是 “Remove Worktree failed: … contains modified or untracked files, use --force to delete it”：旧框承诺 Git 会拒绝，随后 Git 真拒绝了，用户只拿到一句命令行报错
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

func TestWorktreeRemovePromptSaysWhatIsAtStake(t *testing.T) {
	head := strings.Repeat("a", 40)
	clean := gitworkbench.WorktreeRemoval{Path: "/tmp/cache/wt-commit", Head: head, Detached: true}
	title, msg, buttons, modes := worktreeRemovePrompt(clean)
	if title != "Remove Worktree “wt-commit”?" || !strings.Contains(msg, "no commit is lost") {
		t.Fatalf("clean, detached on a branch: %q / %q", title, msg)
	}
	if len(buttons) != 2 || buttons[1].Label != "Remove" || buttons[1].Destructive || modes[1] != gitworkbench.WorktreeRemoveClean {
		t.Fatalf("a clean work tree is Cancel + Remove: %+v %v", buttons, modes)
	}

	dirty := gitworkbench.WorktreeRemoval{
		Path: "/tmp/cache/wt-commit", Head: head, Detached: true, OnlyHere: true, Modified: 3, Untracked: 2,
		Files: []gitworkbench.WorktreeFileChange{{Status: "M", Path: "a.go"}, {Status: "M", Path: "b.go"}, {Status: "M", Path: "c.go"}, {Status: "U", Path: "n.txt"}, {Status: "U", Path: "log.txt"}},
	}
	_, msg, buttons, modes = worktreeRemovePrompt(dirty)
	for _, want := range []string{"5 uncommitted changes", "3 modified", "2 untracked", "a.go", "reflog", "Stash saves all of them"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if len(buttons) != 3 || buttons[0].Label != "Cancel" || buttons[1].Label != "Stash & Remove" || buttons[2].Label != "Discard & Remove" {
		t.Fatalf("a dirty work tree offers Cancel / Stash & Remove / Discard & Remove: %+v", buttons)
	}
	if buttons[1].Destructive || !buttons[2].Destructive {
		t.Fatal("only Discard is destructive (it must never take the default focus)")
	}
	if modes[1] != gitworkbench.WorktreeRemoveStash || modes[2] != gitworkbench.WorktreeRemoveDiscard {
		t.Fatalf("buttons map to the wrong modes: %v", modes)
	}

	many := dirty
	many.Modified, many.Untracked = 8, 0
	if _, msg, _, _ = worktreeRemovePrompt(many); !strings.Contains(msg, "and 3 more") {
		t.Errorf("only the first %d files are named:\n%s", worktreeRemoveFilesShown, msg)
	}
}

// detachedDirtyWorktree adds a detached linked work tree to the fixture with
// one edited file and one untracked file, as the report's wt-commit had.
func detachedDirtyWorktree(t *testing.T, root string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt-commit")
	gitRun(t, root, "worktree", "add", "--detach", wt)
	writeFile(t, filepath.Join(wt, "README.md"), "# demo\n\nedited in the checkout\n")
	writeFile(t, filepath.Join(wt, "notes.txt"), "todo\n")
	return wt
}

func linkedWorktreePath(t *testing.T, sh *Shell) string {
	t.Helper()
	list, err := sh.git.runner.ListWorktrees(context.Background(), sh.git.root)
	if err != nil || len(list) != 2 {
		t.Fatalf("want 2 work trees, got %+v (%v)", list, err)
	}
	return list[1].Path // Git reports the resolved path (macOS /private/var)
}

func TestRemovingADirtyWorktreeStashesItAndRemovesTheFolder(t *testing.T) {
	root := gitFixture(t, "wt-dirty")
	detachedDirtyWorktree(t, root)
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	wt := linkedWorktreePath(t, sh)

	sh.openWorktreeRemove(wt)
	pump.until(t, "the dialog opens after the read", func() bool { return sh.wtRemove.open })
	if info := sh.wtRemove.info; info.Modified != 1 || info.Untracked != 1 || info.OnlyHere {
		t.Fatalf("the dialog read the wrong state: %+v", info)
	}

	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)
	if err := tt.Click("Stash & Remove"); err != nil {
		t.Fatalf("the dirty dialog has no Stash & Remove button: %v", err)
	}
	pump.until(t, "the folder is removed", func() bool {
		settle(tt, pump, 1)
		_, err := os.Stat(wt)
		return err != nil
	})
	if sh.wtRemove.open {
		t.Fatal("the dialog must close once a choice is made")
	}
	if stash := gitRun(t, root, "stash", "list"); !strings.Contains(stash, "wt-commit") {
		t.Fatalf("the changes must be in a stash named after the work tree, got %q", stash)
	}
	if files := gitRun(t, root, "ls-tree", "-r", "--name-only", "stash@{0}^3"); !strings.Contains(files, "notes.txt") {
		t.Fatalf("the untracked file must be stashed too, got %q", files)
	}
}

func TestDiscardAndRemoveDeletesWithoutAStash(t *testing.T) {
	root := gitFixture(t, "wt-discard")
	detachedDirtyWorktree(t, root)
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	wt := linkedWorktreePath(t, sh)

	sh.openWorktreeRemove(wt)
	pump.until(t, "the dialog opens after the read", func() bool { return sh.wtRemove.open })
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)
	if err := tt.Click("Discard & Remove"); err != nil {
		t.Fatalf("the dirty dialog has no Discard & Remove button: %v", err)
	}
	pump.until(t, "the folder is removed", func() bool {
		settle(tt, pump, 1)
		_, err := os.Stat(wt)
		return err != nil
	})
	if stash := strings.TrimSpace(gitRun(t, root, "stash", "list")); stash != "" {
		t.Fatalf("discard must not stash, got %q", stash)
	}
}

func TestACleanDetachedWorktreeIsJustRemoved(t *testing.T) {
	root := gitFixture(t, "wt-clean")
	wt := filepath.Join(t.TempDir(), "wt-commit")
	gitRun(t, root, "worktree", "add", "--detach", wt)
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)

	sh.openWorktreeRemove(linkedWorktreePath(t, sh))
	pump.until(t, "the dialog opens after the read", func() bool { return sh.wtRemove.open })
	if sh.wtRemove.info.Dirty() {
		t.Fatalf("nothing changed in this work tree: %+v", sh.wtRemove.info)
	}
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)
	if err := tt.Click("Remove"); err != nil {
		t.Fatalf("the clean dialog has no Remove button: %v", err)
	}
	pump.until(t, "the folder is removed", func() bool {
		settle(tt, pump, 1)
		_, err := os.Stat(wt)
		return err != nil
	})
}
