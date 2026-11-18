package nativeui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// dragShell opens the fixture with a second changed folder (src/ holds
// main.go and lib/util.go, both modified) so the Unstaged list has folder
// rows as well as files, and renders it.
func dragShell(t *testing.T, name string) (root string, tt *ui.Tester, pump *uiPump, sh *Shell) {
	t.Helper()
	root = gitFixture(t, name)
	writeFile(t, filepath.Join(root, "src", "main.go"), "package main\n\nfunc main() { println(1) }\n")
	writeFile(t, filepath.Join(root, "src", "lib", "util.go"), "package lib\n\nfunc Add(a, b int) int { return b + a }\n")
	w, pump := newTestWindow(t)
	sh = openAndLoad(t, w, pump, root)
	tt = newTester(w, 1280, 800, true)
	pump.until(t, "the changes", func() bool { settle(tt, pump, 1); return len(sh.git.gdFiles) > 0 })
	settle(tt, pump, 3)
	return root, tt, pump, sh
}

func rowPoint(t *testing.T, tt *ui.Tester, text string) (x, y float32) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("no row %q on screen", text)
	}
	return r.X + 20, r.Y + r.H/2
}

func chosenPaths(sel *ui.Selection[string]) []string {
	var out []string
	for p := range sel.All() {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// A press on one file row and a drag to another chooses the rows between
// them, as a Shift-click would (2026-11-18: no way to box-select files).
func TestDraggingOverFilesChoosesThem(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "drag-files")
	x1, y1 := rowPoint(t, tt, "notes.txt")
	x2, y2 := rowPoint(t, tt, "README.md")
	tt.Press(x1, y1)
	tt.Move(x1, (y1+y2)/2)
	tt.Move(x2, y2)
	tt.Release(x2, y2)
	settle(tt, pump, 3)
	got := chosenPaths(&sh.unstagedChoice)
	if !slices.Contains(got, "notes.txt") || !slices.Contains(got, "README.md") {
		t.Fatalf("dragged notes.txt to README.md: chose %v", got)
	}
}

// A drag that passes over a folder row chooses it with the files around it,
// and Space stages the files under the folder too: the choice names the
// folder, the action resolves it to the pane's files under it.
func TestDraggedFolderStagesItsFilesWithTheOthers(t *testing.T) {
	root, tt, pump, sh := dragShell(t, "drag-folder")
	// Press on the last file row and drag up through the folder rows.
	x, yFile := rowPoint(t, tt, "notes.txt")
	_, yFolder := rowPoint(t, tt, "src")
	tt.Press(x, yFile)
	tt.Move(x, (yFile+yFolder)/2)
	tt.Move(x, yFolder)
	tt.Release(x, yFolder)
	settle(tt, pump, 3)
	if !sh.unstagedChoice.Has("src") {
		t.Fatalf("the folder row is not in the choice after the drag: %v", chosenPaths(&sh.unstagedChoice))
	}
	tt.Key(0, ui.KeySpace)
	pump.until(t, "folder and files staged", func() bool {
		settle(tt, pump, 1)
		out := staged(t, root)
		return strings.Contains(out, "notes.txt") &&
			strings.Contains(out, "src/main.go") && strings.Contains(out, "src/lib/util.go")
	})
	if out := staged(t, root); strings.Contains(out, "README.md") {
		t.Fatalf("README.md was not in the drag but was staged: %q", out)
	}
}

// The pane's Stage button takes the same targets as the keys: a chosen
// folder stands for its files.
func TestPaneActionPathsExpandChosenFolders(t *testing.T) {
	_, _, _, sh := dragShell(t, "drag-pane-action")
	unstaged, _ := sh.splitSections(sh.gitSnapshot())
	var choice ui.Selection[string]
	choice.Add("src")
	choice.Add("notes.txt")
	got := gdActionPaths(&choice, unstaged)
	want := []string{"notes.txt", "src/lib/util.go", "src/main.go"}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("gdActionPaths = %v, want %v", got, want)
	}
}

// A lone folder in the choice is a click on its disclosure, not a choice:
// it must not turn the pane's Stage button into "stage this folder".
func TestALoneFolderIsNotAChoice(t *testing.T) {
	_, tt, pump, sh := dragShell(t, "drag-lone-folder")
	x, y := rowPoint(t, tt, "src")
	tt.Press(x, y)
	tt.Release(x, y)
	settle(tt, pump, 4)
	if n := sh.unstagedChoice.Len(); n != 0 {
		t.Fatalf("a click on a folder left %d chosen: %v", n, chosenPaths(&sh.unstagedChoice))
	}
}

// The menu of a row that is one of several chosen stages all of them, not
// just the row under the pointer.
func TestMenuOfAChosenRowStagesTheWholeChoice(t *testing.T) {
	root, tt, pump, _ := dragShell(t, "drag-menu")
	x1, y1 := rowPoint(t, tt, "notes.txt")
	x2, y2 := rowPoint(t, tt, "README.md")
	tt.Press(x1, y1)
	tt.Move(x2, y2)
	tt.Release(x2, y2)
	settle(tt, pump, 3)
	if err := tt.RightClick("README.md"); err != nil {
		t.Fatalf("right-click README.md: %v", err)
	}
	settle(tt, pump, 2)
	if err := tt.ChooseMenuItem("Stage 2 files"); err != nil {
		t.Fatalf("menu %q: %v", tt.Menu(), err)
	}
	pump.until(t, "both chosen files staged", func() bool {
		settle(tt, pump, 1)
		out := staged(t, root)
		return strings.Contains(out, "README.md") && strings.Contains(out, "notes.txt") && !strings.Contains(out, "src/")
	})
}
