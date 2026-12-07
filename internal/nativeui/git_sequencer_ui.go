package nativeui

import (
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

func gitOperationLabel(kind gitworkbench.SequencerKind) string {
	switch kind {
	case gitworkbench.SequencerMerge:
		return "Merge"
	case gitworkbench.SequencerRevert:
		return "Revert"
	case gitworkbench.SequencerCherryPick:
		return "Cherry-pick"
	default:
		return tNow("Git operation")
	}
}

// gitSequencerActions is shared by the Diff state strip and Inspector,
// avoiding competing semantics for two different sets of buttons.
func (s *Shell) gitSequencerActions(c *ui.Context) {
	if s.git == nil || !s.git.sequencerChecked {
		return
	}
	state := s.git.sequencer
	if !state.Active() {
		return
	}
	if state.Kind == gitworkbench.SequencerUnsupported {
		ui.Text(c, T(c, "This Git operation (such as a rebase) must be continued, skipped, or aborted in Terminal.")).
			FontSize(Typography().Caption).TextColor(c.Theme().TextMuted)
		if compactButton(c, T(c, "Open Terminal")).Clicked() {
			s.openTerminal()
		}
	} else {
		continueButton := compactButton(c, Tf(c, "Continue {0}", T(c, gitOperationLabel(state.Kind))))
		continueButton.Disabled(s.git.opBusy || state.Unmerged > 0)
		if state.Unmerged > 0 {
			tipped(c, continueButton, T(c, "Resolve and stage every conflicted file first"))
		}
		if continueButton.Clicked() {
			s.continueSequencer()
		}
		abortButton := compactButton(c, Tf(c, "Abort {0}", T(c, gitOperationLabel(state.Kind))))
		abortButton.Disabled(s.git.opBusy)
		if abortButton.Clicked() {
			s.confirmAbortSequencer()
		}
		if state.Kind == gitworkbench.SequencerCherryPick || state.Kind == gitworkbench.SequencerRevert {
			termBtn := compactButton(c, T(c, "Terminal…"))
			tipped(c, termBtn, T(c, "Open Terminal (e.g. to --skip an empty commit)"))
			if termBtn.Clicked() {
				s.openTerminal()
			}
		}
	}
}

// gitSequencerBanner appears above any worktree state, including an empty
// filtered file list. The user can always find a way back to resolving a
// paused Git operation, instead of mistaking it for a failed toast.
func (s *Shell) gitSequencerBanner(c *ui.Context) {
	if s.git == nil || !s.git.sequencerChecked || !s.git.sequencer.Active() {
		return
	}
	state := s.git.sequencer
	ui.Column(c).FillWidth().Padding(Spacing().S, Spacing().L).Gap(Spacing().XS).
		Background(c.Theme().Warning.Alpha(0.10)).Children(func() {
		ui.Text(c, Tf(c, "{0} needs attention", T(c, gitOperationLabel(state.Kind)))).
			FontSize(Typography().Section).FontWeight(WeightSemibold)
		if state.Unmerged > 0 {
			ui.Text(c, Tf(c, "{0:file|files} with conflicts. Resolve and stage each file, then continue.", state.Unmerged)).
				FontSize(Typography().Caption)
		} else {
			ui.Text(c, T(c, "No conflicts left. Review the staged result, then continue.")).
				FontSize(Typography().Caption)
		}
		expanded := s.gitConflictFilesExpanded || len(state.UnmergedPaths) <= 5
		ui.Row(c).FillWidth().Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
			s.gitSequencerActions(c)
			if len(state.UnmergedPaths) > 5 {
				label := tNow("Show conflict files")
				if s.gitConflictFilesExpanded {
					label = tNow("Hide conflict files")
				}
				if compactButton(c, label).Clicked() {
					s.gitConflictFilesExpanded = !s.gitConflictFilesExpanded
				}
			}
		})
		if expanded && len(state.UnmergedPaths) > 0 {
			ui.Column(c).FillWidth().Gap(Spacing().XXS).Children(func() {
				ui.Text(c, T(c, "Files needing resolution")).FontSize(Typography().Caption).FontWeight(WeightSemibold)
				ui.Scroll(c).FillWidth().MaxHeight(180).Children(func() {
					ui.Column(c).FillWidth().Gap(Spacing().XXS).Children(func() {
						for _, path := range state.UnmergedPaths {
							_, index := s.gdFileForPath(path)
							ui.Row(c).FillWidth().Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
								link := tipped(c.Key("review-"+path), ui.ButtonBase(c.Key("review-"+path)).
									Height(Controls().CompactHeight).Padding(0, 6).Radius(Radius().Control).
									Grow(1).MinWidth(0).AlignItems(ui.Center).Label(Tf(c, "Review Conflict: {0}", path)), path)
								if link.Hovered() && index >= 0 {
									link.Background(designTokens(c.Theme().Dark).SidebarHover)
								}
								link.Children(func() {
									ui.Text(c, path).Font(gdCodeFont()).FontSize(Typography().BodySmall).
										SingleLine().Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
								})
								link.Disabled(index < 0)
								if link.Clicked() && index >= 0 {
									s.revealDiffFile(path)
								}
								if compactPrimaryButton(c.Key("resolve-"+path), T(c, "Resolve…")).Disabled(s.git.opBusy).Clicked() {
									s.openConflictEditor(path)
								}
							})
						}
					})
				})
			})
		}
	})
}
