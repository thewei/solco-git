package nativeui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitMoreState is the presentation state of the sheets and dialogs below.
type gitMoreState struct {
	// pushAfterCommit makes the Commit dialog's success continue with a Push
	// ("Commit and Push…"); cleared whenever the dialog opens or is cancelled.
	pushAfterCommit bool

	remote    remoteDialogState
	rebase    rebaseSheetState
	file      fileSheetState
	tag       tagDialogState
	reflog    reflogSheetState
	recovery  recoverySheetState
	commands  commandLogState
	history   historySheetState
	patchDest patchDestState
	courier   courierState
	stashPick stashLinesState
	cfilter   commitFilterState
	conflict  conflictSheetState
	submodule submoduleDialogState
	stash     stashDialogState
	push      multiPushState
	keys      keyHelpState
	replayGen uint64

	autoFetchTimer *time.Timer
}

func (s *Shell) confirmDeleteRemoteBranch(ref string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy {
		return
	}
	s.openConfirm("git-delete-remote-branch", ref, tNowf("Delete Remote Branch “{0}”?", ref),
		tNow("Removes the branch from the remote server for everyone. Local branches are not touched."))
}

var resetModeText = map[gitworkbench.ResetMode][2]string{
	gitworkbench.ResetSoft:  {N("Soft"), N("Moves the current branch to this commit. The commits after it become staged changes.")},
	gitworkbench.ResetMixed: {N("Mixed"), N("Moves the current branch to this commit. The commits after it become unstaged changes; nothing is deleted.")},
	gitworkbench.ResetHard:  {N("Hard"), N("Moves the current branch to this commit and rewrites the files to match. Needs a clean working tree; the dropped commits stay in Git's reflog.")},
}

func (s *Shell) confirmResetTo(hash, subject string, mode gitworkbench.ResetMode) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || !gitworkbenchFullHash(hash) {
		return
	}
	text := resetModeText[mode]
	s.openConfirm("git-reset-"+string(mode), hash, tNowf("Reset Current Branch to Here ({0})?", tNow(text[0])),
		tNow(text[1])+"\n\n"+subject)
}

func (s *Shell) runReset(hash string, mode gitworkbench.ResetMode) {
	s.runGitOp("Reset", func(ctx context.Context, root string) (string, error) {
		previous, err := s.git.runner.ResetTo(ctx, root, hash, mode)
		if err != nil {
			return "", err
		}
		note := tNowf("Branch reset ({0})", string(mode))
		if len(previous) >= 7 {
			note += tNowf(" — it was at {0}", previous[:7])
		}
		return note, nil
	})
}

func (s *Shell) runDeleteRemoteBranch(ref string) {
	remote, name, ok := strings.Cut(ref, "/")
	if !ok {
		return
	}
	s.runGitNetworkOp("Delete Remote Branch", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.DeleteRemoteBranch(ctx, root, remote, name); err != nil {
			return "", err
		}
		return tNowf("Deleted {0} on the server", ref), nil
	})
}

func (s *Shell) trackingMenu(m *ui.Menu, branch string) {
	var current string
	for _, b := range s.git.branches {
		if b.Name == branch {
			current = b.Upstream
		}
	}
	m.Submenu(tNow("Tracking"), func(sub *ui.Menu) {
		shown := 0
		for _, rb := range s.git.remoteBranches {
			if shown == 40 {
				break
			}
			shown++
			ref := rb.Remote + "/" + rb.Name
			if sub.Item(ref).Checked(ref == current).Disabled(s.git.opBusy).Chosen() {
				s.setUpstream(branch, ref)
			}
		}
		if shown > 0 {
			sub.Separator()
		}
		if sub.Item(tNow("Stop Tracking")).Disabled(current == "" || s.git.opBusy).Chosen() {
			s.runGitOp("Unset Upstream", func(ctx context.Context, root string) (string, error) {
				if err := s.git.runner.UnsetUpstream(ctx, root, branch); err != nil {
					return "", err
				}
				return tNowf("{0} no longer tracks anything", branch), nil
			})
		}
	})
}

func (s *Shell) setUpstream(branch, ref string) {
	s.runGitOp("Set Upstream", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.SetUpstream(ctx, root, branch, ref); err != nil {
			return "", err
		}
		return tNowf("{0} now tracks {1}", branch, ref), nil
	})
}

