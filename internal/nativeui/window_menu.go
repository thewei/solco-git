package nativeui

/**
 * [INPUT]: 依赖 window.go 的仓库/打开/设置、shortcuts.go 的加速键常量、当前仓库的 Git 动作（fetch/pull/push/stash/…）、MyGo 菜单 API
 * [OUTPUT]: 对外提供 MenuBar（macOS 菜单栏：Solco Git / File / Repository / View（Changes/Commits/Files、Back ⌘[ / Forward ⌘]、Toggle Sidebar、Refresh、Show Next/Previous Repository ⇧⌘] ⇧⌘[、Highlight Moved Lines 开关、Hide Stashes 开关）/ Edit / Window（Minimize、Zoom、Show Next/Previous Repository ⌃⇥ ⌃⇧⇥：打开最近使用的仓库浮层，松开 ⌃ 才切换）/ Help，结构与键位同设计稿；Solco Git 菜单里 About 之后是 main 经 SetUpdateItem 注入的 Check for Updates…）、refreshMenu（最近列表、是否有仓库、历史能否 Back/Forward、"隐藏 stash"变化时重装菜单）
 * [POS]: 菜单栏的单一来源：菜单项只调窗口或当前仓库已有的方法，不自带逻辑；⌘B 不在这里（窗口内快捷键，见 window_view.go shortcuts）；⌃Tab / ⌃⇧Tab 只能是可见的菜单项（AppKit 不把它们交给视图，Hidden 项的键位也不触发，见 shortcuts.go）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/thewei/solco-gitkit/gitworkbench"

	"github.com/thewei/solco-git/internal/settings"
)

// menuState is what the menu bar's items depend on; the menu is rebuilt when
// it changes.
type menuState struct {
	hasRepo        bool
	canSave        bool
	canSaveAs      bool
	canBack        bool
	canForward     bool
	hideStashes    bool
	hideMovedLines bool
	inSolco        bool   // the Terminal item's wording
	termMax        bool   // the Maximize Terminal item says Restore
	canSplit       bool   // the terminal in front is a Herdr tab that can split
	locale         string // the menu's language: a new one builds the bar again
	recent         string
	keys           string // the keys in force (Settings → Shortcuts): a change builds the bar again
}

// terminalMenuLabel is the View menu's terminal item for the chosen owner.
func terminalMenuLabel(inSolco bool) string {
	if inSolco {
		return tNow("Open Terminal in Solco")
	}
	return tNow("Toggle Terminal")
}

func (w *Window) currentMenuState() menuState {
	sh := w.activeShell()
	canSaveAs := sh != nil && sh.currentView() == viewFiles && sh.canEdit() && sh.edit.editing
	canSave := canSaveAs && sh.fileDirty()
	state := menuState{
		hasRepo: sh != nil, canSave: canSave, canSaveAs: canSaveAs,
		canBack: w.nav.canBack(), canForward: w.nav.canForward(),
		hideStashes: w.settings.Workbench.HideStashes, hideMovedLines: w.settings.Workbench.HideMovedLines,
		inSolco:  w.settings.Workbench.TerminalInSolco,
		termMax:  sh != nil && sh.term.mode == termMax,
		canSplit: sh != nil && sh.canSplit(),
		locale:   i18n.Locale(),
		keys:     shortcutSignature(),
	}
	for _, root := range w.settings.Window.Recent {
		state.recent += root + "\n"
	}
	return state
}

// refreshMenu installs the menu bar again when something it shows changed.
func (w *Window) refreshMenu() {
	if runtime.GOOS != "darwin" || w.win == nil {
		return
	}
	w.onUI(func() {
		state := w.currentMenuState()
		if w.menuInstalled && state == w.menuShown {
			return
		}
		w.menuInstalled, w.menuShown = true, state
		mygo.App.SetMenu(w.MenuBar())
	})
}

// MenuBar builds the macOS menu bar.
func (w *Window) MenuBar() *mygo.Menu {
	has := w.activeShell() != nil
	do := func(label, accelerator string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: accelerator, Click: func(*mygo.MenuItem, *mygo.Window) {
			w.onUI(func() {
				// Settings → Shortcuts is waiting for a chord: a key the menu
				// already carries reaches the menu, not the page, so this click
				// is that chord and the item's own action must not run.
				if w.captureMenuChord(accelerator) {
					return
				}
				fn()
			})
		}}
	}
	// repo is an item of the repository in front: disabled on the welcome page.
	repo := func(label, accelerator string, fn func(sh *Shell)) *mygo.MenuItem {
		item := do(label, accelerator, func() {
			if sh := w.activeShell(); sh != nil {
				fn(sh)
			}
		})
		item.Disabled = !has
		return item
	}

	appMenu := []*mygo.MenuItem{{Role: mygo.RoleAbout}}
	if w.updateItem != nil {
		appMenu = append(appMenu, w.updateItem())
	}
	appMenu = append(appMenu,
		mygo.Separator(),
		do(tNow("Settings…"), accel(actSettings), w.openSettings),
		do(tNow("Install Command Line Tool…"), "", w.installCLITool),
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleHide},
		&mygo.MenuItem{Role: mygo.RoleHideOthers},
		&mygo.MenuItem{Role: mygo.RoleUnhide},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleQuit},
	)

	recent := []*mygo.MenuItem{}
	for _, root := range w.settings.Window.Recent {
		root := root
		recent = append(recent, do(pathBase(root), "", func() { w.OpenRepository(root, "", "") }))
	}
	if len(recent) == 0 {
		recent = append(recent, &mygo.MenuItem{Label: tNow("No Recent Repositories"), Disabled: true})
	} else {
		recent = append(recent, mygo.Separator(), do(tNow("Clear Menu"), "", w.clearRecent))
	}
	sh := w.activeShell()
	canEditFile := sh != nil && sh.currentView() == viewFiles && sh.canEdit() && sh.edit.editing
	saveItem := repo(tNow("Save"), accel(actSave), func(sh *Shell) { sh.saveRequested() })
	saveItem.Disabled = !canEditFile
	saveAsItem := repo(tNow("Save As…"), accel(actSaveAs), func(sh *Shell) { sh.saveAs() })
	saveAsItem.Disabled = !canEditFile
	fileMenu := []*mygo.MenuItem{
		do(tNow("Open Repository…"), accel(actOpen), w.pickRepositoryFolder),
		{Label: tNow("Open Recent"), Submenu: recent},
		do(tNow("Quick Launch…"), accel(actQuickLaunch), w.openQuickLaunch),
		repo(tNow("Search…"), accel(actGoToFile), func(*Shell) { w.openQuickTab(quickTabAll) }),
		repo(tNow("Find in Files…"), accel(actFindInFiles), func(*Shell) { w.openQuickTab(quickTabText) }),
		mygo.Separator(),
		saveItem,
		saveAsItem,
		mygo.Separator(),
		do(tNow("Close Window"), accel(actCloseWindow), w.closeWindow),
		mygo.Separator(),
		repo(tNow("Show in Finder"), "", func(sh *Shell) { sh.openExternalPathParent(sh.dir) }),
		repo(tNow("Copy Path"), "", func(sh *Shell) { sh.copyToClipboard(sh.dir) }),
	}

	repositoryMenu := []*mygo.MenuItem{
		repo(tNow("Fetch"), "", func(sh *Shell) { sh.fetchRepo() }),
		repo(tNow("Fetch All"), "", func(sh *Shell) { sh.fetchAll(false) }),
		repo(tNow("Fetch All and Prune"), "", func(sh *Shell) { sh.fetchAll(true) }),
		repo(tNow("Fetch All Open Repositories"), "", func(*Shell) { w.fetchAllOpenRepositories() }),
		{Label: tNow("Pull"), Submenu: []*mygo.MenuItem{
			repo(tNow("Fast-Forward Only"), "", func(sh *Shell) { sh.pullRepo() }),
			repo(tNow("Merge"), "", func(sh *Shell) { sh.pullWith(gitworkbench.PullMerge, "Pull and Merge") }),
			repo(tNow("Rebase"), "", func(sh *Shell) { sh.pullWith(gitworkbench.PullRebase, "Pull and Rebase") }),
		}},
		repo(tNow("Push"), "", func(sh *Shell) { sh.pushRepo() }),
		repo(tNow("Push Multiple…"), "", func(sh *Shell) { sh.openMultiPush() }),
		mygo.Separator(),
		repo(tNow("New Branch…"), "", func(sh *Shell) { sh.openNewBranchDialog() }),
		repo(tNow("New Tag…"), "", func(sh *Shell) { sh.openTagDialog("") }),
		mygo.Separator(),
		repo(tNow("Stash…"), "", func(sh *Shell) { sh.openSaveStashDialog() }),
		repo(tNow("Apply Patch…"), "", func(sh *Shell) { sh.applyPatchFile() }),
		repo(tNow("Save Changes as Patch…"), "", func(sh *Shell) { sh.saveWorkingPatch() }),
		repo(tNow("Reflog…"), "", func(sh *Shell) { sh.openReflogSheet() }),
		repo(tNow("Recovery…"), "", func(sh *Shell) { sh.openRecoverySheet() }),
		repo(tNow("Command Log…"), "", func(sh *Shell) { sh.openCommandLog() }),
		mygo.Separator(),
		repo(tNow("Generate Commit Message with AI"), accel(actAICommit), func(sh *Shell) { sh.aiFromMenu() }),
		mygo.Separator(),
		repo(tNow("Undo Git Action…"), accel(actUndoGit), func(sh *Shell) { sh.requestReplay(false) }),
		repo(tNow("Redo Git Action…"), accel(actRedoGit), func(sh *Shell) { sh.requestReplay(true) }),
	}

	// New Terminal and Maximize Terminal are this app's own terminal's; with the
	// terminal in Solco they have nothing to act on.
	inSolco := w.settings.Workbench.TerminalInSolco
	newTerm := repo(tNow("New Terminal"), accel(actNewTerminal), func(sh *Shell) { sh.newTerminal("") })
	maxLabel := tNow("Maximize Terminal")
	if sh := w.activeShell(); sh != nil && sh.term.mode == termMax {
		maxLabel = tNow("Restore Terminal")
	}
	maxTerm := repo(maxLabel, accel(actMaxTerminal), func(sh *Shell) { sh.toggleTerminalMax() })
	newTerm.Disabled, maxTerm.Disabled = newTerm.Disabled || inSolco, maxTerm.Disabled || inSolco
	splitRight := repo(tNow("Split Terminal Right"), accel(actSplitRight), func(sh *Shell) { sh.splitTerminal("right") })
	splitDown := repo(tNow("Split Terminal Down"), accel(actSplitDown), func(sh *Shell) { sh.splitTerminal("down") })
	canSplit := w.activeShell() != nil && w.activeShell().canSplit() && !inSolco
	splitRight.Disabled, splitDown.Disabled = !canSplit, !canSplit

	back := do(tNow("Back"), accel(actBack), w.navBack)
	back.Disabled = !w.nav.canBack()
	forward := do(tNow("Forward"), accel(actForward), w.navForward)
	forward.Disabled = !w.nav.canForward()

	viewMenu := []*mygo.MenuItem{
		repo(tNow("Changes"), accel(actChanges), func(sh *Shell) {
			if !w.quickScope(1) { // an open search centre takes ⌘1–⌘4 for its groups
				sh.showView(viewChanges)
			}
		}),
		repo(tNow("Commits"), accel(actCommits), func(sh *Shell) {
			if !w.quickScope(2) { // an open search centre takes ⌘1–⌘4 for its groups
				sh.showView(viewCommits)
			}
		}),
		repo(tNow("Files"), accel(actFiles), func(sh *Shell) {
			if !w.quickScope(3) { // an open search centre takes ⌘1–⌘4 for its groups
				sh.showView(viewFiles)
			}
		}),
		mygo.Separator(),
		back,
		forward,
		mygo.Separator(),
		// No accelerator: ⌘B is the window's own shortcut, and a toggle must
		// not have two ways to fire in one keystroke.
		do(tNow("Toggle Sidebar"), "", w.toggleSidebar),
		repo(terminalMenuLabel(w.settings.Workbench.TerminalInSolco), accel(actTerminal), func(sh *Shell) { sh.openTerminal() }),
		newTerm,
		splitRight,
		splitDown,
		maxTerm,
		repo(tNow("Refresh"), accel(actRefresh), func(sh *Shell) { sh.refreshCurrent() }),
		mygo.Separator(),
		do(tNow("Show Next Repository"), accel(actNextRepository), func() { w.stepRepository(1) }),
		do(tNow("Show Previous Repository"), accel(actPrevRepository), func() { w.stepRepository(-1) }),
		mygo.Separator(),
		{Label: tNow("Highlight Moved Lines"), Type: mygo.MenuItemCheckbox, Checked: !w.settings.Workbench.HideMovedLines,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				w.onUI(func() {
					hide := !w.settings.Workbench.HideMovedLines
					w.change(func(v *settings.Settings) { v.Workbench.HideMovedLines = hide })
				})
			}},
		{Label: tNow("Hide Stashes in Commit List"), Type: mygo.MenuItemCheckbox, Checked: w.settings.Workbench.HideStashes,
			Disabled: !has, Click: func(*mygo.MenuItem, *mygo.Window) {
				w.onUI(func() {
					hide := !w.settings.Workbench.HideStashes
					w.change(func(v *settings.Settings) { v.Workbench.HideStashes = hide })
					if sh := w.activeShell(); sh != nil {
						sh.loadBranches()
					}
				})
			}},
	}

	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Solco Git", Submenu: appMenu},
		{Label: tNow("File"), Submenu: fileMenu},
		{Label: tNow("Repository"), Submenu: repositoryMenu},
		{Label: tNow("View"), Submenu: viewMenu},
		{Role: mygo.RoleEditMenu},
		// A custom Window menu: Minimize and Zoom without the stock "Close
		// Window ⌘W", which the File menu already carries.
		//
		// ⌃⇥ / ⌃⇧⇥ open the repository list here (repository_switcher.go; letting
		// go of ⌃ switches), as Finder's Window menu steps its tabs: they have to be visible menu items — AppKit never hands
		// the keys to a view (see shortcuts.go), and a hidden item's key
		// equivalent does not fire (2026-11-08 real-machine run). The View
		// menu's ⇧⌘] / ⇧⌘[ do the same.
		{Label: tNow("Window"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleZoom},
			mygo.Separator(),
			do(tNow("Show Next Repository"), accel(actNextCtrlTab), func() { w.switcherStep(1) }),
			do(tNow("Show Previous Repository"), accel(actPrevCtrlTab), func() { w.switcherStep(-1) }),
		}},
		// The role keeps AppKit's Help menu (its search field); the item
		// has no accelerator: a letter key would steal typing (keymap.go).
		{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{
			repo(tNow("Keyboard Shortcuts"), "", func(sh *Shell) { sh.openKeyHelpForView() }),
		}},
	})
}

// fetchAllOpenRepositories triggers a bounded-concurrency fetch on every open
// repository that has already been visited this session.
func (w *Window) fetchAllOpenRepositories() {
	type target struct {
		sh     *Shell
		runner *gitworkbench.Runner
		root   string
	}
	var targets []target
	for _, ws := range w.repositories {
		if ws.sh.git != nil && ws.sh.git.runner != nil && ws.sh.git.root != "" && !ws.sh.git.opBusy {
			targets = append(targets, target{sh: ws.sh, runner: ws.sh.git.runner, root: ws.sh.git.root})
		}
	}
	if len(targets) == 0 {
		w.notice(tNow("No idle repositories to fetch"))
		return
	}
	w.notice(tNowf("Fetching {0:repository|repositories}…", len(targets)))
	go func() {
		const maxConcurrentFetch = 3
		sem := make(chan struct{}, maxConcurrentFetch)
		var wg sync.WaitGroup
		var succeeded, failed, skipped atomic.Int32
		for _, t := range targets {
			wg.Add(1)
			sem <- struct{}{}
			go func(t target) {
				defer wg.Done()
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(context.Background(), gitNetworkTimeout)
				defer cancel()
				remote := t.runner.DefaultRemote(ctx, t.root)
				if remote == "" {
					skipped.Add(1)
					return
				}
				if err := t.runner.Fetch(ctx, t.root, remote); err != nil {
					failed.Add(1)
					return
				}
				succeeded.Add(1)
				t.sh.applyOnUI(func() {
					if t.sh.git != nil && t.sh.git.root == t.root {
						t.sh.git.cache.Invalidate(t.root)
						t.sh.checkFetchedAt(true)
						t.sh.ensureGitSnapshot(true)
						t.sh.loadBranches()
					}
				})
			}(t)
		}
		wg.Wait()
		okN, failN := int(succeeded.Load()), int(failed.Load())
		w.onUI(func() {
			switch {
			case failN > 0 && okN > 0:
				w.notice(tNowf("Fetched {0:repository|repositories}, {1} failed", okN, itoa(failN)))
			case failN > 0:
				w.notice(tNowf("Fetch failed for {0:repository|repositories}", failN))
			case okN > 0:
				w.notice(tNowf("Fetched {0:repository|repositories}", okN))
			default:
				w.notice(tNow("No remotes configured to fetch"))
			}
		})
	}()
}

// clearRecent empties the recent list.
func (w *Window) clearRecent() {
	w.change(func(v *settings.Settings) { v.Window.Recent = nil })
}

// closeWindow is ⌘W: the window hides (its repositories stay), like the close
// button.
func (w *Window) closeWindow() {
	if w.win != nil {
		w.win.Close()
	}
}
