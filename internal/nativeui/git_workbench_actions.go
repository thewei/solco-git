package nativeui

import (
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/settings"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitHeaderToolsShown reports whether the title bar carries the Git tools:
// the local worktree's Changes view only. A historical commit diff is
// read-only and shows no mutation UI.
func (s *Shell) gitHeaderToolsShown() bool {
	return s.git != nil && !s.filesView &&
		s.surface.current() == RepositorySurfaceDiff && !s.gdReviewingCommit() && s.gitSnapshot() != nil
}

// gitActionItems adds the Git actions to the page Actions menu of the
// Changes view: batch stage/unstage, stash, undo, and the way to Commits and
// Git settings.
func (s *Shell) gitActionItems(m *ui.Menu) {
	snap := s.gitSnapshot()
	if snap == nil {
		return
	}
	stage, unstage := gitActionPaths(snap)
	busySequencer := s.git.sequencerChecked && s.git.sequencer.Active()
	canStage := !s.git.opBusy && len(stage) > 0 && (!busySequencer || s.git.sequencer.Unmerged == 0)
	canUnstage := !s.git.opBusy && len(unstage) > 0 && !busySequencer
	if !s.commitsMode {
		if m.Item(tNow("Stage All")).Disabled(!canStage).Chosen() {
			s.stageFiles(stage)
		}
		if m.Item(tNow("Unstage All")).Disabled(!canUnstage).Chosen() {
			s.unstageFiles(unstage)
		}
		if m.Item(toggleLabel(s.changes.hideUntracked, N("Hide Untracked Files"), N("Show Untracked Files"))).Chosen() {
			s.changes.hideUntracked = !s.changes.hideUntracked
			s.changesTree = nil
			s.git.gdRowsDirty = true
		}
		var unstaged, untracked []string
		for _, f := range snap.Files {
			switch {
			case f.Untracked:
				untracked = append(untracked, f.Path)
			case f.Unstaged && f.Status != gitworkbench.StatusConflicted:
				unstaged = append(unstaged, f.Path)
			}
		}
		idle := s.git.opBusy || busySequencer
		if m.Item(tNow("Discard All Unstaged Changes…")).Disabled(idle || len(unstaged) == 0).Chosen() {
			s.discardChanges(unstaged)
		}
		if m.Item(tNow("Delete All Untracked Files…")).Disabled(idle || len(untracked) == 0).Chosen() {
			s.discardChanges(untracked)
		}
		m.Separator()
	}
	canSync := !s.git.opBusy && !busySequencer && snap.Branch != ""
	// The four rarer remote variants share one submenu; plain Fetch / Pull /
	// Push are the toolbar icons.
	m.Submenu(tNow("Fetch & Pull Options"), func(sub *ui.Menu) {
		if sub.Item(tNow("Fetch All Remotes")).Disabled(s.git.opBusy || len(s.git.remotes) == 0).Chosen() {
			s.fetchAll(false)
		}
		if sub.Item(tNow("Fetch All and Prune")).Disabled(s.git.opBusy || len(s.git.remotes) == 0).Chosen() {
			s.fetchAll(true)
		}
		sub.Separator()
		if sub.Item(tNow("Pull and Merge")).Disabled(!canSync || len(s.git.remotes) == 0).Chosen() {
			s.pullWith(gitworkbench.PullMerge, "Pull and Merge")
		}
		if sub.Item(tNow("Pull and Rebase")).Disabled(!canSync || len(s.git.remotes) == 0).Chosen() {
			s.pullWith(gitworkbench.PullRebase, "Pull and Rebase")
		}
		sub.Separator()
		if sub.Item(tNow("Push Multiple…")).Disabled(s.git.opBusy || len(s.git.remotes) == 0).Chosen() {
			s.openMultiPush()
		}
	})
	m.Separator()
	if m.Item(tNow("Stash All Changes")).Disabled(s.git.opBusy || busySequencer || len(snap.Files) == 0).Chosen() {
		s.stashChanges()
	}
	if m.Item(tNow("Stash Staged Changes")).Disabled(s.git.opBusy || busySequencer || !s.hasStagedChanges()).Chosen() {
		s.stashMode(gitworkbench.StashStaged)
	}
	if m.Item(tNow("Stash Changes, Keep Staged")).Disabled(s.git.opBusy || busySequencer || !s.hasStagedChanges() || len(snap.Files) == 0).Chosen() {
		s.stashMode(gitworkbench.StashKeepIndex)
	}
	if m.Item(tNow("Save Stash…")).Disabled(s.git.opBusy || busySequencer || len(snap.Files) == 0).Chosen() {
		s.openSaveStashDialog()
	}
	if len(s.git.stashes) > 0 {
		m.Submenu(tNow("Recent Stashes"), func(sub *ui.Menu) {
			s.recentStashItems(sub)
		})
	}
	if m.Item(tNow("Save Changes as Patch…")).Disabled(s.git.opBusy || len(snap.Files) == 0).Chosen() {
		s.saveWorkingPatch()
	}
	if m.Item(tNow("Apply Patch…")).Disabled(s.git.opBusy || busySequencer).Chosen() {
		s.applyPatchFile()
	}
	if m.Item(tNow("Undo Last Commit…")).Disabled(s.git.opBusy || busySequencer || snap.NoHead || snap.Branch == "").Chosen() {
		s.undoLastCommit()
	}
	m.Separator()
	if s.commitsMode {
		if m.Item(tNow("View Changes")).Chosen() {
			s.showView(viewChanges)
		}
	} else {
		if m.Item(tNow("View Commits")).Chosen() {
			s.showGitCommits()
		}
	}
	if m.Item(toggleLabel(s.settings.Workbench.HideStashes, N("Hide Stashes in Commit List"), N("Show Stashes in Commit List"))).Chosen() {
		hide := !s.settings.Workbench.HideStashes
		s.applySettings(func(st *settings.Settings) error {
			st.Workbench.HideStashes = hide
			return nil
		})
		s.loadBranches()
	}
	if m.Item(tNow("Reflog…")).Chosen() {
		s.openReflogSheet()
	}
	if m.Item(tNow("Recovery…")).Chosen() {
		s.openRecoverySheet()
	}
	if m.Item(tNow("Command Log…")).Chosen() {
		s.openCommandLog()
	}
	if m.Item(tNow("Add Submodule…")).Disabled(s.git.opBusy || busySequencer).Chosen() {
		s.openAddSubmoduleDialog()
	}
	m.Separator()
	if m.Item(tNow("Git Settings…")).Chosen() && s.w != nil {
		s.w.openSettings()
	}
}

func gitActionPaths(snap *gitworkbench.ChangesSnapshot) (stage, unstage []string) {
	if snap == nil {
		return nil, nil
	}
	for _, file := range snap.Files {
		if file.Untracked || file.Unstaged {
			stage = append(stage, file.Path)
		}
		if file.Staged {
			unstage = append(unstage, file.Path)
		}
	}
	return stage, unstage
}
