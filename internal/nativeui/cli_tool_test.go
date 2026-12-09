package nativeui

/**
 * [INPUT]: cli_tool.go、window_menu.go、platform.SolcoGitOpenURL、headless 窗口
 * [OUTPUT]: 命令行入口的合同：应用菜单里有 Install Command Line Tool… 且在 Settings… 之后；非打包运行只说一句、什么也不装；装成功说出目录并区分在 / 不在 PATH 上；装失败说原因；命令行造出的链接（含空格、中文、点开头的文件名）原样被 parseOpenURL 读回
 * [POS]: cmd/solco-git → solcogit:// → Window.OpenURL 这条路的接缝防线（链接形状的字面量在 platform 与 TestOpenURLParsing 各钉一次）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"errors"
	"strings"
	"testing"

	"github.com/thewei/solco-git/internal/platform"
)

func stubCLISeams(t *testing.T, find func() (string, error), link func(string) (platform.CLIStatus, error)) {
	t.Helper()
	oldFind, oldLink := bundledCLI, linkCLI
	bundledCLI, linkCLI = find, link
	t.Cleanup(func() { bundledCLI, linkCLI = oldFind, oldLink })
}

func TestAppMenuOffersTheCommandLineToolAfterSettings(t *testing.T) {
	w, _ := newTestWindow(t)
	labels := appMenuLabels(w)
	i, s := indexOf(labels, "Install Command Line Tool…"), indexOf(labels, "Settings…")
	if i < 0 || s < 0 || i != s+1 {
		t.Errorf("app menu %q: want Install Command Line Tool… right after Settings…", labels)
	}
}

func TestInstallCLIToolOutsideThePackagedAppInstallsNothing(t *testing.T) {
	w, _ := newTestWindow(t)
	linked := false
	stubCLISeams(t,
		func() (string, error) { return "", errors.New("not packaged") },
		func(string) (platform.CLIStatus, error) { linked = true; return platform.CLIStatus{}, nil })
	w.installCLITool()
	if linked || !strings.Contains(w.toast, "packaged") {
		t.Errorf("linked=%v toast=%q; want nothing linked and the packaged-app message", linked, w.toast)
	}
}

func TestInstallCLIToolSaysWhereAndWhetherItIsOnPATH(t *testing.T) {
	w, _ := newTestWindow(t)
	var got string
	stubCLISeams(t,
		func() (string, error) { return "/App/Contents/Resources/solco-git", nil },
		func(src string) (platform.CLIStatus, error) {
			got = src
			return platform.CLIStatus{InstallPath: "/usr/local/bin/solco-git", TargetPath: src, InPath: true}, nil
		})
	w.installCLITool()
	if got != "/App/Contents/Resources/solco-git" || !strings.Contains(w.toast, "/usr/local/bin") || strings.Contains(w.toast, "not on your PATH") {
		t.Errorf("source %q, toast %q", got, w.toast)
	}

	linkOffPath := func(string) (platform.CLIStatus, error) {
		return platform.CLIStatus{InstallPath: "/Users/me/.local/bin/solco-git", InPath: false}, nil
	}
	stubCLISeams(t, func() (string, error) { return "/x", nil }, linkOffPath)
	stubTerminalPath(t, false, true)
	w.installCLITool()
	if !strings.Contains(w.toast, "/Users/me/.local/bin") || !strings.Contains(w.toast, "not on your PATH") {
		t.Errorf("off-PATH toast %q", w.toast)
	}
}

func stubTerminalPath(t *testing.T, has, known bool) {
	t.Helper()
	old := terminalHas
	terminalHas = func(string) (bool, bool) { return has, known }
	t.Cleanup(func() { terminalHas = old })
}

// The app's own PATH is launchd's: a folder missing from it is judged by the
// PATH a terminal starts with (2026-12-09: ~/.local/bin was "not on your
// PATH" for people whose terminal had it).
func TestInstallCLIToolJudgesThePATHByTheTerminalsNotTheApps(t *testing.T) {
	link := func(string) (platform.CLIStatus, error) {
		return platform.CLIStatus{InstallPath: "/Users/me/.local/bin/solco-git", InPath: false}, nil
	}
	cases := []struct {
		name       string
		has, known bool
		want, not  string
	}{
		{"terminal has it", true, true, "Try: solco-git", "not on your PATH"},
		{"terminal does not", false, true, "not on your PATH yet", "Try:"},
		{"could not ask", false, false, "does not find it", "not on your PATH"},
	}
	for _, c := range cases {
		w, _ := newTestWindow(t)
		stubCLISeams(t, func() (string, error) { return "/x", nil }, link)
		stubTerminalPath(t, c.has, c.known)
		w.installCLITool()
		if !strings.Contains(w.toast, c.want) || strings.Contains(w.toast, c.not) {
			t.Errorf("%s: toast %q, want %q and not %q", c.name, w.toast, c.want, c.not)
		}
	}
}

func TestInstallCLIToolFromADiskImageSaysToMoveTheApp(t *testing.T) {
	w, _ := newTestWindow(t)
	stubCLISeams(t,
		func() (string, error) { return "/Volumes/Solco Git/Solco Git.app/Contents/Resources/solco-git", nil },
		func(string) (platform.CLIStatus, error) { return platform.CLIStatus{}, platform.ErrUnstableLocation })
	w.installCLITool()
	if !strings.Contains(w.toast, "Applications folder") || strings.Contains(w.toast, "Could not install") {
		t.Errorf("toast %q", w.toast)
	}
}

func TestInstallCLIToolReportsAFailure(t *testing.T) {
	w, _ := newTestWindow(t)
	stubCLISeams(t,
		func() (string, error) { return "/x", nil },
		func(string) (platform.CLIStatus, error) {
			return platform.CLIStatus{}, errors.New("/usr/local/bin/solco-git exists and is not a link")
		})
	w.installCLITool()
	if !strings.Contains(w.toast, "Could not install") || !strings.Contains(w.toast, "not a link") {
		t.Errorf("toast %q", w.toast)
	}
}

func TestCLILinksParseBack(t *testing.T) {
	cases := []struct {
		repo, view, file string
		want             openRequest
	}{
		{"/Users/me/src/app", "files", "src/main.go", openRequest{Repo: "/Users/me/src/app", File: "src/main.go", View: viewFiles}},
		{"/Users/me/src/app", "changes", "", openRequest{Repo: "/Users/me/src/app", View: viewChanges}},
		{"/Users/me/my app", "", "", openRequest{Repo: "/Users/me/my app"}},
		{"/Users/me/项目", "commits", "", openRequest{Repo: "/Users/me/项目", View: viewCommits}},
		{"/Users/me/app", "files", ".github/ci yml.txt", openRequest{Repo: "/Users/me/app", File: ".github/ci yml.txt", View: viewFiles}},
	}
	for _, c := range cases {
		link, ok := platform.SolcoGitOpenURL(c.repo, c.view, c.file)
		if !ok {
			t.Fatalf("no link for %+v", c)
		}
		got, ok := parseOpenURL(link)
		if !ok || got != c.want {
			t.Errorf("%s parsed as %+v, %v; want %+v", link, got, ok, c.want)
		}
	}
}
