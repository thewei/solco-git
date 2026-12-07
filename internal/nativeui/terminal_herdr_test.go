package nativeui

/**
 * [INPUT]: terminal_herdr.go / herdr_service.go、真实 herdr（命名会话 solco-git-test-*，从不碰用户的 default 会话）、真实终端插件；任何一个取不到整组跳过
 * [OUTPUT]: Herdr 引擎的合同（2026-12-07）：选了 Herdr 就在文件夹对应的工作区里开 tab 并 attach；离开（隐藏 / 退出）只是分离、重开接回同一个会话；＋ 开新 tab、关标签才真关 Herdr 的 tab 且有前台进程先问；运行点来自 Herdr；Herdr 里开关的 tab 这边对账；找不到 herdr 落回本地并说明；先问模式；设置页说出探测到的 herdr
 * [POS]: 与 terminal_drawer_test.go 同一套驱动（SHELL=/bin/sh、uiPump）；每个会话在测试结束时 stop + delete
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/herdr"
	"github.com/thewei/solco-git/internal/settings"
)

// herdrShell is a window whose terminal engine is Herdr, on a Herdr session of
// its own. The terminal is not opened yet.
func herdrShell(t *testing.T, mutate ...func(*settings.Settings)) (*Window, *uiPump, *Shell, *ui.Tester, string, *herdr.Client) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skip("terminal library unavailable: ", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := herdr.Locate(ctx)
	if err != nil || !info.Supported() {
		t.Skip("no supported herdr on this Mac: ", err)
	}
	t.Setenv("SHELL", "/bin/sh")
	w, pump, sh, tt, root := previewShell(t, nil)
	w.herdr.session = "solco-git-test-" + strconv.Itoa(os.Getpid()) + "-" + strconv.Itoa(int(time.Now().UnixNano()%100000))
	c := &herdr.Client{Bin: info.Path, Session: w.herdr.session}
	t.Cleanup(func() {
		sh.closeTerminal()
		c.StopSession(context.Background())
	})
	w.herdr.locate = herdr.Locate // the real one: this test is about it
	w.change(func(v *settings.Settings) {
		for _, m := range mutate {
			m(v)
		}
	})
	probed(t, w, pump)
	sh.showView(viewChanges)
	settle(tt, pump, 2)
	return w, pump, sh, tt, root, c
}

// probed runs the window's first look for herdr and waits for its answer, as the
// first frame of the app does.
func probed(t *testing.T, w *Window, pump *uiPump) {
	t.Helper()
	// the frames before this already looked once (and found nothing: tests do
	// not see the real herdr); look again with the locator the test set
	pump.until(t, "an earlier probe to end", func() bool { return !w.herdr.probing })
	w.herdr.mu.Lock()
	w.herdr.found = false
	w.herdr.mu.Unlock()
	w.herdr.probed = false
	w.probeHerdr()
	pump.until(t, "the probe for herdr", func() bool { return w.herdr.probed })
}

// openHerdr opens the terminal and waits until the first tab is attached.
func openHerdr(t *testing.T, pump *uiPump, tt *ui.Tester, sh *Shell) *termSession {
	t.Helper()
	sh.toggleTerminal()
	pump.until(t, "a Herdr tab to be attached", func() bool {
		cur := sh.term.cur()
		return cur != nil && cur.hx != nil && cur.t != nil
	})
	settle(tt, pump, 2)
	return sh.term.cur()
}

func realDir(t *testing.T, dir string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestHerdrEngineOpensTheFoldersWorkspaceAndAttachesAPane(t *testing.T) {
	_, pump, sh, tt, root, c := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	d := &sh.term
	if d.hws == nil || d.hws.label != filepath.Base(root) || !d.hws.created {
		t.Fatalf("no workspace for the folder: one is made, named after it: %+v", d.hws)
	}
	if x.label() != "sh" {
		t.Errorf("the first tab is named for the shell, not \"1\": %q", x.label())
	}
	out := filepath.Join(t.TempDir(), "pwd")
	x.t.Send([]byte("pwd > " + out + "\n"))
	if got := waitFile(t, pump, tt, out); got != realDir(t, root) {
		t.Errorf("the pane starts in the repository: %q, want %q", got, realDir(t, root))
	}
	settle(tt, pump, 2)
	for _, want := range []string{"herdr · " + filepath.Base(root), "Sessions keep running when you quit", "opened by Solco"} {
		if !tt.HasText(want) {
			t.Errorf("the dock says %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Local shell · closes with the app.") {
		t.Error("a Herdr tab does not claim to be a local shell")
	}
	ws, ok, err := c.FindWorkspace(context.Background(), root)
	if err != nil || !ok || ws.Label != filepath.Base(root) {
		t.Fatalf("Herdr has the workspace: %+v ok=%v err=%v", ws, ok, err)
	}
	saveEvidence(t, "terminal-herdr", tt)
}

// Leaving the terminal (hide, quit, repository gone) only detaches: the pane
// and what the shell knows are still there, and opening it again picks the same
// pane up instead of making another.
func TestHerdrSessionsSurviveLeavingAndAreAdopted(t *testing.T) {
	_, pump, sh, tt, root, c := herdrShell(t)
	x := openHerdr(t, pump, tt, sh)
	d := &sh.term
	terminalID, tab := x.hx.ap().terminalID, x.hx.tabID
	mark := filepath.Join(t.TempDir(), "mark")
	x.t.Send([]byte("SOLCOMARK=42; export SOLCOMARK; echo ready > " + mark + ".ready\n"))
	waitFile(t, pump, tt, mark+".ready")

	if sh.w.QuitNeedsAsk() {
		t.Error("a Herdr tab never holds a quit: leaving it does not end it")
	}
	sh.closeTerminal() // what removing the repository or quitting does
	if len(d.sessions) != 0 {
		t.Fatal("the tabs are gone from this window")
	}
	ws, ok, _ := c.FindWorkspace(context.Background(), root)
	if !ok {
		t.Fatal("the workspace outlives the window")
	}
	if panes, _ := c.Panes(context.Background(), ws.ID); len(panes) != 1 || panes[0].TerminalID != terminalID {
		t.Fatalf("the pane is still there: %+v", panes)
	}

	y := openHerdr(t, pump, tt, sh)
	if len(d.sessions) != 1 || y.hx.ap().terminalID != terminalID || y.hx.tabID != tab || d.hws.created {
		t.Fatalf("the same pane is adopted, not a new one: %+v created=%v tabs=%d", y.hx, d.hws.created, len(d.sessions))
	}
	y.t.Send([]byte("echo $SOLCOMARK > " + mark + "\n"))
	if got := waitFile(t, pump, tt, mark); got != "42" {
		t.Errorf("the shell is the one that was left running: %q", got)
	}
	if tt.HasText("opened by Solco") {
		t.Error("a workspace that was already there was not opened by us")
	}
}

func TestHerdrTabsOpenRenameAndCloseWithTheRunningAsk(t *testing.T) {
	_, pump, sh, tt, _, c := herdrShell(t)
	first := openHerdr(t, pump, tt, sh)
	d := &sh.term
	ctx := context.Background()

	sh.newTerminal("")
	pump.until(t, "the second tab", func() bool {
		return len(d.sessions) == 2 && d.sessions[1].hx != nil && d.sessions[1].t != nil
	})
	second := d.sessions[1]
	if d.cur() != second || second.label() != "sh 2" || second.hx.tabID == first.hx.tabID {
		t.Fatalf("＋ opens another Herdr tab in the same workspace and brings it up: %q %+v", second.label(), second.hx)
	}
	if tabs, _ := c.Tabs(ctx, d.hws.id); len(tabs) != 2 {
		t.Fatalf("Herdr has two tabs: %+v", tabs)
	}

	sh.submitTextDialog("term-rename", strconv.Itoa(second.id), "build")
	pump.until(t, "Herdr to know the new name", func() bool {
		tabs, _ := c.Tabs(ctx, d.hws.id)
		return len(tabs) == 2 && tabs[1].Label == "build"
	})
	if second.label() != "build" {
		t.Errorf("the tab says its new name: %q", second.label())
	}

	// the running light comes from Herdr, and closing a busy tab asks
	second.t.Send([]byte("sleep 31.81\n"))
	pump.until(t, "the light", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return second.busy
	})
	if first.busy {
		t.Error("the other tab is quiet")
	}
	sh.setTermMode(termMin)
	settle(tt, pump, 2)
	if !tt.HasText("1 running") {
		t.Errorf("the strip counts it: %q", tt.Texts())
	}
	saveEvidence(t, "terminal-herdr-min", tt)
	sh.setTermMode(termDock)

	sh.askTerminal("close", second.id)
	settle(tt, pump, 3)
	if d.ask != "close" || !tt.HasText("Close the terminal?") {
		t.Fatalf("a running command raises the sheet: ask=%q", d.ask)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if tabs, _ := c.Tabs(ctx, d.hws.id); d.ask != "" || len(d.sessions) != 2 || len(tabs) != 2 {
		t.Fatalf("Cancel changes nothing: ask=%q tabs=%d herdr=%d", d.ask, len(d.sessions), len(tabs))
	}
	sh.askTerminal("close", second.id)
	settle(tt, pump, 3)
	if err := tt.Click("Close Terminal"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the Herdr tab to be gone", func() bool {
		tabs, _ := c.Tabs(ctx, d.hws.id)
		return len(tabs) == 1
	})
	if len(d.sessions) != 1 || d.cur() != first {
		t.Fatalf("closing the tab closes it in Herdr too: tabs=%d", len(d.sessions))
	}
	if ok, _ := c.PaneExists(ctx, second.hx.ap().id); ok {
		t.Error("its pane is gone with it")
	}
}

// What is opened or closed in Herdr itself shows up here at the next look, and
// a shell that exits takes its tab with it.
func TestHerdrTabListFollowsHerdr(t *testing.T) {
	_, pump, sh, tt, _, c := herdrShell(t)
	first := openHerdr(t, pump, tt, sh)
	d := &sh.term
	ctx := context.Background()

	tab, _, err := c.CreateTab(ctx, d.hws.id, t.TempDir(), "logs")
	if err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the tab opened in Herdr to appear", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return len(d.sessions) == 2
	})
	if got := d.sessions[1]; got.label() != "logs" || got.hx.tabID != tab.ID || got.t != nil {
		t.Errorf("it appears by name, not yet attached: %q attached=%v", got.label(), got.t != nil)
	}
	if !tt.HasText("logs") {
		t.Errorf("the strip shows it: %q", tt.Texts())
	}
	if err := c.CloseTab(ctx, tab.ID); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the tab closed in Herdr to go", func() bool {
		d.busyAt = time.Time{}
		settle(tt, pump, 1)
		return len(d.sessions) == 1
	})

	// the shell exits: the pane goes, so the tab does
	second := func() *termSession {
		sh.newTerminal("")
		pump.until(t, "the new tab", func() bool { return len(d.sessions) == 2 && d.sessions[1].t != nil })
		return d.sessions[1]
	}()
	second.t.Send([]byte("exit\n"))
	pump.until(t, "the tab of the exited shell to go", func() bool {
		settle(tt, pump, 1)
		return len(d.sessions) == 1
	})
	if d.cur() != first {
		t.Error("the first tab is in front again")
	}
}

// No herdr is the ordinary case: a local shell, no complaint, and the way to
// Herdr in the footer. A herdr this build does not drive is said out loud.
func TestHerdrMissingFallsBackToTheLocalShell(t *testing.T) {
	if err := terminal.Load(); err != nil {
		t.Skip("terminal library unavailable: ", err)
	}
	t.Setenv("SHELL", "/bin/sh")
	for name, tc := range map[string]struct {
		locate func(context.Context) (herdr.Info, error)
		note   bool
	}{
		"not installed": {func(context.Context) (herdr.Info, error) { return herdr.Info{}, herdr.ErrNotFound }, false},
		"old version":   {func(context.Context) (herdr.Info, error) { return herdr.Info{Path: "/x/herdr", Version: "0.3.0"}, nil }, true},
	} {
		t.Run(name, func(t *testing.T) {
			w, pump, sh, tt, _ := previewShell(t, nil)
			w.herdr.locate = tc.locate
			probed(t, w, pump)
			sh.showView(viewChanges)
			settle(tt, pump, 2)
			t.Cleanup(sh.closeTerminal)
			sh.toggleTerminal()
			pump.until(t, "the local tab", func() bool { cur := sh.term.cur(); return cur != nil && cur.t != nil })
			settle(tt, pump, 2)
			if cur := sh.term.cur(); cur.hx != nil || cur.pidFile == "" {
				t.Fatalf("the tab is a local shell: %+v", cur.hx)
			}
			want := []string{"Local", "Install Herdr to keep sessions…"}
			if tc.note {
				want = []string{"Local", "Herdr 0.3.0 is older than Solco Git supports — using the local shell.", "Terminal settings…"}
			}
			for _, w := range want {
				if !tt.HasText(w) {
					t.Errorf("the dock says %q: %q", w, tt.Texts())
				}
			}
			if !tc.note && tt.HasText("older than Solco Git supports") {
				t.Error("a Mac without Herdr is not told off")
			}
			saveEvidence(t, "terminal-herdr-"+map[bool]string{false: "missing", true: "old"}[tc.note], tt)
		})
	}
}

// Choosing Local shell keeps the tabs local even where Herdr is installed.
func TestChoosingLocalShellNeverTouchesHerdr(t *testing.T) {
	_, pump, sh, _, _, c := herdrShell(t, func(v *settings.Settings) { v.Workbench.TerminalLocal = true })
	t.Cleanup(sh.closeTerminal)
	sh.toggleTerminal()
	pump.until(t, "the local tab", func() bool { cur := sh.term.cur(); return cur != nil && cur.t != nil })
	if cur := sh.term.cur(); cur.hx != nil || cur.pidFile == "" {
		t.Fatalf("a local shell: %+v", cur.hx)
	}
	if st, _ := c.Status(context.Background()); st.Running {
		t.Error("no server is started for a local terminal")
	}
}

func TestHerdrAskFirstCreatesOnlyWhenTheUserSaysSo(t *testing.T) {
	_, pump, sh, tt, root, c := herdrShell(t, func(v *settings.Settings) { v.Workbench.HerdrAskFirst = true })
	d := &sh.term
	sh.toggleTerminal()
	pump.until(t, "the question", func() bool { return d.ask == "herdr-ws" })
	settle(tt, pump, 3)
	if !tt.HasText("Create a Herdr workspace?") || !tt.HasText("Use Local Shell") {
		t.Fatalf("the sheet asks first: %q", tt.Texts())
	}
	saveEvidence(t, "terminal-herdr-ask", tt)
	if _, ok, _ := c.FindWorkspace(context.Background(), root); ok {
		t.Fatal("nothing is created before the answer")
	}
	if err := tt.Click("Use Local Shell"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	if cur := d.cur(); cur == nil || cur.hx != nil || d.ask != "" {
		t.Fatalf("declining opens a local shell: %+v ask=%q", cur, d.ask)
	}
	if _, ok, _ := c.FindWorkspace(context.Background(), root); ok {
		t.Fatal("and still creates nothing in Herdr")
	}

	sh.closeTerminal()
	sh.toggleTerminal()
	pump.until(t, "the question again", func() bool { return d.ask == "herdr-ws" })
	settle(tt, pump, 3)
	if err := tt.Click("Create Workspace"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the workspace's tab", func() bool { cur := d.cur(); return cur != nil && cur.hx != nil && cur.t != nil })
	if ws, ok, _ := c.FindWorkspace(context.Background(), root); !ok || ws.Label != filepath.Base(root) {
		t.Fatalf("Create Workspace creates it: %+v ok=%v", ws, ok)
	}
}

func TestSettingsTerminalPageSaysWhatWasFoundOfHerdr(t *testing.T) {
	w, pump, _, tt, _ := previewShell(t, nil)
	info, err := herdr.Locate(context.Background())
	if err != nil || !info.Supported() {
		t.Skip("no supported herdr on this Mac: ", err)
	}
	w.herdr.locate = herdr.Locate
	w.herdr.session = "solco-git-test-page-" + strconv.Itoa(os.Getpid())
	t.Cleanup(func() { (&herdr.Client{Bin: info.Path, Session: w.herdr.session}).StopSession(context.Background()) })
	probed(t, w, pump)
	w.openSettingsAt(settingsPageTerminal)
	settle(tt, pump, 3)
	for _, want := range []string{"Engine", "Local shell", "Herdr", "Detected " + info.Version, "Reuse this repository's workspace", "When there is none"} {
		if !tt.HasText(want) {
			t.Errorf("the page says %q: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "settings-terminal-herdr", tt)
	if w.settings.Workbench.TerminalLocal {
		t.Fatal("Herdr is the default where it is found")
	}
	if err := tt.Click("Local shell"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if !w.settings.Workbench.TerminalLocal {
		t.Error("choosing Local shell is remembered")
	}
}

// With "Reuse this repository's workspace" off, the workspace the window made is
// still its own to go back to: opening the terminal again does not pile up
// another one, until the app is started afresh.
func TestHerdrNoReuseMakesOneWorkspacePerSessionNotOnePerOpening(t *testing.T) {
	w, pump, sh, tt, _, c := herdrShell(t, func(v *settings.Settings) { v.Workbench.HerdrNoReuse = true })
	d := &sh.term
	ctx := context.Background()
	x := openHerdr(t, pump, tt, sh)
	first := d.hws.id
	tab, terminalID := x.hx.tabID, x.hx.ap().terminalID
	all, err := c.Workspaces(ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("one workspace so far: %+v %v", all, err)
	}

	sh.closeTerminal() // leaving detaches; the workspace stays in Herdr
	y := openHerdr(t, pump, tt, sh)
	if all, _ := c.Workspaces(ctx); len(all) != 1 || d.hws.id != first {
		t.Fatalf("opening again goes back to the workspace it made: %+v ws=%q first=%q", all, d.hws.id, first)
	}
	if y.hx.tabID != tab || y.hx.ap().terminalID != terminalID || !d.hws.created {
		t.Errorf("and to its tab: %+v", y.hx)
	}

	// a workspace that has been closed in Herdr meanwhile is forgotten, and a
	// new one is made
	sh.closeTerminal()
	w.rememberWorkspace(sh.dir, "w999")
	z := openHerdr(t, pump, tt, sh)
	if z.hx == nil || d.hws.id == "w999" || w.ownedWorkspace(sh.dir) != d.hws.id {
		t.Fatalf("the vanished workspace is dropped for a new one: %+v owned=%q", d.hws, w.ownedWorkspace(sh.dir))
	}
}
