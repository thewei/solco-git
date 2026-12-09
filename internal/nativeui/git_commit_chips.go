package nativeui

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitChip is one label on a commit row.
type gitChip struct {
	text, tip string
	glyph     *ui.SVG
	branch    bool
	// tone indexes gitLaneColors: the colour of the chip's kind (branch amber,
	// remote rose, tag blue, worktree green, stash violet); current is the
	// checked-out branch, drawn solid with a check.
	tone    int
	current bool
	// target is the sidebar row the chip stands for; review is the commit a
	// click on it opens when that is not the row's own (a stash).
	target gitSidebarTarget
	review string
	// ref and name say which ref the chip is (chipRefLocal / chipRefRemote /
	// chipRefTag; empty for a stash or a worktree) and its name as the
	// sidebar's tree has it: what a double click or the right-click menu acts on.
	ref, name string
}

// The kinds of ref a chip can be.
const (
	chipRefLocal  = "local"
	chipRefRemote = "remote"
	chipRefTag    = "tag"
)

// gitSidebarTarget names a sidebar ref row (and what must be open to show it),
// so a chip can reveal the entry it labels.
type gitSidebarTarget struct {
	section string   // section title: Worktrees, Branches, Remotes, Tags, Stashes
	folders []string // closed-state keys of the tree folders above the row
	key     string
}

// gitRefTarget is the row of a ref in its slash-grouped tree.
func gitRefTarget(section, scope, full string) gitSidebarTarget {
	parts := strings.Split(full, "/")
	t := gitSidebarTarget{section: section, key: gitRefRowKey(gitRefKinds[scope], parts[len(parts)-1], full)}
	for i := 1; i < len(parts); i++ {
		t.folders = append(t.folders, scope+"/"+strings.Join(parts[:i], "/"))
	}
	return t
}

// revealInSidebar selects and scrolls to the sidebar row of a chip, opening the
// section and folders above it and dropping a search that would hide it.
func (s *Shell) revealInSidebar(t gitSidebarTarget) {
	if t.key == "" {
		return
	}
	s.gitRefsFilter = ""
	s.setGitFolded(s.gitFoldKey("section/"+t.section), false)
	for _, folder := range t.folders {
		s.setGitFolded(s.gitFoldKey(folder), false)
	}
	s.gitRefsSelected, s.gitRefsReveal = t.key, t.key
}

// gitChipIndex holds what the repository attaches to commits beyond the %D
// decorations: stashes sit on the commit they were made on, a detached
// worktree on its HEAD, and a branch checked out in another worktree says so.
type gitChipIndex struct {
	stashes    map[string][]gitworkbench.Stash
	detached   map[string][]gitworkbench.Worktree
	checkedOut map[string]string // branch name → worktree path
}

func (s *Shell) newGitChipIndex() gitChipIndex {
	hideStashes := s.settings.Workbench.HideStashes
	if s.git != nil {
		c := &s.git.chipCache
		if c.valid && c.hideStashes == hideStashes &&
			sameSlice(c.stashes, s.git.stashes) &&
			sameSlice(c.worktrees, s.git.worktrees) &&
			sameSlice(c.branches, s.git.branches) {
			return c.index
		}
	}
	x := gitChipIndex{
		stashes:    map[string][]gitworkbench.Stash{},
		detached:   map[string][]gitworkbench.Worktree{},
		checkedOut: map[string]string{},
	}
	for _, st := range s.git.stashes {
		if st.Base != "" && !hideStashes {
			x.stashes[st.Base] = append(x.stashes[st.Base], st)
		}
	}
	for _, wt := range s.git.worktrees {
		switch {
		case wt.Bare:
		case wt.Detached && wt.Head != "":
			x.detached[wt.Head] = append(x.detached[wt.Head], wt)
		case wt.Branch != "" && !s.isCurrentBranch(wt.Branch):
			x.checkedOut[wt.Branch] = wt.Path
		}
	}
	if s.git != nil {
		s.git.chipCache.stashes = s.git.stashes
		s.git.chipCache.worktrees = s.git.worktrees
		s.git.chipCache.branches = s.git.branches
		s.git.chipCache.hideStashes = hideStashes
		s.git.chipCache.index = x
		s.git.chipCache.valid = true
	}
	return x
}

// chips lists a commit's labels: the refs Git reports (hidden ones skipped),
// then detached worktrees, then stashes.
func (x gitChipIndex) chips(cm gitworkbench.CommitInfo, hidden map[string]bool) []gitChip {
	var out []gitChip
	for _, r := range cm.Refs {
		if hidden[r.Full] {
			continue
		}
		chip := gitChip{text: r.Name, tip: r.Name}
		switch r.Kind {
		case gitworkbench.RefBranch:
			chip.branch, chip.glyph, chip.tone, chip.current = true, iconBranch, chipToneBranch, r.Head
			chip.target = gitRefTarget("Branches", "local", r.Name)
			chip.ref, chip.name = chipRefLocal, r.Name
			if path, ok := x.checkedOut[r.Name]; ok {
				chip.glyph, chip.tip = iconWorktree, tNowf("{0}\nChecked out in {1}", r.Name, tildePath(path))
			}
		case gitworkbench.RefRemote:
			chip.glyph, chip.tone = iconCloud, chipToneRemote
			chip.target = gitRefTarget("Remotes", "remote", r.Name)
			if !strings.HasSuffix(r.Name, "/HEAD") {
				chip.ref, chip.name = chipRefRemote, r.Name
			}
		default:
			chip.glyph, chip.tone = iconTag, chipToneTag
			chip.target = gitRefTarget("Tags", "tag", r.Name)
			chip.ref, chip.name = chipRefTag, r.Name
		}
		out = append(out, chip)
	}
	for _, wt := range x.detached[cm.Hash] {
		out = append(out, gitChip{text: filepath.Base(wt.Path), tip: tildePath(wt.Path) + "\n" + tNow("Detached worktree"), glyph: iconWorktree, tone: chipToneWorktree,
			target: gitSidebarTarget{section: "Worktrees", key: gitRefRowKey("Worktree", gitWorktreeLabel(wt), wt.Path)}})
	}
	for _, st := range x.stashes[cm.Hash] {
		out = append(out, gitChip{text: st.Ref, tip: st.Ref + "\n" + strings.TrimSpace(st.Subject), glyph: iconStash, tone: chipToneStash,
			target: gitSidebarTarget{section: "Stashes", key: gitRefRowKey("Stash", stashTitle(st.Subject), st.Ref+"  "+st.Subject)}, review: st.Hash})
	}
	return out
}

