package nativeui

/**
 * [INPUT]: 依赖 Window（标签条宿主：窗口句柄、偏好存储、主题）、gitkit 的 gitworkbench/filesview（Git 与 Files 的唯一数据层）、MyGo ui/Window
 * [OUTPUT]: 对外提供 Shell（一个仓库标签的完整工作台：Git 状态机 gitService、Diff/Commit 表面、Files 缓存与预览、各列表/对话框的呈现状态）、NewShell、窗口车道（onUI/applyOnWindow/callOnWindow）与偏好写入（applySettings）
 * [POS]: 从 Solco 的 Shell 里只带走 Git + Files 用到的那部分成员（2026-11-07 决定「Solco Git」第 1/4 条）；没有 Workspace/Pane/终端/Herdr；一个标签 = 一个 Shell，Window 负责把它们排成标签条
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"log/slog"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"

	"github.com/thewei/solco-git/internal/preview"
	"github.com/thewei/solco-git/internal/settings"
)

// Shell is one repository's whole workbench (one entry of
// the window's list): the Git orchestration, the Diff / Commit surfaces, the
// Files explorer and every list and dialog's own presentation state. State
// that belongs to the window (the repository list, the preferences store, the
// theme) lives on Window and is reached through w.
type Shell struct {
	// w is the window that hosts this repository; nil in headless tests.
	w *Window
	// iconDone is the icon action just pressed, drawn as a check for a second (icon_action.go).
	iconDone iconDoneState
	// openIn is the Open in… menu's cached probe of this machine and folder (open_in.go).
	openIn openInProbe
	// find is the ⌘F flow: which field glows and which list is to take the keyboard (find_flow.go).
	find findFlow
	// commitCache remembers the commits read for review and reads their neighbours ahead (commit_review_cache.go).
	commitCache commitReadCache
	// win is the window handle every UI-lane hop goes through; nil without a
	// window (headless tests), which then run inline.
	win *mygo.Window
	// dir is the directory the repository was opened on. The repository root is
	// resolved from it (gitService.root); a directory that is not inside a
	// repository stays an honest empty state.
	dir string
	// filesView is the sidebar's Files choice; off, the repository shows Changes or
	// Commits (commitsMode picks which).
	filesView bool

	// status is the one line the shell toasts (flushed in View); errText is
	// the last operation error a surface shows itself.
	status  string
	errText string

	// filesGit is Solco Git's layer over the Files view (files_git.go);
	// commitTree the Tree mode of the commit review (commit_tree.go).
	filesGit     filesGitState
	commitTree   commitTreeState
	imageCompare imageCompareState

	// statusShown is the status line already toasted, so a line that stays
	// set is shown once.
	statusShown string

	// dialog* is the shared single-field dialog (new branch, rename, ...);
	// confirm* the shared confirmation. Both are bound to the repository they
	// were opened for (confirmRepoRoot) so a repository switch cannot apply one to
	// another repository.
	dialogOpen      bool
	dialogKind      string
	dialogTarget    string
	dialogTitle     string
	dialogLabel     string
	dialogValue     string
	dialogAction    string // the primary button's title; "Save" when empty
	confirmOpen     bool
	confirmKind     string
	confirmTarget   string
	confirmTitle    string
	confirmMessage  string
	confirmRepoRoot string              // binds any pending Git confirmation to its original repository
	wtRemove        worktreeRemoveState // the Remove Worktree dialog (git_worktree_remove.go)
	// tableLive holds the column widths of a drag in flight, by table name and
	// column id; they are written to the preferences when the drag ends.
	tableLive map[string]map[string]float32

	// Commit shares the one verified Commit state (surface.commit); the
	// dialog is presentation-only and never creates a second Git draft.
	commitDialogOpen    bool
	commitDiscardPrompt bool
	commitFilesList     ui.ListState

	mergeDialogOpen bool
	mergeTarget     string
	mergeRepoRoot   string
	mergeStrategy   int // 0: FF-only, 1: create merge commit, 2: squash

	gitMore   gitMoreState
	gitNotice gitNoticeState

	// settings is the presentation snapshot of the app's preferences,
	// refreshed whenever any repository (or the settings page) changes them.
	settings settings.Settings

	// recentFiles are the files opened in Files, newest first.
	recentFiles    []string
	filesStartInfo filesStartCache
	// rightPanel holds the Files explorer's cache and preview tiers.
	rightPanel rightPanelState
	// term is the bottom terminal drawer (terminal_drawer.go).
	term termDrawer
	// edit is the editing state of the open file (files_edit.go).
	edit fileEditState
	// lsp is the language-server side of the open file (files_lsp.go).
	lsp lspState
	// filesSearch is the Files sidebar's one search (names | content).
	filesSearch filesSearchState
	// staticPreview serves the project root to HTML previews, started by the
	// first Open Preview and closed with the root (files_static_preview.go).
	staticPreview     *preview.StaticServer
	staticPreviewRoot string

	// nav is the keyboard model of the sidebar lists and trees (list_nav.go).
	nav listNavs
	// sidebarCollapsed hides the sidebar: session-only presentation state.
	sidebarCollapsed bool
	// sidebarW is the sidebar's width: sidebarWidth until the user drags the
	// trailing edge.
	sidebarW float32

	// git owns the Git Workbench orchestration (single cache).
	git *gitService
	// surface owns the Diff / Commit state machine.
	surface repositorySurfaceState
	// changes panel state.
	changes         changesPanelState
	changesList     ui.ListState
	changesSelected int
	changesTree     *gitworkbench.TreeNode
	// The sidebar's Unstaged/Staged panes: Fork-style split lists, each with
	// its own list state over the shared tree data. The choices hold the rows
	// picked with Cmd/Shift-click for the pane's Stage or Unstage action,
	// keyed by path.
	unstagedList     ui.ListState
	unstagedSelected int
	unstagedChoice   ui.Selection[string]
	stagedList       ui.ListState
	stagedSelected   int
	stagedChoice     ui.Selection[string]
	stagedPaneHeight float32
	// marquees is each changes list's rubber band (changes_marquee.go).
	marquees map[*ui.ListState]*changesMarquee
	// stagedPaneSized is true once the user has dragged the divider: from then
	// the Staged list stands at that height, not at its rows'. stagedPaneShown
	// is the height it was laid out at last frame, the base of the next drag.
	stagedPaneSized bool
	stagedPaneShown float32
	// splitDown is each seam's held state of the last frame (pane_sizes.go).
	splitDown    map[string]bool
	unstagedOpen bool
	stagedOpen   bool

	// The Changes center is split between commits/files and the Diff viewer.
	gitUpperHeight float32
	// gitUpperSized is true once the user chose the commit list's height (a drag
	// or a stored size); until then a short history gets a short list.
	gitUpperSized     bool
	gitFilePaneWidth  float32
	gitCommitBodyOpen bool // the commit card shows the whole body
	// ai is the composer's AI draft (ai_commit.go).
	ai              aiDraftState
	gitQuickSubject string
	gitQuickBody    string
	gitQuickAmend   bool
	gitQuickSignOff bool
	// commitPillOpen names the Commits head's value pill whose field shows ("author" or "path"), commitPillText what it holds.
	commitPillOpen, commitPillText string
	// commitPillSel is the candidate the arrows are on in that field's list (-1: the typed text); commitPathCache the path candidates built from the file index.
	commitPillSel        int
	commitPathCache      commitPathCache
	gitCommitFilesFilter string
	// The file navigator closes by itself in a narrow center; the user's say
	// over it is kept per width class (see gitFilePaneOpen).
	gitFilePaneOpenNarrow bool
	gitFilePaneClosedWide bool

	// The Git reference tree is a presentation projection, scoped to the repo.
	gitTreeClosed map[string]bool
	gitRefsFilter string
	// gitRefsAll holds the ref trees (scope: local, remote, tag) the user opened
	// past gitRefRowCap with "Show N more".
	gitRefsAll      map[string]bool
	gitCommitFilter string
	// gitRefsSearchOpen shows the sidebar head's reference search field;
	// gitRefsSelected is the ref row a single click selected (kind:name),
	// which a double click or Enter then acts on; gitRefsHinted is whether the
	// "double-click to act" hint has already been shown this run.
	gitRefsSearchOpen bool
	gitRefsSelected   string
	gitRefsHinted     bool
	// gitRefsReveal is the sidebar ref row a commit chip asked to scroll to.
	gitRefsReveal string
	// The three Git lists' search buttons: Changes files, Commits, commit files.
	changesSearchOpen, gitCommitSearchOpen, gitCommitFilesSearchOpen bool
	gitConflictFilesExpanded                                         bool
	// commitsMode shows the All Commits pane instead of the split panes.
	commitsMode bool
	commitsList ui.ListState
	// commitChoice is the ⌘ / ⇧ multi-selection of commits (git_history_ui.go);
	// commitAnchor is where a ⇧ range starts.
	commitChoice map[string]bool
	commitAnchor string
	// patch is the Custom Patch choice on the commit under review (git_patch_ui.go).
	patch           patchSelection
	commitsSelected int
	// commitKbd is the Commits list's keyboard cursor (keymap_nav.go).
	commitKbd commitKeyState
	// keyBack is the list Enter took the keyboard from, for Esc to return it to;
	// diffFocusAt is when the diff was asked to take the keyboard (keymap_nav.go).
	keyBack    *ui.ListState
	keyBackNow bool
	// keyScope is the Changes list being built while its keys are bound;
	// keyFocusSubject hands the keyboard to the commit bar's subject once.
	keyScope        *changesScope
	keyFocusSubject bool
	// refRows records, as the references tree is drawn, what each row stands for.
	refRows        map[string]refTarget
	diffFocusAt    time.Time
	diffLines      diffLineCursor // the keyboard's line in the chosen hunk (keymap_diff_lines.go)
	branchMenuOpen bool
	branchFilter   string

	// pendingToast is flushed as a toast on the next frame (background lanes
	// cannot toast). Optional action + callback render a ToastAction button.
	pendingToast       string
	pendingToastAction string
	pendingToastRun    func()

	// filesWebview is the AVIF/ICO preview page's embedded WebView (2026-11-08);
	// it exists only while one of those two formats is the open file, and
	// filesWebviewBroken latches a failed creation so the center shows a
	// truthful empty state.
	filesWebview       *mygo.WebView
	filesWebviewBroken bool

	// previews are the Local Preview windows that open an HTML file's served
	// page (files_static_preview.go).
	previews *previewManager
	// viewFrame counts the repository's View passes: the list keyboard model uses it
	// to tell "the same mount" from "a new one" (list_nav.go).
	viewFrame uint64

	// uiApplyOverride lets a test observe the real apply lane of background
	// work. Production never sets it; nil keeps the drop-in-headless rule.
	uiApplyOverride func(fn func())
}

// NewShell makes the workbench of one repository opened on dir.
func NewShell(w *Window, dir string) *Shell {
	s := &Shell{
		w:        w,
		dir:      dir,
		settings: settings.Default(),

		rightPanel: defaultRightPanelState(),
	}
	if w != nil {
		s.win = w.win
		s.settings = w.settings
		s.uiApplyOverride = w.uiApply
	}
	s.git = newGitService()
	s.previews = newPreviewManager()
	s.previews.report = func(msg string) { s.applyOnUI(func() { s.pendingToast = msg }) }
	s.changesSelected = -1
	s.changesList.Selected = &s.changesSelected
	s.unstagedSelected = -1
	s.unstagedList.Selected = &s.unstagedSelected
	s.stagedSelected = -1
	s.stagedList.Selected = &s.stagedSelected
	s.stagedPaneHeight = stagedPaneDefault
	s.sidebarW = sidebarWidth
	s.gitUpperHeight = gitSplitDefaultTop
	s.gitFilePaneWidth = gitFilePaneDefaultWidth
	s.loadPaneSizes()
	s.gitTreeClosed = make(map[string]bool)
	s.unstagedOpen, s.stagedOpen = true, true
	s.git.splitLayout = s.settings.Workbench.SplitDiff
	s.surface.start(RepositoryContextKey{})
	return s
}

// selectedTabCWD is the directory the repository was opened on: the Git context and
// the Files explorer both start from it.
func (s *Shell) selectedTabCWD() string { return s.dir }

// applyOnWindow marshals a state mutation onto the window update lane, or
// runs it inline when no window exists (headless tests).
func (s *Shell) applyOnWindow(apply func()) {
	if s.win == nil {
		apply()
		return
	}
	s.win.Update(apply)
}

// callOnWindow runs fn on the window UI lane and waits for it; inline when no
// window exists (headless tests). Shell-bound methods run on their own
// goroutines, so this is the only path back to Shell state.
func (s *Shell) callOnWindow(fn func()) {
	if s.win == nil {
		fn()
		return
	}
	done := make(chan struct{})
	s.applyOnWindow(func() {
		fn()
		close(done)
	})
	<-done
}

// webTheme is the appearance the embedded WebView page follows: the
// framework call blocks on the main thread, so it only runs with a window
// attached and always on the UI lane; headless sessions report light without
// touching the framework.
func (s *Shell) webTheme() string {
	if s.win != nil && mygo.Theme.IsDark() {
		return "dark"
	}
	return "light"
}

// applySettings routes one preference mutation through the window's store and
// refreshes every repository's presentation snapshot.
func (s *Shell) applySettings(mutate func(*settings.Settings) error) {
	if s.w == nil {
		// Headless: apply on the local snapshot so tests can observe it.
		if err := mutate(&s.settings); err != nil {
			slog.Warn("apply settings update failed", "err_class", errClass(err))
		}
		return
	}
	updated, err := s.w.updateSettings(context.Background(), mutate)
	if err != nil {
		slog.Warn("apply settings update failed", "err_class", errClass(err))
		return
	}
	s.settings = updated
}

// openExternalURL hands a web URL to the system browser and reports failures.
func (s *Shell) openExternalURL(rawURL string) {
	go func() {
		if err := mygo.Shell.OpenExternal(rawURL); err != nil {
			slog.Warn("open external URL failed", "err_class", errClass(err))
			s.applyOnUI(func() { s.pendingToast = tNow("Could not open link in browser") })
		}
	}()
}
