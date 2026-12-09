package nativeui

/**
 * [INPUT]: terminal_drawer.go、真实临时仓库、MyGo 终端插件（libghostty-vt 取不到时整组跳过）、headless ui.Tester
 * [OUTPUT]: 终端的合同（2026-11-13 决定第 (5) 条 + 2026-12-07 设计稿本地部分）：⌃` 起第一个标签的 shell（工作目录 = 仓库根，包装层写下的 pid 就是 shell 的 pid），再按收成最小化条、再按回 dock；＋ / ⌃⇧` 多开、在所选文件夹开、改名；关标签只结束那一个（有进程在跑先问，Cancel 什么都不动）；× 只隐藏、进程继续跑；⌘⇧↩ 最大化盖住页面、还原后页面回来；标签的运行点与最小化条的「N running」；有进程时移除仓库 / 退出先问；shell 自己退出后状态行显示退出码
 * [POS]: 用 SHELL=/bin/sh 保证确定性；每条规则做过变异检查（去掉询问分支 / 去掉 pid 文件 / 不设 Dir，对应测试必红）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

func termShell(t *testing.T) (*Window, *uiPump, *Shell, *ui.Tester, string) {
	t.Helper()
	if err := terminal.Load(); err != nil {
		t.Skip("terminal library unavailable: ", err)
	}
	t.Setenv("SHELL", "/bin/sh")
	w, pump, sh, tt, root := previewShell(t, nil)
	sh.showView(viewChanges)
	settle(tt, pump, 2)
	sh.toggleTerminal()
	settle(tt, pump, 3)
	t.Cleanup(sh.closeTerminal)
	return w, pump, sh, tt, root
}

// waitFile pumps until the shell has written path.
func waitFile(t *testing.T, pump *uiPump, tt *ui.Tester, path string) string {
	t.Helper()
	pump.until(t, "the shell to write "+filepath.Base(path), func() bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.HasSuffix(string(data), "\n")
	})
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

// up waits until tab x's shell has written its pid.
func up(t *testing.T, pump *uiPump, x *termSession) {
	t.Helper()
	pump.until(t, "the shell of "+x.label()+" to be up", func() bool { return x.pidFile != "" && fileHas(x.pidFile) })
}

func TestTerminalRunsTheShellInTheRepositoryRootAndItsPidIsTheShells(t *testing.T) {
	_, pump, sh, tt, root := termShell(t)
	d := &sh.term
	cur := d.cur()
	if d.mode != termDock || cur == nil || cur.t == nil {
		t.Fatalf("⌃` opens the dock and starts a shell: mode=%v", d.mode)
	}
	out := filepath.Join(tempDir(t), "out")
	cur.t.Send([]byte("pwd > " + out + ".pwd; echo $$ > " + out + ".pid\n"))
	if got := waitFile(t, pump, tt, out+".pwd"); got != root {
		t.Errorf("the shell starts in the repository root: %q, want %q", got, root)
	}
	shellPid := waitFile(t, pump, tt, out+".pid")
	pidFile, _ := os.ReadFile(cur.pidFile)
	if string(pidFile) != shellPid {
		t.Errorf("the recorded pid is the shell's: file=%q shell=%q", pidFile, shellPid)
	}
	saveEvidence(t, "terminal-drawer", tt)
	sh.toggleTerminal()
	if d.mode != termMin || d.cur() == nil || d.cur().t == nil {
		t.Errorf("a second ⌃` folds the dock to its strip and keeps the shell: mode=%v", d.mode)
	}
	sh.toggleTerminal()
	if d.mode != termDock {
		t.Errorf("a third brings the dock back: mode=%v", d.mode)
	}
}

// runSleep starts a long foreground command in tab x and waits until the shell has it.
func runSleep(t *testing.T, pump *uiPump, sh *Shell, x *termSession, seconds string) {
	t.Helper()
	x.t.Send([]byte("sleep " + seconds + "\n"))
	pump.until(t, "the process to run", func() bool { return sh.sessionBusy(x) })
}

func sleeping(seconds string) bool {
	return exec.Command("pgrep", "-f", "sleep "+seconds).Run() == nil
}

func TestClosingATabAsksOnlyWhileItsProcessRuns(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	d := &sh.term
	up(t, pump, d.cur())

	sh.askTerminal("close", d.cur().id) // nothing runs: it ends at once
	if len(d.sessions) != 0 || d.mode != termHidden || d.ask != "" {
		t.Fatalf("an idle tab closes without asking, and the last one takes the terminal with it: tabs=%d mode=%v ask=%q", len(d.sessions), d.mode, d.ask)
	}

	sh.toggleTerminal()
	settle(tt, pump, 3)
	cur := d.cur()
	up(t, pump, cur)
	runSleep(t, pump, sh, cur, "31.71")
	sh.askTerminal("close", cur.id)
	settle(tt, pump, 3)
	if d.ask != "close" || !tt.HasText("Close the terminal?") {
		t.Fatalf("a running process raises the sheet: ask=%q texts=%q", d.ask, tt.Texts())
	}
	saveEvidence(t, "terminal-close-ask", tt)
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if d.ask != "" || len(d.sessions) != 1 || !sleeping("31.71") {
		t.Fatalf("Cancel changes nothing: ask=%q tabs=%d sleeping=%v", d.ask, len(d.sessions), sleeping("31.71"))
	}

	sh.askTerminal("close", cur.id)
	settle(tt, pump, 3)
	if err := tt.Click("Close Terminal"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if len(d.sessions) != 0 {
		t.Fatalf("Close Terminal ends it: tabs=%d", len(d.sessions))
	}
	deadline := time.Now().Add(5 * time.Second)
	for sleeping("31.71") && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if sleeping("31.71") {
		t.Error("the process outlived its terminal")
	}
}

func fileHas(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	_, perr := strconv.Atoi(strings.TrimSpace(string(data)))
	return perr == nil
}

// Several tabs, each its own shell: ＋ adds one, a folder choice starts it there,
// closing one ends only that one, and a rename sticks (empty goes back).
func TestTerminalTabsAreSeparateShells(t *testing.T) {
	_, pump, sh, tt, root := termShell(t)
	d := &sh.term
	first := d.cur()
	up(t, pump, first)
	sub := filepath.Join(root, "src", "lib")
	sh.newTerminal("")
	sh.newTerminal(sub)
	settle(tt, pump, 3)
	if len(d.sessions) != 3 || d.cur() != d.sessions[2] {
		t.Fatalf("two more tabs, the newest in front: tabs=%d active=%d", len(d.sessions), d.active)
	}
	names := []string{d.sessions[0].label(), d.sessions[1].label(), d.sessions[2].label()}
	if names[0] != "sh" || names[1] != "sh 2" || names[2] != "sh 3" {
		t.Fatalf("a repeated shell name is numbered: %v", names)
	}
	for _, x := range d.sessions {
		up(t, pump, x)
		if !tt.HasText(x.label()) {
			t.Errorf("the tab %q is drawn: %q", x.label(), tt.Texts())
		}
	}
	pids := map[string]bool{}
	for _, x := range d.sessions {
		data, _ := os.ReadFile(x.pidFile)
		pids[string(data)] = true
	}
	if len(pids) != 3 {
		t.Errorf("each tab is its own shell: %v", pids)
	}
	out := filepath.Join(tempDir(t), "pwd")
	d.cur().t.Send([]byte("pwd > " + out + "\n"))
	if got := waitFile(t, pump, tt, out); got != sub {
		t.Errorf("a tab opened in a folder starts there: %q, want %q", got, sub)
	}
	saveEvidence(t, "terminal-tabs", tt)

	// a click on a tab brings it to the front
	if err := tt.Click("sh 2"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if d.cur() != d.sessions[1] {
		t.Fatalf("clicking a tab activates it: active=%d", d.active)
	}

	// closing the middle one ends that shell and no other
	mid := d.sessions[1]
	midPid := mid.pidFile
	sh.askTerminal("close", mid.id)
	settle(tt, pump, 2)
	if len(d.sessions) != 2 || d.sessions[0] != first || !mid.closed {
		t.Fatalf("only the closed tab goes: tabs=%d", len(d.sessions))
	}
	if _, err := os.Stat(midPid); err == nil {
		t.Error("its pid file is removed with it")
	}
	if d.sessions[0].t == nil || d.sessions[1].t == nil {
		t.Error("the other shells keep running")
	}

	// rename
	id := strconv.Itoa(d.sessions[0].id)
	sh.submitTextDialog("term-rename", id, "build")
	settle(tt, pump, 2)
	if d.sessions[0].label() != "build" || !tt.HasText("build") {
		t.Fatalf("a renamed tab says so: %q", d.sessions[0].label())
	}
	sh.submitTextDialog("term-rename", id, "  ")
	if d.sessions[0].label() != "sh" {
		t.Fatalf("an empty name goes back to the default: %q", d.sessions[0].label())
	}
}

// × hides the terminal and the shells go on; ⌘⇧↩ maximizes over the page and
// back; the strip's chips bring the dock back on their tab.
func TestTerminalModesHideMaximizeAndFold(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	d := &sh.term
	first := d.cur()
	up(t, pump, first)
	sh.newTerminal("")
	second := d.cur()
	up(t, pump, second)
	runSleep(t, pump, sh, second, "31.74")

	if !tt.HasText("Staged") {
		t.Fatalf("the page is there under the dock: %q", tt.Texts())
	}
	sh.toggleTerminalMax()
	settle(tt, pump, 3)
	if d.mode != termMax || tt.HasText("Staged") {
		t.Fatalf("maximized, the terminal takes the stage and the page waits: mode=%v", d.mode)
	}
	if !tt.HasText("Restore terminal") && !tt.HasText("Local shell · closes with the app.") {
		t.Errorf("the maximized terminal keeps its strip and status: %q", tt.Texts())
	}
	saveEvidence(t, "terminal-max", tt)
	sh.toggleTerminalMax()
	settle(tt, pump, 3)
	if d.mode != termDock || !tt.HasText("Staged") {
		t.Fatalf("restored, the page is back under the dock: mode=%v", d.mode)
	}

	// the minimized strip: a chip per tab, a count of what runs
	sh.setTermMode(termMin)
	d.busyAt = time.Time{}
	settle(tt, pump, 2)
	for i := 0; i < 20 && !second.busy; i++ {
		settle(tt, pump, 1)
		time.Sleep(20 * time.Millisecond)
		d.busyAt = time.Time{}
	}
	if !second.busy || first.busy {
		t.Fatalf("the running dot follows the process: first=%v second=%v", first.busy, second.busy)
	}
	for _, want := range []string{"Terminal", "sh", "sh 2", "1 running"} {
		if !tt.HasText(want) {
			t.Errorf("the strip says %q: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "terminal-min", tt)
	if err := tt.Click("sh"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if d.mode != termDock || d.cur() != first {
		t.Fatalf("a chip brings the dock back on its tab: mode=%v", d.mode)
	}

	// × hides; nothing stops
	sh.hideTerminal()
	settle(tt, pump, 2)
	if d.mode != termHidden || len(d.sessions) != 2 || !sleeping("31.74") {
		t.Fatalf("hiding keeps the tabs and their processes: mode=%v tabs=%d sleeping=%v", d.mode, len(d.sessions), sleeping("31.74"))
	}
	if tt.HasText("Local shell · closes with the app.") {
		t.Error("hidden, nothing of it is drawn")
	}
	sh.showTerminal()
	if d.mode != termDock || len(d.sessions) != 2 || d.cur() != first {
		t.Fatalf("showing it again returns to the same tabs: mode=%v", d.mode)
	}
}

// View carries New Terminal and Maximize / Restore Terminal on their chords; with
// the terminal in Solco they have nothing to act on.
func TestTerminalMenuItemsFollowTheTerminal(t *testing.T) {
	w, pump, sh, tt, _ := termShell(t)
	view := menuNamed(w, "View")
	newItem, maxItem := itemNamed(view, "New Terminal"), itemNamed(view, "Maximize Terminal")
	if newItem == nil || newItem.Accelerator != accel(actNewTerminal) || maxItem == nil || maxItem.Accelerator != accel(actMaxTerminal) {
		t.Fatalf("View ▸ New Terminal / Maximize Terminal: %+v %+v", newItem, maxItem)
	}
	if accel(actNewTerminal) == accel(actMaxTerminal) || accel(actNewTerminal) == accel(actTerminal) || accel(actMaxTerminal) == accel(actTerminal) {
		t.Fatal("three commands, three chords")
	}
	before := len(sh.term.sessions)
	newItem.Click(newItem, nil)
	settle(tt, pump, 2)
	if len(sh.term.sessions) != before+1 {
		t.Fatalf("New Terminal opens a tab: %d → %d", before, len(sh.term.sessions))
	}
	maxItem.Click(maxItem, nil)
	settle(tt, pump, 2)
	if sh.term.mode != termMax {
		t.Fatalf("Maximize Terminal maximizes: %v", sh.term.mode)
	}
	if itemNamed(menuNamed(w, "View"), "Restore Terminal") == nil {
		t.Error("while maximized the item says Restore Terminal")
	}
	found := map[string]bool{}
	for _, row := range globalShortcutRows() {
		found[row.label] = true
	}
	if !found["New Terminal"] || !found["Maximize Terminal"] {
		t.Errorf("the keyboard shortcuts sheet lists both: %v", found)
	}
	w.change(func(v *settings.Settings) { v.Workbench.TerminalInSolco = true })
	for _, label := range []string{"New Terminal", "Maximize Terminal", "Restore Terminal"} {
		if item := itemNamed(menuNamed(w, "View"), label); item != nil && !item.Disabled {
			t.Errorf("with the terminal in Solco %q has nothing to act on", label)
		}
	}
}

func TestRemovingARepositoryAsksWhileATerminalRuns(t *testing.T) {
	w, pump, sh, tt, _ := termShell(t)
	d := &sh.term
	up(t, pump, d.cur())

	w.requestRemoveRepository(w.indexOfID(w.repositories[w.active].id))
	if w.removeAsk != 0 || len(w.repositories) != 0 {
		t.Fatalf("an idle terminal does not hold the removal: ask=%d repositories=%d", w.removeAsk, len(w.repositories))
	}
	if len(d.sessions) != 0 {
		t.Error("removing the repository ends its terminals")
	}

	root := gitFixture(t, "busy")
	sh2 := openAndLoad(t, w, pump, root)
	sh2.toggleTerminal()
	settle(tt, pump, 3)
	t.Cleanup(sh2.closeTerminal)
	sh2.newTerminal("") // the one running is the second tab: any tab holds the removal
	up(t, pump, sh2.term.sessions[0])
	up(t, pump, sh2.term.sessions[1])
	runSleep(t, pump, sh2, sh2.term.sessions[1], "31.72")
	w.requestRemoveRepository(w.indexOfID(w.repositories[w.active].id))
	if w.removeAsk == 0 || len(w.repositories) != 1 {
		t.Fatalf("a running process holds the removal: ask=%d repositories=%d", w.removeAsk, len(w.repositories))
	}
}

func TestTerminalShowsTheExitCodeWhenTheShellEnds(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	cur := sh.term.cur()
	up(t, pump, cur)
	cur.t.Send([]byte("exit 7\n"))
	pump.until(t, "the exit", func() bool { return cur.exited })
	settle(tt, pump, 2)
	if cur.exitCode != 7 || !tt.HasText("exited 7") || !tt.HasText("Restart") {
		t.Errorf("the status line says how it ended and offers a restart: code=%d texts=%q", cur.exitCode, tt.Texts())
	}
}

func TestQuitAsksWhileATerminalProcessRunsAndNotWhenIdle(t *testing.T) {
	w, pump, sh, tt, _ := termShell(t)
	cur := sh.term.cur()
	up(t, pump, cur)
	if w.QuitNeedsAsk() {
		t.Fatal("an idle shell does not hold a quit")
	}
	runSleep(t, pump, sh, cur, "31.73")
	if !w.QuitNeedsAsk() || w.BusyTerminals() != 1 {
		t.Fatalf("a running process holds the quit: busy=%d", w.BusyTerminals())
	}
	quit := 0
	w.AskQuit(func() { quit++ })
	settle(tt, pump, 3)
	if !tt.HasText("Quit with a running process?") || !tt.HasText("1 terminal still has a process running") {
		t.Fatalf("the sheet says what would end: %q", tt.Texts())
	}
	saveEvidence(t, "quit-running-process", tt)
	tt.Click("Cancel")
	settle(tt, pump, 3)
	if quit != 0 || w.quitAsk != nil || !sleeping("31.73") {
		t.Fatalf("Cancel changes nothing: quit=%d sleeping=%v", quit, sleeping("31.73"))
	}
	w.AskQuit(func() { quit++ })
	settle(tt, pump, 3)
	tt.Click("Quit Anyway")
	settle(tt, pump, 3)
	if quit != 1 {
		t.Fatalf("Quit Anyway quits: %d", quit)
	}
}