// gitLaneColors are the chips' kind colours (the graph's lanes have their own
// palette, gitGraphColor).
var gitLaneColors = []ui.Color{
	ui.Hex("#e8a23a"), ui.Hex("#5b9bff"), ui.Hex("#43c07a"),
	ui.Hex("#a97bff"), ui.Hex("#e56fa0"), ui.Hex("#e5ca68"),
}

// gitHeadChipColor is the checked-out branch's solid chip (the design's
// KIND.head); its text is white.
var gitHeadChipColor = ui.Hex("#346bf1")

// Chip tones: indexes into gitLaneColors (amber, blue, green, violet, rose).
const (
	chipToneBranch   = 0
	chipToneTag      = 1
	chipToneWorktree = 2
	chipToneStash    = 3
	chipToneRemote   = 4
)

// gitCommitChipsShown is how many chips a row spells out; the rest fold into
// one "+N" chip whose tooltip lists them.
const gitCommitChipsShown = 3

// chipActions is what a row's chips do: click reveals, double reacts to a
// double click, menu fills a right click on a ref chip.
type chipActions struct {
	click  func(gitChip)
	double func(gitChip)
	menu   func(*ui.Menu, gitChip)
}

// gitCommitChips draws a row's chips.
func gitCommitChips(c *ui.Context, chips []gitChip, accent ui.Color, act chipActions) {
	t := c.Theme()
	for i, chip := range chips {
		if i == gitCommitChipsShown {
			var rest []string
			for _, r := range chips[i:] {
				rest = append(rest, r.text)
			}
			tipped(c, neutralCountBadge(c, "+"+itoa(len(rest))), strings.Join(rest, "\n"))
			return
		}
		tone := gitLaneColors[chip.tone%len(gitLaneColors)]
		// 2026-12-06 S3: a quieter chip — the tint and the outline were heavy enough to
		// outshout the commit subject beside them; the checked-out one stays solid.
		bg, border, fg := tone.Alpha(0.15), tone.Alpha(0.28), tone.Mix(t.Text, 0.45)
		glyph := chip.glyph
		if chip.current {
			// The checked-out branch is the solid one, in the head blue (the design).
			bg, border, fg = gitHeadChipColor, gitHeadChipColor, ui.Hex("#ffffff")
		}
		el := ui.Row(c).Height(19).Gap(4).AlignItems(ui.Center).Padding(0, 6, 0, 5).Radius(Radius().Control).Background(bg).
			Border(1, border).Shrink(0).MaxWidth(160).Children(func() {
			ui.Icon(c, glyph).FontSize(10).TextColor(fg).Shrink(0)
			ui.Text(c, chip.text).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(fg).SingleLine().MinWidth(0)
		})
		tipped(c, el, chip.tip)
		if chip.ref != "" && act.menu != nil {
			// The innermost element with a menu gets the right click, so on a
			// ref chip the row's commit menu gives way to the ref's own.
			el.ContextMenu(func(m *ui.Menu) { act.menu(m, chip) })
		}
		if el.Clicked() {
			act.click(chip)
		}
		if chip.ref != "" && act.double != nil && el.DoubleClicked() {
			act.double(chip)
		}
	}
}

// gitCommitSubject draws a commit subject on one line. A conventional-commit
// type ("feat:", "fix(ui):") is set in bold, as Fork does, so the kind of a
// change reads before its words.
func gitCommitSubject(c *ui.Context, subject string, color ui.Color, marks [][2]int) {
	kind, rest, ok := splitConventionalSubject(subject)
	if !ok {
		highlightedText(c, subject, marks).FontSize(Typography().Body).TextColor(color).Grow(1).MinWidth(0)
		return
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
		cut := len(subject) - len(rest)
		highlightedText(c, kind, rangesWithin(marks, 0, len(kind))).FontSize(Typography().Body).FontWeight(WeightSemibold).TextColor(color).Shrink(0)
		highlightedText(c, rest, rangesWithin(marks, cut, len(subject))).FontSize(Typography().Body).TextColor(color).Grow(1).MinWidth(0)
	})
}

// splitConventionalSubject cuts "type(scope)!: text" into "type(scope)!:" and
// "text"; ok is false for any other subject (including an empty text).
func splitConventionalSubject(subject string) (kind, rest string, ok bool) {
	head, tail, found := strings.Cut(subject, ": ")
	if !found || strings.TrimSpace(tail) == "" || head == "" || len(head) > 24 {
		return "", "", false
	}
	for i, r := range head {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '(' || r == ')' || r == '!' || r == '-' || r == '/' || r == ',' || r == '_' || r == '.'):
		default:
			return "", "", false
		}
	}
	return head + ":", tail, true
}
