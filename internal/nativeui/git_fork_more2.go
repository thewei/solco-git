package nativeui

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// pullWith pulls the branch's upstream with one integration mode. The plain
// header Pull stays fast-forward only; Merge and Rebase live in the Actions
// menu and report conflicts through the integration notice.
func (s *Shell) pullWith(mode gitworkbench.PullMode, op string) {
	s.runGitNetworkOp(op, func(ctx context.Context, root string) (string, error) {
		remote := s.git.runner.DefaultRemote(ctx, root)
		branch := s.git.runner.CurrentBranch(ctx, root)
		if branch == "" {
			return "", errGitOp("detached HEAD: check out a branch first")
		}
		theirs := branch
		if up := s.git.upstream; up.OK && up.Remote != "" {
			remote, theirs = up.Remote, up.Branch
		}
		if err := s.git.runner.Pull(ctx, root, remote, theirs, mode); err != nil {
			return "", err
		}
		return tNowf("Pulled {0}/{1}", remote, theirs), nil
	})
}

func (s *Shell) fetchAll(prune bool) {
	s.runGitNetworkOp("Fetch", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.FetchAll(ctx, root, prune); err != nil {
			return "", err
		}
		if prune {
			return tNow("Fetched all remotes and removed stale branches"), nil
		}
		return tNow("Fetched all remotes"), nil
	})
}

// confirmMergeSquash folds a branch into the working tree as staged changes.
func (s *Shell) confirmMergeSquash(target string) {
	if s.git == nil || s.git.root == "" || target == "" || target == s.currentBranchName() || s.git.opBusy {
		return
	}
	s.openConfirm("git-merge-squash", target, tNowf("Squash “{0}” Into the Working Tree?", target),
		tNow("All of its changes arrive as staged changes and no commit is made — review them, then Commit. Needs a clean working tree. If files conflict, the merge is cancelled and nothing changes."))
}

func (s *Shell) confirmCheckoutCommit(hash, subject string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || !gitworkbenchFullHash(hash) {
		return
	}
	s.openConfirm("git-checkout-detached", hash, tNowf("Check Out Commit “{0}”?", hash[:8]),
		tNowf("HEAD becomes detached at this commit. Commits made there belong to no branch until you create one. Git refuses if your local changes would be overwritten.\n\n{0}", subject))
}

func (s *Shell) confirmRestoreFile(hash, path string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || !gitworkbenchFullHash(hash) {
		return
	}
	s.openConfirm("git-restore-file", hash+"\x00"+path, tNowf("Restore “{0}” From {1}?", filepath.Base(path), hash[:8]),
		tNowf("Overwrites your working copy of {0} with that commit's version. It stays unstaged, so you can still review or discard it.", path))
}

// applyPatchFile asks for a patch file and applies it to the working tree.
func (s *Shell) applyPatchFile() {
	if s.git == nil || s.git.root == "" || s.git.opBusy {
		return
	}
	root := s.git.root
	win := s.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: tNow("Choose a patch to apply"), Message: tNow("The patch is applied to the working tree only — nothing is staged or committed. Repository ▸ Recovery… can take it back."),
		})
		s.applyOnUI(func() {
			if err != nil || len(paths) == 0 || paths[0] == "" {
				return
			}
			if s.git == nil || s.git.root != root {
				s.pendingToast = tNow("Repository changed. Reopen Apply Patch to continue.")
				return
			}
			if s.git.opBusy {
				return
			}
			file := paths[0]
			s.runGitOp("Apply Patch", func(ctx context.Context, root string) (string, error) {
				if err := s.git.runner.ApplyPatch(ctx, root, file); err != nil {
					return "", err
				}
				return tNowf("Applied {0} to the working tree", filepath.Base(file)), nil
			})
		})
	}()
}

type tagDialogState struct {
	open    bool
	root    string
	hash    string // "" = HEAD
	name    string
	message string
}

// openTagDialog asks for a tag name and an optional message (a message makes
// an annotated tag); hash "" tags HEAD.
func (s *Shell) openTagDialog(hash string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || (hash != "" && !gitworkbenchFullHash(hash)) || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.gitMore.tag = tagDialogState{open: true, root: s.git.root, hash: hash}
}