// savePatch asks where to write one commit's patch, then writes it.
func (s *Shell) savePatch(hash, subject string) {
	if !gitworkbenchFullHash(hash) {
		return
	}
	s.savePatchFile(tNow("Save commit as patch"), hash[:8]+"-"+patchFileStem(fallbackText(subject, hash[:8])),
		func(ctx context.Context, root string) ([]byte, error) {
			return s.git.runner.FormatPatch(ctx, root, hash)
		})
}

// saveStashPatch writes one stash entry (untracked files included) as a patch.
func (s *Shell) saveStashPatch(ref, subject string) {
	s.savePatchFile(tNow("Save stash as patch"), "stash-"+patchFileStem(stashTitle(subject)),
		func(ctx context.Context, root string) ([]byte, error) { return s.git.runner.StashPatch(ctx, root, ref) })
}

// saveWorkingPatch writes the working changes — staged, unstaged and
// untracked — as one patch, without touching the repository's own index.
func (s *Shell) saveWorkingPatch() {
	branch := "changes"
	if snap := s.gitSnapshot(); snap != nil && snap.Branch != "" {
		branch = snap.Branch
	}
	s.savePatchFile(tNow("Save changes as patch"), "changes-"+patchFileStem(branch),
		func(ctx context.Context, root string) ([]byte, error) { return s.git.runner.WorkingPatch(ctx, root) })
}

// patchFileStem makes a subject safe and short enough for a file name.
func patchFileStem(text string) string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == ':' || r == '\\' || r == ' ' {
			return '-'
		}
		return r
	}, text)
	if len(name) > 60 {
		name = strings.ToValidUTF8(name[:60], "")
	}
	return name
}

// savePatchFile produces a patch off the UI thread, asks for a destination
// and writes it. A refusal or write failure is a toast, never silent.
func (s *Shell) savePatchFile(title, stem string, produce func(ctx context.Context, root string) ([]byte, error)) {
	if s.git == nil || s.git.root == "" {
		return
	}
	root := s.git.root
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitOpTimeout)
		defer cancel()
		patch, err := produce(ctx, root)
		s.applyOnUI(func() {
			if err != nil {
				s.pendingToast = tNowf("Save as Patch failed: {0}", gitFailureText(err))
				return
			}
			path, derr := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent: s.win, Title: title, DefaultPath: stem + ".patch", ButtonLabel: "Save",
			})
			if derr != nil || path == "" {
				return
			}
			if werr := os.WriteFile(path, patch, 0o644); werr != nil {
				s.pendingToast = tNowf("Could not write the patch: {0}", werr.Error())
				return
			}
			s.pendingToast = tNowf("Patch saved to {0}", filepath.Base(path))
		})
	}()
}

// compareToWorktree reviews one commit against the working tree.
func (s *Shell) compareToWorktree(hash string) {
	s.reviewCommitAs(hash, true)
}

// afterCommitPush continues a "Commit and Push…" with the Push, once.
func (s *Shell) afterCommitPush() {
	if !s.gitMore.pushAfterCommit {
		return
	}
	s.gitMore.pushAfterCommit = false
	s.pushRepo()
}

type remoteDialogState struct {
	open     bool
	root     string
	mode     string // "add" | "url" | "rename"
	name     string
	url      string
	newName  string
	original string // the remote being edited
}

func (s *Shell) openRemoteDialog(mode, remote string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	d := &s.gitMore.remote
	*d = remoteDialogState{open: true, root: s.git.root, mode: mode, original: remote, newName: remote}
	if mode == "url" {
		for _, r := range s.git.remotes {
			if r.Name == remote {
				d.url = r.FetchURL
			}
		}
	}
}

func (s *Shell) fetchRemote(remote string) {
	s.runGitNetworkOp("Fetch", func(ctx context.Context, root string) (string, error) {
		if err := s.git.runner.Fetch(ctx, root, remote); err != nil {
			return "", err
		}
		return tNowf("Fetched {0}", remote), nil
	})
}

