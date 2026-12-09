package nativeui

/**
 * [INPUT]: open_in.go、frame.go 的标题带、headless 窗口与真实临时仓库
 * [OUTPUT]: "Open in…" 按钮的合同：在终端按钮右边；菜单有 Terminal 与 Finder，根上的 Xcode 工程各一行，远端是网页托管时多一行 View … on GitHub（没有远端就没有）；选 Terminal / 工程把仓库根 / 工程路径交给 open（argv），失败说一句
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