func (s *Shell) tagDialog(c *ui.Context) {
	d := &s.gitMore.tag
	if !d.open {
		return
	}
	title := tNow("New Tag")
	if d.hash != "" {
		title = tNowf("New Tag Here ({0})", d.hash[:8])
	}
	ui.Modal(c, &d.open, func() {
		modalTitle(c, title)
		submit := false
		ui.Column(c).Gap(Spacing().M).Children(func() {
			captionedField(c, T(c, "Tag name"), "", func() {
				submit = textField(c.Key("tag-name"), &d.name).Label(T(c, "Tag name")).AutoFocus().Width(380).Submitted()
			})
			captionedField(c, T(c, "Message"), T(c, "Optional. A message makes it an annotated tag."), func() {
				textArea(c.Key("tag-message"), &d.message).Label(T(c, "Tag message")).Width(380).Height(76)
			})
			ui.Row(c).Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					d.open = false
				}
				if regularPrimaryButton(c, T(c, "Create")).Disabled(strings.TrimSpace(d.name) == "").Clicked() {
					submit = true
				}
			})
		})
		name := strings.TrimSpace(d.name)
		if !submit || name == "" {
			return
		}
		root, hash, message := d.root, d.hash, d.message
		d.open = false
		s.createTagAt(root, hash, name, message)
	})
}

// createTagAt creates the tag for the repository the dialog was opened on; a
// submit after the context moved on is refused rather than applied elsewhere.
func (s *Shell) createTagAt(root, hash, name, message string) {
	if s.git == nil || s.git.root != root {
		s.pendingToast = tNow("Repository changed. Reopen the dialog to continue.")
		return
	}
	s.runGitOp("Create Tag", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.CreateTagAnnotated(ctx, root, name, hash, message); err != nil {
			return "", err
		}
		return tNowf("Created tag {0}", name), nil
	})
}

// tagRemote is the remote a tag is pushed to / removed from: the branch's own
// upstream remote, else origin, else the first one.
func (s *Shell) tagRemote() string {
	if up := s.git.upstream; up.OK && up.Remote != "" {
		return up.Remote
	}
	first := ""
	for _, r := range s.git.remotes {
		if r.Name == "origin" {
			return r.Name
		}
		if first == "" {
			first = r.Name
		}
	}
	return first
}

func (s *Shell) confirmDeleteRemoteTag(name string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy {
		return
	}
	remote := s.tagRemote()
	if remote == "" {
		s.pendingToast = tNow("This repository has no remote.")
		return
	}
	s.openConfirm("git-delete-remote-tag", remote+"\x00"+name, tNowf("Delete Tag “{0}” From {1}?", name, remote),
		tNow("Removes the tag from the remote server for everyone. Your local tag stays."))
}

func (s *Shell) worktreeMenu(m *ui.Menu, wt gitworkbench.Worktree, main bool) {
	if !wt.Bare && s.w != nil && m.Item(tNow("Open as Repository")).Disabled(s.git.opBusy).Chosen() {
		s.w.openRepository(wt.Path, viewChanges, "")
	}
	if m.Item(tNow("Copy Path")).Chosen() {
		s.copyToClipboard(wt.Path)
	}
	if !wt.Bare && m.Item(tNow("Reveal in Finder")).Chosen() {
		s.openExternalPathParent(wt.Path)
	}
	if !main {
		m.Separator()
		if m.Item(tNow("Remove Worktree…")).Disabled(s.git.opBusy).Chosen() {
			s.openWorktreeRemove(wt.Path)
		}
	}
}

// gdConflictItems resolves one conflicted file: keep either side, or accept
// the file as edited by hand.
func (s *Shell) gdConflictItems(m *ui.Menu, cf *gitworkbench.ChangeFile) {
	if m.Item(tNow("Resolve Conflicts…")).Disabled(s.git.opBusy).Chosen() {
		s.openConflictEditor(cf.Path)
	}
	m.Separator()
	if m.Item(tNow("Keep Current Branch's Version")).Disabled(s.git.opBusy).Chosen() {
		s.resolveConflictSide(cf.Path, gitworkbench.ConflictOurs, "Kept the current branch's version of ")
	}
	if m.Item(tNow("Take Incoming Version")).Disabled(s.git.opBusy).Chosen() {
		s.resolveConflictSide(cf.Path, gitworkbench.ConflictTheirs, "Took the incoming version of ")
	}
	if m.Item(tNow("Mark as Resolved")).Disabled(s.git.opBusy).Chosen() {
		s.resolveConflictSide(cf.Path, gitworkbench.ConflictMarked, "Marked resolved: ")
	}
	m.Separator()
}

func (s *Shell) stashFile(path string) {
	s.runGitOp("Stash", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.StashPushPaths(ctx, root, "", []string{path}); err != nil {
			return "", err
		}
		return tNowf("Stashed {0}", path), nil
	})
}

func (s *Shell) confirmDropAllStashes() {
	if s.git == nil || s.git.root == "" || s.git.opBusy || len(s.git.stashes) == 0 {
		return
	}
	s.openConfirm("git-stash-clear", "", tNowf("Drop All {0} Stashes?", itoa(len(s.git.stashes))),
		tNow("Solco Git keeps a recovery point: Repository ▸ Recovery… puts all of them back."))
}