func (s *Shell) remoteMenu(m *ui.Menu, remote string) {
	if m.Item(tNow("Fetch")).Disabled(s.git.opBusy).Chosen() {
		s.fetchRemote(remote)
	}
	rawURL := s.remoteURL(remote)
	if webURL := remoteWebURL(rawURL); webURL != "" {
		if m.Item(tNow("Open in Browser")).Chosen() {
			s.openExternalURL(webURL)
		}
	}
	if rawURL != "" {
		if m.Item(tNow("Copy Remote URL")).Chosen() {
			s.copyToClipboard(rawURL)
			s.pendingToast = tNow("Copied remote URL")
		}
	}
	m.Separator()
	if m.Item(tNow("Edit Remote URL…")).Disabled(s.git.opBusy).Chosen() {
		s.openRemoteDialog("url", remote)
	}
	if m.Item(tNow("Rename Remote…")).Disabled(s.git.opBusy).Chosen() {
		s.openRemoteDialog("rename", remote)
	}
	if m.Item(tNow("Remove Remote…")).Disabled(s.git.opBusy).Chosen() {
		s.openConfirm("git-remove-remote", remote, tNowf("Remove Remote “{0}”?", remote),
			tNow("Forgets the remote and its remote-tracking branches. Nothing changes on the server."))
	}
}

// remoteWebURL converts an SSH or HTTPS Git remote URL into a safe browser URL.
func remoteWebURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var web string
	switch {
	case strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://"):
		web = raw
	case strings.HasPrefix(raw, "ssh://"):
		rest := strings.TrimPrefix(raw, "ssh://")
		if _, after, ok := strings.Cut(rest, "@"); ok {
			rest = after
		}
		web = "https://" + rest
	default:
		if _, after, ok := strings.Cut(raw, "@"); ok {
			if host, path, ok2 := strings.Cut(after, ":"); ok2 && host != "" && path != "" {
				web = "https://" + host + "/" + path
			}
		}
	}
	web = strings.TrimSuffix(web, ".git")
	if !safeExternalURL(web) {
		return ""
	}
	return web
}

// remoteURL is the configured fetch address of a remote ("" when unknown).
func (s *Shell) remoteURL(name string) string {
	for _, r := range s.git.remotes {
		if r.Name == name {
			return r.FetchURL
		}
	}
	return ""
}

// remotesWithoutBranches are configured remotes nothing has been fetched
// from yet; the tree is built from branches, so they would otherwise be
// invisible.
func (s *Shell) remotesWithoutBranches() []gitworkbench.Remote {
	var out []gitworkbench.Remote
	for _, r := range s.git.remotes {
		has := false
		for _, b := range s.git.remoteBranches {
			if b.Remote == r.Name {
				has = true
				break
			}
		}
		if !has {
			out = append(out, r)
		}
	}
	return out
}

func (s *Shell) remoteDialog(c *ui.Context) {
	d := &s.gitMore.remote
	if !d.open {
		return
	}
	title, action := tNow("Add Remote"), tNow("Add")
	switch d.mode {
	case "url":
		title, action = tNow("Edit Remote URL"), tNow("Save")
	case "rename":
		title, action = tNow("Rename Remote"), tNow("Rename")
	}
	ui.Modal(c, &d.open, func() {
		modalTitle(c, title)
		submit := false
		ui.Column(c).Gap(Spacing().M).Children(func() {
			switch d.mode {
			case "add":
				captionedField(c, T(c, "Remote name"), "", func() {
					f := textField(c.Key("remote-name"), &d.name).Label(T(c, "Remote name")).Placeholder("origin").AutoFocus().Width(380)
					submit = submit || f.Submitted()
				})
				captionedField(c, T(c, "Address"), "", func() {
					u := textField(c.Key("remote-url"), &d.url).Label(T(c, "Address")).Placeholder("https://github.com/you/repo.git or git@host:you/repo.git").Width(380)
					submit = submit || u.Submitted()
				})
			case "url":
				ui.Text(c, d.original).FontSize(Typography().Body).FontWeight(WeightSemibold)
				captionedField(c, T(c, "Address"), "", func() {
					u := textField(c.Key("remote-url"), &d.url).Label(T(c, "Address")).AutoFocus().Width(380)
					submit = u.Submitted()
				})
			case "rename":
				captionedField(c, Tf(c, "New name for {0}", d.original), "", func() {
					f := textField(c.Key("remote-new"), &d.newName).Label(Tf(c, "New name for {0}", d.original)).AutoFocus().Width(380)
					submit = f.Submitted()
				})
			}
			name, url, newName := strings.TrimSpace(d.name), strings.TrimSpace(d.url), strings.TrimSpace(d.newName)
			valid := false
			switch d.mode {
			case "add":
				valid = name != "" && url != ""
			case "url":
				valid = url != ""
			case "rename":
				valid = newName != "" && newName != d.original
			}
			ui.Row(c).Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					d.open = false
				}
				if regularPrimaryButton(c, action).Disabled(!valid).Clicked() {
					submit = true
				}
			})
		})
		mode, name, url, newName, original, root := d.mode, strings.TrimSpace(d.name), strings.TrimSpace(d.url), strings.TrimSpace(d.newName), d.original, d.root
		valid := false
		switch mode {
		case "add":
			valid = name != "" && url != ""
		case "url":
			valid = url != ""
		case "rename":
			valid = newName != "" && newName != original
		}
		if !submit || !valid {
			return
		}
		d.open = false
		if s.git == nil || s.git.root != root {
			s.pendingToast = tNow("Repository changed. Reopen the dialog to continue.")
			return
		}
		switch mode {
		case "add":
			s.runGitOp("Add Remote", func(ctx context.Context, root string) (string, error) {
				if err := s.git.runner.AddRemote(ctx, root, name, url); err != nil {
					return "", err
				}
				return tNowf("Added remote {0} — Fetch it to see its branches", name), nil
			})
		case "url":
			s.runGitOp("Edit Remote", func(ctx context.Context, root string) (string, error) {
				if err := s.git.runner.SetRemoteURL(ctx, root, original, url); err != nil {
					return "", err
				}
				return tNowf("Updated {0}", original), nil
			})
		case "rename":
			s.runGitOp("Rename Remote", func(ctx context.Context, root string) (string, error) {
				if err := s.git.runner.RenameRemote(ctx, root, original, newName); err != nil {
					return "", err
				}
				return tNowf("Renamed {0} to {1}", original, newName), nil
			})
		}
	})
}

