package nativeui

/**
 * [INPUT]: 依赖 settings.Store（偏好与窗口可恢复状态）、gitworkbench.Runner（只用来把目录解析成仓库根）、MyGo 窗口句柄、shell.go 的 Shell（一个仓库仓库的工作台）
 * [OUTPUT]: 对外提供 Window（一个窗口 = 一份仓库清单 + 当前仓库：打开/去重/切换并刷新/排序/移除确认/恢复）、NewWindow、AttachWindow、OpenRepository/OpenURL（外部入口：打开即加入清单）、addRepositoryPath（设置里「添加仓库」：只加入，不抢走当前）、偏好写入 updateSettings、themeSourceFor / syncThemeSource（Theme 偏好 → 框架的 theme source：窗口侧栏材质、菜单与 WebView 页跟着变，而不只是每帧挑的颜色）、Close
 * [POS]: Solco Git 的最外层状态机：清单条目 = 用户留在标题带下拉里的一个仓库（Solco Git 自己的清单，与 Herdr 的 workspace 无关）；同一个仓库根只有一个仓库（再打开就切过去）；移除有草稿或正在跑操作的仓库先确认；清单、当前仓库与每个仓库的视图写进偏好，重开时恢复（不恢复提交信息草稿）；没有 Pane/终端/Herdr
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/thewei/solco-gitkit/gitworkbench"

	"github.com/thewei/solco-git/internal/platform"
	"github.com/thewei/solco-git/internal/settings"
)

const (
	// maxRepositories bounds the list: a repository is a watcher-less, timer-light
	// Shell, and only the ones that were shown hold a Git snapshot and a Files
	// cache.
	maxRepositories = 100
	// pollEvery is how often the front repository asks its snapshot cache whether a
	// background refresh is due (the cache itself decides: 30 s). Unfocused visible
	// windows throttle polling to pollUnfocusedTicks× to save idle wakeups.
	pollEvery          = 4 * time.Second
	pollUnfocusedTicks = 5
)

// repository is one entry of the title band's pull-down: a repository's whole
// workbench under an id that is never reused, so a click, a key or a pending
// confirm can name it safely. The list is Solco Git's own — nothing to do with
// Herdr's workspaces, which this app has none of.
type repository struct {
	id int
	sh *Shell
	// visited is when it last left the front (zero while it has not this run):
	// the order ⌃⇥ walks and the age its row shows.
	visited time.Time
}

// Window is the one Solco Git window: the repository in front over the shared
// chrome (sidebar frame, title band with its repository pull-down, settings,
// Quick Launch).
type Window struct {
	win    *mygo.Window
	store  settings.Store
	runner *gitworkbench.Runner
	solco  *platform.SolcoLink // the one-way link to Solco (terminal owner: In Solco)
	// servers lists the installed language servers for Settings; swapped in tests.
	servers languageServers
	// ai is the Keychain key cache and Test connection of AI Commit (ai_service.go).
	ai *aiService
	// herdr is what this window knows of the user's Herdr (terminal engine).
	herdr *herdrService
	// shellErr is why the shell typed in Settings → Terminal was not kept.
	shellErr string

	setMu    sync.Mutex // serializes read-modify-write of the preferences
	settings settings.Settings

	repositories []*repository
	active       int // index into repositories; -1 on the welcome page
	nextID       int

	// The sidebar is window chrome: its width and fold are shared by every
	// repository (each Shell is handed them at the start of its frame and hands
	// them back at the end).
	sidebarW         float32
	sidebarCollapsed bool
	sidebarFold      autoFold
	sidebarSlideW    float32
	sidebarWDragging bool

	picker repositoryPicker

	// nav is the Back / Forward stack: (repository, view) places, this run only.
	nav navHistory

	settingsOpen bool
	// settingsPage is the page of the Settings sheet the left navigation shows;
	// it is kept for the session, not saved.
	settingsPage settingsPage
	// keyRec is Settings → Shortcuts' recording state (settings_shortcuts.go).
	keyRec shortcutRecorder
	// hints is the hold-⌘ key hint layer (hint_overlay.go).
	hints hintState
	// switcher is the ⌃⇥ session (repository_switcher.go).
	switcher repositorySwitcher
	// removeAsk is the id of the repository whose removal awaits confirmation.
	removeAsk int
	quick     quickLaunch
	// quitAsk is set while a quit waits on unsaved edits (files_edit.go); the
	// quit it holds is run when the user chooses to quit anyway.
	quitAsk func()
	// quitProcs/quitGitBusy/quitDrafts cache what QuitNeedsAsk found so AskQuit
	// does not run pgrep a second time.
	quitProcs        int
	quitGitBusy      int
	quitDrafts       int
	quitProcsChecked bool

	// recentBranch is each recent repository's current branch, read once in
	// the background for the welcome page and Quick Launch; recentAsked marks
	// the roots already being read.
	recentBranch map[string]string
	recentAsked  map[string]bool

	// uiApply is a test seam: when set, every repository's background results are
	// handed to it instead of the window's update lane (see Shell.uiApplyOverride).
	uiApply func(fn func())

	// pending holds the solcogit:// links that arrived before the window was
	// attached; attached flips once the last session is restored.
	pendingMu sync.Mutex
	pending   []openRequest
	attached  bool

	// menuInstalled/menuShown remember the state the installed menu bar was
	// built from, so it is rebuilt only when it would differ.
	menuInstalled bool
	menuShown     menuState

	// toast is flushed on the next frame (background lanes cannot toast).
	toast string
	// raise brings the window to the front (set by main once it exists).
	raise func()
	// updateItem makes the app menu's Check for Updates… item; main sets it
	// when the updater plugin is in use, so headless windows have none.
	updateItem func() *mygo.MenuItem

	pollStop chan struct{}
}

// NewWindow reads the preferences and makes an empty window; AttachWindow
// restores its repositories once the native window exists.
func NewWindow(store settings.Store) *Window {
	w := &Window{
		store:    store,
		runner:   &gitworkbench.Runner{},
		solco:    platform.NewSolcoLink(),
		ai:       newAIService(),
		herdr:    &herdrService{},
		active:   -1,
		nextID:   1,
		sidebarW: sidebarWidth,
	}
	cfg, err := store.Load(context.Background())
	if err != nil {
		slog.Warn("load settings failed; starting from defaults", "err_class", errClass(err))
		cfg = settings.Default()
		w.toast = tNow("Settings could not be loaded — using defaults (a backup was saved).")
	}
	w.settings = normalizeSettings(cfg)
	highContrast.Store(w.settings.General.HighContrast)
	applyShortcuts(w.settings.General.Shortcuts)
	if width := float32(w.settings.Window.SidebarWidth); width > 0 {
		w.sidebarW = clampF(width, sidebarMinWidth, sidebarMaxWidth)
	}
	return w
}

// normalizeSettings clamps a loaded or edited document to what the UI offers.
func normalizeSettings(cfg settings.Settings) settings.Settings {
	cfg.Window.Migrate()
	if len(cfg.Window.Repositories) > maxRepositories {
		cfg.Window.Repositories = cfg.Window.Repositories[:maxRepositories]
	}
	p := &cfg.Window.Panes
	for _, v := range []*int{&p.StagedHeight, &p.HistoryHeight, &p.FileNavWidth, &p.TerminalHeight} {
		*v = max(0, min(*v, paneSizeMax))
	}
	switch cfg.General.Appearance {
	case "system", "light", "dark":
	default:
		cfg.General.Appearance = "system"
	}
	cfg.General.Language = normalizeLanguage(cfg.General.Language)
	switch cfg.General.Density {
	case "", "compact", "default", "comfortable":
	default:
		cfg.General.Density = ""
	}
	known := false
	for _, choice := range autoFetchChoices {
		known = known || choice.minutes == cfg.Workbench.AutoFetchMinutes
	}
	if !known {
		cfg.Workbench.AutoFetchMinutes = 0
	}
	if len(cfg.Window.Recent) > settings.RecentMax {
		cfg.Window.Recent = cfg.Window.Recent[:settings.RecentMax]
	}
	return cfg
}

// WindowStateKey is the MyGo window-state key: empty turns restoration off.
func (w *Window) WindowStateKey() string {
	if !w.settings.General.RestoreWindow {
		return ""
	}
	return "main"
}

// EffectiveOpacity returns the window's effective opacity in [0.50, 1.00].
func (w *Window) EffectiveOpacity() float64 {
	return w.settings.General.EffectiveOpacity()
}

// syncWindowOpacity applies Settings -> Appearance -> Window opacity to the attached window.
func (w *Window) syncWindowOpacity() {
	if w.win != nil {
		w.win.SetOpacity(w.settings.General.EffectiveOpacity())
	}
}

// AttachWindow binds the native window, restores the repositories of the last
// run and starts the front repository's refresh poll.
func (w *Window) AttachWindow(win *mygo.Window) {
	w.win = win
	w.syncThemeSource()
	w.syncWindowOpacity()
	w.syncLanguage()
	mygo.Theme.OnUpdated(func() {
		w.onUI(func() {
			w.syncTerminalsTheme()
			if w.win != nil {
				w.win.Invalidate()
			}
		})
	})
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		paths := e.Paths
		w.onUI(func() { w.dropFolders(paths) })
	})
	win.OnFocus(w.onWindowFocus)
	w.restoreRepositories()
	w.finishAttach()
	w.startPoll()
	w.refreshMenu()
}

// SaveState writes the repository list (and window preferences) now; the close
// button calls it, since closing only hides the window.
func (w *Window) SaveState() { w.saveState() }

// SetRaise installs the callback that brings the window to the front.
func (w *Window) SetRaise(raise func()) { w.raise = raise }

// SetUpdateItem installs the maker of the app menu's Check for Updates… item
// (the updater plugin's, which main owns). The menu is rebuilt when its state
// changes, so it asks for a fresh item each time.
func (w *Window) SetUpdateItem(newItem func() *mygo.MenuItem) { w.updateItem = newItem }

// Close stops the poll and every repository; call once at quit.
func (w *Window) Close() {
	if w.pollStop != nil {
		close(w.pollStop)
		w.pollStop = nil
	}
	for _, ws := range w.repositories {
		ws.sh.Close()
	}
}

// onUI runs fn on the window's update lane, inline without a window.
func (w *Window) onUI(fn func()) {
	if w.win == nil {
		fn()
		return
	}
	w.win.Update(fn)
}

// notice shows one toast on the next frame.
func (w *Window) notice(text string) {
	w.toast = text
	if w.win != nil {
		w.win.Invalidate()
	}
}

// activeShell is the front repository's workbench; nil on the welcome page.
func (w *Window) activeShell() *Shell {
	if w.active < 0 || w.active >= len(w.repositories) {
		return nil
	}
	return w.repositories[w.active].sh
}

// onWindowFocus runs when the window gains focus (a click, ⌘-Tab, the Dock):
// the front repository reads again, so what was done in a terminal meanwhile
// shows without ⌘R. It may arrive on a native thread: the work goes through
// the window's update lane.
func (w *Window) onWindowFocus() {
	w.onUI(func() {
		if sh := w.activeShell(); sh != nil {
			sh.refreshGitOnActivation()
		}
	})
}

// startPoll asks the front repository, every few seconds, whether its Git snapshot
// is due for a background refresh. The cache decides (30 s); an idle window
// costs one cheap check.
func (w *Window) startPoll() {
	if w.win == nil || w.pollStop != nil {
		return
	}
	stop := make(chan struct{})
	w.pollStop = stop
	go func() {
		tick := time.NewTicker(pollEvery)
		defer tick.Stop()
		unfocused := 0
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if !w.win.IsVisible() || w.win.IsMinimized() {
					unfocused = 0
					continue
				}
				if !w.win.IsFocused() {
					unfocused++
					if unfocused < pollUnfocusedTicks {
						continue
					}
				}
				unfocused = 0
				w.win.Update(func() {
					if sh := w.activeShell(); sh != nil {
						sh.pollGit()
					}
				})
			}
		}
	}()
}

// ---- repositories ------------------------------------------------------------

// indexOfRoot finds the entry that already shows a repository root.
func (w *Window) indexOfRoot(root string) int {
	for i, ws := range w.repositories {
		if ws.sh.dir == root {
			return i
		}
	}
	return -1
}

// indexOfID finds a repository by its id; -1 when it is gone.
func (w *Window) indexOfID(id int) int {
	for i, ws := range w.repositories {
		if ws.id == id {
			return i
		}
	}
	return -1
}

// addRepository adds a repository on an already resolved root. show brings it to
// the front; without it the front stays where it is (unless nothing was in
// front, which is the welcome page).
func (w *Window) addRepository(root string, view viewKind, show bool) *repository {
	if view == "" {
		view = viewChanges
	}
	sh := NewShell(w, root)
	// The root is known (it was just resolved), so the first frame goes
	// straight to reading it.
	sh.git.rootOf[root] = root
	ws := &repository{id: w.nextID, sh: sh}
	w.nextID++
	if show {
		w.markFrontLeft()
	}
	w.repositories = append(w.repositories, ws)
	if show || w.active < 0 {
		w.active = len(w.repositories) - 1
	}
	sh.setView(view)
	return ws
}

// markFrontLeft stamps the repository in front as left now: ⌃⇥ orders by it.
func (w *Window) markFrontLeft() {
	if w.active >= 0 && w.active < len(w.repositories) {
		w.repositories[w.active].visited = timeNow()
	}
}

// selectRepository brings repository i to the front. One that was shown before
// is read again on the way in — choosing it from the pull-down is the refresh
// the title band promises; a first visit reads it anyway.
func (w *Window) selectRepository(i int) {
	if i < 0 || i >= len(w.repositories) || i == w.active {
		return
	}
	if from := w.activeShell(); from != nil && from.holdCommitNavigation() {
		return
	}
	if w.hasProtectedModal() {
		return
	}
	w.markFrontLeft()
	w.active = i
	sh := w.repositories[i].sh
	seen := sh.git != nil && sh.git.root != ""
	sh.arrive()
	if seen {
		sh.refreshCurrent()
	}
	w.syncTitle()
	w.saveState()
}

// chooseRepository is a pick in the pull-down: another repository comes to the
// front, and the one already in front is simply read again.
func (w *Window) chooseRepository(id int) {
	i := w.indexOfID(id)
	switch {
	case i < 0:
	case i == w.active:
		w.repositories[i].sh.refreshCurrent()
	default:
		w.selectRepository(i)
	}
}

// stepRepository moves the front repository by delta, wrapping.
func (w *Window) stepRepository(delta int) {
	if len(w.repositories) < 2 {
		return
	}
	w.selectRepository((w.active + delta + len(w.repositories)) % len(w.repositories))
}

// moveRepository shifts repository id up (-1) or down (+1) the list: the order
// the pull-down shows. The front repository stays in front.
func (w *Window) moveRepository(id, delta int) {
	w.dropRepository(id, w.indexOfID(id)+delta)
}

// dropRepository takes repository id out of its place and puts it at index to
// (the slot the row it was dropped on had), the others closing up around it.
// The front repository stays in front.
func (w *Window) dropRepository(id, to int) {
	from := w.indexOfID(id)
	if from < 0 || to < 0 || to >= len(w.repositories) || from == to {
		return
	}
	var frontID int
	if w.active >= 0 && w.active < len(w.repositories) {
		frontID = w.repositories[w.active].id
	}
	ws := w.repositories[from]
	// A new slice, not an edit in place: a view that is still ranging over the
	// old list this frame must not see a repository twice.
	order := slices.Delete(slices.Clone(w.repositories), from, from+1)
	w.repositories = slices.Insert(order, to, ws)
	if frontID != 0 {
		w.active = w.indexOfID(frontID)
	}
	w.saveState()
}

// repositoryNeedsConfirm reports a repository whose removal would lose
// something: a commit message being written, or a Git operation still running.
func (w *Window) repositoryNeedsConfirm(ws *repository) bool {
	sh := ws.sh
	return sh.commitDraftPresent() || sh.gitBusy() || sh.fileDirty()
}

// requestRemoveRepository removes repository i, asking first when it holds a
// draft or a running operation.
func (w *Window) requestRemoveRepository(i int) {
	if i < 0 || i >= len(w.repositories) {
		return
	}
	sh := w.repositories[i].sh
	sh.term.askBusy = sh.termBusy() // asked once, here, not per frame
	if w.repositoryNeedsConfirm(w.repositories[i]) || sh.term.askBusy {
		w.removeAsk = w.repositories[i].id
		return
	}
	w.removeRepository(i)
}

// removeRepository takes repository i out of the list — only the list: the
// repository on disk is untouched, and it stays in Recent. The last one
// leaves the welcome page, not a closed window.
func (w *Window) removeRepository(i int) {
	if i < 0 || i >= len(w.repositories) {
		return
	}
	gone := w.repositories[i]
	w.repositories = append(w.repositories[:i], w.repositories[i+1:]...)
	w.nav.forget(gone.id) // Back and Forward never lead to a repository that left
	switch {
	case len(w.repositories) == 0:
		w.active = -1
	case i < w.active:
		w.active--
	case i == w.active:
		w.active = min(i, len(w.repositories)-1)
		w.repositories[w.active].sh.arrive()
	}
	gone.sh.Close()
	w.syncTitle()
	w.saveState()
}

// syncTitle names the native window after the front repository.
func (w *Window) syncTitle() {
	if w.win == nil {
		return
	}
	title := "Solco Git"
	if sh := w.activeShell(); sh != nil && sh.dir != "" {
		title = filepath.Base(sh.dir) + " — Solco Git"
	}
	w.win.SetTitle(title)
	w.refreshMenu()
}

// ---- opening ---------------------------------------------------------------

// OpenRepository opens a directory — the repository root or anything inside
// it — as a repository: one not in the list yet is added to it, and
// either way it comes to the front. view and file are optional
// (Changes/Commits/Files; a path inside the repository). Every way in — ⌘O,
// Quick Launch, a drop, a solcogit:// link — comes through here.
func (w *Window) OpenRepository(path string, view viewKind, file string) {
	w.openPath(path, view, file, true)
}

// addRepositoryPath is Settings → Repositories → Add Repository…: the repository
// joins the list without taking the front, unless there is none yet.
func (w *Window) addRepositoryPath(path string) { w.openPath(path, "", "", false) }

func (w *Window) openPath(path string, view viewKind, file string, show bool) {
	path = expandHome(path)
	if path == "" || !filepath.IsAbs(path) {
		w.notice(tNow("Choose a folder to open"))
		return
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		switch {
		case errors.Is(statErr, os.ErrNotExist):
			w.notice(tNowf("“{0}” no longer exists on disk", filepath.Base(path)))
		case errors.Is(statErr, os.ErrPermission):
			w.notice(tNowf("Permission denied opening “{0}”", filepath.Base(path)))
		default:
			w.notice(tNowf("Could not open “{0}”", filepath.Base(path)))
		}
		return
	}
	if !info.IsDir() {
		path = filepath.Dir(path) // a file stands for the folder it is in
	}
	resolve := func() {
		ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
		defer cancel()
		root, err := w.runner.ResolveRoot(ctx, path)
		w.onUI(func() {
			if err != nil || root == "" {
				if errors.Is(err, context.DeadlineExceeded) {
					w.notice(tNowf("Timed out reading “{0}”", filepath.Base(path)))
				} else {
					w.notice(tNowf("“{0}” is not a Git repository", filepath.Base(path)))
				}
				return
			}
			if show {
				w.openResolved(root, view, file)
			} else {
				w.addResolved(root)
			}
		})
	}
	if w.win == nil {
		resolve() // headless: inline
		return
	}
	go resolve()
}

// openRepository is the in-package spelling shells use.
func (w *Window) openRepository(path string, view viewKind, file string) {
	w.OpenRepository(path, view, file)
}

// addResolved is addRepositoryPath's UI-lane half: a new repository is
// appended and remembered; one already listed says so rather than doing
// nothing.
func (w *Window) addResolved(root string) {
	if i := w.indexOfRoot(root); i >= 0 {
		w.notice(tNowf("“{0}” is already open", filepath.Base(root)))
		return
	}
	if len(w.repositories) >= maxRepositories {
		w.notice(tNow("Remove a repository before adding another"))
		return
	}
	ws := w.addRepository(root, "", false)
	if w.activeShell() == ws.sh {
		ws.sh.arrive() // the list was empty: the new one is in front
		w.syncTitle()
	}
	w.noteRecent(root)
	w.saveState()
	w.refreshMenu()
	slog.Info("repository added", "repositories", len(w.repositories))
}

// openResolved is OpenRepository's UI-lane half.
func (w *Window) openResolved(root string, view viewKind, file string) {
	reused := false
	if i := w.indexOfRoot(root); i >= 0 {
		reused = true
		w.selectRepository(i)
	} else {
		if len(w.repositories) >= maxRepositories {
			w.notice(tNow("Remove a repository before opening another repository"))
			return
		}
		if w.hasProtectedModal() {
			w.addRepository(root, view, false)
			w.noteRecent(root)
			w.saveState()
			w.refreshMenu()
			w.notice(tNowf("Added “{0}” — finish or cancel the open dialog to switch", filepath.Base(root)))
			return
		}
		w.addRepository(root, view, true)
	}
	sh := w.activeShell()
	if sh == nil || sh.dir != root {
		return
	}
	if view != "" {
		sh.setView(view)
	}
	if file != "" {
		if view == viewChanges {
			sh.selectChangedFile(file) // Changes names a changed file in its own list
		} else {
			sh.revealFile(file)
		}
	}
	sh.arrive()
	w.noteRecent(root)
	w.syncTitle()
	w.saveState()
	slog.Info("repository shown", "repositories", len(w.repositories), "reused", reused, "view", string(view))
	if w.raise != nil {
		w.raise()
	}
}

// pickRepositoryFolder is ⌘O: the system folder picker, then OpenRepository.
func (w *Window) pickRepositoryFolder() {
	w.pickFolders("Open Repository", "Choose a Git repository, or any folder inside one.", false, func(path string) {
		w.OpenRepository(path, "", "")
	})
}

// chooseRepositoriesToAdd is Settings → Repositories → Add Repository…: the same
// picker, several folders at once, each joining the list without taking the
// front.
func (w *Window) chooseRepositoriesToAdd() {
	w.pickFolders("Add Repository", "Choose Git repositories, or folders inside them.", true, w.addRepositoryPath)
}

func (w *Window) pickFolders(title, message string, multiple bool, each func(path string)) {
	if w.win == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    w.win,
			Title:     title,
			Message:   message,
			Directory: true,
			Multiple:  multiple,
		})
		if err != nil {
			return
		}
		for _, path := range paths {
			if path != "" {
				each(path)
			}
		}
	}()
}

// expandHome expands a leading ~ so a typed or restored path is absolute.
func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}

// noteRecent moves a root to the front of the recent list.
func (w *Window) noteRecent(root string) {
	_, _ = w.mutateSettings(func(cfg *settings.Settings) error {
		recent := []string{root}
		for _, r := range cfg.Window.Recent {
			if r != root && len(recent) < settings.RecentMax {
				recent = append(recent, r)
			}
		}
		cfg.Window.Recent = recent
		return nil
	})
}

// ---- persistence -----------------------------------------------------------

// restoreRepositories reopens the repositories of the last run (repositories that
// are still directories), with each one's view and the front repository. A
// commit message draft is deliberately not restored.
func (w *Window) restoreRepositories() {
	cfg := w.settings.Window
	skipped := 0
	for _, saved := range cfg.Repositories {
		if len(w.repositories) >= maxRepositories {
			break
		}
		root := expandHome(saved.Root)
		if w.indexOfRoot(root) >= 0 {
			continue
		}
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			skipped++
			continue
		}
		w.addRepository(root, parseView(saved.View), false)
	}
	if skipped > 0 && w.toast == "" {
		w.toast = tNowf("Skipped {0:unavailable repository|unavailable repositories}.", skipped)
	}
	if len(w.repositories) > 0 {
		w.active = clamp(cfg.Active, 0, len(w.repositories)-1)
		w.repositories[w.active].sh.arrive()
		w.syncTitle()
	}
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

// saveState writes the repositories, the front one and the sidebar width.
func (w *Window) saveState() {
	saved := make([]settings.RepositorySettings, 0, len(w.repositories))
	for _, ws := range w.repositories {
		saved = append(saved, settings.RepositorySettings{Root: ws.sh.dir, View: string(ws.sh.currentView())})
	}
	active, width := max(w.active, 0), int(w.sidebarW)
	_, _ = w.mutateSettings(func(cfg *settings.Settings) error {
		cfg.Window.Repositories, cfg.Window.Active, cfg.Window.SidebarWidth = saved, active, width
		return nil
	})
}

// updateSettings is the shells' way to change preferences: it returns the
// stored document and refreshes every repository's snapshot of it.
func (w *Window) updateSettings(ctx context.Context, mutate func(*settings.Settings) error) (settings.Settings, error) {
	return w.mutateSettingsCtx(ctx, mutate)
}

func (w *Window) mutateSettings(mutate func(*settings.Settings) error) (settings.Settings, error) {
	return w.mutateSettingsCtx(context.Background(), mutate)
}

func (w *Window) mutateSettingsCtx(ctx context.Context, mutate func(*settings.Settings) error) (settings.Settings, error) {
	w.setMu.Lock()
	defer w.setMu.Unlock()
	next := w.settings
	if err := mutate(&next); err != nil {
		return w.settings, err
	}
	next = normalizeSettings(next)
	if err := w.store.Save(ctx, next); err != nil {
		slog.Warn("save settings failed", "err_class", errClass(err))
		return w.settings, err
	}
	w.settings = next
	highContrast.Store(next.General.HighContrast)
	applyShortcuts(next.General.Shortcuts)
	for _, ws := range w.repositories {
		ws.sh.settings = next
	}
	w.refreshMenu()
	return next, nil
}

// hasProtectedModal reports whether a confirmation or unsaved-work modal is open.
func (s *Shell) hasProtectedModal() bool {
	return s.commitDialogOpen || s.dialogOpen || s.mergeDialogOpen ||
		s.gitMore.conflict.open || s.confirmOpen || s.gitNotice.open || s.term.ask != "" ||
		s.edit.askOpen || (s.lsp.rename != nil && s.lsp.rename.open) ||
		s.gitMore.remote.open || s.gitMore.rebase.open || s.gitMore.tag.open ||
		s.gitMore.history.open || s.gitMore.patchDest.open || s.gitMore.courier.open ||
		s.gitMore.submodule.open || s.gitMore.stash.open || s.gitMore.push.open
}

// closeTransientModals closes non-destructive tool overlays on this shell.
func (s *Shell) closeTransientModals() {
	s.gitMore.keys.open = false
	s.gitMore.commands.open = false
	s.gitMore.recovery.open = false
	s.gitMore.reflog.open = false
	s.gitMore.cfilter.open = false
	s.gitMore.file.open = false
	s.branchMenuOpen = false
}

// hasProtectedModal reports whether a window- or shell-level protected modal is open.
func (w *Window) hasProtectedModal() bool {
	if w.removeAsk != 0 || w.quitAsk != nil {
		return true
	}
	if sh := w.activeShell(); sh != nil && sh.hasProtectedModal() {
		return true
	}
	return false
}

// dismissTransientModals closes lightweight overlays so a new modal never stacks over one.
func (w *Window) dismissTransientModals() {
	w.settingsOpen = false
	w.quick.open = false
	w.picker.open = false
	if sh := w.activeShell(); sh != nil {
		sh.closeTransientModals()
	}
}

// openSettings opens the preferences sheet (⌘,).
func (w *Window) openSettings() {
	if w.hasProtectedModal() {
		return
	}
	w.dismissTransientModals()
	w.settingsOpen = true
}

// openSettingsAt opens Settings on one page (the composer's "Set up AI Commit").
func (w *Window) openSettingsAt(page settingsPage) {
	w.openSettings()
	if w.settingsOpen {
		w.settingsPage = page
	}
}

// ---- the front repository's per-frame sync ----------------------------------

// handOver gives the front repository the window's sidebar state before its frame.
func (w *Window) handOver(sh *Shell) {
	sh.sidebarW = w.sidebarW
	sh.sidebarCollapsed = w.sidebarCollapsed
	sh.settings = w.settings
}

// themeSourceFor is the framework's theme source a Theme preference stands
// for: only an explicit Light or Dark overrides the system.
func themeSourceFor(appearance string) mygo.ThemeSource {
	switch appearance {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	}
	return mygo.ThemeSystem
}

// syncThemeSource applies Settings → Theme to the framework's theme. The
// colours this package picks per frame are not enough: the window's sidebar
// material, the in-window menus and the Files preview's web page follow the
// framework's source, so a Light choice on a dark Mac drew light text over a
// dark sidebar (seen in a real window). Headless windows leave the framework
// alone.
func (w *Window) syncThemeSource() {
	if w.win == nil {
		return
	}
	mygo.Theme.SetSource(themeSourceFor(w.settings.General.Appearance))
	w.syncTerminalsTheme()
}

// syncTerminalsOptions refreshes all open terminal drawers (theme, font,
// contrast, copy-on-select) without restarting shells.
func (w *Window) syncTerminalsOptions() {
	for _, ws := range w.repositories {
		ws.sh.syncTerminalOptions()
	}
}

// syncTerminalsTheme refreshes any open terminal drawers and AVIF/ICO WebViews when appearance changes.
func (w *Window) syncTerminalsTheme() {
	dark := w.resolvedDark(mygo.Theme.IsDark())
	for _, ws := range w.repositories {
		ws.sh.syncTerminalTheme(dark)
		if ws.sh.rightPanel.webImage && ws.sh.filesWebview != nil && ws.sh.rightPanel.selectedFilePath != "" {
			path := ws.sh.rightPanel.selectedFilePath
			ws.sh.dropFilesWebview()
			ws.sh.beginWebImage(path)
		}
	}
}

// resolvedDark maps the appearance preference onto the system's scheme.
func (w *Window) resolvedDark(systemDark bool) bool {
	switch w.settings.General.Appearance {
	case "light":
		return false
	case "dark":
		return true
	}
	return systemDark
}
