package nativeui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// commitSurface renders the single fenced Commit editor inside its native
// modal: subject/body, selected-file checklist, totals, branch identity,
// privacy-reviewed AI handoff and stale-state status. It does not own a
// second Git transaction or an independent primary work surface.
func (s *Shell) commitSurface(c *ui.Context) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	sp := Spacing()

	snap := s.gitSnapshot()
	if s.git == nil || s.git.root == "" {
		emptyState(c, T(c, "No Git repository"), T(c, "The selected repository is not inside a Git repository."))
		return
	}
	if snap == nil || len(snap.Files) == 0 {
		emptyState(c, T(c, "Nothing to commit"), T(c, "The working tree is clean."))
		return
	}

	ui.Column(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(sp.L).Gap(sp.M).Children(func() {
				// Identity line: N files · +A -D on branch.
				add, del := snap.TotalAdditions, snap.TotalDeletions
				ui.Row(c).FillWidth().Gap(sp.S).AlignItems(ui.Center).Children(func() {
					identity := pluralFiles(len(snap.Files))
					if stat := gdStatText(add, del, itoa, "-"); stat != "" {
						identity += " · " + stat
					}
					ui.Text(c, identity).FontSize(Typography().Caption).TextColor(t.TextMuted)
					if s.surface.commit.Captured {
						statusPill(c, T(c, "review verified"), ToneSuccess)
					} else if s.surface.commit.ErrText != "" {
						statusPill(c, T(c, "fence failed"), ToneError)
					} else {
						statusPill(c, T(c, "capturing review state…"), ToneWorking)
					}
				})

				// Subject.
				ui.Column(c).FillWidth().Gap(sp.XXS).Children(func() {
					ui.Row(c).FillWidth().Gap(sp.S).AlignItems(ui.Center).Children(func() {
						ui.Text(c, T(c, "Subject")).FontSize(Typography().Caption).FontWeight(WeightSemibold).Grow(1)
						amend := s.surface.commit.Amend
						ui.Checkbox(c, &amend, T(c, "Amend last commit"))
						s.surface.commit.Amend = amend
					})
					if s.surface.commit.Amend && !s.surface.commit.AmendPrefilled {
						s.surface.commit.AmendPrefilled = true
						s.amendPrefill()
					}
					if !s.surface.commit.Amend {
						s.surface.commit.AmendPrefilled = false
					}
					// Height is explicit: Grow inside this intrinsic-height Column
					// collapsed the subject input to 0px — invisible and
					// unclickable (2026-10-06 F26).
					textField(c, &s.surface.commit.Subject).Grow(0).Height(Controls().RegularHeight).Placeholder(T(c, "Required commit summary")).Label(T(c, "Commit subject"))
				})

				// Body.
				ui.Column(c).FillWidth().Gap(sp.XXS).Children(func() {
					ui.Text(c, T(c, "Description (optional)")).FontSize(Typography().Caption).FontWeight(WeightSemibold)
					textArea(c, &s.surface.commit.Body).Grow(0).Height(72).Placeholder(T(c, "Extra detail")).Label(T(c, "Commit description"))
				})

				// Per-commit options.
				ui.Row(c).FillWidth().Gap(sp.L).AlignItems(ui.Center).Children(func() {
					signOff, noVerify := s.surface.commit.SignOff, s.surface.commit.NoVerify
					ui.Checkbox(c.Key("commit-signoff"), &signOff, T(c, "Sign off"))
					ui.Checkbox(c.Key("commit-noverify"), &noVerify, T(c, "Skip hooks"))
					s.surface.commit.SignOff, s.surface.commit.NoVerify = signOff, noVerify
					if s.surface.commit.Amend {
						resetAuthor := s.surface.commit.ResetAuthor
						ui.Checkbox(c.Key("commit-resetauthor"), &resetAuthor, T(c, "Reset author"))
						s.surface.commit.ResetAuthor = resetAuthor
					}
				})
				textField(c, &s.surface.commit.CoAuthors).Grow(0).Height(Controls().RegularHeight).
					Placeholder(T(c, "Co-authors: Name <email>; Name <email>")).Label(T(c, "Commit co-authors"))

				// Selected-file checklist (GWB-223 selection checklist).
				ui.Column(c).FillWidth().Gap(sp.XXS).Children(func() {
					ui.Row(c).FillWidth().Gap(sp.S).AlignItems(ui.Center).Children(func() {
						ui.Text(c, T(c, "Files to include")).FontSize(Typography().Caption).FontWeight(WeightSemibold).Grow(1)
						ui.Textf(c, "%d / %d", len(s.selectedCommitPaths()), len(snap.Files)).
							FontSize(Typography().Micro).TextColor(t.TextMuted)
						if compactButton(c, T(c, "Select All")).Clicked() {
							for _, file := range snap.Files {
								s.surface.commit.Selected[file.Path] = true
							}
						}
						if compactButton(c, T(c, "Clear Selection")).Clicked() {
							for _, file := range snap.Files {
								s.surface.commit.Selected[file.Path] = false
							}
						}
					})
					const commitFileRowH float32 = 26
					listH := clampF(float32(len(snap.Files))*commitFileRowH+6, commitFileRowH+6, 220)
					s.commitFilesList.Key = func(i int) any {
						if i >= 0 && i < len(snap.Files) {
							return snap.Files[i].Path
						}
						return i
					}
					ui.List(c, &s.commitFilesList, len(snap.Files), func(i int) {
						if i < 0 || i >= len(snap.Files) {
							return
						}
						cf := snap.Files[i]
						checked := s.surface.commit.Selected[cf.Path]
						row := ui.Row(c.Key("commit-file:"+cf.Path)).FillWidth().Height(commitFileRowH).Padding(0, sp.XS).Gap(sp.S).AlignItems(ui.Center).
							Radius(Radius().Control).Cursor(ui.CursorPointer)
						if row.Hovered() {
							row.Background(tokens.SidebarHover)
						}
						row.Children(func() {
							ui.Checkbox(c, &checked, "")
							ui.Text(c, cf.Status.Letter()).FontSize(Typography().Micro).FontWeight(WeightSemibold).
								TextColor(tokens.StatusColor(statusTone(cf.Status), t.Dark)).PassThrough()
							tipped(c, ui.Text(c, cf.Path).FontSize(Typography().BodySmall).Grow(1).MinWidth(0).SingleLine().PassThrough(), cf.Path)
							ui.Text(c, gdStatText(cf.Additions, cf.Deletions, itoa, "-")).
								FontSize(Typography().Micro).TextColor(t.TextMuted).SingleLine().PassThrough()
						})
						if row.Clicked() && checked == s.surface.commit.Selected[cf.Path] {
							checked = !checked
						}
						s.surface.commit.Selected[cf.Path] = checked
					}).FillWidth().Height(listH)
				})

				// Pre-commit guardrail warnings (non-blocking).
				var guardWarnings []string
				for _, cf := range snap.Files {
					if !s.surface.commit.Selected[cf.Path] {
						continue
					}
					if cf.Status == gitworkbench.StatusConflicted {
						guardWarnings = append(guardWarnings, tNowf("{0} still has unresolved conflicts", cf.Path))
					} else if cf.TooLarge {
						guardWarnings = append(guardWarnings, tNowf("{0} is a large file", cf.Path))
					}
				}
				if len(guardWarnings) > 0 {
					msg := guardWarnings[0]
					if len(guardWarnings) > 1 {
						msg += tNowf(" (and {0} more)", itoa(len(guardWarnings)-1))
					}
					ui.Row(c).FillWidth().Padding(sp.S, sp.M).Background(t.Warning.Alpha(0.12)).
						Radius(Radius().Control).Children(func() {
						ui.Text(c, Tf(c, "Check before committing: {0}", msg)).FontSize(Typography().Caption).TextColor(t.Warning).Grow(1)
					})
				}

				// Error / result area.
				if s.surface.commit.ErrText != "" {
					ui.Row(c).FillWidth().Padding(sp.S, sp.M).Background(t.Danger.Alpha(0.12)).
						Radius(Radius().Control).Children(func() {
						ui.Text(c, s.surface.commit.ErrText).FontSize(Typography().Caption).TextColor(t.Danger).Grow(1)
					})
				}
				if s.surface.commit.CommittedHash != "" {
					ui.Row(c).FillWidth().Padding(sp.S, sp.M).Background(t.Success.Alpha(0.12)).
						Radius(Radius().Control).Children(func() {
						ui.Text(c, Tf(c, "Committed {0}. Working tree refreshed below.", s.surface.commit.CommittedHash)).
							FontSize(Typography().Caption).TextColor(t.Success).Grow(1)
					})
				}

			})
		})
		s.commitActionFooter(c)
	})
}