func submoduleBadge(st gitworkbench.SubmoduleState) string {
	switch st {
	case gitworkbench.SubmoduleUninitialized:
		return tNow("not set up")
	case gitworkbench.SubmoduleModified:
		return "moved"
	case gitworkbench.SubmoduleConflict:
		return "conflict"
	}
	return ""
}

func (s *Shell) submodulesSection(c *ui.Context) {
	if len(s.git.submodules) == 0 {
		return
	}
	s.gitSidebarSection(c, "Submodules", len(s.git.submodules), nil, func() {
		shown := 0
		for _, sm := range s.git.submodules {
			if !gitRefMatches(s.gitRefsFilter, sm.Path, sm.Describe) {
				continue
			}
			shown++
			sub := sm
			s.gitTreeRow(c, gitTreeItem{title: filepath.Base(sub.Path), tooltip: sub.Path + "  " + sub.Commit[:min(8, len(sub.Commit))],
				kind: "Submodule", glyph: iconFolder, badge: submoduleBadge(sub.State)}, func() {},
				func(m *ui.Menu) {
					update := tNow("Update Submodule")
					if sub.State == gitworkbench.SubmoduleUninitialized {
						update = tNow("Set Up Submodule")
					}
					if m.Item(update).Disabled(s.git.opBusy).Chosen() {
						s.runGitNetworkOp("Update Submodule", func(ctx context.Context, root string) (string, error) {
							if err := s.git.runner.UpdateSubmodule(ctx, root, sub.Path); err != nil {
								return "", err
							}
							return tNowf("{0} is at the commit this repository records", sub.Path), nil
						})
					}
					if m.Item(T(c, "Show in Finder")).Disabled(sub.State == gitworkbench.SubmoduleUninitialized).Chosen() {
						s.openExternalPathParent(filepath.Join(s.git.root, sub.Path))
					}
					m.Separator()
					if m.Item(T(c, "Copy Path")).Chosen() {
						s.copyToClipboard(sub.Path)
					}
					if m.Item(T(c, "Remove Submodule…")).Disabled(s.git.opBusy).Chosen() {
						s.confirmRemoveSubmodule(sub.Path)
					}
				})
		}
		s.gitEmptySection(c, shown)
	})
}

type fileSheetState struct {
	open    bool
	mode    string // "history" | "blame"
	path    string
	loading bool
	err     string
	commits []gitworkbench.CommitInfo
	blame   []gitworkbench.BlameLine
	list    ui.ListState
	gen     int
}

