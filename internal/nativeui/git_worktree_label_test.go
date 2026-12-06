package nativeui

import (
	"strings"
	"testing"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

// A detached work tree is titled by its folder and marked "detached": the old
// bare "(detached)" made every such tree read the same and told nothing.
func TestDetachedWorktreeIsNamedByItsFolder(t *testing.T) {
	head := "5c94a018f18645028bd2bc53ff12f7089cceb66a"
	detached := gitworkbench.Worktree{Path: "/tmp/cache/wt-commit", Head: head, Detached: true}
	branch := gitworkbench.Worktree{Path: "/tmp/work/app", Head: head, Branch: "feature/x"}
	bare := gitworkbench.Worktree{Path: "/tmp/repo.git", Bare: true}

	if got := gitWorktreeLabel(detached); got != "wt-commit" {
		t.Fatalf("detached label = %q, want the folder name", got)
	}
	if !gitWorktreeDetached(detached) || gitWorktreeDetached(branch) || gitWorktreeDetached(bare) {
		t.Fatal("only a non-bare tree without a branch is detached")
	}
	if got := gitWorktreeLabel(branch); got != "feature/x" {
		t.Fatalf("branch label = %q", got)
	}
	if got := gitWorktreeLabel(bare); got != "(bare)" {
		t.Fatalf("bare label = %q", got)
	}
	if tip := gitWorktreeTooltip(detached); !strings.Contains(tip, detached.Path) || !strings.Contains(tip, "Detached at "+shortHash(head)) {
		t.Fatalf("detached tooltip = %q", tip)
	}
	if tip := gitWorktreeTooltip(branch); tip != branch.Path {
		t.Fatalf("branch tooltip = %q, want the path only", tip)
	}
}
