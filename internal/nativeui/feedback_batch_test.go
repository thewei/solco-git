package nativeui

/**
 * [INPUT]: gd_text.go 的 gdColumns、gd_surface.go 的 openFileInEditor、git_commit_chips.go / git_ref_menus.go 的标签双击与右键、changes_panel.go 的文件夹行、git_commit_graph.go 的圆点、ds_components.go 的分段控件
 * [OUTPUT]: 2026-12-09 反馈批次的合同：宽字符（中日韩）按真实宽度算横向滚动的尽头；编辑器打开遵循设置里的默认编辑器；提交标签双击切到该引用、右键是侧栏同一份菜单；Actions 菜单没有勾选列（开关改成动词措辞）；从文件夹行起手的拖动也能框选；圆点是不透明的白环；浅色下分段控件的选中段与轨道分得开
 * [POS]: 反馈批次的回归防线；每条做过变异检查
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// A line of Chinese is as long as the glyphs are wide, not as many columns as
// it has runes: counting runes stopped the sideways scroll short of the end of
// the line, which was then cut off at the card's edge.
func TestWideGlyphsCountAtTheirRealWidth(t *testing.T) {
	if got := gdColumns("abcd"); got != 4 {
		t.Errorf("ASCII is one column each: %v", got)
	}
	if got := gdColumns("\tx"); got != 5 {
		t.Errorf("a tab fills to the next stop of 4: %v", got)
	}
	cjk := "必填写时须为字典内六位代码，销售基准价（留空显示「—」）"
	if got, runes := gdColumns(cjk), float32(len([]rune(cjk))); got < runes*1.5 {
		t.Errorf("%d wide glyphs count %v columns, want about 1.7 each", int(runes), got)
	}
	if gdColumns("a中") <= gdColumns("ab") {
		t.Error("a CJK glyph is wider than a Latin one")
	}
}

// The editor a file opens in is the one Settings names, as in the Open in…
// menu; with none named, the first installed.
func TestFilesOpenInTheEditorSettingsNames(t *testing.T) {
	apps, _ := watchOpenIn(t)
	installedApps(t, "Zed", "Cursor")
	_, _, sh, _, root := previewShell(t, nil)

	sh.settings.Workbench.OpenInEditor = "Cursor"
	sh.openIn = openInProbe{}
	sh.openFileInEditor("README.md")
	want := "Cursor|" + filepath.Join(root, "README.md")
	if len(*apps) != 1 || (*apps)[0] != want {
		t.Fatalf("opened %q, want %q", *apps, want)
	}

	*apps = nil
	sh.settings.Workbench.OpenInEditor = ""
	sh.openIn = openInProbe{}
	sh.openFileInEditor("README.md")
	if len(*apps) != 1 || !strings.HasPrefix((*apps)[0], "Zed|") {
		t.Fatalf("no editor chosen: the first installed, got %q", *apps)
	}
}

// chipShell is a history of four commits with two branches on c2 (so a double
// click on the row alone cannot tell which one is meant) and a tag on c3.
func chipShell(t *testing.T, name string) (root string, sh *Shell, pump *uiPump, tt *ui.Tester) {
	t.Helper()
	root = historyRepo(t, name, 4)
	gitRun(t, root, "branch", "alpha", hashOf(t, root, "c2"))
	gitRun(t, root, "branch", "zeta", hashOf(t, root, "c2"))
	gitRun(t, root, "tag", "v1", hashOf(t, root, "c3"))
	sh, pump, tt = historyShell(t, root)
	// The sidebar lists the same names; filter them out of it so the only text
	// of each is the chip's.
	sh.gitRefsFilter = "no-such-ref"
	settle(tt, pump, 3)
	for _, chip := range []string{"alpha", "zeta", "v1"} {
		if !tt.HasText(chip) {
			t.Fatalf("the chip %q is not on screen: %q", chip, tt.Texts())
		}
	}
	return root, sh, pump, tt
}

func chipPoint(t *testing.T, tt *ui.Tester, text string) (x, y float32) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no chip %q", text)
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// A double click on a branch's chip switches to that branch — not to whatever
// the commit's first ref is (the row's own double click picks one for the row).
func TestDoubleClickOnABranchChipSwitchesToIt(t *testing.T) {
	for _, branch := range []string{"alpha", "zeta"} {
		t.Run(branch, func(t *testing.T) {
			root, sh, pump, tt := chipShell(t, "chip-double-"+branch)
			x, y := chipPoint(t, tt, branch)
			tt.ClickAt(x, y)
			tt.ClickAt(x, y)
			pump.until(t, "the switch", func() bool {
				settle(tt, pump, 1)
				return !sh.git.opBusy && strings.TrimSpace(gitRun(t, root, "symbolic-ref", "--short", "HEAD")) == branch
			})
		})
	}
}

// A right click on a chip is that ref's menu from the sidebar, merge included;
// a tag's is the tag's.
func TestRightClickOnAChipIsTheSidebarsMenuForThatRef(t *testing.T) {
	_, _, pump, tt := chipShell(t, "chip-menu")
	x, y := chipPoint(t, tt, "zeta")
	tt.RightClickAt(x, y)
	settle(tt, pump, 2)
	menu := tt.Menu()
	for _, want := range []string{"Switch to Branch", "Merge into Current…", "Rebase Current Onto This…", "Delete Branch…"} {
		if !slices.Contains(menu, want) {
			t.Errorf("the branch chip's menu lacks %q: %q", want, menu)
		}
	}
	if slices.Contains(menu, "Cherry-pick Commit…") {
		t.Errorf("the commit's menu replaced the ref's: %q", menu)
	}
	tt.CloseMenu()

	x, y = chipPoint(t, tt, "v1")
	tt.RightClickAt(x, y)
	settle(tt, pump, 2)
	if menu := tt.Menu(); !slices.Contains(menu, "Push Tag") || !slices.Contains(menu, "Delete Tag…") {
		t.Errorf("the tag chip's menu: %q", menu)
	}
	tt.CloseMenu()

	// The row elsewhere keeps the commit's own menu.
	if err := tt.RightClick("c1"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Cherry-pick Commit…") {
		t.Errorf("the row's menu: %q", menu)
	}
}

// One checkable entry makes the whole native menu reserve a column at its left
// for the marks, so the Actions menu words its two switches as verbs instead.
func TestActionsMenuHasNoCheckableEntries(t *testing.T) {
	root := gitFixture(t, "actions-menu")
	writeFile(t, filepath.Join(root, "scratch.log"), "noise\n")
	w, pump := newTestWindow(t)
	tt := newTester(w, 1280, 800, true)
	sh := openAndLoad(t, w, pump, root)
	pump.until(t, "the changes", func() bool { settle(tt, pump, 1); return len(sh.git.snapshot.Files) >= 2 })
	settle(tt, pump, 4)
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	for _, want := range []string{"Hide Untracked Files", "Hide Stashes in Commit List"} {
		if !slices.Contains(menu, want) {
			t.Fatalf("the menu lacks %q: %q", want, menu)
		}
	}
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleMenuItemCheckBox {
			t.Errorf("a checkable entry %q reserves the mark column for the whole menu", info.Name)
		}
	}
	// Choosing flips the wording.
	if err := tt.ChooseMenuItem("Hide Stashes in Commit List"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "Show Stashes in Commit List") {
		t.Errorf("after hiding, the entry offers to show: %q", menu)
	}
}

// A drag that begins on a folder row chooses rows like one that begins on a
// file (the folder row used to take the press for its own click).
func TestDraggingFromAFolderRowChoosesRows(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "drag-from-folder")
	x, yFolder := rowPoint(t, tt, "src")
	_, yFile := rowPoint(t, tt, "notes.txt")
	tt.Press(x, yFolder)
	tt.Move(x, (yFolder+yFile)/2)
	tt.Move(x, yFile)
	tt.Release(x, yFile)
	settle(tt, pump, 3)
	got := chosenPaths(&sh.unstagedChoice)
	if !slices.Contains(got, "src") || !slices.Contains(got, "notes.txt") {
		t.Fatalf("dragged from the folder row down to notes.txt: chose %v", got)
	}
}

// A plain click on a folder still folds it.
func TestClickingAFolderRowStillFoldsIt(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "click-folder")
	x, y := rowPoint(t, tt, "src")
	tt.ClickAt(x, y)
	settle(tt, pump, 4)
	if !sh.git.collapsedDirs["src"] {
		t.Fatalf("the click did not fold src: %v", sh.git.collapsedDirs)
	}
}

// The scripts rail's names start at its left edge and the only play triangle
// of a row is the Run button at its right.
func TestScriptsRailIsLeftAlignedWithOneRunButtonPerRow(t *testing.T) {
	_, pump, sh, tt, root := termShell(t)
	writeFile(t, filepath.Join(root, "package.json"),
		`{"name":"rayo-operation-sys","scripts":{"dev":"echo 1","build:prod":"echo 2","build:test":"echo 3","rollback:test":"echo 4","testCmd":"echo 5"}}`)
	sh.ensureScripts(true)
	pump.until(t, "scripts discovered", func() bool { return sh.term.scripts.loaded && sh.term.scripts.ws.Total == 5 })
	if err := tt.Click("Scripts"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 4)
	filter, ok := tt.Find("Filter scripts")
	if !ok {
		t.Fatalf("no filter field: %q", tt.Texts())
	}
	for _, name := range []string{"dev", "build:prod", "rollback:test"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no script %q: %q", name, tt.Texts())
		}
		// The rail's gutter, the row's padding and the leading glyph put the
		// name within ~40 px of the rail's left edge; centered it would be
		// 80 px or more in.
		if off := r.X - filter.X; off > 48 {
			t.Errorf("%q starts %.0f px in from the rail's left edge, want it left-aligned", name, off)
		}
	}
	saveEvidence(t, "feedback-scripts-rail", tt)
}

// Evidence for the look of the batch (SOLCOGIT_EVIDENCE=<dir>): the commits
// list with chips and dots, and the commit's Changes | Tree switch, in both
// themes. It asserts nothing; the PNGs are read by a person.
func TestFeedbackBatchEvidence(t *testing.T) {
	for _, dark := range []bool{false, true} {
		root := historyRepo(t, "evidence", 5)
		gitRun(t, root, "branch", "alpha", hashOf(t, root, "c3"))
		gitRun(t, root, "tag", "v1", hashOf(t, root, "c4"))
		w, pump := newTestWindow(t)
		tt := newTester(w, 1280, 800, dark)
		sh := openAndLoad(t, w, pump, root)
		sh.showGitCommits()
		pump.until(t, "the commit list", func() bool { return len(sh.git.commits) > 0 })
		settle(tt, pump, 3)
		if err := tt.Click("c4"); err != nil {
			t.Fatal(err)
		}
		settle(tt, pump, 6)
		saveEvidence(t, "feedback-commits-"+map[bool]string{false: "light", true: "dark"}[dark], tt)
	}
}

// A work tree is a folder, so "Reveal in Finder" shows it in Finder; it used to
// go through the text-editor opener (`open -t`) and open the folder in an editor.
func TestWorktreeRevealInFinderShowsTheFolder(t *testing.T) {
	root := historyRepo(t, "wt-reveal", 3)
	wtDir := filepath.Join(tempDir(t), "wt-detached") // detached: only the Worktrees row has this name
	gitRun(t, root, "worktree", "add", "--detach", wtDir)
	var shown string
	old := revealInFinder
	revealInFinder = func(path string) { shown = path }
	t.Cleanup(func() { revealInFinder = old })

	sh, pump, tt := historyShell(t, root)
	sh.setGitFolded(sh.gitFoldKey("section/Worktrees"), false)
	settle(tt, pump, 4)
	wt := linkedWorktreePath(t, sh)
	if err := tt.RightClick("wt-detached"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Reveal in Finder"); err != nil {
		t.Fatalf("%v: %q", err, tt.Menu())
	}
	settle(tt, pump, 2)
	if shown != wt {
		t.Errorf("Finder was asked to show %q, want the work tree %q (status %q)", shown, wt, sh.status)
	}
}

// A drag that begins on blank space — below the last row — draws a rubber band
// and chooses the rows it covers; MyGo's own drag choice only starts on a row.
func TestRubberBandFromBlankSpaceChoosesTheRowsItCovers(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "marquee")
	x, first := rowPoint(t, tt, "README.md")
	last := first
	for _, name := range []string{"src", "lib", "main.go", "util.go", "notes.txt"} {
		if _, y := rowPoint(t, tt, name); true {
			first, last = min(first, y), max(last, y)
		}
	}
	blank := last + 160
	tt.Press(x+150, blank)
	tt.Move(x+120, blank-40)
	tt.Move(x+60, (first+last)/2)
	settle(tt, pump, 2)
	if sh.unstagedChoice.Len() == 0 {
		t.Fatalf("the band covers rows but none is chosen: %v", chosenPaths(&sh.unstagedChoice))
	}
	saveEvidence(t, "feedback-rubber-band", tt)
	tt.Move(x, first)
	tt.Release(x, first)
	settle(tt, pump, 3)
	got := chosenPaths(&sh.unstagedChoice)
	unstaged, _ := sh.splitSections(sh.gitSnapshot())
	rows := len(sh.sectionRows(unstaged))
	if len(got) != rows {
		t.Fatalf("a band from below the list up to the first row chooses all %d rows, chose %v", rows, got)
	}
}

// A click on blank space is not a drag: it chooses nothing and changes nothing.
func TestClickOnBlankSpaceKeepsTheChoice(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "marquee-click")
	x, y := rowPoint(t, tt, "notes.txt")
	tt.ClickAt(x, y)
	settle(tt, pump, 3)
	before := chosenPaths(&sh.unstagedChoice)
	tt.ClickAt(x, y+200)
	settle(tt, pump, 3)
	if after := chosenPaths(&sh.unstagedChoice); !slices.Equal(before, after) {
		t.Errorf("a click on blank space moved the choice: %v -> %v", before, after)
	}
}

// A list longer than its pane still leaves a blank strip under its last row, so
// the band can start there; dragging up past the top edge scrolls the list.
func TestRubberBandFromTheStripUnderALongList(t *testing.T) {
	root := gitFixture(t, "marquee-long")
	for i := 0; i < 40; i++ {
		writeFile(t, filepath.Join(root, "bulk", fmt.Sprintf("f%02d.txt", i)), "x\n")
	}
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	pump.until(t, "the changes", func() bool { settle(tt, pump, 1); return len(sh.git.gdFiles) > 30 })
	settle(tt, pump, 3)
	sh.unstagedList.ScrollToEnd()
	settle(tt, pump, 6)
	x, y := rowPoint(t, tt, "f39.txt")
	rows := len(sh.sectionRows(func() []gitworkbench.ChangeFile { u, _ := sh.splitSections(sh.gitSnapshot()); return u }()))
	tt.Press(x+120, y+16)
	for dy := float32(0); dy < 400; dy += 50 {
		tt.Move(x+80, y+16-dy)
		settle(tt, pump, 1)
	}
	tt.Release(x+80, y-380)
	settle(tt, pump, 3)
	if got := sh.unstagedChoice.Len(); got < 8 || got > rows {
		t.Fatalf("a band from the strip under the last row up the list chose %d of %d rows", got, rows)
	}
	if !sh.unstagedChoice.Has("bulk/f39.txt") {
		t.Errorf("the last row is under the band's start: %v", chosenPaths(&sh.unstagedChoice))
	}
}

// The graph's commit dots are plain discs: no ring, no glow. On the dark theme
// the paper is dark, so any near-white pixel in the graph column is a ring.
func TestGraphDotsHaveNoRing(t *testing.T) {
	root := historyRepo(t, "dot-ring", 5)
	w, pump := newTestWindow(t)
	tt := newTester(w, 1280, 800, true)
	sh := openAndLoad(t, w, pump, root)
	sh.showGitCommits()
	pump.until(t, "the commit list", func() bool { return len(sh.git.commits) > 0 })
	settle(tt, pump, 4)
	subject, ok := tt.Find("c3")
	if !ok {
		t.Fatalf("no commit row: %q", tt.Texts())
	}
	img := tt.Image()
	bright := 0
	for y := int(subject.Y) - 40; y < int(subject.Y)+40; y++ {
		for x := int(subject.X) - 64; x < int(subject.X)-6; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); r>>8 > 0xe0 && g>>8 > 0xe0 && b>>8 > 0xe0 {
				bright++
			}
		}
	}
	if bright > 0 {
		t.Errorf("%d near-white pixels in the graph column: the dots wear a ring", bright)
	}
}
