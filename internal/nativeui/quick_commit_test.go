package nativeui

import "testing"

// A real click on Commit works with the composer idle. The press must not move
// the focus onto the button: focus in the form opens it and moves the buttons to
// the options row mid-click, and the release then lands on a new button — the
// first click only opened the form (real-machine run, 2026-11-08).
func TestQuickCommitButtonWorksOnTheFirstClick(t *testing.T) {
	root := gitFixture(t, "quick")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)

	button, ok := tt.Find("Commit")
	if !ok {
		t.Fatalf("no Commit button: %q", tt.Texts())
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.Move(x, y)
	tt.Frame()
	tt.Press(x, y)
	tt.Frame() // the press would focus the form: it opens and the buttons move
	tt.Frame()
	tt.Release(x, y)
	settle(tt, pump, 2)
	if sh.surface.current() != RepositorySurfaceCommit || !sh.commitDialogOpen {
		t.Fatalf("one press and release on Commit left the surface at %v (dialog open %v)", sh.surface.current(), sh.commitDialogOpen)
	}
}

func TestQuickCommitLabelSaysWhatTheClickDoes(t *testing.T) {
	for staged, want := range map[int]string{-1: "Commit", 0: "Commit", 1: "Commit 1 file", 2: "Commit 2 files", 12: "Commit 12 files"} {
		if got := quickCommitLabel(staged); got != want {
			t.Errorf("quickCommitLabel(%d) = %q, want %q", staged, got, want)
		}
	}
}

// The composer is the design's whole box, idle or not: subject, description,
// Amend and Sign off, the branch it commits to and one full-width Commit button
// with its options segment. Sign off is carried into the dialog the button opens.
func TestQuickCommitComposerShowsTheWholeBoxAndCarriesSignOff(t *testing.T) {
	root := gitFixture(t, "quick")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 3)

	for _, label := range []string{"Commit subject draft", "Commit description draft", "Amend", "Sign off", "Commit options"} {
		if _, ok := tt.Access(label); !ok {
			t.Errorf("the idle composer has no %q: %q", label, tt.Texts())
		}
	}
	act, ok := tt.Access("Commit")
	if !ok && !tt.HasText("Commit 1 file") && !tt.HasText("Commit 2 files") {
		t.Fatalf("no Commit button: %q", tt.Texts())
	}
	_ = act
	more, _ := tt.Access("Commit options")
	if more.Bounds.H != commitSplitHeight {
		t.Errorf("the Commit button is %v high, the design says %v", more.Bounds.H, commitSplitHeight)
	}
	saveEvidence(t, "composer-idle", tt)

	if err := tt.Click("Sign off"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if !sh.gitQuickSignOff {
		t.Fatal("ticking Sign off did not set the composer's choice")
	}
	sh.openQuickCommit(false)
	if !sh.surface.commit.SignOff {
		t.Error("the dialog did not receive Sign off from the composer")
	}
}
