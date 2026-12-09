package nativeui

/**
 * [INPUT]: internal/platform 的 OpenWith / OpenFolder / OpenPath / InstalledApps / XcodeProjects、git_fork_more2.go 的 commitWebRepo（远端的网页）、chrome_parts.go 的 headerActions 同款图标按钮、icons.go 的 iconShare
 * [OUTPUT]: 对外提供标题带上终端按钮右边的"Open in…"按钮（Shell.openInButton）与它的菜单（Shell.openInItems）：Open in Terminal / 已装的 iTerm、Ghostty、Warp，Open in Finder；分隔；仓库根上的 .xcworkspace / .xcodeproj（至多两个）与已装的编辑器（Zed、VS Code、Cursor、Windsurf、Sublime Text、Xcode）；分隔；View <仓库> on GitHub（远端不是网页托管则没有这一项）
 * [POS]: 仓库交给本机别的应用的唯一入口；探测（应用在不在、根上有没有 Xcode 工程）菜单打开时每帧都会重建，所以按时间缓存，不在 UI 线程上反复读磁盘；只用 argv 调 open，不拼 shell 串；菜单只列本机真有的
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/platform"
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
		openInApps.terminals = platform.InstalledApps(openInTerminals)
		openInApps.editors = platform.InstalledApps(openInEditors)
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
		p.projects = platform.XcodeProjects(s.dir, 2)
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

// openInItems is the menu of the button.
func (s *Shell) openInItems(m *ui.Menu) {
	p := s.openInSnapshot()
	if m.Item(tNow("Open in Terminal")).Icon(menuIconOf(iconTerminal)).Chosen() {
		s.openInApp("Terminal", s.dir)
	}
	for _, app := range p.terminals {
		if m.Item(tNowf("Open in {0}", app)).Icon(menuIconOf(iconTerminal)).Chosen() {
			s.openInApp(app, s.dir)
		}
	}
	if m.Item(tNow("Open in Finder")).Icon(menuIconOf(iconFolderOpen)).Chosen() {
		s.openInDone(openInFolder(s.dir))
	}
	if len(p.projects) > 0 || len(p.editors) > 0 {
		m.Separator()
	}
	for _, name := range p.projects {
		if m.Item(tNowf("Open {0}", name)).Icon(menuIconOf(iconFile)).Chosen() {
			s.openInDone(openInPath(filepath.Join(s.dir, name)))
		}
	}
	for _, app := range p.editors {
		if m.Item(tNowf("Open in {0}", app)).Icon(menuIconOf(iconFileText)).Chosen() {
			s.openInApp(app, s.dir)
		}
	}
	if s.git == nil {
		return
	}
	web, ok := s.commitWebRepo()
	if !ok || !safeExternalURL(web.Base) {
		return
	}
	m.Separator()
	name := filepath.Base(s.git.root)
	if name == "." || name == "" {
		name = filepath.Base(s.dir)
	}
	if m.Item(tNowf("View {0} on {1}", name, web.Name())).Icon(menuIconOf(iconGlobe)).Chosen() {
		s.openExternalURL(web.Base)
	}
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