func (s *Shell) openFileSheet(mode, path, rev string) {
	if s.git == nil || s.git.root == "" || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	f := &s.gitMore.file
	f.gen++
	gen := f.gen
	*f = fileSheetState{open: true, mode: mode, path: path, loading: true, gen: gen}
	root := s.git.root
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		var (
			commits []gitworkbench.CommitInfo
			blame   []gitworkbench.BlameLine
			err     error
		)
		if mode == "history" {
			commits, err = s.git.runner.FileHistory(ctx, root, path, 300)
		} else {
			blame, err = s.git.runner.Blame(ctx, root, rev, path)
		}
		s.applyOnUI(func() {
			f := &s.gitMore.file
			if !f.open || f.gen != gen || s.git == nil || s.git.root != root {
				return
			}
			f.loading = false
			if err != nil {
				f.err = gitFailureText(err)
				return
			}
			f.commits, f.blame = commits, blame
		})
	}()
}

func (s *Shell) fileSheet(c *ui.Context) {
	f := &s.gitMore.file
	if !f.open {
		return
	}
	t := c.Theme()
	title := tNowf("History of {0}", filepath.Base(f.path))
	if f.mode == "blame" {
		title = tNowf("Blame {0}", filepath.Base(f.path))
	}
	ui.Modal(c, &f.open, func() {
		w, h := modalBounds(c, 760, 520, 340, 240)
		ui.Column(c).Width(w).MaxWidth(900).Height(h).MinHeight(240).MinWidth(0).Gap(Spacing().M).Children(func() {
			modalTitle(c, title)
			ui.Text(c, f.path).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine()
			switch {
			case f.loading:
				busyNote(c, T(c, "Reading…"))
			case f.err != "":
				ui.Text(c, f.err).FontSize(Typography().Body).TextColor(t.Warning)
			case f.mode == "history":
				s.fileHistoryList(c)
			default:
				s.blameList(c)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if regularPrimaryButton(c, T(c, "Close")).Clicked() {
					f.open = false
				}
			})
		})
	})
}

func (s *Shell) openCommitFromSheet(hash string) {
	s.gitMore.file.open = false
	s.revealCommitReviewing(hash, hash)
}

func (s *Shell) fileHistoryList(c *ui.Context) {
	t := c.Theme()
	f := &s.gitMore.file
	if len(f.commits) == 0 {
		quietNote(c, T(c, "No commits touch this file yet."))
		return
	}
	ui.List(c, &f.list, len(f.commits), func(i int) {
		if i < 0 || i >= len(f.commits) {
			return
		}
		cm := f.commits[i]
		row := ui.Row(c).Gap(8).Padding(4, 8).Radius(treeRowRadius).AlignItems(ui.Center).MinWidth(0)
		if row.Hovered() {
			row.Background(designTokens(t.Dark).SidebarHover)
		}
		if row.Clicked() {
			s.openCommitFromSheet(cm.Hash)
		}
		row.Children(func() {
			ui.Text(c, cm.Short).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Width(64).SingleLine()
			ui.Text(c, cm.Subject).FontSize(Typography().Body).Grow(1).MinWidth(0).SingleLine()
			ui.Text(c, cm.Author).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Width(110).SingleLine()
			ui.Row(c).Width(commitDateColW).Shrink(0).Children(func() { commitTimeText(c, cm.Time, Typography().BodySmall, t.TextMuted) })
		})
	}).Grow(1).MinHeight(0)
}

func (s *Shell) blameList(c *ui.Context) {
	t := c.Theme()
	f := &s.gitMore.file
	if len(f.blame) == 0 {
		quietNote(c, T(c, "Nothing to annotate."))
		return
	}
	ui.List(c, &f.list, len(f.blame), func(i int) {
		if i < 0 || i >= len(f.blame) {
			return
		}
		bl := f.blame[i]
		row := ui.Row(c).Gap(8).Padding(0, 8).AlignItems(ui.Center).MinWidth(0)
		if row.Hovered() {
			row.Background(designTokens(t.Dark).SidebarHover)
		}
		if row.Clicked() {
			s.openCommitFromSheet(bl.Hash)
		}
		tipped(c, row, bl.Summary+"\n"+bl.Author+" · "+gdCommitTime(bl.Time))
		row.Children(func() {
			ui.Text(c, bl.Short).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.Accent).Width(58).SingleLine()
			ui.Text(c, bl.Author).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Width(96).SingleLine()
			ui.Text(c, itoa(bl.Line)).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Width(36).SingleLine()
			ui.Text(c, bl.Text).Font(gdCodeFont()).FontSize(Typography().BodySmall).Grow(1).MinWidth(0).SingleLine()
		})
	}).Grow(1).MinHeight(0)
}

type rebaseRow struct {
	commit  gitworkbench.RebaseCommit
	action  string
	message string
}