type reflogSheetState struct {
	open    bool
	loading bool
	err     string
	entries []gitworkbench.ReflogEntry
	list    ui.ListState
	gen     int
}

func (s *Shell) openReflogSheet() {
	if s.git == nil || s.git.root == "" || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	r := &s.gitMore.reflog
	r.gen++
	gen := r.gen
	*r = reflogSheetState{open: true, loading: true, gen: gen}
	root := s.git.root
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		entries, err := s.git.runner.Reflog(ctx, root, gitworkbench.MaxReflogEntries)
		s.applyOnUI(func() {
			r := &s.gitMore.reflog
			if !r.open || r.gen != gen || s.git == nil || s.git.root != root {
				return
			}
			r.loading = false
			if err != nil {
				r.err = gitFailureText(err)
				return
			}
			r.entries = entries
		})
	}()
}

func (s *Shell) reflogSheet(c *ui.Context) {
	r := &s.gitMore.reflog
	if !r.open {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.open, func() {
		w, h := modalBounds(c, 760, 520, 340, 240)
		ui.Column(c).Width(w).MaxWidth(900).Height(h).MinHeight(240).MinWidth(0).Gap(Spacing().M).Children(func() {
			modalTitle(c, T(c, "Reflog"))
			ui.Text(c, T(c, "Where HEAD has been, newest first. Right-click an entry to go back to it.")).
				FontSize(Typography().BodySmall).TextColor(t.TextMuted)
			switch {
			case r.loading:
				busyNote(c, T(c, "Reading…"))
			case r.err != "":
				ui.Text(c, r.err).FontSize(Typography().Body).TextColor(t.Warning)
			case len(r.entries) == 0:
				ui.Text(c, T(c, "HEAD has not moved yet.")).FontSize(Typography().Body).TextColor(t.TextMuted)
			default:
				ui.List(c, &r.list, len(r.entries), func(i int) {
					if i < 0 || i >= len(r.entries) {
						return
					}
					s.reflogRow(c, r.entries[i])
				}).Grow(1).MinHeight(0)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if regularPrimaryButton(c, T(c, "Close")).Clicked() {
					r.open = false
				}
			})
		})
	})
}

func (s *Shell) reflogRow(c *ui.Context, e gitworkbench.ReflogEntry) {
	t := c.Theme()
	row := ui.Row(c).Gap(8).Padding(4, 8).Radius(treeRowRadius).AlignItems(ui.Center).MinWidth(0)
	if row.Hovered() {
		row.Background(designTokens(t.Dark).SidebarHover)
	}
	if row.Clicked() {
		s.gitMore.reflog.open = false
		s.showGitCommits()
		s.reviewCommit(e.Hash)
	}
	tipped(c, row, e.Action+"\n"+e.Subject+" · "+gdCommitTime(e.Time)+"\n"+e.Selector+" · "+e.Hash)
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item(T(c, "Check Out This Commit…")).Disabled(s.git.opBusy).Chosen() {
			s.gitMore.reflog.open = false
			s.confirmCheckoutCommit(e.Hash, e.Subject)
		}
		if m.Item(T(c, "New Branch Here…")).Disabled(s.git.opBusy).Chosen() {
			s.gitMore.reflog.open = false
			s.openCreateAt("git-create-branch-at", e.Hash)
		}
		m.Submenu(T(c, "Reset Current Branch to Here"), func(sub *ui.Menu) {
			for _, mode := range []gitworkbench.ResetMode{gitworkbench.ResetSoft, gitworkbench.ResetMixed, gitworkbench.ResetHard} {
				if sub.Item(resetModeText[mode][0] + "…").Disabled(s.git.opBusy).Chosen() {
					s.gitMore.reflog.open = false
					s.confirmResetTo(e.Hash, e.Subject, mode)
				}
			}
		})
		m.Separator()
		if m.Item(T(c, "Copy Commit Hash")).Chosen() {
			s.copyToClipboard(e.Hash)
		}
	})
	kind, detail := reflogParts(e.Action)
	row.Children(func() {
		// kind chip · what happened · commit · how long ago: the selector
		// (HEAD@{n}) is in the tooltip, where nobody reads it by eye.
		ui.Row(c).Size(70, 18).Shrink(0).Center().Radius(treeRowRadius).
			Background(t.TextMuted.Alpha(0.14)).Children(func() {
			ui.Text(c, kind).FontSize(Typography().Caption).FontWeight(WeightMedium).TextColor(t.TextMuted).SingleLine()
		})
		ui.Text(c, detail).FontSize(Typography().Body).Grow(1).MinWidth(0).SingleLine()
		ui.Text(c, e.Hash[:min(8, len(e.Hash))]).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.Accent).Shrink(0).SingleLine()
		ui.Text(c, gdRelativeTime(c.Locale(), e.Time)).FontSize(Typography().BodySmall).TextColor(t.TextMuted).
			Width(72).TextAlign(ui.End).Shrink(0).SingleLine()
	})
}

