package nativeui

/**
 * [INPUT]: git_sidebar_tree.go 的引用树（侧栏）与 git_commit_chips.go 的提交标签（Commits 列表）；git_branch_confirms.go / git_ref_actions.go 的分支与标签操作
 * [OUTPUT]: 对外提供 localBranchMenu / remoteBranchMenu / tagMenu：一条引用的右键菜单，侧栏的引用行与提交行上的引用标签共用同一份（2026-12-09：在标签上右击与在侧栏上右击是同一组操作，合并 / 变基 / 切换都在其中）；chipRefMenu 按标签的种类选其一；chipRefAction 是标签的双击（切到该分支 / 检出该标签）
 * [POS]: 引用操作菜单的唯一来源，菜单项只调已有的 Shell 方法
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import "github.com/egoist/mygo/ui"

// localBranchMenu is the menu of a local branch, by its full name.
func (s *Shell) localBranchMenu(c *ui.Context, m *ui.Menu, full string) {
	var current bool
	for _, branch := range s.git.branches {
		if branch.Name == full {
			current = branch.Current
			break
		}
	}
	if !current {
		if m.Item(T(c, "Switch to Branch")).Chosen() {
			s.confirmSwitchBranch(full)
		}
		if m.Item(T(c, "Merge into Current…")).Chosen() {
			s.openMergeDialog(full)
		}
		if m.Item(T(c, "Rebase Current Onto This…")).Disabled(s.git.opBusy).Chosen() {
			s.confirmRebaseOnto(full)
		}
		m.Separator()
	} else if s.git.upstream.OK {
		// What Fork's current-branch menu offers beside the toolbar.
		if m.Item(T(c, "Pull (Fast-Forward Only)")).Disabled(s.git.opBusy).Chosen() {
			s.pullRepo()
		}
		if m.Item(T(c, "Push")).Disabled(s.git.opBusy || s.git.upstream.Diverged()).Chosen() {
			s.pushRepo()
		}
		m.Separator()
	}
	if m.Item(T(c, "Rename Branch…")).Disabled(s.git.opBusy).Chosen() {
		s.openRenameBranch(full)
	}
	s.trackingMenu(m, full)
	if !current && m.Item(T(c, "Delete Branch…")).Chosen() {
		s.deleteBranch(full)
	}
	m.Separator()
	if m.Item(T(c, "Copy Branch Name")).Chosen() {
		s.copyToClipboard(full)
	}
}

// remoteBranchMenu is the menu of a remote-tracking branch ("origin/main").
func (s *Shell) remoteBranchMenu(c *ui.Context, m *ui.Menu, full string) {
	if m.Item(T(c, "Check Out…")).Disabled(s.git.opBusy).Chosen() {
		s.checkoutRemoteBranch(full)
	}
	if s.currentBranchName() != "" {
		if m.Item(T(c, "Merge into Current…")).Disabled(s.git.opBusy).Chosen() {
			s.openMergeDialog(full)
		}
		if m.Item(T(c, "Rebase Current Onto This…")).Disabled(s.git.opBusy).Chosen() {
			s.confirmRebaseOnto(full)
		}
	}
	m.Separator()
	if m.Item(T(c, "Delete Remote Branch…")).Disabled(s.git.opBusy).Chosen() {
		s.confirmDeleteRemoteBranch(full)
	}
	if m.Item(T(c, "Copy Remote-Tracking Ref")).Chosen() {
		s.copyToClipboard(full)
	}
}

// tagMenu is the menu of a tag.
func (s *Shell) tagMenu(c *ui.Context, m *ui.Menu, full string) {
	if m.Item(T(c, "Push Tag")).Disabled(s.git.opBusy).Chosen() {
		s.pushTag(full)
	}
	m.Separator()
	if m.Item(T(c, "Copy Tag Name")).Chosen() {
		s.copyToClipboard(full)
	}
	if m.Item(T(c, "Delete Tag…")).Chosen() {
		s.deleteTagConfirm(full)
	}
	if m.Item(T(c, "Delete Tag from Remote…")).Disabled(s.git.opBusy || len(s.git.remotes) == 0).Chosen() {
		s.confirmDeleteRemoteTag(full)
	}
}

// chipRefMenu is the menu of the ref a commit's chip stands for: the same one
// the sidebar's row of that ref has. A chip without a ref of its own (stash,
// worktree, origin/HEAD) has no menu and leaves the right click to the row.
func (s *Shell) chipRefMenu(c *ui.Context, m *ui.Menu, chip gitChip) {
	if s.git == nil || chip.name == "" {
		return
	}
	switch chip.ref {
	case chipRefLocal:
		s.localBranchMenu(c, m, chip.name)
	case chipRefRemote:
		s.remoteBranchMenu(c, m, chip.name)
	case chipRefTag:
		s.tagMenu(c, m, chip.name)
	}
}

// chipRefAction is a double click on a chip, as in the sidebar: a local
// branch is switched to, a remote branch checked out (it becomes or reuses a
// local one), a tag's commit checked out detached. The commit row's own
// double click picks one ref for the whole row; this one is the ref clicked.
func (s *Shell) chipRefAction(chip gitChip, commit, subject string) {
	if s.git == nil || s.git.opBusy || chip.name == "" {
		return
	}
	switch chip.ref {
	case chipRefLocal:
		if chip.current {
			s.pendingToast = tNowf("Already on {0}", chip.name)
			return
		}
		s.confirmSwitchBranch(chip.name)
	case chipRefRemote:
		s.checkoutRemoteBranch(chip.name)
	case chipRefTag:
		s.confirmCheckoutCommit(commit, subject)
	}
}