type rebaseSheetState struct {
	open      bool
	loading   bool
	base      string
	baseShort string
	rows      []rebaseRow
	list      ui.ListState
	gen       int
}

var rebaseActions = []string{"pick", "reword", "squash", "fixup", "drop"}

func (s *Shell) openRebaseSheet(base, short string) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || !gitworkbenchFullHash(base) || s.hasProtectedModal() {
		return
	}
	s.closeTransientModals()
	r := &s.gitMore.rebase
	r.gen++
	gen := r.gen
	*r = rebaseSheetState{open: true, loading: true, base: base, baseShort: short, gen: gen}
	root := s.git.root
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout*2)
		defer cancel()
		plan, err := s.git.runner.RebasePlan(ctx, root, base)
		s.applyOnUI(func() {
			r := &s.gitMore.rebase
			if !r.open || r.gen != gen || s.git == nil || s.git.root != root {
				return
			}
			r.loading = false
			if err != nil {
				r.open = false
				s.pendingToast = tNowf("Interactive Rebase: {0}", gitFailureText(err))
				return
			}
			for _, c := range plan {
				r.rows = append(r.rows, rebaseRow{commit: c, action: "pick", message: c.Message})
			}
		})
	}()
}

func (r *rebaseSheetState) move(i, delta int) {
	j := i + delta
	if i < 0 || j < 0 || i >= len(r.rows) || j >= len(r.rows) {
		return
	}
	r.rows[i], r.rows[j] = r.rows[j], r.rows[i]
}

// steps turns the sheet into the Runner's plan.
func (r *rebaseSheetState) steps() []gitworkbench.RebaseStep {
	out := make([]gitworkbench.RebaseStep, 0, len(r.rows))
	for _, row := range r.rows {
		out = append(out, gitworkbench.RebaseStep{Hash: row.commit.Hash, Action: gitworkbench.RebaseAction(row.action), Message: row.message})
	}
	return out
}

func (s *Shell) rebaseSheet(c *ui.Context) {
	r := &s.gitMore.rebase
	if !r.open {
		return
	}
	t := c.Theme()
	ui.Modal(c, &r.open, func() {
		w, h := modalBounds(c, 720, 560, 340, 260)
		ui.Column(c).Width(w).MaxWidth(820).Height(h).MinHeight(260).MinWidth(0).Gap(Spacing().M).Children(func() {
			modalTitle(c, T(c, "Interactive Rebase"))
			if r.loading {
				busyNote(c, T(c, "Reading commits…"))
				ui.Spacer(c)
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					if regularButton(c, T(c, "Cancel")).Clicked() {
						r.open = false
					}
				})
				return
			}
			ui.Text(c, Tf(c, "{0} commits after {1}, oldest first. Pick an action for each; ↑ ↓ reorder. If anything conflicts, the rebase is cancelled and nothing changes.", itoa(len(r.rows)), r.baseShort)).
				FontSize(Typography().BodySmall).TextColor(t.TextMuted).MaxWidth(680)
			published := 0
			for _, row := range r.rows {
				if row.commit.Published {
					published++
				}
			}
			if published > 0 {
				ui.Text(c, Tf(c, "{0} of these commits are already on a remote. Rewriting them means the branch can no longer be pushed without forcing, which Solco does not do.", itoa(published))).
					FontSize(Typography().BodySmall).TextColor(t.Warning).MaxWidth(680)
			}
			ui.List(c, &r.list, len(r.rows), func(i int) {
				if i < 0 || i >= len(r.rows) {
					return
				}
				s.rebaseRowView(c, r, i)
			}).Grow(1).MinHeight(0)
			ok := s.rebaseValid()
			ui.Row(c).FillWidth().Gap(Spacing().M).Justify(ui.End).Children(func() {
				if regularButton(c, T(c, "Cancel")).Clicked() {
					r.open = false
				}
				if regularPrimaryButton(c, T(c, "Rebase")).Disabled(!ok || s.git.opBusy).Clicked() {
					base, steps := r.base, r.steps()
					r.open = false
					s.runGitOp("Interactive Rebase", func(ctx context.Context, root string) (string, error) {
						if err := s.git.runner.InteractiveRebase(ctx, root, base, steps); err != nil {
							return "", err
						}
						return tNow("Rebase done"), nil
					})
				}
			})
		})
	})
}

