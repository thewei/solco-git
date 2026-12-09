package nativeui

/**
 * [INPUT]: internal/platform 的 OpenWith / OpenFolder / OpenPath / InstalledApps / XcodeProjects、git_fork_more2.go 的 commitWebRepo（远端的网页）、chrome_parts.go 的 headerActions 同款图标按钮、icons.go 的 iconShare
 * [OUTPUT]: 对外提供标题带上终端按钮右边的"Open in…"按钮（Shell.openInButton）与它的菜单（Shell.openInItems）：一个终端（设置里选的，否则系统 Terminal）、Open in Finder；分隔；仓库根上的一个 .xcworkspace / .xcodeproj 与一个编辑器（设置里选的，否则第一个已装的）；分隔；View <分支> on GitHub（当前分支在远端上就是分支页，否则 View <仓库> 是仓库页；远端不是网页托管则没有这一项；webBranchURL 按站点写 /tree/、/-/tree/、/src/）。菜单只放一个终端、一个编辑器以保持整洁，其余的在设置里换；`openFileInEditor`（文件头、右键菜单、E 键的“Open in Editor”）也用同一个编辑器（`openInEditorChoices(...)[0]`），没装任何编辑器才退回系统文本编辑器
 * [POS]: 仓库交给本机别的应用的唯一入口；探测（应用在不在、根上有没有 Xcode 工程）菜单打开时每帧都会重建，所以按时间缓存，不在 UI 线程上反复读磁盘；只用 argv 调 open，不拼 shell 串；菜单只列本机真有的
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"log/slog"
	neturl "net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/platform"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// Candidates, in menu order. Terminal and Finder are always offered; the rest
// only when the app is installed.
var (
	openInTerminals = []string{"iTerm", "Ghostty", "Warp"}
	openInEditors   = []string{"Zed", "Visual Studio Code", "Cursor", "Windsurf", "Sublime Text", "Xcode"}
)

// openInTTL is how long a probe of the disk is trusted.
const openInTTL = 5 * time.Second

// Seams for tests: the real calls start processes.
var (
	openInWith   = platform.OpenWith
	openInFolder = platform.OpenFolder
	openInPath   = platform.OpenPath
	// openInInstalled says which of the named apps are on this Mac.
	openInInstalled = platform.InstalledApps
)

// openInProbe is what the menu knows of this machine and repository.
type openInProbe struct {
	at        time.Time
	dir       string
	terminals []string
	editors   []string
	projects  []string
}

var (
	openInMu   sync.Mutex
	openInApps struct {
		at                 time.Time
		terminals, editors []string
	}
)

// installedOpenInApps probes the application folders at most every openInTTL
// for the whole process (the menu rebuilds every frame it is open).
func installedOpenInApps() (terminals, editors []string) {
	openInMu.Lock()
	defer openInMu.Unlock()
	if openInApps.at.IsZero() || timeNow().Sub(openInApps.at) > openInTTL {
		openInApps.terminals = openInInstalled(openInTerminals)
		openInApps.editors = openInInstalled(openInEditors)
		openInApps.at = timeNow()
	}
	return openInApps.terminals, openInApps.editors
}

// openInSnapshot is the probe for this repository's folder, refreshed by age.
func (s *Shell) openInSnapshot() openInProbe {
	p := &s.openIn
	if p.dir != s.dir || p.at.IsZero() || timeNow().Sub(p.at) > openInTTL {
		p.dir, p.at = s.dir, timeNow()
		p.terminals, p.editors = installedOpenInApps()
		p.projects = platform.XcodeProjects(s.dir, 1)
	}
	return *p
}

// openInButton is the title band's "Open in…" button, right of the terminal's.
func (s *Shell) openInButton(c *ui.Context) {
	k := gorexColorsOf(c.Theme().Dark)
	var trigger ui.Element
	ui.Box(c).Children(func() {
		trigger = gorexIconButton(c, k, iconShare, T(c, "Open in…"), T(c, "Open in…"), false, gorexIconBtn, gorexIconGlyph)
	})
	trigger.Menu(s.openInItems)
}

// openInSystemTerminal is the terminal macOS always has; it is offered even
// though it is not in the probe.
const openInSystemTerminal = "Terminal"

// openInOrder puts the default app first and keeps the others in their order.
func openInOrder(apps []string, def string) []string {
	out := make([]string, 0, len(apps))
	out = append(out, def)
	for _, a := range apps {
		if a != def {
			out = append(out, a)
		}
	}
	return out
}

// openInTerminalChoices is the terminal apps the menu offers, the chosen default
// first (Terminal unless Settings picked an installed one).
func (s *Shell) openInTerminalChoices(installed []string) []string {
	all := append([]string{openInSystemTerminal}, installed...)
	def := openInSystemTerminal
	if want := s.settings.Workbench.OpenInTerminal; want != "" && slices.Contains(all, want) {
		def = want
	}
	return openInOrder(all, def)
}

// openInEditorChoices is the editors the menu offers, the chosen default first
// (the first installed one unless Settings picked an installed one).
func (s *Shell) openInEditorChoices(installed []string) []string {
	if len(installed) == 0 {
		return nil
	}
	def := installed[0]
	if want := s.settings.Workbench.OpenInEditor; want != "" && slices.Contains(installed, want) {
		def = want
	}
	return openInOrder(installed, def)
}

// openInItems is the menu of the button.
func (s *Shell) openInItems(m *ui.Menu) {
	p := s.openInSnapshot()
	terminals, editors := s.openInTerminalChoices(p.terminals), s.openInEditorChoices(p.editors)
	// One terminal and one editor — the ones chosen in Settings, else the
	// system Terminal and the first editor found — keep the menu short.
	appItem := func(app string, glyph *ui.SVG) {
		if m.Item(tNowf("Open in {0}", app)).Icon(menuIconOf(glyph)).Chosen() {
			s.openInApp(app, s.dir)
		}
	}
	appItem(terminals[0], iconTerminal)
	if m.Item(tNow("Open in Finder")).Icon(menuIconOf(iconFolderOpen)).Chosen() {
		s.openInDone(openInFolder(s.dir))
	}
	if len(p.projects) > 0 || len(editors) > 0 {
		m.Separator()
	}
	for _, name := range p.projects {
		if m.Item(tNowf("Open {0}", name)).Icon(menuIconOf(iconFile)).Chosen() {
			s.openInDone(openInPath(filepath.Join(s.dir, name)))
		}
	}
	if len(editors) > 0 {
		appItem(editors[0], iconFileText)
	}
	if s.git == nil {
		return
	}
	web, ok := s.commitWebRepo()
	if !ok || !safeExternalURL(web.Base) {
		return
	}
	m.Separator()
	// The branch page when the current branch is on the remote, else the
	// repository's.
	target, link := filepath.Base(s.git.root), web.Base
	if target == "." || target == "" {
		target = filepath.Base(s.dir)
	}
	if branch, url, ok := s.webBranchPage(web); ok {
		target, link = branch, url
	}
	if m.Item(tNowf("View {0} on {1}", target, web.Name())).Icon(menuIconOf(iconGlobe)).Chosen() {
		s.openExternalURL(link)
	}
}

// webBranchPage is the hosting site's page of the current branch, when the
// branch exists on the remote: the branch it tracks, else the remote branch of
// the same name. A detached HEAD or an unpushed branch has none (the caller
// falls back to the repository's page).
func (s *Shell) webBranchPage(web gitworkbench.WebRepo) (branch, url string, ok bool) {
	name := s.currentBranchName()
	if s.git == nil || name == "" || name == "HEAD" || strings.HasPrefix(name, "(") {
		return "", "", false
	}
	remote := s.tagRemote()
	onRemote := ""
	if up := s.git.upstream; up.OK && up.Branch != "" {
		onRemote = up.Branch
	} else {
		for _, b := range s.git.remoteBranches {
			if b.Remote == remote && b.Name == name {
				onRemote = name
				break
			}
		}
	}
	if onRemote == "" {
		return "", "", false
	}
	return onRemote, webBranchURL(web, onRemote), true
}

// webBranchURL is the branch's page on a hosting site: /tree/ on GitHub and
// alike, /-/tree/ on GitLab, /src/ on Bitbucket. Each path segment is escaped.
func webBranchURL(web gitworkbench.WebRepo, branch string) string {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = neturl.PathEscape(p)
	}
	escaped := strings.Join(parts, "/")
	switch {
	case strings.Contains(web.Host, "gitlab"):
		return web.Base + "/-/tree/" + escaped
	case web.Host == "bitbucket.org":
		return web.Base + "/src/" + escaped
	}
	return web.Base + "/tree/" + escaped
}

// openInApp hands the repository folder to an application and says so when
// that fails.
func (s *Shell) openInApp(app, path string) { s.openInDone(openInWith(app, path)) }

func (s *Shell) openInDone(err error) {
	if err == nil {
		return
	}
	slog.Warn("open in failed", "err_class", errClass(err))
	s.pendingToast = tNow("Could not open the repository there")
}
