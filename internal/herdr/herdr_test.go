package herdr

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSupportedVersions(t *testing.T) {
	for v, want := range map[string]bool{
		"0.9.5": true, "0.9.0": true, "0.10.1": true,
		"0.8.9": false, "1.0.0": false, "": false, "next": false,
	} {
		if got := (Info{Version: v}).Supported(); got != want {
			t.Errorf("Supported(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestAttachCommandTakesTheTerminalOver(t *testing.T) {
	c := &Client{Bin: "/x/herdr", Session: "work"}
	got := strings.Join(c.AttachCommand("term_1"), " ")
	if got != "/x/herdr --session work terminal attach term_1 --takeover" {
		t.Errorf("attach command = %q", got)
	}
	d := &Client{Bin: "/x/herdr"}
	if got := strings.Join(d.AttachCommand("term_1"), " "); got != "/x/herdr terminal attach term_1 --takeover" {
		t.Errorf("default session names no --session: %q", got)
	}
}

// The layout Herdr answered for: p1 over p4 on the left, p2 over p3 on the right.
func TestLayoutTreeRebuildsTheSplitsFromTheFlatList(t *testing.T) {
	l := Layout{
		Area: Rect{0, 0, 120, 40},
		Panes: []LayoutPane{
			{ID: "p1", Rect: Rect{0, 0, 60, 20}}, {ID: "p4", Rect: Rect{0, 20, 60, 20}},
			{ID: "p2", Rect: Rect{60, 0, 60, 20}}, {ID: "p3", Rect: Rect{60, 20, 60, 20}},
		},
		Splits: []Split{
			{ID: "root", Direction: "right", Ratio: 0.5, Rect: Rect{0, 0, 120, 40}},
			{ID: "l", Direction: "down", Ratio: 0.5, Rect: Rect{0, 0, 60, 40}},
			{ID: "r", Direction: "down", Ratio: 0.5, Rect: Rect{60, 0, 60, 40}},
		},
	}
	n := l.Tree()
	if n.Direction != "right" || n.A.Direction != "down" || n.B.Direction != "down" ||
		n.A.A.Pane != "p1" || n.A.B.Pane != "p4" || n.B.A.Pane != "p2" || n.B.B.Pane != "p3" {
		t.Fatalf("tree = %+v / %+v / %+v", n, n.A, n.B)
	}

	// uneven: a third of the width for the first
	uneven := Layout{
		Panes:  []LayoutPane{{ID: "a", Rect: Rect{0, 0, 40, 40}}, {ID: "b", Rect: Rect{40, 0, 80, 40}}},
		Splits: []Split{{ID: "root", Direction: "right", Ratio: 1.0 / 3, Rect: Rect{0, 0, 120, 40}}},
	}
	if n := uneven.Tree(); n.A.Pane != "a" || n.B.Pane != "b" || n.Ratio < 0.33 || n.Ratio > 0.34 {
		t.Fatalf("uneven: %+v", n)
	}

	// splits that do not explain the panes degrade to a row, never to nothing
	odd := Layout{Panes: []LayoutPane{{ID: "a", Rect: Rect{0, 0, 10, 10}}, {ID: "b", Rect: Rect{10, 0, 10, 10}}, {ID: "c", Rect: Rect{20, 0, 10, 10}}}}
	n = odd.Tree()
	if n == nil || n.A.Pane != "a" || n.B.A.Pane != "b" || n.B.B.Pane != "c" {
		t.Fatalf("degraded: %+v", n)
	}
	if (Layout{}).Tree() != nil {
		t.Error("no panes, no tree")
	}
}

// Herdr names the agent that runs in a pane (the real thing only while it does:
// a report for a plain shell is released again within moments), so the shape is
// pinned from what `pane get` printed.
func TestPaneKnowsItsAgent(t *testing.T) {
	var r struct {
		Panes []Pane `json:"panes"`
	}
	raw := []byte(`{"panes":[{"agent":"claude","agent_status":"blocked","cwd":"/a","foreground_cwd":"/a","pane_id":"w1:p1","tab_id":"w1:t1","terminal_id":"t"},{"agent_status":"unknown","pane_id":"w1:p2","tab_id":"w1:t1"}]}`)
	if err := decode(raw, &r); err != nil || len(r.Panes) != 2 {
		t.Fatal(err, r)
	}
	if p := r.Panes[0]; p.Agent != "claude" || p.AgentStatus != "blocked" {
		t.Errorf("the agent: %+v", p)
	}
	if p := r.Panes[1]; p.Agent != "" || p.AgentStatus != "unknown" {
		t.Errorf("a plain shell has none: %+v", p)
	}
}

func TestTreeEditsKeepTheRestOfTheLayout(t *testing.T) {
	tree := Row([]string{"a", "b"})
	g := tree.Graft("b", "down", "c")
	if g.B.Direction != "down" || g.B.A.Pane != "b" || g.B.B.Pane != "c" || g.A.Pane != "a" {
		t.Fatalf("graft: %+v", g)
	}
	if got := g.Panes(); len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("panes: %v", got)
	}
	w := g.Without("b")
	if w.Direction != "right" || w.A.Pane != "a" || w.B.Pane != "c" {
		t.Fatalf("without b: the sibling takes the room: %+v", w)
	}
	if g.Without("a").Direction != "down" {
		t.Error("without a leaves the stack")
	}
	if got := tree.Graft("zz", "down", "c").Panes(); len(got) != 2 {
		t.Error("an unknown pane changes nothing")
	}
	if Row([]string{"a"}).Without("a") != nil || (*Node)(nil).Without("a") != nil {
		t.Error("the last pane leaves nothing")
	}
}

func TestNoHerdrNoSession(t *testing.T) {
	c := &Client{Bin: filepath.Join(t.TempDir(), "missing")}
	if _, err := c.Status(context.Background()); err == nil {
		t.Error("a missing binary is an error, not a running server")
	}
}

// A real Herdr in its own named session (the user's default one is never
// touched): a server we start, a workspace matched by folder, tabs, a busy
// light that follows a command, a closed tab that is really gone.
func TestAgainstARealHerdr(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	info, err := Locate(ctx)
	if err != nil || !info.Supported() {
		t.Skip("no supported herdr on this Mac: ", err)
	}
	c := &Client{Bin: info.Path, Session: "solco-git-test-" + strconv.Itoa(os.Getpid())}
	t.Cleanup(func() { c.StopSession(context.Background()) })

	if st, err := c.Status(ctx); err != nil || st.Running {
		t.Fatalf("a fresh session has no server: %+v %v", st, err)
	}
	if err := c.EnsureServer(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := c.Status(ctx); !st.Running || !st.Compatible {
		t.Fatalf("EnsureServer starts a compatible server: %+v", st)
	}

	repo, _ := filepath.EvalSymlinks(t.TempDir())
	if _, ok, err := c.FindWorkspace(ctx, repo); err != nil || ok {
		t.Fatalf("no workspace for a folder nobody opened: ok=%v err=%v", ok, err)
	}
	ws, tab, pane, err := c.CreateWorkspace(ctx, repo, "repo")
	if err != nil || ws.ID == "" || pane.TerminalID == "" || tab.ID == "" {
		t.Fatalf("CreateWorkspace: %+v %+v %+v %v", ws, tab, pane, err)
	}
	found, ok, err := c.FindWorkspace(ctx, repo)
	if err != nil || !ok || found.ID != ws.ID || found.Label != "repo" {
		t.Fatalf("the workspace is matched by its folder: %+v ok=%v err=%v", found, ok, err)
	}

	dev, devPane, err := c.CreateTab(ctx, ws.ID, repo, "dev")
	if err != nil || dev.Label != "dev" || devPane.TerminalID == "" {
		t.Fatalf("CreateTab: %+v %+v %v", dev, devPane, err)
	}
	if err := c.RenameTab(ctx, dev.ID, "build"); err != nil {
		t.Fatal(err)
	}
	tabs, err := c.Tabs(ctx, ws.ID)
	if err != nil || len(tabs) != 2 || tabs[1].Label != "build" {
		t.Fatalf("two tabs, the second renamed: %+v %v", tabs, err)
	}
	panes, _ := c.Panes(ctx, ws.ID)
	if len(panes) != 2 {
		t.Fatalf("a pane per tab: %+v", panes)
	}

	// idle shell → quiet (it may need a moment to read its rc files)
	deadline := time.Now().Add(10 * time.Second)
	for {
		busy, err := c.Busy(ctx, devPane.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("an idle shell is not busy")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := c.call(ctx, "pane", "run", devPane.ID, "sleep 31.9"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		if busy, _ := c.Busy(ctx, devPane.ID); busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a running command makes the pane busy")
		}
		time.Sleep(100 * time.Millisecond)
	}

	// what runs: the command line of the foreground process
	var proc Process
	for deadline = time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if proc, err = c.Process(ctx, devPane.ID); err == nil && proc.Busy && proc.Command == "sleep 31.9" {
			break
		}
	}
	if err != nil || !proc.Busy || proc.Command != "sleep 31.9" {
		t.Fatalf("what runs: %+v %v", proc, err)
	}

	// SHELL given on creation is the shell the pane runs
	if _, err := os.Stat("/bin/sh"); err == nil {
		shTab, shPane, err := c.CreateTab(ctx, ws.ID, repo, "sh", "SHELL=/bin/sh")
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(repo, "zero")
		deadline := time.Now().Add(10 * time.Second)
		for {
			_, _ = c.call(ctx, "pane", "run", shPane.ID, "echo $0 > "+out)
			if data, err := os.ReadFile(out); err == nil && strings.TrimSpace(string(data)) != "" {
				if got := strings.TrimSpace(string(data)); got != "-sh" && got != "sh" {
					t.Fatalf("the pane runs the shell it was told to: %q", got)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the pane never answered")
			}
			time.Sleep(200 * time.Millisecond)
		}
		_ = c.CloseTab(ctx, shTab.ID)
	}

	// splitting: a pane beside, a pane under it; the layout says so; closing one
	// leaves the others
	side, err := c.Split(ctx, devPane.ID, "right", repo)
	if err != nil || side.TerminalID == "" || side.TabID != dev.ID {
		t.Fatalf("Split right: %+v %v", side, err)
	}
	under, err := c.Split(ctx, side.ID, "down", repo)
	if err != nil {
		t.Fatal(err)
	}
	lay, err := c.Layout(ctx, devPane.ID)
	if err != nil || len(lay.Panes) != 3 {
		t.Fatalf("three panes in the layout: %+v %v", lay, err)
	}
	if n := lay.Tree(); n.Direction != "right" || n.A.Pane != devPane.ID || n.B.Direction != "down" || n.B.A.Pane != side.ID || n.B.B.Pane != under.ID {
		t.Fatalf("the tree is the one that was made: %+v", n)
	}
	if err := c.ClosePane(ctx, side.ID); err != nil {
		t.Fatal(err)
	}
	if lay, _ := c.Layout(ctx, devPane.ID); len(lay.Panes) != 2 {
		t.Fatalf("closing a pane leaves two: %+v", lay.Panes)
	}

	if err := c.CloseTab(ctx, dev.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.PaneExists(ctx, devPane.ID); err != nil || ok {
		t.Fatalf("a closed tab's pane is gone: exists=%v err=%v", ok, err)
	}
	if ok, _ := c.PaneExists(ctx, pane.ID); !ok {
		t.Fatal("the other tab is untouched")
	}
}
