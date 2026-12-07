package nativeui

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

type stashFileChoice struct {
	path string
	on   bool
}

type stashDialogState struct {
	open bool
	kind string // "save" | "apply"
	root string
	// save
	message string
	files   []stashFileChoice
	list    ui.ListState
	// apply
	hash        string
	title       string
	deleteAfter bool
}

// openSaveStashDialog asks for a message and the files to put away; every
// changed file starts ticked, so confirming stashes the whole change set.
func (s *Shell) openSaveStashDialog() {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	snap := s.gitSnapshot()
	if snap == nil || len(snap.Files) == 0 {
		return
	}
	s.closeTransientModals()
	files := make([]stashFileChoice, 0, len(snap.Files))
	for _, f := range snap.Files {
		files = append(files, stashFileChoice{path: f.Path, on: true})
	}
	s.gitMore.stash = stashDialogState{open: true, kind: "save", root: s.git.root, files: files}
}

// openApplyStashDialog is Fork's Apply Stash sheet for one stash.
func (s *Shell) openApplyStashDialog(st gitworkbench.Stash) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.gitMore.stash = stashDialogState{open: true, kind: "apply", root: s.git.root, hash: st.Hash, title: stashTitle(st.Subject)}
}

// openRenameStash asks for a stash's new message; the stash is identified by
// its commit, which survives the list shifting.
func (s *Shell) openRenameStash(st gitworkbench.Stash) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.openTextDialog("git-rename-stash", s.git.root+"\x00"+st.Hash, tNow("Rename Stash"), tNow("Enter new stash message"), stashTitle(st.Subject))
	s.dialogAction = "Rename"
}

func (s *Shell) stashDialog(c *ui.Context) {
	d := &s.gitMore.stash
	if !d.open {
		return
	}
	switch d.kind {
	case "apply":
		s.applyStashDialog(c, d)
	default:
		s.saveStashDialog(c, d)
	}
}

func (s *Shell) saveStashDialog(c *ui.Context, d *stashDialogState) {
	t := c.Theme()
	ticked := 0
	for _, f := range d.files {
		if f.on {
			ticked++
		}
	}
	submit := false
	ui.Modal(c, &d.open, func() {
		modalTitle(c, T(c, "Save Stash"))
		w, _ := modalBounds(c, 420, 0, 320, 0)
		ui.Column(c).Width(w).MaxWidth(480).Gap(Spacing().M).Children(func() {
			ui.Text(c, T(c, "Save your local changes to a new stash. Staged and unstaged changes are stashed, new files included.")).
				FontSize(Typography().BodySmall).TextColor(t.TextMuted)
			captionedField(c, T(c, "Stash message"), "Optional.", func() {
				submit = textField(c.Key("stash-message"), &d.message).Label(T(c, "Stash message")).AutoFocus().FillWidth().Submitted()
			})
			if len(d.files) > 1 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, T(c, "Files")).FontSize(Typography().BodySmall).FontWeight(WeightMedium)
					ui.Spacer(c)
					all := ticked == len(d.files)
					label := tNow("Select all")
					if all {
						label = tNow("Select none")
					}
					if regularButton(c, label).Clicked() {
						for i := range d.files {
							d.files[i].on = !all
						}
					}
				})
				rows := min(len(d.files), 8)
				listH := float32(rows) * 30
				if _, winH := c.Size(); winH > 0 {
					listH = min(listH, max(float32(72), winH-280))
				}
				ui.List(c, &d.list, len(d.files), func(i int) {
					if i < 0 || i >= len(d.files) {
						return
					}
					ui.Checkbox(c.Key("stash-file-"+d.files[i].path), &d.files[i].on, d.files[i].path)
				}).Height(listH).MinHeight(0)
			}
			ui.Row(c).Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					d.open = false
				}
				if regularPrimaryButton(c, T(c, "Stash")).Disabled(ticked == 0).Clicked() {
					submit = true
				}
			})
		})
	})
	if !submit || ticked == 0 || !d.open {
		return
	}
	root, message := d.root, strings.TrimSpace(d.message)
	var paths []string
	for _, f := range d.files {
		if f.on {
			paths = append(paths, f.path)
		}
	}
	whole := len(paths) == len(d.files)
	d.open = false
	s.submitSaveStash(root, message, paths, whole)
}

func (s *Shell) submitSaveStash(root, message string, paths []string, whole bool) {
	if s.git == nil || s.git.root != root {
		s.pendingToast = tNow("Repository changed. Reopen the dialog to continue.")
		return
	}
	s.runGitOp("Stash", func(ctx context.Context, root string) (string, error) {
		if whole {
			if err := s.git.runner.StashPush(ctx, root, message); err != nil {
				return "", err
			}
			return tNow("Changes stashed"), nil
		}
		if err := s.git.runner.StashPushPaths(ctx, root, message, paths); err != nil {
			return "", err
		}
		return tNowf("Stashed {0:file|files}", len(paths)), nil
	})
}

func (s *Shell) applyStashDialog(c *ui.Context, d *stashDialogState) {
	t := c.Theme()
	submit := false
	ui.Modal(c, &d.open, func() {
		modalTitle(c, T(c, "Apply Stash"))
		w, _ := modalBounds(c, 420, 0, 320, 0)
		ui.Column(c).Width(w).MaxWidth(480).Gap(Spacing().M).Children(func() {
			ui.Text(c, T(c, "Apply changes of the stash to your working directory.")).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
			ui.Row(c).Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T(c, "Stash:")).FontSize(Typography().BodySmall).FontWeight(WeightMedium)
				ui.Text(c, d.title).FontSize(Typography().Body).SingleLine()
			})
			ui.Column(c).Gap(Spacing().XS).Children(func() {
				ui.Checkbox(c.Key("stash-delete-after"), &d.deleteAfter, T(c, "Delete stash after applying"))
				ui.Text(c, T(c, "Stash will not be deleted if a conflict occurs.")).FontSize(Typography().Caption).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					d.open = false
				}
				if regularPrimaryButton(c, T(c, "Apply")).AutoFocus().Clicked() {
					submit = true
				}
			})
		})
	})
	if !submit || !d.open {
		return
	}
	root, hash, drop := d.root, d.hash, d.deleteAfter
	d.open = false
	if s.git == nil || s.git.root != root {
		s.pendingToast = tNow("Repository changed. Reopen the dialog to continue.")
		return
	}
	i := slices.IndexFunc(s.git.stashes, func(st gitworkbench.Stash) bool { return st.Hash == hash })
	if i < 0 {
		s.pendingToast = tNow("That stash no longer exists.")
		return
	}
	if drop {
		s.popStash(s.git.stashes[i].Ref)
	} else {
		s.applyStash(s.git.stashes[i].Ref)
	}
}

// renameStash completes the Rename Stash text dialog (target = root, hash).
func (s *Shell) renameStash(hash, message string) {
	s.runGitOp("Rename Stash", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.StashRename(ctx, root, hash, message); err != nil {
			return "", err
		}
		return tNow("Stash renamed"), nil
	})
}

// recentStashItems is the Changes menu's list of the newest stashes, each
// opening the Apply Stash sheet (Fork's "Recent Stashes").
func (s *Shell) recentStashItems(m *ui.Menu) {
	const most = 5
	for i, st := range s.git.stashes {
		if i == most {
			break
		}
		title := stashTitle(st.Subject)
		if len([]rune(title)) > 48 {
			title = string([]rune(title)[:47]) + "…"
		}
		if m.Item(title).Disabled(s.git.opBusy).Chosen() {
			s.openApplyStashDialog(st)
		}
	}
}
