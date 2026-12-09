package nativeui

/**
 * [INPUT]: open_in.go、frame.go 的标题带、headless 窗口与真实临时仓库
 * [OUTPUT]: 设置里选的终端 / 编辑器排第一并被点到时拿到仓库根（选的 App 没装就退回默认）；View … on GitHub 是分支页（跟踪的分支优先，其次同名远程分支；没推过就是仓库页）且 URL 按站点写；"Open in…" 按钮的合同：在终端按钮右边；菜单有 Terminal 与 Finder，根上的 Xcode 工程各一行，远端是网页托管时多一行 View … on GitHub（没有远端就没有）；选 Terminal / 工程把仓库根 / 工程路径交给 open（argv），失败说一句
 * [POS]: 仓库交给别的应用这条路的防线；不真的起进程（seam 换掉）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/settings"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

func watchOpenIn(t *testing.T) (apps, paths *[]string) {
	t.Helper()
	var withApp, opened []string
	oldWith, oldFolder, oldPath := openInWith, openInFolder, openInPath
	openInWith = func(app, path string) error { withApp = append(withApp, app+"|"+path); return nil }
	openInFolder = func(dir string) error { opened = append(opened, "folder|"+dir); return nil }
	openInPath = func(path string) error { opened = append(opened, "path|"+path); return nil }
	t.Cleanup(func() { openInWith, openInFolder, openInPath = oldWith, oldFolder, oldPath })
	return &withApp, &opened
}

func TestOpenInMenuHandsTheRepositoryToTerminalFinderAndXcode(t *testing.T) {
	apps, paths := watchOpenIn(t)
	_, pump, sh, tt, root := previewShell(t, nil)
	if err := os.MkdirAll(filepath.Join(root, "Demo.xcodeproj"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh.openIn = openInProbe{} // the probe is by age: ask again
	settle(tt, pump, 2)

	if err := tt.Click("Open in…"); err != nil {
		t.Fatalf("no Open in… button next to the terminal's: %v", err)
	}
	menu := tt.Menu()
	for _, want := range []string{"Open in Terminal", "Open in Finder", "Open Demo.xcodeproj"} {
		if !slices.Contains(menu, want) {
			t.Fatalf("menu %q lost %q", menu, want)
		}
	}
	if slices.ContainsFunc(menu, func(s string) bool { return strings.HasPrefix(s, "View ") }) {
		t.Errorf("a repository with no web remote has no View item: %q", menu)
	}
	if err := tt.ChooseMenuItem("Open in Terminal"); err != nil {
		t.Fatal(err)
	}
	if len(*apps) != 1 || (*apps)[0] != "Terminal|"+sh.dir {
		t.Errorf("Terminal was asked for %q, want the repository folder %q", *apps, sh.dir)
	}
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Open Demo.xcodeproj"); err != nil {
		t.Fatal(err)
	}
	if want := "path|" + filepath.Join(sh.dir, "Demo.xcodeproj"); len(*paths) != 1 || (*paths)[0] != want {
		t.Errorf("the project was opened as %q, want %q", *paths, want)
	}
}

func TestOpenInMenuOffersTheWebPageOfAHostedRemote(t *testing.T) {
	watchOpenIn(t)
	_, pump, sh, tt, _ := previewShell(t, nil)
	sh.git.remotes = []gitworkbench.Remote{{Name: "origin", FetchURL: "git@github.com:acme/widget.git"}}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.ContainsFunc(menu, func(s string) bool { return strings.HasPrefix(s, "View ") && strings.HasSuffix(s, " on GitHub") }) {
		t.Errorf("a GitHub remote gets a View … on GitHub item: %q", menu)
	}
}

func TestOpenInFailureIsSaidOnce(t *testing.T) {
	watchOpenIn(t)
	openInWith = func(string, string) error { return errors.New("boom") }
	_, _, sh, _, _ := previewShell(t, nil)
	sh.openInApp("Zed", sh.dir)
	if !strings.Contains(sh.pendingToast, "Could not open") {
		t.Errorf("toast %q", sh.pendingToast)
	}
}

// installedApps swaps what the probe finds on "this Mac" and forgets the
// cached answer.
func installedApps(t *testing.T, apps ...string) {
	t.Helper()
	old := openInInstalled
	openInInstalled = func(candidates []string) []string {
		var out []string
		for _, c := range candidates {
			if slices.Contains(apps, c) {
				out = append(out, c)
			}
		}
		return out
	}
	openInMu.Lock()
	openInApps.at = time.Time{}
	openInMu.Unlock()
	t.Cleanup(func() {
		openInInstalled = old
		openInMu.Lock()
		openInApps.at = time.Time{}
		openInMu.Unlock()
	})
}

func TestWebBranchURLFollowsTheSite(t *testing.T) {
	for _, c := range []struct{ remote, branch, want string }{
		{"git@github.com:acme/app.git", "main", "https://github.com/acme/app/tree/main"},
		{"git@github.com:acme/app.git", "feat/new thing#1", "https://github.com/acme/app/tree/feat/new%20thing%231"},
		{"ssh://git@gitlab.example.com/grp/app.git", "dev", "https://gitlab.example.com/grp/app/-/tree/dev"},
		{"git@bitbucket.org:t/r.git", "dev", "https://bitbucket.org/t/r/src/dev"},
	} {
		web, ok := gitworkbench.ParseWebRepo(c.remote)
		if !ok {
			t.Fatalf("%q is not a web remote", c.remote)
		}
		if got := webBranchURL(web, c.branch); got != c.want {
			t.Errorf("%s %s → %q, want %q", c.remote, c.branch, got, c.want)
		}
	}
}

func TestViewOnGitHubIsTheBranchPageWhenTheBranchIsOnTheRemote(t *testing.T) {
	watchOpenIn(t)
	_, pump, sh, tt, _ := previewShell(t, nil)
	branch := sh.currentBranchName()
	sh.git.remotes = []gitworkbench.Remote{{Name: "origin", FetchURL: "git@github.com:acme/widget.git"}}
	web, _ := sh.commitWebRepo()

	// not pushed: the repository's page
	sh.git.remoteBranches, sh.git.upstream = nil, gitworkbench.UpstreamStatus{}
	if b, u, ok := sh.webBranchPage(web); ok {
		t.Errorf("a branch the remote lacks has no page: %q %q", b, u)
	}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "View preview on GitHub") {
		t.Errorf("unpushed → the repository page: %q", menu)
	}
	tt.Key(0, ui.KeyEscape)

	// on the remote under the same name
	sh.git.remoteBranches = []gitworkbench.RemoteBranch{{Remote: "origin", Name: branch}}
	if b, u, ok := sh.webBranchPage(web); !ok || b != branch || u != "https://github.com/acme/widget/tree/"+branch {
		t.Errorf("same-named remote branch: %q %q %v", b, u, ok)
	}
	// tracking one with another name wins
	sh.git.upstream = gitworkbench.UpstreamStatus{OK: true, Remote: "origin", Branch: "release/1"}
	if b, u, ok := sh.webBranchPage(web); !ok || b != "release/1" || u != "https://github.com/acme/widget/tree/release/1" {
		t.Errorf("tracked branch: %q %q %v", b, u, ok)
	}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "View release/1 on GitHub") {
		t.Errorf("the branch page item names the branch: %q", menu)
	}
}

func TestOpenInPutsTheChosenTerminalAndEditorFirst(t *testing.T) {
	watchOpenIn(t)
	installedApps(t, "iTerm", "Ghostty", "Zed", "Cursor")
	_, _, sh, _, _ := previewShell(t, nil)

	if got := sh.openInTerminalChoices([]string{"iTerm", "Ghostty"}); !slices.Equal(got, []string{"Terminal", "iTerm", "Ghostty"}) {
		t.Errorf("default terminal is the system's: %q", got)
	}
	if got := sh.openInEditorChoices([]string{"Zed", "Cursor"}); !slices.Equal(got, []string{"Zed", "Cursor"}) {
		t.Errorf("default editor is the first installed: %q", got)
	}
	sh.settings.Workbench.OpenInTerminal, sh.settings.Workbench.OpenInEditor = "Ghostty", "Cursor"
	if got := sh.openInTerminalChoices([]string{"iTerm", "Ghostty"}); !slices.Equal(got, []string{"Ghostty", "Terminal", "iTerm"}) {
		t.Errorf("chosen terminal first: %q", got)
	}
	if got := sh.openInEditorChoices([]string{"Zed", "Cursor"}); !slices.Equal(got, []string{"Cursor", "Zed"}) {
		t.Errorf("chosen editor first: %q", got)
	}
	// an app that is gone is ignored
	sh.settings.Workbench.OpenInTerminal, sh.settings.Workbench.OpenInEditor = "Warp", "Sublime Text"
	if got := sh.openInTerminalChoices([]string{"iTerm"}); got[0] != "Terminal" {
		t.Errorf("a missing terminal falls back: %q", got)
	}
	if got := sh.openInEditorChoices([]string{"Zed"}); got[0] != "Zed" {
		t.Errorf("a missing editor falls back: %q", got)
	}
	if got := sh.openInEditorChoices(nil); got != nil {
		t.Errorf("no editor installed, none offered: %q", got)
	}
}

func TestOpenInMenuListsOnlyTheChosenEditorAndHandsItTheFolder(t *testing.T) {
	apps, _ := watchOpenIn(t)
	installedApps(t, "Zed", "Cursor")
	w, pump, sh, tt, _ := previewShell(t, nil)
	w.settings.Workbench.OpenInEditor = "Cursor" // the shell takes its settings from the window each frame
	sh.openIn = openInProbe{}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, "Open in Cursor") || slices.Contains(menu, "Open in Zed") {
		t.Fatalf("only the chosen editor is listed: %q", menu)
	}
	if err := tt.ChooseMenuItem("Open in Cursor"); err != nil {
		t.Fatal(err)
	}
	if len(*apps) != 1 || (*apps)[0] != "Cursor|"+sh.dir {
		t.Errorf("Cursor got %q, want the folder %q", *apps, sh.dir)
	}
}

func TestSettingsOffersTheOpenInTerminalAndEditorChoices(t *testing.T) {
	installedApps(t, "iTerm", "Zed")
	w, pump, _, tt, _ := previewShell(t, nil)
	w.openSettingsAt(settingsPageTerminal)
	settle(tt, pump, 3)
	for _, want := range []string{"Open in…", "Terminal app", "System default"} {
		if !tt.HasText(want) {
			t.Errorf("Settings → Terminal lacks %q: %q", want, tt.Texts())
		}
	}
	w.openSettingsAt(settingsPageEditor)
	settle(tt, pump, 3)
	for _, want := range []string{"Open in… editor", "Automatic"} {
		if !tt.HasText(want) {
			t.Errorf("Settings → Editor lacks %q: %q", want, tt.Texts())
		}
	}
	// the choice is kept in the settings file's shape
	w.change(func(v *settings.Settings) { v.Workbench.OpenInTerminal, v.Workbench.OpenInEditor = "iTerm", "Zed" })
	if w.settings.Workbench.OpenInTerminal != "iTerm" || w.settings.Workbench.OpenInEditor != "Zed" {
		t.Errorf("the choice is stored: %+v", w.settings.Workbench)
	}
}

func TestOpenInMenuListsOneTerminalAndOneEditor(t *testing.T) {
	apps, _ := watchOpenIn(t)
	installedApps(t, "iTerm", "Ghostty", "Warp", "Zed", "Cursor", "Xcode")
	w, pump, sh, tt, _ := previewShell(t, nil)
	sh.openIn = openInProbe{}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	var opens []string
	for _, item := range menu {
		if strings.HasPrefix(item, "Open in ") && item != "Open in Finder" {
			opens = append(opens, item)
		}
	}
	if !slices.Equal(opens, []string{"Open in Terminal", "Open in Zed"}) {
		t.Fatalf("one terminal (the system's) and one editor (the first found), no more: %q", menu)
	}
	tt.Key(0, ui.KeyEscape)

	// Settings pick which
	w.settings.Workbench.OpenInTerminal, w.settings.Workbench.OpenInEditor = "Ghostty", "Cursor"
	sh.openIn = openInProbe{}
	settle(tt, pump, 2)
	if err := tt.Click("Open in…"); err != nil {
		t.Fatal(err)
	}
	opens = nil
	for _, item := range tt.Menu() {
		if strings.HasPrefix(item, "Open in ") && item != "Open in Finder" {
			opens = append(opens, item)
		}
	}
	if !slices.Equal(opens, []string{"Open in Ghostty", "Open in Cursor"}) {
		t.Fatalf("the chosen ones: %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Open in Ghostty"); err != nil {
		t.Fatal(err)
	}
	if len(*apps) != 1 || (*apps)[0] != "Ghostty|"+sh.dir {
		t.Errorf("Ghostty got %q", *apps)
	}
}
