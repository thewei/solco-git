package nativeui

/**
 * [INPUT]: herdr 包（客户端）、herdr_service.go 的窗口侧、terminal_drawer.go 的会话与形态、plugins/terminal 的 pty 视图
 * [OUTPUT]: Terminal 的 Herdr 引擎（2026-12-07 spike 后的决定）：设置里选了 Herdr 时，标签 = Herdr 的一个 tab，标签里跑 `herdr terminal attach --takeover <terminal_id>`（只是一个客户端，结束它只是分离）；打开终端时按文件夹找已有工作区并接管它的全部 tab，没有就按设置创建或先问；＋ 在该工作区开 tab；关标签 = 关 Herdr 的 tab（有前台进程先问），× 隐藏 / 退出 App = 分离、会话继续；每 2 秒一次 process-info 给运行点、tab 列表对账（Herdr 里开关的 tab 这边跟着变）；找不到 / 版本不支持 / server 起不来时落回本地 shell 并在状态行说明；也含统一的后台轮询 pollTermBusy
 * [POS]: 只翻译 Herdr 的事实到终端标签，不画界面（terminal_dock.go 画）、不装 / 不升级 Herdr、不碰用户默认会话以外的东西；server 只在用户选了 Herdr 并打开终端时才由我们 setsid 起。pane 与分屏在 terminal_herdr_panes.go；这里的 herdrTab 持有多个 herdrPane，每个 pane 一个 attach 客户端，轮询对账 pane 集合与 layout
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/thewei/solco-git/internal/herdr"
)

// herdrTab is the Herdr side of a tab: the Herdr tab and its panes, each shown
// through a client of its own.
type herdrTab struct {
	tabID  string
	panes  []*herdrPane
	active int    // index of the pane that has the keyboard
	zoomed string // id of the pane shown alone (our own zoom; Herdr's is untouched)
	tree   *herdr.Node
	// A split being dragged: the node, the share it had when the drag began, and
	// until when Herdr's own reading must not overwrite what the pointer made.
	dragNode  *herdr.Node
	dragFrom  float64
	holdUntil time.Time
	byUs      bool // the tab was made by Solco Git (the menu says so), not found in the workspace
}

// herdrPane is one pane of a Herdr tab and the client attached to it.
type herdrPane struct {
	id           string
	terminalID   string
	t            *terminal.Terminal
	conn         *herdrAttachConn
	gen          int
	exited       bool
	exitCode     int
	label        string // the name given in Herdr (pane rename)
	title        string // what the program set
	cwd          string // where Herdr last saw the foreground process
	proc         string // the command running in the foreground, "" at the prompt
	busy         bool
	agent        string // the agent Herdr knows runs here, "" for a plain shell
	scrollOffset uint64 // Herdr scrollback offset from bottom
	scrollMax    uint64 // max scrollback rows reported by session.snapshot
}

// ap is the pane that has the keyboard (nil for a tab with none yet).
func (h *herdrTab) ap() *herdrPane {
	if h == nil || h.active < 0 || h.active >= len(h.panes) {
		return nil
	}
	return h.panes[h.active]
}

// agent is the agent running in the tab ("claude"), or "": a tab with one is
// the design's agent tab (sparkles, accent light), not a running command.
func (h *herdrTab) agent() string {
	if h == nil {
		return ""
	}
	for _, p := range h.panes {
		if p.agent != "" {
			return p.agent
		}
	}
	return ""
}

// anyExited is whether a pane's client has ended without the pane being gone.
func (h *herdrTab) anyExited() bool {
	for _, p := range h.panes {
		if p.exited {
			return true
		}
	}
	return false
}

func (h *herdrTab) pane(id string) *herdrPane {
	for _, p := range h.panes {
		if p.id == id {
			return p
		}
	}
	return nil
}

// stop ends the pane's client (the pane itself lives on in Herdr).
func (p *herdrPane) stop() {
	p.gen++
	if p.t != nil {
		p.t.Close()
		p.t = nil
	}
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
	p.exited = false
}

// name is the pane header's title: the name given in Herdr, else the shell. (Not
// what the program says: an idle shell titles itself with its folder, which the
// header's second part already gives, and a running command is that part too.)
func (p *herdrPane) name(fallback string) string {
	if p.label != "" {
		return p.label
	}
	return fallback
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
	if cfg.HerdrNoReuse {
		// Not matching by folder, but the workspace this window made for it
		// earlier is still ours to go back to.
		if id := s.w.ownedWorkspace(root); id != "" {
			all, werr := c.Workspaces(ctx)
			if werr != nil {
				out.err = werr
				return out
			}
			for _, ws := range all {
				if ws.ID != id {
					continue
				}
				out.ws, out.created = ws, true
				if out.tabs, out.err = c.Tabs(ctx, ws.ID); out.err == nil {
					out.panes, out.err = c.Panes(ctx, ws.ID)
				}
				return out
			}
			s.w.rememberWorkspace(root, "") // closed in Herdr since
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
		if cfg.HerdrNoReuse {
			s.w.rememberWorkspace(root, ws.ID)
		}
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
		x.hx = herdrTabOf(tab, []herdr.Pane{pane})
		x.hx.byUs = true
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
			x.hx.byUs = res.created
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

// herdrTabOf is a Herdr tab with its panes; the keyboard starts in the one
// Herdr has focused.
func herdrTabOf(t herdr.Tab, panes []herdr.Pane) *herdrTab {
	hx := &herdrTab{tabID: t.ID}
	for _, p := range panes {
		if p.TabID != t.ID {
			continue
		}
		hx.panes = append(hx.panes, newHerdrPane(p))
		if p.Focused {
			hx.active = len(hx.panes) - 1
		}
	}
	return hx
}

func newHerdrPane(p herdr.Pane) *herdrPane {
	hp := &herdrPane{id: p.ID, terminalID: p.TerminalID, label: p.Label, title: p.Title, cwd: p.ForegroundCWD, agent: p.Agent}
	if p.Scroll != nil {
		hp.scrollOffset = p.Scroll.OffsetFromBottom
		hp.scrollMax = p.Scroll.MaxOffsetFromBottom
	}
	return hp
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

// attachHerdr shows a Herdr tab's panes, each in a pty of ours, once.
func (s *Shell) attachHerdr(x *termSession) {
	if x == nil || x.hx == nil || x.connecting || s.w == nil {
		return
	}
	var todo []*herdrPane
	for _, p := range x.hx.panes {
		if p.t == nil && p.terminalID != "" && !p.exited {
			todo = append(todo, p)
		}
	}
	if len(todo) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := s.w.herdrClient(ctx)
	if err != nil {
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		return
	}
	x.closed, x.err = false, ""
	for _, p := range todo {
		s.attachHerdrPane(x, p, c)
	}
	s.syncActivePane(x)
	if x.pendingCmd != "" && x.t != nil {
		cmd := x.pendingCmd
		x.pendingCmd = ""
		x.t.Send([]byte(cmd))
	}
	x.focus = true
}

func (s *Shell) attachHerdrPane(x *termSession, p *herdrPane, c *herdr.Client) {
	gen := p.gen
	opts := s.baseTerminalOptions(
		func() string {
			if p.cwd != "" {
				return p.cwd
			}
			return x.dir
		},
		func() *terminal.Terminal { return p.t },
	)
	opts.Dir = x.dir
	opts.OnTitle = func(title string) {
		s.applyOnUI(func() {
			if p.gen == gen && !x.closed {
				p.title = title
				if x.hx.ap() == p {
					x.title = title
				}
			}
		})
	}
	opts.OnExit = func(code int) {
		s.applyOnUI(func() {
			if p.gen == gen && !x.closed {
				s.herdrDetached(x, p, code)
			}
		})
	}
	opts.OnClear = func(terminal.Clear) bool {
		if p.scrollOffset > 0 {
			p.scrollOffset = 0
			s.dispatchHerdrScroll(p.id, 0)
		}
		if p.t != nil {
			p.t.Send([]byte{0x0c})
		}
		return true
	}
	var attachConn *herdrAttachConn
	if conn, cerr := newHerdrAttachConn(c.AttachCommand(p.terminalID), x.dir, 100, 24, func(seq string) {
		s.applyOnUI(func() { s.routeHerdrMouse(p, seq) })
	}); cerr == nil {
		attachConn = conn
		opts.Conn = conn
	} else {
		opts.Command = c.AttachCommand(p.terminalID)
	}
	t, err := terminal.New(opts)
	if err != nil {
		if attachConn != nil {
			attachConn.Close()
		}
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		slog.Warn("herdr attach failed", "err_class", errClass(err))
		return
	}
	p.conn = attachConn
	p.t = t
	slog.Info("herdr pane attached")
}

// routeHerdrMouse translates wheel events from Herdr's forced SGR mouse mode
// into Herdr pane.scroll calls over the fast Unix socket, while dropping hover
// noise so scrollback works smoothly.
func (s *Shell) routeHerdrMouse(p *herdrPane, seq string) {
	if p == nil || p.id == "" || s.w == nil {
		return
	}
	btn, wheel, ok := parseSGRMouse(seq)
	if !ok || !wheel {
		return
	}
	base := btn &^ 28
	if base != 64 && base != 65 {
		return
	}
	const step = 3
	next := int(p.scrollOffset)
	if base == 64 {
		next += step
	} else {
		next -= step
	}
	if next < 0 {
		next = 0
	}
	if p.scrollMax > 0 && uint64(next) > p.scrollMax {
		next = int(p.scrollMax)
	}
	if uint64(next) == p.scrollOffset {
		return
	}
	p.scrollOffset = uint64(next)
	s.dispatchHerdrScroll(p.id, next)
}

func (s *Shell) dispatchHerdrScroll(paneID string, offset int) {
	if s.w == nil || paneID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if c, err := s.w.herdrClient(ctx); err == nil {
			_ = c.ScrollPane(ctx, paneID, offset)
		}
	}()
}

// syncActivePane makes the tab speak for the pane that has the keyboard: its
// client is the tab's t, its end the tab's exit.
func (s *Shell) syncActivePane(x *termSession) {
	p := x.hx.ap()
	if p == nil {
		x.t, x.exited = nil, false
		return
	}
	x.t, x.exited, x.exitCode = p.t, p.exited, p.exitCode
	if p.title != "" {
		x.title = p.title
	}
}

// focusPane gives the keyboard to pane p of tab x.
func (s *Shell) focusPane(x *termSession, p *herdrPane) {
	for i, q := range x.hx.panes {
		if q == p {
			x.hx.active = i
			s.syncActivePane(x)
			return
		}
	}
}

// herdrDetached is a pane's attach client ending. When the pane is gone from
// Herdr (the shell exited, it was closed there) it goes — the tab with its last
// pane; otherwise the pane says it lost the connection and offers to reattach.
func (s *Shell) herdrDetached(x *termSession, p *herdrPane, code int) {
	p.exited, p.exitCode = true, code
	if x.hx.ap() == p {
		x.exited, x.exitCode, x.busy = true, code, false
	}
	p.busy = false
	id := p.id
	gone := false
	s.herdrAsync(func(ctx context.Context) {
		c, err := s.w.herdrClient(ctx)
		if err != nil {
			return
		}
		if ok, perr := c.PaneExists(ctx, id); perr == nil && !ok {
			gone = true
		}
	}, func() {
		if gone && s.hasSession(x) && !x.closed {
			s.dropPane(x, p)
		}
	})
}

// dropPane forgets pane p after Herdr lost it; the last one takes the tab.
func (s *Shell) dropPane(x *termSession, p *herdrPane) {
	hx := x.hx
	if hx.pane(p.id) == nil {
		return
	}
	if len(hx.panes) == 1 {
		s.removeSession(x.id)
		return
	}
	was := hx.ap()
	p.stop()
	for i, q := range hx.panes {
		if q == p {
			hx.panes = append(hx.panes[:i:i], hx.panes[i+1:]...)
			break
		}
	}
	if hx.zoomed == p.id {
		hx.zoomed = ""
	}
	hx.active = 0
	for i, q := range hx.panes {
		if q == was {
			hx.active = i
		}
	}
	hx.tree = hx.tree.Without(p.id)
	s.syncActivePane(x)
	if was == p {
		x.focus = true
	}
	s.term.busyAt = time.Time{}
}

// reattachHerdr is Reattach: drop the dead clients and attach again.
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
	for _, p := range x.hx.panes {
		if busy, _ := c.Busy(ctx, p.id); busy {
			return true
		}
	}
	return false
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
	busy    []bool            // per tab
	procs   [][]herdr.Process // per tab, per pane of the snapshot (Herdr tabs)
	layouts map[string]herdr.Layout
	synced  bool
	tabs    []herdr.Tab
	panes   []herdr.Pane
}

// pollTermBusy re-reads the tabs' running lights (pgrep for local shells,
// process-info for Herdr's panes) and reconciles the Herdr tab list, at most
// every termBusyEvery, in the background; it is called from the frame while the
// terminal shows.
func (s *Shell) pollTermBusy() {
	d := &s.term
	if d.busyPolling || len(d.sessions) == 0 || timeNow().Sub(d.busyAt) < termBusyEvery {
		return
	}
	d.busyPolling, d.busyAt = true, timeNow()
	sessions := append([]*termSession(nil), d.sessions...)
	snaps := make([][]*herdrPane, len(sessions))
	for i, x := range sessions {
		if x.hx != nil {
			snaps[i] = append([]*herdrPane(nil), x.hx.panes...)
		}
	}
	ws := ""
	if d.hws != nil {
		ws = d.hws.id
	}
	got := termPoll{layouts: map[string]herdr.Layout{}}
	s.pollAsync(func(ctx context.Context) {
		got.busy = make([]bool, len(sessions))
		got.procs = make([][]herdr.Process, len(sessions))
		var c *herdr.Client
		for _, x := range sessions {
			if x.hx != nil && !x.connecting {
				c, _ = s.w.herdrClient(ctx)
				break
			}
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		for i, x := range sessions {
			if x.hx == nil {
				got.busy[i] = localBusy(x)
				continue
			}
			if c == nil || x.connecting {
				continue
			}
			got.procs[i] = make([]herdr.Process, len(snaps[i]))
			for j, p := range snaps[i] {
				i, j, paneID := i, j, p.id
				wg.Add(1)
				go func() {
					defer wg.Done()
					proc, _ := c.Process(ctx, paneID)
					mu.Lock()
					got.procs[i][j] = proc
					got.busy[i] = got.busy[i] || proc.Busy
					mu.Unlock()
				}()
			}
		}
		// Single session.snapshot RPC reads all tabs, panes, scroll bounds,
		// and split layouts in ~0.3ms instead of N sequential CLI spawns.
		if c != nil && ws != "" {
			if snap, err := c.Snapshot(ctx); err == nil {
				for _, t := range snap.Tabs {
					if t.WorkspaceID == ws {
						got.tabs = append(got.tabs, t)
					}
				}
				for _, p := range snap.Panes {
					if p.WorkspaceID == ws {
						got.panes = append(got.panes, p)
					}
				}
				for _, x := range sessions {
					if x.hx != nil && len(x.hx.panes) > 1 {
						if l, ok := snap.Layouts[x.hx.tabID]; ok {
							got.layouts[x.hx.tabID] = l
						}
					}
				}
				got.synced = true
			} else {
				tabs, terr := c.Tabs(ctx, ws)
				panes, perr := c.Panes(ctx, ws)
				got.tabs, got.panes, got.synced = tabs, panes, terr == nil && perr == nil
				for i, x := range sessions {
					if x.hx != nil && len(snaps[i]) > 1 {
						if l, lerr := c.Layout(ctx, snaps[i][0].id); lerr == nil {
							got.layouts[x.hx.tabID] = l
						}
					}
				}
			}
		}
		wg.Wait()
	}, func() {
		d.busyPolling = false
		for i, x := range sessions {
			if x.closed {
				continue
			}
			x.busy = got.busy[i]
			for j, p := range snaps[i] {
				if j < len(got.procs[i]) {
					p.busy, p.proc = got.procs[i][j].Busy, got.procs[i][j].Command
				}
			}
		}
		if got.synced {
			s.reconcileHerdr(got)
		}
		for _, x := range sessions {
			if x.hx != nil && !x.closed {
				x.hx.useLayout(got.layouts[x.hx.tabID])
			}
		}
	})
}

// useLayout takes Herdr's reading of the splits — when it is about the panes
// this tab has now (a reading made before a split, or a close, is not).
func (h *herdrTab) useLayout(l herdr.Layout) {
	if len(l.Panes) == 0 || h.dragNode != nil || time.Now().Before(h.holdUntil) {
		return
	}
	tree := l.Tree()
	have := map[string]bool{}
	for _, p := range h.panes {
		have[p.id] = true
	}
	ids := tree.Panes()
	if len(ids) != len(h.panes) {
		return
	}
	for _, id := range ids {
		if !have[id] {
			return
		}
	}
	h.tree = tree
}

// layoutTree is what to draw: Herdr's splits, or — before they are known — the
// panes side by side.
func (h *herdrTab) layoutTree() *herdr.Node {
	if h.tree != nil && len(h.tree.Panes()) == len(h.panes) {
		return h.tree
	}
	ids := make([]string, len(h.panes))
	for i, p := range h.panes {
		ids[i] = p.id
	}
	return herdr.Row(ids)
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
// tabs opened there appear, names follow, and so do each tab's panes.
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
		x.base = t.Label
		s.syncHerdrPanes(x, p.panes)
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
	if cur := d.cur(); cur != nil && cur.hx != nil && cur.t != nil {
		s.attachHerdr(cur) // a pane opened in Herdr joins the tab in front
	}
}

// syncHerdrPanes brings tab x's panes to Herdr's list: panes opened there are
// added (and attached once the tab is in front), panes closed there leave,
// names and folders follow.
func (s *Shell) syncHerdrPanes(x *termSession, all []herdr.Pane) {
	hx := x.hx
	var now []herdr.Pane
	for _, p := range all {
		if p.TabID == hx.tabID {
			now = append(now, p)
		}
	}
	if len(now) == 0 {
		return
	}
	live := map[string]herdr.Pane{}
	for _, p := range now {
		live[p.ID] = p
		if q := hx.pane(p.ID); q != nil {
			q.label, q.cwd, q.agent = p.Label, p.ForegroundCWD, p.Agent
			if p.Scroll != nil {
				q.scrollOffset = p.Scroll.OffsetFromBottom
				q.scrollMax = p.Scroll.MaxOffsetFromBottom
			}
			if q.title == "" {
				q.title = p.Title
			}
		}
	}
	added := false
	for _, p := range now {
		if hx.pane(p.ID) == nil {
			hx.panes = append(hx.panes, newHerdrPane(p))
			added = true
		}
	}
	for _, q := range append([]*herdrPane(nil), hx.panes...) {
		if _, ok := live[q.id]; !ok {
			s.dropPane(x, q)
		}
	}
	if added {
		hx.tree = nil // the next reading has the new pane's place
	}
}
