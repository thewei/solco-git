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
