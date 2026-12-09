package nativeui

/**
 * [INPUT]: terminal_drawer.go 的 shellPath / startDir、window_dialogs.go 的 shellGroup、真实终端插件（取不到整组跳过）
 * [OUTPUT]: Settings → Terminal → Shell 的合同（2026-12-07）：填了 shell 新标签就跑它（标签名与 $0 都是它）；不是可执行文件的路径不保存并说明；「Last folder」让不指定文件夹的新标签从前台标签所在的文件夹起，默认仍是仓库根；改动只影响新标签
 * [POS]: 与 terminal_drawer_test.go 同一套驱动（SHELL=/bin/sh）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

func TestTerminalRunsTheShellChosenInSettingsInNewTabsOnly(t *testing.T) {
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("no /bin/bash")
	}
	w, pump, sh, tt, _ := termShell(t)
	d := &sh.term
	first := d.cur()
	up(t, pump, first)

	w.change(func(v *settings.Settings) { v.Workbench.ShellPath = "/bin/bash" })
	settle(tt, pump, 2)
	sh.newTerminal("")
	second := d.cur()
	up(t, pump, second)
	if first.label() != "sh" || second.label() != "bash" {
		t.Fatalf("the new tab is named for its shell, the old one keeps its: %q %q", first.label(), second.label())
	}
	out := filepath.Join(tempDir(t), "zero")
	second.t.Send([]byte("echo $0 > " + out + "\n"))
	if got := waitFile(t, pump, tt, out); got != "-bash" {
		t.Errorf("the new tab runs the chosen shell as a login shell: %q", got)
	}
	out2 := filepath.Join(tempDir(t), "zero")
	first.t.Send([]byte("echo $0 > " + out2 + "\n"))
	if got := waitFile(t, pump, tt, out2); got != "-sh" {
		t.Errorf("the tab that was running stays as it was: %q", got)
	}
}

func TestStartInLastFolderFollowsTheTabInFront(t *testing.T) {
	w, pump, sh, tt, root := termShell(t)
	d := &sh.term
	sub := filepath.Join(root, "src", "lib")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	sh.newTerminal("")
	if got := d.cur().dir; got != root {
		t.Fatalf("by default a new tab starts in the repository root: %q", got)
	}
	sh.newTerminal(sub) // a folder was picked: it wins, whatever the setting says
	if got := d.cur().dir; got != sub {
		t.Fatalf("a chosen folder is where it starts: %q", got)
	}

	w.change(func(v *settings.Settings) { v.Workbench.ShellStartLast = true })
	settle(tt, pump, 2)
	sh.newTerminal("")
	if got := d.cur().dir; got != sub {
		t.Fatalf("Last folder: the tab in front was in %q, the new one starts in %q", sub, got)
	}
	out := filepath.Join(tempDir(t), "pwd")
	d.cur().t.Send([]byte("pwd > " + out + "\n"))
	if got := waitFile(t, pump, tt, out); got != sub {
		t.Errorf("and its shell really is there: %q", got)
	}
}

func TestSettingsShellRowKeepsOnlyAnExecutableFile(t *testing.T) {
	w, pump, _, tt, _ := previewShell(t, nil)
	w.openSettingsAt(settingsPageTerminal)
	settle(tt, pump, 3)
	for _, want := range []string{"Shell", "Start in", "Repository root", "Last folder"} {
		if !tt.HasText(want) {
			t.Errorf("the page says %q: %q", want, tt.Texts())
		}
	}
	typeShell := func(path string) {
		t.Helper()
		// the input, the row's title and the group's are all "Shell": Tab from the
		// row's note to the input rather than clicking a name three things share
		note := "Used by the local engine and for new Herdr tabs. Empty runs your login shell. Applies to new tabs."
		if w.shellErr != "" {
			note = w.shellErr // the note's place, while a path was refused
		}
		if err := tt.Click(note); err != nil {
			t.Fatal(err)
		}
		// (the Settings nav's pages are tab stops before the body: one more
		// page, one more Tab; the bound leaves room for the next)
		for i := 0; i < 20 && !tt.Focused("Shell"); i++ {
			tt.Key(0, ui.KeyTab)
		}
		if !tt.Focused("Shell") {
			t.Fatal("the Shell input never took the focus")
		}
		for _, ch := range path {
			tt.TypeKey(0, ui.Key(0), string(ch))
		}
		tt.Key(0, ui.KeyEnter)
		settle(tt, pump, 2)
	}

	typeShell("/nope/not-a-shell")
	if w.settings.Workbench.ShellPath != "" || !tt.HasText("“/nope/not-a-shell” is not an executable file.") {
		t.Fatalf("a path that is no file is not kept, and the page says why: kept=%q texts=%q", w.settings.Workbench.ShellPath, tt.Texts())
	}
	saveEvidence(t, "settings-terminal-shell-error", tt)

	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("no /bin/bash")
	}
	for range "/nope/not-a-shell" { // the box still holds what was typed: fix it
		tt.Key(0, ui.KeyBackspace)
	}
	typeShell("/bin/bash")
	if w.settings.Workbench.ShellPath != "/bin/bash" || tt.HasText("is not an executable file") {
		t.Fatalf("an executable file is kept and the complaint goes: kept=%q", w.settings.Workbench.ShellPath)
	}
	if err := tt.Click("Last folder"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if !w.settings.Workbench.ShellStartLast {
		t.Error("Last folder is remembered")
	}
}
