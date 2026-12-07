package nativeui

/**
 * [INPUT]: herdr 包（客户端）、herdr_service.go 的窗口侧、terminal_drawer.go 的会话与形态、plugins/terminal 的 pty 视图
 * [OUTPUT]: Terminal 的 Herdr 引擎（2026-12-07 spike 后的决定）：设置里选了 Herdr 时，标签 = Herdr 的一个 tab，标签里跑 `herdr terminal attach --takeover <terminal_id>`（只是一个客户端，结束它只是分离）；打开终端时按文件夹找已有工作区并接管它的全部 tab，没有就按设置创建或先问；＋ 在该工作区开 tab；关标签 = 关 Herdr 的 tab（有前台进程先问），× 隐藏 / 退出 App = 分离、会话继续；每 2 秒一次 process-info 给运行点、tab 列表对账（Herdr 里开关的 tab 这边跟着变）；找不到 / 版本不支持 / server 起不来时落回本地 shell 并在状态行说明；也含统一的后台轮询 pollTermBusy
 * [POS]: 只翻译 Herdr 的事实到终端标签，不画界面（terminal_dock.go 画）、不装 / 不升级 Herdr、不碰用户默认会话以外的东西；server 只在用户选了 Herdr 并打开终端时才由我们 setsid 起。拆分（pane split）还没有：一个 tab 有多个 pane 时只显示聚焦的那个并说明
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/thewei/solco-git/internal/herdr"
)

// herdrTab is the Herdr side of a tab: the Herdr tab and the one pane shown.
type herdrTab struct {
	cwd        string // where Herdr last saw the pane's foreground process
	tabID      string
	paneID     string
	terminalID string
	panes      int // how many panes the Herdr tab has; only paneID is shown
}

// herdrWorkspace is the Herdr workspace a repository's tabs live in.
type herdrWorkspace struct {
	id      string
	label   string
	created bool // we made it (the status line says "opened by Solco")
	tabs    int
	panes   int
}

// herdrWanted is whether this window's new tabs go to Herdr: the default,
// unless the user chose Local shell, and only once a probe has found a Herdr
// this build drives (a Mac without one just gets local shells, with no lookup in
// the way of the first tab).
func (s *Shell) herdrWanted() bool {
	return s.w != nil && !s.settings.Workbench.TerminalLocal && s.w.herdrUsable()
}

// herdrAsync runs work off the UI lane (it may start a server) and apply back
// on it; with no native window both run inline, in order.
func (s *Shell) herdrAsync(work func(ctx context.Context), apply func()) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		work(ctx)
	}
	if s.win == nil && s.uiApplyOverride == nil {
		run()
		apply()
		return
	}
	go func() {
		run()
		s.applyOnUI(apply)
	}()
}

// herdrOpened is what looking for this folder's workspace found.
type herdrOpened struct {
	err     error
	ask     bool // none yet and the user said to ask first
	ws      herdr.Workspace
	created bool
	tabs    []herdr.Tab
	panes   []herdr.Pane
}

// herdrLookup connects (starting the server), then finds the workspace opened in
// root, or makes one named after the folder. create says "make it without
// asking" (the user already said yes).
func (s *Shell) herdrLookup(ctx context.Context, root string, create bool) herdrOpened {
	cfg := s.settings.Workbench
	env := s.herdrEnv()
	var out herdrOpened
	c, err := s.w.herdrClient(ctx)
	if err == nil {
		err = c.EnsureServer(ctx)
	}
	if err != nil {
		out.err = err
		return out
	}
	if !cfg.HerdrNoReuse {
		ws, ok, ferr := c.FindWorkspace(ctx, root)
		if ferr != nil {
			out.err = ferr
			return out
		}
		if ok {
			out.ws = ws
			if out.tabs, out.err = c.Tabs(ctx, ws.ID); out.err == nil {
				out.panes, out.err = c.Panes(ctx, ws.ID)
			}
			return out
		}
	}
	if cfg.HerdrAskFirst && !create {
		out.ask = true
		out.ws = herdr.Workspace{Label: filepath.Base(root)}
		return out
	}
	ws, tab, pane, cerr := c.CreateWorkspace(ctx, root, filepath.Base(root), env...)
	out.ws, out.created, out.err = ws, true, cerr
	if cerr == nil {
		if name := s.shellBase(); c.RenameTab(ctx, tab.ID, name) == nil { // "1" says nothing
			tab.Label = name
		}
	}
	out.tabs, out.panes = []herdr.Tab{tab}, []herdr.Pane{pane}
	return out
}

// newHerdrTerminal is ＋ with Herdr chosen: another tab in the workspace, or —
// when there is no workspace yet in hand — the lookup that opens (and adopts)
// it.
func (s *Shell) newHerdrTerminal(dir string) {
	d := &s.term
	if d.hws == nil || len(d.sessions) == 0 {
		s.openHerdrTerminal(false)
		return
	}
	x := &termSession{id: d.nextID + 1, dir: dir, connecting: true}
	d.nextID = x.id
	x.base = d.freshBase(s.shellBase())
	d.sessions = append(d.sessions, x)
	d.active = len(d.sessions) - 1
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	x.focus = true
	ws, base, env := d.hws.id, x.base, s.herdrEnv()
	var (
		tab  herdr.Tab
		pane herdr.Pane
		err  error
	)
	s.herdrAsync(func(ctx context.Context) {
		var c *herdr.Client
		if c, err = s.w.herdrClient(ctx); err == nil {
			tab, pane, err = c.CreateTab(ctx, ws, dir, base, env...)
		}
	}, func() {
		if x.closed || !s.hasSession(x) {
			return
		}
		x.connecting = false
		if err != nil {
			slog.Warn("herdr tab failed", "err_class", errClass(err))
			d.note = tNow("Herdr isn't available — using the local shell.")
			s.startSession(x) // the tab stays, on a shell of our own
			return
		}
		if _, dup := s.byTab(tab.ID); dup != nil { // the next poll already adopted it
			s.removeSession(x.id)
			return
		}
		x.hx = &herdrTab{tabID: tab.ID, paneID: pane.ID, terminalID: pane.TerminalID, panes: 1}
		x.base = tab.Label
		s.attachHerdr(x)
	})
}

// openHerdrTerminal finds this repository's workspace and shows its tabs; with
// none, creates it, asks first, or — when Herdr cannot be used — falls back.
func (s *Shell) openHerdrTerminal(create bool) {
	d := &s.term
	if d.opening {
		return
	}
	d.opening, d.note = true, ""
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	root := s.dir
	var res herdrOpened
	s.herdrAsync(func(ctx context.Context) { res = s.herdrLookup(ctx, root, create) }, func() {
		d.opening = false
		s.herdrOpenedApply(root, res)
	})
}

func (s *Shell) herdrOpenedApply(root string, res herdrOpened) {
	d := &s.term
	switch {
	case res.err != nil:
		// No herdr on this Mac is the ordinary case and says nothing; anything
		// else (a version not checked, a server that would not start) does.
		if !errors.Is(res.err, herdr.ErrNotFound) {
			slog.Warn("herdr unavailable", "err_class", errClass(res.err))
			d.note = tNow("Herdr isn't available — using the local shell.")
		}
		s.newLocalTerminal(root)
	case res.ask:
		d.ask, d.askID = "herdr-ws", 0
		d.hws = &herdrWorkspace{label: res.ws.Label}
	default:
		d.hws = &herdrWorkspace{id: res.ws.ID, label: res.ws.Label, created: res.created}
		for _, t := range res.tabs {
			if _, have := s.byTab(t.ID); have != nil {
				continue
			}
			x := &termSession{id: d.nextID + 1, dir: root, base: t.Label}
			d.nextID = x.id
			x.hx = herdrTabOf(t, res.panes)
			d.sessions = append(d.sessions, x)
		}
		for i, x := range d.sessions {
			if x.hx != nil && tabFocused(res.tabs, x.hx.tabID) {
				d.active = i
			}
		}
		if len(d.sessions) == 0 {
			s.newLocalTerminal(root)
			return
		}
		s.setTermMode(termDock)
		if cur := d.cur(); cur != nil {
			cur.focus = true
			s.attachHerdr(cur)
		}
	}
}

func tabFocused(tabs []herdr.Tab, id string) bool {
	for _, t := range tabs {
		if t.ID == id {
			return t.Focused
		}
	}
	return false
}

// herdrTabOf pairs a Herdr tab with the pane to show: its focused one, or the
// first.
func herdrTabOf(t herdr.Tab, panes []herdr.Pane) *herdrTab {
	hx := &herdrTab{tabID: t.ID, panes: t.Panes}
	for _, p := range panes {
		if p.TabID != t.ID {
			continue
		}
		if hx.paneID == "" || p.Focused {
			hx.paneID, hx.terminalID = p.ID, p.TerminalID
		}
	}
	return hx
}

// herdrEnv is what a new Herdr tab's shell is told: the shell chosen in
// Settings (Herdr runs $SHELL otherwise).
func (s *Shell) herdrEnv() []string {
	if p := s.settings.Workbench.ShellPath; p != "" {
		return []string{"SHELL=" + p}
	}
	return nil
}

func (s *Shell) hasSession(x *termSession) bool {
	for _, y := range s.term.sessions {
		if y == x {
			return true
		}
	}
	return false
}

// byTab finds the session showing Herdr tab id.
func (s *Shell) byTab(id string) (int, *termSession) {
	for i, x := range s.term.sessions {
		if x.hx != nil && x.hx.tabID == id {
			return i, x
		}
	}
	return -1, nil
}

// createHerdrWorkspace is "Create Workspace" in the asking sheet.
func (s *Shell) createHerdrWorkspace() {
	d := &s.term
	d.ask, d.hws = "", nil
	s.openHerdrTerminal(true)
}

// declineHerdrWorkspace is "Use Local Shell" in the asking sheet.
func (s *Shell) declineHerdrWorkspace() {
	d := &s.term
	d.ask, d.hws = "", nil
	d.note = tNow("No Herdr workspace for this folder — using the local shell.")
	s.newLocalTerminal(s.dir)
}

// attachHerdr shows a Herdr tab's pane in a pty of ours, once.
func (s *Shell) attachHerdr(x *termSession) {
	if x == nil || x.hx == nil || x.t != nil || x.connecting || x.hx.terminalID == "" || s.w == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := s.w.herdrClient(ctx)
	if err != nil {
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		return
	}
	x.closed, x.err, x.exited = false, "", false
	dark := s.resolvedDark(s.win != nil && s.webTheme() == "dark")
	gen := x.gen
	cmd := c.AttachCommand(x.hx.terminalID)
	t, err := terminal.New(terminal.Options{
		Command: cmd,
		Dir:     x.dir,
		Theme:   terminalDrawerTheme(dark),
		OnTitle: func(title string) {
			s.applyOnUI(func() {
				if x.gen == gen && !x.closed {
					x.title = title
				}
			})
		},
		OnExit: func(code int) {
			s.applyOnUI(func() {
				if x.gen == gen && !x.closed {
					s.herdrDetached(x, code)
				}
			})
		},
	})
	if err != nil {
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		slog.Warn("herdr attach failed", "err_class", errClass(err))
		return
	}
	x.t, x.focus = t, true
	slog.Info("herdr tab attached")
}

// herdrDetached is the attach client ending. When the pane is gone from Herdr
// (the shell exited, the tab was closed there) the tab goes; otherwise the tab
// says it lost the connection and offers to reattach.
func (s *Shell) herdrDetached(x *termSession, code int) {
	x.exited, x.exitCode, x.busy = true, code, false
	pane := x.hx.paneID
	gone := false
	s.herdrAsync(func(ctx context.Context) {
		c, err := s.w.herdrClient(ctx)
		if err != nil {
			return
		}
		if ok, perr := c.PaneExists(ctx, pane); perr == nil && !ok {
			gone = true
		}
	}, func() {
		if gone && s.hasSession(x) && !x.closed {
			s.removeSession(x.id)
		}
	})
}

// reattachHerdr is Reattach: drop the dead client and attach again.
func (s *Shell) reattachHerdr(x *termSession) {
	x.stop()
	x.closed = false
	s.attachHerdr(x)
}

// herdrBusy asks Herdr whether a command runs in the tab's pane (answered when
// the user acts, never per frame).
func (s *Shell) herdrBusy(x *termSession) bool {
	if x.hx == nil || x.connecting || s.w == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	c, err := s.w.herdrClient(ctx)
	if err != nil {
		return false
	}
	busy, _ := c.Busy(ctx, x.hx.paneID)
	return busy
}

// closeHerdrTab ends the Herdr tab (and what runs in it); the answer is not
// waited for.
func (s *Shell) closeHerdrTab(x *termSession) {
	tab := x.hx.tabID
	s.herdrAsync(func(ctx context.Context) {
		if c, err := s.w.herdrClient(ctx); err == nil {
			if err := c.CloseTab(ctx, tab); err != nil {
				slog.Warn("herdr tab close failed", "err_class", errClass(err))
			}
		}
	}, func() {})
}

func (s *Shell) renameHerdrTab(x *termSession, name string) {
	tab := x.hx.tabID
	s.herdrAsync(func(ctx context.Context) {
		if c, err := s.w.herdrClient(ctx); err == nil {
			_ = c.RenameTab(ctx, tab, name)
		}
	}, func() {})
}

// termPoll is what one poll read: the lights, and — with a Herdr workspace —
// its tabs and panes as they are now.
type termPoll struct {
	busy   []bool
	synced bool
	tabs   []herdr.Tab
	panes  []herdr.Pane
}

// pollTermBusy re-reads the tabs' running lights (pgrep for local shells,
// process-info for Herdr's) and reconciles the Herdr tab list, at most every
// termBusyEvery, in the background; it is called from the frame while the
// terminal shows.
func (s *Shell) pollTermBusy() {
	d := &s.term
	if d.busyPolling || len(d.sessions) == 0 || timeNow().Sub(d.busyAt) < termBusyEvery {
		return
	}
	d.busyPolling, d.busyAt = true, timeNow()
	sessions := append([]*termSession(nil), d.sessions...)
	ws := ""
	if d.hws != nil {
		ws = d.hws.id
	}
	var got termPoll
	s.pollAsync(func(ctx context.Context) {
		got.busy = make([]bool, len(sessions))
		var c *herdr.Client
		for i, x := range sessions {
			if x.hx == nil {
				got.busy[i] = localBusy(x)
				continue
			}
			if c == nil {
				c, _ = s.w.herdrClient(ctx)
			}
			if c != nil && !x.connecting {
				got.busy[i], _ = c.Busy(ctx, x.hx.paneID)
			}
		}
		if c != nil && ws != "" {
			tabs, terr := c.Tabs(ctx, ws)
			panes, perr := c.Panes(ctx, ws)
			got.tabs, got.panes, got.synced = tabs, panes, terr == nil && perr == nil
		}
	}, func() {
		d.busyPolling = false
		for i, x := range sessions {
			if !x.closed {
				x.busy = got.busy[i]
			}
		}
		if got.synced {
			s.reconcileHerdr(got)
		}
	})
}

// pollAsync is herdrAsync with a shorter leash: a poll that cannot finish in
// a few seconds is dropped, not waited for.
func (s *Shell) pollAsync(work func(ctx context.Context), apply func()) {
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		work(ctx)
	}
	if s.win == nil && s.uiApplyOverride == nil {
		run()
		apply()
		return
	}
	go func() {
		run()
		s.applyOnUI(apply)
	}()
}

// reconcileHerdr makes the tab strip say what Herdr says: tabs closed there go,
// tabs opened there appear, names and pane counts follow.
func (s *Shell) reconcileHerdr(p termPoll) {
	d := &s.term
	if d.hws == nil {
		return
	}
	byID := map[string]herdr.Tab{}
	for _, t := range p.tabs {
		byID[t.ID] = t
	}
	var gone []int
	for _, x := range d.sessions {
		if x.hx == nil || x.closed {
			continue
		}
		t, ok := byID[x.hx.tabID]
		if !ok {
			gone = append(gone, x.id)
			continue
		}
		x.base, x.hx.panes = t.Label, t.Panes
		for _, pn := range p.panes {
			if pn.ID == x.hx.paneID {
				x.hx.cwd = pn.ForegroundCWD
			}
		}
	}
	for _, id := range gone {
		s.removeSession(id)
	}
	for _, t := range p.tabs {
		if _, have := s.byTab(t.ID); have != nil {
			continue
		}
		x := &termSession{id: d.nextID + 1, dir: s.dir, base: t.Label}
		d.nextID = x.id
		x.hx = herdrTabOf(t, p.panes)
		d.sessions = append(d.sessions, x)
	}
	d.hws.tabs, d.hws.panes = len(p.tabs), len(p.panes)
}