// commitActionFooter stays outside the Scroll viewport. A large file
// checklist can never push Commit/Cancel offscreen.
func (s *Shell) commitActionFooter(c *ui.Context) {
	sp := Spacing()
	t := c.Theme()
	ui.Column(c).FillWidth().BorderWidth(1, 0, 0, 0).
		BorderColor(designTokens(t.Dark).BorderSubtle).Padding(sp.M, sp.L).Gap(sp.S).Children(func() {
		if s.commitDiscardPrompt {
			ui.Text(c, T(c, "Discard this commit message draft?")).FontSize(Typography().Caption).FontWeight(WeightSemibold)
			ui.Row(c).Gap(sp.S).Children(func() {
				if compactButton(c, T(c, "Keep Editing")).Clicked() {
					s.commitDiscardPrompt = false
				}
				if compactButton(c, T(c, "Discard Draft")).Clicked() {
					s.cancelCommitSurface()
				}
			})
			return
		}
		ui.Row(c).FillWidth().Gap(sp.M).AlignItems(ui.Center).Children(func() {
			selected := s.selectedCommitPaths()
			label := tNowf("Commit {0:file|files}", len(selected))
			if s.surface.commit.Amend {
				label = tNowf("Amend {0}", label)
			}
			if s.gitMore.pushAfterCommit {
				label += tNow(" and Push")
			}
			ready := len(selected) > 0 && strings.TrimSpace(s.surface.commit.Subject) != "" &&
				!s.surface.commit.InFlight && s.surface.commit.Captured
			if len(selected) > 0 {
				ui.Text(c, Tf(c, "{0} selected", len(selected))).FontSize(Typography().Caption).TextColor(t.TextMuted)
			}
			ui.Box(c).Grow(1)
			if compactButton(c, T(c, "Cancel Commit")).Clicked() {
				s.requestCancelCommit()
			}
			button := compactPrimaryButton(c, label)
			button.Disabled(!ready)
			tipped(c, button, label, tipKeys([]string{"⌘", "↩"}))
			if (button.Clicked() || c.Shortcut(ui.Super, ui.KeyEnter)) && ready {
				s.submitCommitAmend(strings.TrimSpace(s.surface.commit.Subject),
					s.surface.commit.Body, selected, s.surface.commit.Amend)
			}
			if s.surface.commit.InFlight {
				ui.Spinner(c).Size(14, 14)
			}
		})
	})
}

// selectedCommitPaths gathers the checked paths in snapshot order.
func (s *Shell) selectedCommitPaths() []string {
	snap := s.gitSnapshot()
	if snap == nil {
		return nil
	}
	var paths []string
	for _, cf := range snap.Files {
		if s.surface.commit.Selected[cf.Path] {
			paths = append(paths, cf.Path)
		}
	}
	return paths
}