// rebaseValid mirrors the Runner's cheap rules so the button says no early.
func (s *Shell) rebaseValid() bool {
	r := &s.gitMore.rebase
	kept := 0
	for _, row := range r.rows {
		switch row.action {
		case "squash", "fixup":
			if kept == 0 {
				return false
			}
		case "reword":
			if strings.TrimSpace(row.message) == "" {
				return false
			}
		}
		if row.action != "drop" {
			kept++
		}
	}
	return kept > 0
}

func (s *Shell) rebaseRowView(c *ui.Context, r *rebaseSheetState, i int) {
	t := c.Theme()
	row := &r.rows[i]
	c = c.Key("rebase-" + row.commit.Hash)
	ui.Column(c).FillWidth().Padding(3, 4).Gap(4).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			k := gorexColorsOf(t.Dark)
			if i == 0 {
				gorexIconButtonDisabled(c, k, iconChevronUp, T(c, "Move Up"), T(c, "Move Up"), gorexRowBtn, gorexRowGlyph)
			} else if gorexIconButton(c, k, iconChevronUp, T(c, "Move Up"), T(c, "Move Up"), false, gorexRowBtn, gorexRowGlyph).Clicked() {
				r.move(i, -1)
			}
			if i == len(r.rows)-1 {
				gorexIconButtonDisabled(c, k, iconChevronDown, T(c, "Move Down"), T(c, "Move Down"), gorexRowBtn, gorexRowGlyph)
			} else if gorexIconButton(c, k, iconChevronDown, T(c, "Move Down"), T(c, "Move Down"), false, gorexRowBtn, gorexRowGlyph).Clicked() {
				r.move(i, 1)
			}
			selectField(c, &row.action, rebaseActions).Width(96).Label(Tf(c, "Action for {0}", row.commit.Short))
			ui.Text(c, row.commit.Short).Font(gdCodeFont()).FontSize(Typography().BodySmall).TextColor(t.TextMuted).Width(62).SingleLine()
			subject := ui.Text(c, row.commit.Subject).FontSize(Typography().Body).Grow(1).MinWidth(0).SingleLine()
			if row.action == "drop" {
				subject.TextColor(t.TextMuted)
			}
		})
		if row.action == "reword" {
			textArea(c, &row.message).FillWidth().Height(76).Label(Tf(c, "New message for {0}", row.commit.Short))
		}
	})
}

func (s *Shell) gitMoreDialogs(c *ui.Context) {
	s.remoteDialog(c)
	s.rebaseSheet(c)
	s.fileSheet(c)
	s.tagDialog(c)
	s.reflogSheet(c)
	s.recoverySheet(c)
	s.commandLogSheet(c)
	s.historySheet(c)
	s.patchDestSheet(c)
	s.courierSheet(c)
	s.submoduleDialog(c)
	s.stashDialog(c)
	s.multiPushDialog(c)
	s.keyHelpSheet(c)
}

// gdFileLogItems is the file menus' shared Finder / History / Blame group (one
// owner for the changes tree, the file card and the diff cell menus).
func (s *Shell) gdFileLogItems(m *ui.Menu, cf *gitworkbench.ChangeFile) {
	if s.git == nil || s.git.root == "" || cf == nil {
		return
	}
	commit := s.gdReviewingCommit()
	deleted := cf.Status == gitworkbench.StatusDeleted
	tracked := !cf.Untracked && (commit || cf.Status != gitworkbench.StatusAdded)
	if !commit && cf.Status == gitworkbench.StatusConflicted {
		s.gdConflictItems(m, cf)
	}
	if !commit && m.Item(tNow("Show in Finder")).Disabled(deleted).Chosen() {
		s.openExternalPathParent(filepath.Join(s.git.root, cf.Path))
	}
	if m.Item(tNow("File History…")).Disabled(!tracked).Chosen() {
		s.openFileSheet("history", cf.Path, "")
	}
	if m.Item(tNow("Blame…")).Disabled(!tracked || (deleted && !commit)).Chosen() {
		rev := ""
		if commit {
			rev = s.git.commitHash
		}
		s.openFileSheet("blame", cf.Path, rev)
	}
	if commit {
		s.patchItems(m, cf)
		if m.Item(tNow("Restore File from This Commit…")).Disabled(s.git.opBusy || (deleted && (!s.git.compare || s.git.pairBase != ""))).Chosen() {
			s.confirmRestoreFile(s.git.commitHash, cf.Path)
		}
	} else if cf.Status != gitworkbench.StatusConflicted {
		if m.Item(tNow("Stash File")).Disabled(s.git.opBusy).Chosen() {
			s.stashFile(cf.Path)
		}
		s.courierItem(m, cf)
	}
}

