package nativeui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitCleanState is the center of the Changes view on a clean worktree: not a
// page of its own but the empty-diff banner every other empty review uses
// (2026-11-16), saying so and where the branch stands against its upstream,
// with the one action that follows (Push when ahead, Pull when behind, Merge
// when diverged, Publish without an upstream, else Fetch). The file list
// column beside it keeps its place; the latest commits are the Commits view's.
func (s *Shell) gitCleanState(c *ui.Context, title string) {
	where := s.currentBranchName()
	if where == "" {
		where = gdAbbreviateHome(s.git.root)
	}
	s.gdEmptyPanel(c, nil, title, upstreamSummary(where, s.git.upstream), s.cleanStateAction(c))
}

// cleanStateAction draws the clean banner's one button; nil on a detached HEAD,
// where no branch has an upstream to speak of.
func (s *Shell) cleanStateAction(c *ui.Context) func() {
	branch := s.currentBranchName()
	if branch == "" {
		return nil
	}
	st := s.git.upstream
	busy := s.git.opBusy || s.git.sequencerChecked && s.git.sequencer.Active()
	return func() {
		ui.Row(c).Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
			switch {
			case st.Diverged():
				// Push is refused for sure and a fast-forward pull too: the one
				// way forward is to bring the remote's work in.
				if compactPrimaryButton(c, Tf(c, "Merge {0}/{1}…", st.Remote, st.Branch)).Disabled(busy).Clicked() {
					s.openMergeDialog(st.Remote + "/" + st.Branch)
				}
			case !st.OK:
				if compactPrimaryButton(c, T(c, "Publish Branch")).Disabled(busy).Clicked() {
					s.pushRepo()
				}
			case st.Ahead > 0:
				if compactPrimaryButton(c, Tf(c, "Push {0:commit|commits}", st.Ahead)).Disabled(busy).Clicked() {
					s.pushRepo()
				}
			case st.Behind > 0:
				if compactPrimaryButton(c, Tf(c, "Pull {0:commit|commits}", st.Behind)).Disabled(busy).Clicked() {
					s.pullRepo()
				}
			default:
				if compactButton(c, T(c, "Fetch")).Disabled(busy).Clicked() {
					s.fetchRepo()
				}
			}
			if s.git.snapshot != nil && !s.git.snapshot.NoHead && len(s.git.commits) > 0 {
				if compactButton(c, T(c, "Amend Last Commit…")).Disabled(busy).Clicked() {
					s.openReword(s.git.commits[0])
				}
			}
		})
	}
}

// upstreamSummary says where a branch stands against its upstream in one
// line: ahead, behind, level, or without one.
func upstreamSummary(where string, st gitworkbench.UpstreamStatus) string {
	var parts []string
	if where != "" {
		parts = append(parts, where)
	}
	switch {
	case !st.OK:
		parts = append(parts, tNow("No upstream"))
	case st.Ahead == 0 && st.Behind == 0:
		parts = append(parts, tNowf("Up to date with {0}/{1}", st.Remote, st.Branch))
	default:
		if st.Ahead > 0 {
			parts = append(parts, tNowf("↑{0} ahead of {1}/{2}", itoa(st.Ahead), st.Remote, st.Branch))
		}
		if st.Behind > 0 {
			parts = append(parts, tNowf("↓{0} behind", itoa(st.Behind)))
		}
		if st.Diverged() {
			parts = append(parts, tNow("Diverged — merge or rebase before pushing"))
		}
	}
	return strings.Join(parts, " · ")
}
