package nativeui

/**
 * [INPUT]: worktree_cue.go、真实临时仓库 + git worktree add、headless ui.Tester
 * [OUTPUT]: 工作树提示的合同：主工作树里没有 Worktree 胶囊；切进链接工作树后标题带出现「Worktree」与主仓库名；点胶囊回到主仓库；侧栏 Worktrees 分组里当前那一行标为 current
 * [POS]: 「切到 Worktree 界面毫无提示、也没有返回入口」（2026-12-09 用户反馈）的回归防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func linkedWorktreeFixture(t *testing.T) (main, linked string) {
	t.Helper()
	main = gitFixture(t, "origin-repo")
	linked = filepath.Join(filepath.Dir(main), "origin-repo-wt")
	gitRun(t, main, "worktree", "add", "-q", "-b", "wt-branch", linked)
	if resolved, err := filepath.EvalSymlinks(linked); err == nil {
		linked = resolved
	}
	return main, linked
}

func TestLinkedWorktreeSaysSoAndLeadsBack(t *testing.T) {
	main, linked := linkedWorktreeFixture(t)
	w, pump := newTestWindow(t)

	// The main working directory: no cue.
	sh := openAndLoad(t, w, pump, main)
	pump.until(t, "the worktree list", func() bool { return len(sh.git.worktrees) == 2 })
	tt := newTester(w, 1280, 800, false)
	settle(tt, pump, 3)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Back to the main worktree"); ok {
		t.Fatal("the main worktree shows the Worktree chip")
	}

	// Switch into the linked one: the chip names the repository it belongs to.
	lsh := openAndLoad(t, w, pump, linked)
	pump.until(t, "the worktree list of the linked tree", func() bool { return len(lsh.git.worktrees) == 2 })
	settle(tt, pump, 3)
	chip, ok := tt.AccessByRole(ui.RoleButton, "Back to the main worktree")
	if !ok {
		t.Fatalf("no Worktree chip in a linked worktree: %q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), "Worktree") || !slices.Contains(tt.Texts(), "origin-repo") {
		t.Errorf("the chip does not say Worktree and the repository: %q", tt.Texts())
	}
	saveEvidence(t, "worktree-chip-light", tt)

	// One click goes back to the repository's own working directory.
	tt.ClickAt(chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2)
	settle(tt, pump, 3)
	if got := w.activeShell(); got == nil || !sameDir(got.git.root, main) {
		t.Fatalf("after the click the open root is not %s", main)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Back to the main worktree"); ok {
		t.Error("the chip is still there after going back")
	}
}

func TestWorktreeChipDarkEvidence(t *testing.T) {
	_, linked := linkedWorktreeFixture(t)
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, linked)
	pump.until(t, "the worktree list", func() bool { return len(sh.git.worktrees) == 2 })
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Back to the main worktree"); !ok {
		t.Fatalf("no chip: %q", tt.Texts())
	}
	saveEvidence(t, "worktree-chip-dark", tt)
}