var autoFetchChoices = []struct {
	label   string
	minutes int
}{{N("Off"), 0}, {N("Every 5 minutes"), 5}, {N("Every 15 minutes"), 15}, {N("Every 30 minutes"), 30}, {N("Every hour"), 60}}

func autoFetchLabel(minutes int) string {
	for _, ch := range autoFetchChoices {
		if ch.minutes == minutes {
			return tNow(ch.label)
		}
	}
	return tNow(autoFetchChoices[0].label)
}

func autoFetchLabels() []string {
	out := make([]string, len(autoFetchChoices))
	for i, ch := range autoFetchChoices {
		out[i] = tNow(ch.label)
	}
	return out
}

// autoFetchInterval is the saved cadence; anything off the menu means off.
func (s *Shell) autoFetchInterval() time.Duration {
	for _, ch := range autoFetchChoices {
		if ch.minutes > 0 && ch.minutes == s.settings.Workbench.AutoFetchMinutes {
			return time.Duration(ch.minutes) * time.Minute
		}
	}
	return 0
}

// rearmAutoFetch (re)starts the one background timer from the saved cadence.
func (s *Shell) rearmAutoFetch() {
	m := &s.gitMore
	if m.autoFetchTimer != nil {
		m.autoFetchTimer.Stop()
		m.autoFetchTimer = nil
	}
	d := s.autoFetchInterval()
	if d == 0 {
		return
	}
	m.autoFetchTimer = time.AfterFunc(d, func() { s.applyOnWindow(s.autoFetchTick) })
}

// ensureAutoFetch arms the timer the first time a repository is read.
func (s *Shell) ensureAutoFetch() {
	if s.gitMore.autoFetchTimer == nil {
		s.rearmAutoFetch()
	}
}

// autoFetchTick fetches the open repository's remote quietly: no toast, no busy
// state, failures (offline, sign-in) are simply skipped. Fetch only — it never
// merges or pushes.
func (s *Shell) autoFetchTick() {
	s.rearmAutoFetch()
	if s.win != nil && !s.win.IsVisible() {
		return
	}
	s.quietFetch(0)
}

// fetchOnFocusAfter is how old the last fetch must be before coming back to
// the window fetches again (2026-11-16 decision).
const fetchOnFocusAfter = 10 * time.Minute

// fetchOnActivation is the window gaining focus: a quiet fetch when the last
// one is older than fetchOnFocusAfter, unless Settings turned it off.
func (s *Shell) fetchOnActivation() {
	if s.settings.Workbench.NoFetchOnFocus {
		return
	}
	s.quietFetch(fetchOnFocusAfter)
}

// quietFetch fetches the open repository's remote in the background. With
// staleAfter > 0 it first asks when the remotes were last fetched and does
// nothing if that is more recent, and a started attempt blocks the next one
// for as long — so an offline remote is tried once per period. Never while a
// Git operation runs or another quiet fetch is in flight.
func (s *Shell) quietFetch(staleAfter time.Duration) {
	if s.git == nil || s.git.root == "" || s.git.opBusy || s.git.committing || s.git.runner == nil || s.git.quietFetching {
		return
	}
	now := timeNow()
	if staleAfter > 0 && !s.git.lastQuietFetch.IsZero() && now.Sub(s.git.lastQuietFetch) < staleAfter {
		return
	}
	root := s.git.root
	remote := ""
	if up := s.git.upstream; up.OK {
		remote = up.Remote
	}
	s.git.quietFetching = true
	s.git.lastQuietFetch = now
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitNetworkTimeout)
		defer cancel()
		fetched := false
		defer func() {
			s.applyOnUI(func() {
				if s.git == nil || s.git.root != root {
					return
				}
				s.git.quietFetching = false
				if !fetched || s.git.opBusy {
					return
				}
				s.git.cache.Invalidate(root)
				s.loadBranches()
				s.checkFetchedAt(true)
			})
		}()
		if staleAfter > 0 {
			if at, ok := s.git.runner.FetchedAt(ctx, root); ok && timeNow().Sub(at) < staleAfter {
				return
			}
		}
		if remote == "" {
			remote = s.git.runner.DefaultRemote(ctx, root)
		}
		if remote == "" {
			return
		}
		fetched = s.git.runner.Fetch(ctx, root, remote) == nil
	}()
}
