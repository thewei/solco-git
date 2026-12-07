package nativeui

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// integrationOps are the operations whose failure deserves a dialog.
var integrationOps = map[string]bool{
	"Fast-forward Merge": true,
	"Merge Commit":       true,
	"Rebase":             true,
	"Interactive Rebase": true,
	"Pull and Merge":     true,
	"Pull and Rebase":    true,
	"Squash Merge":       true,
	"Cherry-pick Commit": true,
	"Revert Commit":      true,
}

// checkoutOps are the checkouts whose refusal by local files deserves a dialog
// naming those files (Fork's "can't switch" alert).
var checkoutOps = map[string]bool{
	"Check Out":        true,
	"Check Out Branch": true,
	"Check Out Commit": true,
}

// checkoutBlockedPaths lists the files Git names when it refuses a checkout
// because local changes (or untracked files) would be overwritten.
func checkoutBlockedPaths(err error) []string {
	ge, ok := gitworkbench.GitError(err)
	if !ok {
		return nil
	}
	var paths []string
	in := false
	for _, line := range strings.Split(ge.Stderr, "\n") {
		switch {
		case strings.Contains(line, "would be overwritten by checkout") || strings.Contains(line, "would be overwritten by merge"):
			in = true
		case in && strings.HasPrefix(line, "\t"):
			paths = append(paths, strings.TrimSpace(line))
		case in:
			in = false
		}
	}
	return paths
}

// autostashOps are the operations that can be retried with "Stash and reapply"
// when local changes block them: checkouts, pulls, merges and rebases.
var autostashOps = map[string]bool{
	"Check Out": true, "Check Out Branch": true, "Check Out Commit": true,
	"Pull": true, "Pull and Merge": true, "Pull and Rebase": true,
	"Fast-forward Merge": true, "Merge Commit": true,
	"Rebase": true, "Interactive Rebase": true,
}

// offerAutostash gives the open notice a "Stash and Reapply" button that runs
// the same operation again between a stash and its pop.
func (s *Shell) offerAutostash(name string, budget time.Duration, run func(ctx context.Context, root string) (string, error)) {
	n := &s.gitNotice
	n.retryLabel = tNow("Stash and Reapply")
	n.retry = func() {
		s.runGitOpFlow(name, budget, func(ctx context.Context, root string) (string, error) {
			var notice string
			res, err := s.git.runner.WithAutostash(ctx, root, func() error {
				var e error
				notice, e = run(ctx, root)
				return e
			})
			if err != nil {
				return "", err
			}
			switch {
			case res.Kept:
				notice += tNow(" — your changes conflict with the result and stay in the stash")
			case res.Stashed:
				notice += tNow(" — your changes were reapplied")
			}
			return notice, nil
		}, true)
	}
}

// gitNoticeState is one open explanation of why a merge/rebase did not land.
type gitNoticeState struct {
	open  bool
	title string
	body  string
	paths []string
	// retry, when set, is an alternative way through (Stash and Reapply).
	retry      func()
	retryLabel string
}

// openGitNotice words the failure of an integration op. paused means a merge
// stopped half-way (MERGE_HEAD present): Local Changes then offers
// Continue/Abort; a stopped rebase is always aborted by the Runner.
func (s *Shell) openGitNotice(op string, err error, paths []string, paused bool) {
	n := &s.gitNotice
	n.paths = paths
	n.retry, n.retryLabel = nil, ""
	reason := gitFailureText(err)
	switch {
	case op == "Squash Merge" && len(paths) > 0:
		n.title = tNow("Squash Merge Cancelled")
		n.body = tNow("These files conflict, so the squash was cancelled and nothing changed. Merge with a merge commit instead to resolve them in Local Changes.")
	case (op == "Rebase" || op == "Interactive Rebase" || op == "Pull and Rebase") && len(paths) > 0:
		n.title = tNow("Rebase Stopped on Conflicts")
		n.body = tNow("The rebase was cancelled and nothing changed. Merge instead, or rebase in the Terminal and resolve the conflicts there.")
		n.retryLabel = tNow("Open Terminal")
		n.retry = s.openTerminal
	case checkoutOps[op] && len(paths) > 0:
		n.title = tNow("Can't Switch Yet")
		n.body = tNow("These files have local changes that the checkout would overwrite. Commit, stash or discard them first, or let Solco Git stash them, switch and reapply them. Nothing was changed.")
	case paused:
		opName := "Merge"
		switch op {
		case "Cherry-pick Commit":
			opName = "Cherry-pick"
		case "Revert Commit":
			opName = "Revert"
		}
		n.title = tNowf("{0} Needs Your Help", tNow(opName))
		n.body = tNowf("These files conflict. The {0} is paused in your working tree: resolve them in Local Changes, then continue — or abort to go back.", tNow(strings.ToLower(opName)))
		if s.currentView() != viewChanges {
			n.retryLabel = tNow("Open Local Changes")
			n.retry = func() { s.showView(viewChanges) }
		}
	case op == "Fast-forward Merge":
		n.title = tNow("Can't Fast-Forward")
		n.body = capitalizeFirst(reason)
	default:
		n.title = tNowf("{0} Didn't Happen", tNow(op))
		n.body = capitalizeFirst(reason)
	}
	n.open = true
}

func capitalizeFirst(text string) string {
	if text == "" {
		return text
	}
	r, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[size:]
}

const gitNoticeMaxPaths = 8

func (s *Shell) gitNoticeDialog(c *ui.Context) {
	n := &s.gitNotice
	if !n.open {
		return
	}
	ui.Modal(c, &n.open, func() {
		w, _ := modalBounds(c, 430, 0, 320, 0)
		ui.Column(c).Width(w).MaxWidth(480).MinWidth(0).Gap(Spacing().L).Children(func() {
			modalTitle(c, n.title)
			ui.Text(c, n.body).FontSize(Typography().Body)
			if len(n.paths) > 0 {
				ui.Scroll(c).FillWidth().MaxHeight(160).Children(func() {
					ui.Column(c).FillWidth().Gap(Spacing().XS).Children(func() {
						for i, path := range n.paths {
							if i == gitNoticeMaxPaths {
								ui.Text(c, Tf(c, "and {0} more", len(n.paths)-i)).FontSize(Typography().Caption).TextColor(c.Theme().TextMuted)
								break
							}
							ui.Text(c, path).FontSize(Typography().BodySmall).Font(gdCodeFont()).SingleLine().Ellipsis("…")
						}
					})
				})
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(Spacing().M).Children(func() {
				if n.retry != nil && regularButton(c, n.retryLabel).Clicked() {
					retry := n.retry
					n.open = false
					retry()
				}
				if regularPrimaryButton(c, T(c, "OK")).AutoFocus().Clicked() {
					n.open = false
				}
			})
		})
	})
}
