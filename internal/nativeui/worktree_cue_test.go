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

// The repository pull-down is a tree: a repository, then its worktrees under
// it — open ones and the ones only Git lists — so each worktree sits under the
// repository it was made from.
func TestRepositoryPullDownIsATreeOfWorktrees(t *testing.T) {
	main, linked := linkedWorktreeFixture(t)
	spare := filepath.Join(filepath.Dir(main), "origin-repo-spare")
	gitRun(t, main, "worktree", "add", "-q", "-b", "spare-branch", spare)
	other := gitFixture(t, "other-repo")

	w, pump := newTestWindow(t)
	msh := openAndLoad(t, w, pump, main)
	pump.until(t, "both worktrees listed", func() bool { return len(msh.git.worktrees) == 3 })
	openAndLoad(t, w, pump, other)
	lsh := openAndLoad(t, w, pump, linked)
	pump.until(t, "the linked tree's list", func() bool { return len(lsh.git.worktrees) == 3 })

	var got []string
	for _, n := range w.repositoryTree("") {
		got = append(got, filepath.Base(n.path)+"/"+itoa(n.level))
	}
	// Git's order among the worktrees; the repository first, the other one after.
	if len(got) != 4 || got[0] != "origin-repo/0" || got[3] != "other-repo/0" ||
		!slices.Contains(got[1:3], "origin-repo-wt/1") || !slices.Contains(got[1:3], "origin-repo-spare/1") {
		t.Fatalf("tree = %v", got)
	}
	nodes := w.repositoryTree("")
	at := func(name string) repoNode {
		for _, n := range nodes {
			if filepath.Base(n.path) == name {
				return n
			}
		}
		t.Fatalf("no %s in the tree", name)
		return repoNode{}
	}
	open, listed := at("origin-repo-wt"), at("origin-repo-spare")
	if !open.open || !open.current || !open.worktree || open.parent != "origin-repo" {
		t.Errorf("the open worktree is %+v", open)
	}
	if listed.open || !listed.worktree || nodes[2].last != true || nodes[1].last {
		t.Errorf("the listed-only worktree is %+v, or the last flag is off: %+v", listed, nodes)
	}
	// A query flattens the tree and keeps the repository's name on the worktree.
	flat := w.repositoryTree("spare")
	if len(flat) != 1 || flat[0].level != 0 || flat[0].parent != "origin-repo" {
		t.Errorf("flat result = %+v", flat)
	}

	tt := newTester(w, 1280, 800, false)
	settle(tt, pump, 3)
	chip, ok := tt.AccessByRole(ui.RoleButton, "Repository: origin-repo-wt")
	if !ok {
		t.Fatalf("no foot chip: %q", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), "origin-repo") {
		t.Errorf("the chip does not name the repository the worktree belongs to: %q", tt.Texts())
	}
	saveEvidence(t, "repository-chip-worktree-light", tt)
	tt.ClickAt(chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2)
	settle(tt, pump, 3)
	saveEvidence(t, "repository-tree-light", tt)

	// With the sidebar shut the header carries the same chip.
	tt.Key(0, ui.KeyEscape)
	settle(tt, pump, 2)
	w.toggleSidebar()
	settle(tt, pump, 4)
	if _, ok := tt.AccessByRole(ui.RoleButton, "Repository: origin-repo-wt"); !ok {
		t.Errorf("no repository chip in the header while the sidebar is shut: %q", tt.Texts())
	}
	saveEvidence(t, "repository-chip-header-worktree-light", tt)
	w.toggleSidebar()
	settle(tt, pump, 4)

	// Opening the listed-only worktree from the tree adds it to the window.
	before := len(w.repositories)
	w.pickRepositoryNode(listed)
	pump.until(t, "the spare worktree opens", func() bool { return len(w.repositories) == before+1 })

	dark := newTester(w, 1280, 800, true)
	settle(dark, pump, 3)
	if c2, ok := dark.AccessByRole(ui.RoleButton, "Repository: origin-repo-spare"); ok {
		dark.ClickAt(c2.Bounds.X+c2.Bounds.W/2, c2.Bounds.Y+c2.Bounds.H/2)
		settle(dark, pump, 3)
	}
	saveEvidence(t, "repository-tree-dark", dark)
}

// A worktree open without its repository still hangs under that repository,
// shown as a root that is not open.
func TestOrphanWorktreeGetsItsRepositoryAsARoot(t *testing.T) {
	_, linked := linkedWorktreeFixture(t)
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, linked)
	pump.until(t, "the list", func() bool { return len(sh.git.worktrees) == 2 })
	nodes := w.repositoryTree("")
	if len(nodes) != 2 || nodes[0].open || nodes[0].name != "origin-repo" || !nodes[1].worktree || nodes[1].level != 1 {
		t.Fatalf("orphan tree = %+v", nodes)
	}
}

// The sidebar's Worktrees section marks the tree in front and the repository's
// own: badges "current" and "primary" beside the names.
func TestSidebarWorktreesMarkCurrentAndPrimary(t *testing.T) {
	main, linked := linkedWorktreeFixture(t)
	w, pump := newTestWindow(t)
	msh := openAndLoad(t, w, pump, main)
	pump.until(t, "list", func() bool { return len(msh.git.worktrees) == 2 })
	lsh := openAndLoad(t, w, pump, linked)
	pump.until(t, "linked list", func() bool { return len(lsh.git.worktrees) == 2 })
	tt := newTester(w, 1280, 800, false)
	settle(tt, pump, 3)
	if err := tt.Click("WORKTREES"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	for _, want := range []string{"current", "primary"} {
		if !slices.Contains(tt.Texts(), want) {
			t.Errorf("no %q badge in the Worktrees section: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "sidebar-worktrees-light", tt)
}