// reflogParts splits a reflog message into the kind of move (its first word)
// and the rest: "rebase (finish): returning to x" → "rebase", "(finish) ·
// returning to x".
func reflogParts(action string) (kind, detail string) {
	head, msg, _ := strings.Cut(strings.TrimSpace(action), ": ")
	kind, mod, _ := strings.Cut(head, " ")
	switch {
	case kind == "":
		return "head", action
	case mod == "":
		return kind, msg
	case msg == "":
		return kind, mod
	}
	return kind, mod + " · " + msg
}

type submoduleDialogState struct {
	open bool
	root string
	url  string
	path string
}

func (s *Shell) openAddSubmoduleDialog() {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	s.gitMore.submodule = submoduleDialogState{open: true, root: s.git.root}
}

// submoduleFolder guesses the folder from the address: the repository name.
func submoduleFolder(address string) string {
	address = strings.TrimSuffix(strings.TrimSpace(address), "/")
	address = strings.TrimSuffix(address, ".git")
	if i := strings.LastIndexAny(address, "/:"); i >= 0 {
		address = address[i+1:]
	}
	return address
}

func (s *Shell) submoduleDialog(c *ui.Context) {
	d := &s.gitMore.submodule
	if !d.open {
		return
	}
	ui.Modal(c, &d.open, func() {
		modalTitle(c, T(c, "Add Submodule"))
		submit := false
		ui.Column(c).Gap(Spacing().M).Children(func() {
			captionedField(c, T(c, "Repository address"), "", func() {
				submit = textField(c.Key("sub-url"), &d.url).Label(T(c, "Repository address")).Placeholder("https://github.com/you/lib.git").AutoFocus().Width(380).Submitted()
			})
			captionedField(c, T(c, "Folder"), T(c, "Optional. Defaults to the repository name."), func() {
				submit = textField(c.Key("sub-path"), &d.path).Label(T(c, "Submodule folder")).Placeholder(fallbackText(submoduleFolder(d.url), "lib")).Width(380).Submitted() || submit
			})
			address := strings.TrimSpace(d.url)
			folder := strings.TrimSpace(d.path)
			if folder == "" {
				folder = submoduleFolder(address)
			}
			valid := address != "" && folder != ""
			ui.Row(c).Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					d.open = false
				}
				if regularPrimaryButton(c, T(c, "Add")).Disabled(!valid).Clicked() {
					submit = true
				}
			})
		})
		address := strings.TrimSpace(d.url)
		folder := strings.TrimSpace(d.path)
		if folder == "" {
			folder = submoduleFolder(address)
		}
		if !submit || address == "" || folder == "" {
			return
		}
		root := d.root
		d.open = false
		if s.git == nil || s.git.root != root {
			s.pendingToast = tNow("Repository changed. Reopen the dialog to continue.")
			return
		}
		s.runGitNetworkOp("Add Submodule", func(ctx context.Context, root string) (string, error) {
			if err := s.git.runner.AddSubmodule(ctx, root, address, folder); err != nil {
				return "", err
			}
			return tNowf("Added submodule {0} — Commit to record it", folder), nil
		})
	})
}

func (s *Shell) confirmRemoveSubmodule(path string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy {
		return
	}
	s.openConfirm("git-remove-submodule", path, tNowf("Remove Submodule “{0}”?", path),
		tNow("Unregisters it and deletes its folder; the removal is staged for the next Commit. Git refuses if the submodule has local changes."))
}

// commitWebRepo reads the remote a commit link points at: the branch's own
// remote, else origin. ok is false for a local-path or unparsable remote.
func (s *Shell) commitWebRepo() (gitworkbench.WebRepo, bool) {
	if s.git == nil {
		return gitworkbench.WebRepo{}, false
	}
	remote := s.tagRemote()
	if remote == "" {
		return gitworkbench.WebRepo{}, false
	}
	return gitworkbench.ParseWebRepo(s.remoteURL(remote))
}

// commitLinkItems adds "Copy Commit Link" / "Open on <Host>" to a commit menu
// when the remote is a web-hosted repository.
func (s *Shell) commitLinkItems(m *ui.Menu, hash string) {
	web, ok := s.commitWebRepo()
	if !ok {
		return
	}
	link := web.CommitURL(hash)
	if m.Item(tNow("Copy Commit Link")).Chosen() {
		s.copyToClipboard(link)
	}
	if m.Item(tNowf("Open on {0}", web.Name())).Chosen() {
		s.openExternalURL(link)
	}
}
