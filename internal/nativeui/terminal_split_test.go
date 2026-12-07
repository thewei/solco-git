package nativeui

/**
 * [INPUT]: terminal_herdr_panes.go、真实 herdr（命名会话 solco-git-test-*，从不碰用户的 default 会话）、真实终端插件；任何一个取不到整组跳过
 * [OUTPUT]: 分屏的合同（2026-12-07）：向右 / 向下拆分得到 Herdr 里真实的 pane，新 pane 在当前 pane 的文件夹里、各自一个 attach 客户端、键盘跟到新 pane；layout 树按 Herdr 的读数嵌套；关 pane 有前台进程先问、最后一个 pane 就是关 tab；缩放只在本 App 内；Herdr 里开的 pane 这边对账进来；本地标签没有分屏
 * [POS]: 与 terminal_herdr_test.go 同一套驱动（herdrShell / openHerdr）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// panesOf is how many panes Herdr says the tab has.
func panesOf(t *testing.T, sh *Shell, x *termSession, count func(ids []string) int) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := sh.w.herdrClient(ctx)
	if err != nil {
		t.Fatal(err)
	}
	panes, err := c.Panes(ctx, sh.term.hws.id)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range panes {
		if p.TabID == x.hx.tabID {
			ids = append(ids, p.ID)
		}
	}
	return count(ids)
}

func herdrPaneCount(t *testing.T, sh *Shell, x *termSession) int {
	return panesOf(t, sh, x, func(ids []string) int { return len(ids) })
}

func TestSplitMakesRealHerdrPanesInTheCurrentFolderAndMovesTheKeyboard(t *testing.T) {
	_, pump, sh, tt, root, _ := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	d := &sh.term
	first := x.hx.ap()
	if !sh.canSplit() || len(x.hx.panes) != 1 {
		t.Fatalf("one pane, and it can be split: %d", len(x.hx.panes))
	}

	// the folder the new pane starts in is the one the current pane is in
	sub := filepath.Join(realDir(t, root), "sub")
	marker := filepath.Join(t.TempDir(), "cd")
	x.t.Send([]byte("mkdir -p " + sub + " && cd " + sub + " && echo ok > " + marker + "\n"))
	waitFile(t, pump, tt, marker)
	pump.until(t, "Herdr to see the folder", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return first.cwd == sub
	})

	if err := tt.Click("Split right"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the second pane to be attached", func() bool {
		return len(x.hx.panes) == 2 && x.hx.panes[1].t != nil
	})
	second := x.hx.panes[1]
	if x.hx.ap() != second || x.t != second.t {
		t.Fatalf("the keyboard goes to the new pane: active=%d", x.hx.active)
	}
	if n := herdrPaneCount(t, sh, x); n != 2 {
		t.Fatalf("Herdr has two panes: %d", n)
	}
	out := filepath.Join(t.TempDir(), "pwd")
	x.t.Send([]byte("pwd > " + out + "\n"))
	if got := waitFile(t, pump, tt, out); got != sub {
		t.Errorf("the new pane starts where the old one was: %q, want %q", got, sub)
	}

	// each pane has its own client and its own header
	if first.t == nil || first.t == second.t {
		t.Error("each pane has a client of its own")
	}
	sh.splitTerminal("down")
	pump.until(t, "the third pane", func() bool { return len(x.hx.panes) == 3 && x.hx.panes[2].t != nil })
	pump.until(t, "Herdr's layout", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		n := x.hx.tree
		return n != nil && n.Direction == "right" && n.A != nil && n.A.Pane == first.id && n.B != nil && n.B.Direction == "down"
	})
	third := x.hx.panes[2]
	if n := x.hx.tree; n.B.A.Pane != second.id || n.B.B.Pane != third.id {
		t.Errorf("the second is split, the third is under it: %+v", n.B)
	}
	settle(tt, pump, 3)
	if !tt.HasText("3") {
		t.Errorf("the tab counts its panes: %q", tt.Texts())
	}
	if tt.HasText("Zoom pane") == false && tt.HasText("sh · ") == false {
		t.Logf("headers: %q", tt.Texts())
	}
	saveEvidence(t, "terminal-split", tt)

	// clicking into a pane brings the keyboard to it
	sh.focusPane(x, first)
	if x.t != first.t || x.hx.active != 0 {
		t.Errorf("focusing a pane makes it the tab's: %d", x.hx.active)
	}

	// zoom is ours: one pane alone, then all again; Herdr's layout untouched
	sh.zoomPane(x, second)
	settle(tt, pump, 2)
	if x.hx.zoomed != second.id || x.hx.ap() != second {
		t.Fatalf("zoomed: %q active=%d", x.hx.zoomed, x.hx.active)
	}
	saveEvidence(t, "terminal-split-zoom", tt)
	sh.zoomPane(x, second)
	if x.hx.zoomed != "" {
		t.Error("zooming again shows all")
	}
	if n := herdrPaneCount(t, sh, x); n != 3 {
		t.Errorf("zoom does not touch Herdr: %d panes", n)
	}
}

func TestClosingAPaneAsksOnlyWhileItsCommandRunsAndTheLastPaneIsTheTab(t *testing.T) {
	_, pump, sh, tt, _, _ := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	d := &sh.term
	sh.splitTerminal("right")
	pump.until(t, "two panes", func() bool { return len(x.hx.panes) == 2 && x.hx.panes[1].t != nil })
	second := x.hx.panes[1]

	second.t.Send([]byte("sleep 31.83\n"))
	pump.until(t, "the pane's light", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return second.busy && second.proc == "sleep 31.83"
	})
	settle(tt, pump, 2)
	if !tt.HasText("sleep 31.83") {
		t.Errorf("the header says what runs: %q", tt.Texts())
	}

	sh.askClosePane(x, second)
	settle(tt, pump, 3)
	if d.ask != "pane" || !tt.HasText("Close the pane?") {
		t.Fatalf("a running command raises the sheet: ask=%q", d.ask)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if d.ask != "" || len(x.hx.panes) != 2 || herdrPaneCount(t, sh, x) != 2 {
		t.Fatalf("Cancel changes nothing: ask=%q panes=%d", d.ask, len(x.hx.panes))
	}
	sh.askClosePane(x, second)
	settle(tt, pump, 3)
	if err := tt.Click("Close Pane"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the pane to be gone from Herdr", func() bool { return herdrPaneCount(t, sh, x) == 1 })
	if len(x.hx.panes) != 1 || x.hx.active != 0 || x.t != x.hx.panes[0].t || second.t != nil {
		t.Fatalf("the tab keeps the other pane and ends the client: panes=%d", len(x.hx.panes))
	}
	if len(d.sessions) != 1 {
		t.Fatal("closing a pane keeps the tab")
	}

	// the last pane: closing it is closing the tab (nothing runs, so no sheet)
	sh.askClosePane(x, x.hx.panes[0])
	pump.until(t, "the tab to be gone", func() bool { return len(d.sessions) == 0 || d.mode == termHidden })
}

// A pane opened (or closed) in Herdr itself joins (or leaves) the tab at the next
// look, with its own client.
func TestPanesOpenedInHerdrAreAdoptedAndOnesClosedThereLeave(t *testing.T) {
	_, pump, sh, tt, root, c := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	d := &sh.term
	ctx := context.Background()

	pane, err := c.Split(ctx, x.hx.ap().id, "down", realDir(t, root))
	if err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the pane to be adopted and attached", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		p := x.hx.pane(pane.ID)
		return len(x.hx.panes) == 2 && p != nil && p.t != nil
	})
	if x.hx.ap() == x.hx.pane(pane.ID) {
		t.Error("a pane made elsewhere does not take the keyboard")
	}
	pump.until(t, "its place in the layout", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return x.hx.tree != nil && x.hx.tree.Direction == "down"
	})

	if err := c.ClosePane(ctx, pane.ID); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the pane to leave", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return len(x.hx.panes) == 1
	})
	if x.hx.tree != nil && x.hx.tree.A != nil {
		t.Errorf("the tree is one pane again: %+v", x.hx.tree)
	}
}

func TestALocalTabHasNoSplits(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	x := sh.term.cur()
	up(t, pump, x)
	if sh.canSplit() {
		t.Fatal("a local shell cannot be split")
	}
	sh.splitTerminal("right")
	settle(tt, pump, 2)
	if x.hx != nil || len(sh.term.sessions) != 1 {
		t.Fatalf("splitting a local tab does nothing: %+v", x.hx)
	}
}

// The ▾ menu lists the workspace's tabs with who made them and what runs in them,
// and the minimized strip counts agents apart from running commands (the design's
// agent light: Herdr says which agent runs where).
func TestMenuAndStripSayWhichTabsAreAgentsAndWhichSolcoMade(t *testing.T) {
	_, pump, sh, tt, _, _ := herdrShell(t)
	d := &sh.term
	first := openHerdr(t, pump, tt, sh)
	sh.newTerminal("")
	pump.until(t, "the second tab", func() bool {
		return len(d.sessions) == 2 && d.sessions[1].hx != nil && d.sessions[1].t != nil
	})
	second := d.sessions[1]
	d.busyPolling = true // the poll would put back what Herdr says: nothing runs here
	second.hx.panes[0].agent = "claude"
	first.busy = true // a running command in the other tab
	settle(tt, pump, 3)

	if err := tt.Click("Terminal options"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	for _, want := range []string{"New Terminal in Folder…", "Split Right", "Split Down", "Rename Tab…", "Herdr · workspace " + d.hws.label, "agent", "Solco"} {
		if !tt.HasText(want) {
			t.Errorf("the menu says %q: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "terminal-menu", tt)
	if err := tt.Click(first.label()); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if d.cur() != first {
		t.Errorf("choosing a tab in the menu brings it up: %q", d.cur().label())
	}

	sh.setTermMode(termMin)
	settle(tt, pump, 2)
	if !tt.HasText("1 running · 1 agent") {
		t.Errorf("the strip counts a running command and an agent apart: %q", tt.Texts())
	}
	saveEvidence(t, "terminal-min-agent", tt)
}

// The strips keep the design's heights (kit.mjs: .tt 36, .ttab 28, .ph
// --h-head 40, .tstrip 28), so a change to one is a decision, not drift.
func TestStripHeightsMatchTheDesign(t *testing.T) {
	for name, got := range map[string][2]float32{
		"terminal tab strip": {termBarHeight, 36},
		"terminal tab":       {termTabHeight, 28},
		"minimized strip":    {termStripHeight, 28},
		"list head":          {sectionHeadHeight, 40},
		"diff file head":     {gdFileHeadHeight, 36},
		"section label":      {secHeadHeight, 26},
	} {
		if got[0] != got[1] {
			t.Errorf("%s is %v, the design says %v", name, got[0], got[1])
		}
	}
}

// The Changes group head renders 28 points high at the default density (the
// design's .group-h = --h-row), measured on the real window, not the constant.
func TestChangesGroupHeadIsTheDesignRowHeight(t *testing.T) {
	root := gitFixture(t, "dirty")
	w, pump := newTestWindow(t)
	openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	settle(tt, pump, 4)
	info, ok := tt.Access("Toggle Unstaged")
	if !ok {
		t.Fatalf("no Unstaged Files group head: %q", tt.Texts())
	}
	if info.Bounds.H != 28 {
		t.Errorf("group head is %v high, the design says 28", info.Bounds.H)
	}
}

// Dragging the line between two panes moves the share at once, and on letting
// go Herdr has moved the same edge by the same amount (a double click puts it
// back in the middle). Herdr's own layout is what is compared, not ours.
func TestDraggingThePaneLineResizesTheSplitInHerdr(t *testing.T) {
	_, pump, sh, tt, _, _ := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	sh.splitTerminal("right")
	pump.until(t, "two panes", func() bool { return len(x.hx.panes) == 2 && x.hx.panes[1].t != nil })
	pump.until(t, "the layout", func() bool {
		sh.term.busyAt = time.Time{}
		settle(tt, pump, 1)
		return x.hx.tree != nil && x.hx.tree.A != nil && x.hx.tree.Direction == "right"
	})
	settle(tt, pump, 3)

	herdrRatio := func() float64 {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c, err := sh.w.herdrClient(ctx)
		if err != nil {
			t.Fatal(err)
		}
		lay, err := c.Layout(ctx, x.hx.panes[0].id)
		if err != nil || len(lay.Splits) != 1 {
			t.Fatalf("Herdr's layout: %+v %v", lay, err)
		}
		return lay.Splits[0].Ratio
	}
	if r := herdrRatio(); math.Abs(r-0.5) > 0.01 {
		t.Fatalf("a fresh split is in the middle: %v", r)
	}
	grip, ok := tt.Access("Resize terminal panes")
	if !ok || grip.Bounds.W == 0 {
		t.Fatalf("no grip between the panes: %q", tt.Texts())
	}
	room := float64(grip.Bounds.X*2 + grip.Bounds.W) // the split's width, to a point (the line is in the middle)
	px, py := grip.Bounds.X+grip.Bounds.W/2, grip.Bounds.Y+grip.Bounds.H/2
	tt.Press(px, py)
	tt.Move(px+30, py)
	tt.Frame()
	tt.Move(px+60, py)
	tt.Frame()
	if r := x.hx.tree.Ratio; r <= 0.52 {
		t.Fatalf("the line follows the pointer at once: %v", r)
	}
	tt.Release(px+60, py)
	want := 0.5 + 60/room
	pump.until(t, "Herdr to have the new share", func() bool {
		settle(tt, pump, 1)
		return math.Abs(herdrRatio()-want) < 0.06
	})
	if r := x.hx.tree.Ratio; math.Abs(r-herdrRatio()) > 0.06 {
		t.Errorf("we draw %v, Herdr has %v", r, herdrRatio())
	}
	saveEvidence(t, "terminal-split-dragged", tt)

	grip, _ = tt.Access("Resize terminal panes")
	tt.ClickAt(grip.Bounds.X+grip.Bounds.W/2, grip.Bounds.Y+grip.Bounds.H/2)
	tt.ClickAt(grip.Bounds.X+grip.Bounds.W/2, grip.Bounds.Y+grip.Bounds.H/2)
	pump.until(t, "the middle again", func() bool {
		settle(tt, pump, 1)
		return math.Abs(herdrRatio()-0.5) < 0.02
	})
}

// The light of an agent comes from Herdr: an agent that reports in a pane (the
// way Claude Code's hook does) shows as "agent" on the strip, and goes when it
// is released. Run against a real Herdr, no field set by hand.
func TestARealAgentReportLightsThePaneAndItsStripCount(t *testing.T) {
	_, pump, sh, tt, _, c := herdrShell(t)
	d := &sh.term
	x := openHerdr(t, pump, tt, sh)
	pane := x.hx.panes[0]
	herdrCLI := func(args ...string) {
		t.Helper()
		a := append([]string{"--session", c.Session, "pane"}, args...)
		if out, err := exec.Command(c.Bin, a...).CombinedOutput(); err != nil {
			t.Fatalf("herdr %v: %v: %s", a, err, out)
		}
	}
	herdrCLI("report-agent", pane.id, "--source", "solco-git-test", "--agent", "claude", "--state", "working")
	pump.until(t, "the pane to know its agent", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return pane.agent == "claude"
	})
	sh.setTermMode(termMin)
	pump.until(t, "the strip to count the agent", func() bool { settle(tt, pump, 1); return tt.HasText("1 agent") })
	saveEvidence(t, "terminal-real-agent", tt)

	herdrCLI("release-agent", pane.id, "--source", "solco-git-test", "--agent", "claude")
	pump.until(t, "the light to go out", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return pane.agent == ""
	})
}
