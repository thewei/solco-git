package nativeui

/**
 * [INPUT]: MyGo 官方 plugins/terminal（Ghostty libghostty-vt，运行时加载，mygo build 放进 Contents/Resources）、shell.go 的 Shell 与舞台（frame.go stage）、window_repositories.go 的移除确认、dialogs.go 的单字段对话框（重命名）
 * [OUTPUT]: 底部终端（2026-11-13 决定第 (5) 条 In Solco Git；2026-12-07 设计稿 app-terminal 的本地部分）：每个仓库一组终端标签（会话），每个都是用户登录 shell、工作目录 = 仓库根或所选文件夹；四种形态 hidden / dock / max / min（⌃` 在 dock 与最小化条之间切换，⌃⇧` 新建，⌘⇧↩ 最大化 / 还原，× 只隐藏、会话继续跑）；关标签 / 重启 / 移除仓库 / 退出遇到还在跑的进程先问；窗口收起 / 仓库移除时全部结束
 * [POS]: 这是本应用自己的本地 shell，不是 Herdr 也不是第二个运行时：不持久化、不恢复、不记录终端字节，"随应用关闭"。插件没有"前台进程"接口，所以用一层 sh 包装先把自己的 pid 写到临时文件再 exec 成登录 shell（pid 不变），"有进程在跑" = 该 pid 有子进程（pgrep -P）。Herdr 引擎见 terminal_herdr.go（Herdr 标签 hx != nil：t 只是 attach 客户端，stop 只是分离）；分栏（split）还没有做
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/thewei/solco-git/internal/platform"
)

const (
	termMinHeight     float32 = 120
	termDefaultHeight float32 = 236 // the design's dock
	termMinAbove      float32 = 160 // what the page above keeps
	termPageChrome    float32 = 60  // the title band and its margins, out of the window height
	termStripHeight   float32 = 28  // the minimized strip
	termBarHeight     float32 = 36  // the tab strip over the terminal (the design's)
	termTabHeight     float32 = 28  // and one tab in it
	termPidEnv                = "SOLCO_GIT_TERMINAL_PID_FILE"

	// termBusyEvery is how often the tabs' running dots are re-read (pgrep per
	// session), while the terminal is showing.
	termBusyEvery = 2 * time.Second

	// termWrapper writes its own pid, drops launching color-suppression env
	// vars, ensures a UTF-8 locale when launched from Finder, and becomes the
	// user's login shell so the pid stays the shell's.
	termWrapper = `printf %s "$$" > "$` + termPidEnv + `"; unset NO_COLOR FORCE_COLOR; [ "${TERM:-}" = "dumb" ] && unset TERM; [ -z "${LANG:-}" ] && [ -z "${LC_ALL:-}" ] && export LANG=en_US.UTF-8; sh=${SHELL:-/bin/zsh}; exec -a "-${sh##*/}" "$sh"`
)

// termMode is how the terminal shows: not at all (the sessions keep running),
// as a dock under the page, over the whole stage, or as a one-line strip.
type termMode int

const (
	termHidden termMode = iota
	termDock
	termMax
	termMin
)

// termSession is one terminal tab: a login shell and what the tab says of it.
type termSession struct {
	id       int
	base     string // the default tab name: the shell's, numbered when it repeats
	name     string // the user's rename; "" shows base
	t        *terminal.Terminal
	dir      string
	closed   bool // the session was ended
	gen      int  // names the current shell: a late callback of an older one is dropped
	exited   bool
	exitCode int
	title    string // what the program set (OSC): the tab's tooltip
	err      string
	pidFile  string
	pty      *localPtyConn // fast macOS PTY (IUTF8 + TIOCGPGRP busy + zsh shell integration)
	busy     bool          // a process runs under the shell, as of the last poll
	focus    bool          // the view takes the keyboard on the next frame
	scriptID string        // non-empty when this tab was launched from a workspace script

	// hx is set when the tab is a Herdr tab: the shell lives in Herdr and t is
	// only a client attached to it. connecting is a Herdr tab being made.
	hx         *herdrTab
	connecting bool
	pendingCmd string // command queued to send once the shell/attach is live
}

// label is the tab's name.
func (x *termSession) label() string {
	if x.hx == nil && x.name != "" {
		return x.name
	}
	return x.base
}

// termDrawer is one repository's terminal: its tabs, how it shows and the
// sheet that asks before a running process is ended.
type termDrawer struct {
	mode     termMode
	sessions []*termSession
	active   int // index into sessions
	nextID   int
	height   float32

	// ask is the sheet in front: "" none, "close" (a tab) or "restart";
	// askID is the session it is about. askBusy is what pgrep said for the
	// whole terminal when a repository removal was raised (never per frame).
	ask     string
	askID   int
	askPane string // with ask "pane": the Herdr pane to close
	askBusy bool

	busyAt      time.Time // the last busy poll
	busyPolling bool
	watch       termWatchState

	// Herdr: the workspace the tabs live in, whether a workspace is being
	// looked for, and why the local shell stands in for it.
	hws     *herdrWorkspace
	opening bool
	note    string

	// In-terminal native search bar (⌘F).
	find termFindState

	// Workspace scripts panel integrated into the terminal drawer.
	scripts          termScriptsState
	scriptsOpen      bool
	scriptsFilter    string
	scriptsCollapsed map[string]bool
}

// shown is whether the dock or the maximized terminal is up (the title band's
// button is "on" then).
func (d *termDrawer) shown() bool { return d.mode == termDock || d.mode == termMax }

// cur is the tab in front, or nil.
func (d *termDrawer) cur() *termSession {
	if d.active < 0 || d.active >= len(d.sessions) {
		return nil
	}
	return d.sessions[d.active]
}

// byID finds a session.
func (d *termDrawer) byID(id int) (int, *termSession) {
	for i, x := range d.sessions {
		if x.id == id {
			return i, x
		}
	}
	return -1, nil
}

// terminalInSolco is the Settings choice "Open Terminal goes to Solco".
func (s *Shell) terminalInSolco() bool { return s.settings.Workbench.TerminalInSolco }

// solcoLink is the link to Solco; nil in headless tests that make no Window.
func (s *Shell) solcoLink() *platform.SolcoLink {
	if s.w == nil {
		return nil
	}
	return s.w.solco
}

// openTerminal is ⌃` and the band's button: this app's terminal, or — when the
// Settings choice says so — a terminal in Solco on this repository. It never
// falls back to the dock without being told to: Solco missing is said.
func (s *Shell) openTerminal() {
	if !s.terminalInSolco() {
		s.toggleTerminal()
		return
	}
	link := s.solcoLink()
	if !link.Available() {
		s.pendingToast = tNow("Solco isn't installed — choose In Solco Git in Settings to use this app's terminal")
		return
	}
	go func() {
		if err := link.OpenTerminal(s.dir); err != nil {
			slog.Warn("open terminal in Solco failed", "err_class", errClass(err))
			s.applyOnUI(func() { s.pendingToast = tNow("Couldn't hand the terminal to Solco") })
		}
	}()
}

// syncTerminalTheme updates every tab's terminal theme and live options when
// appearance or terminal settings change.
func (s *Shell) syncTerminalTheme(_ bool) {
	s.syncTerminalOptions()
}

// setTermMode moves the terminal to a mode; the menu follows (its Maximize
// item says Restore while maximized).
func (s *Shell) setTermMode(m termMode) {
	if s.term.mode == m {
		return
	}
	s.term.mode = m
	if m == termDock || m == termMax {
		if cur := s.term.cur(); cur != nil {
			cur.focus = true
			s.attachHerdr(cur)
		}
	}
	if m != termHidden {
		s.term.busyAt = time.Time{} // read the lights as it comes up
	}
	if s.w != nil {
		s.w.refreshMenu()
	}
}

// toggleTerminal is ⌃`: hidden → the dock (starting the first tab), the dock or
// the maximized terminal → the strip, the strip → the dock. The sessions run
// through all of it.
func (s *Shell) toggleTerminal() {
	d := &s.term
	switch d.mode {
	case termHidden:
		s.showTerminal()
	case termMin:
		s.setTermMode(termDock)
	default:
		s.setTermMode(termMin)
	}
}

// showTerminal brings the dock up from hidden or the strip, starting the first
// tab when there is none.
func (s *Shell) showTerminal() {
	d := &s.term
	if len(d.sessions) == 0 {
		s.newTerminal("")
		return
	}
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
}

// toggleTerminalMax is ⌘⇧↩: the terminal over the whole stage, and back.
func (s *Shell) toggleTerminalMax() {
	d := &s.term
	if d.mode == termMax {
		s.setTermMode(termDock)
		return
	}
	if len(d.sessions) == 0 {
		s.newTerminal("")
	}
	s.setTermMode(termMax)
}

// hideTerminal is the × of the dock: it goes away, the tabs keep running.
func (s *Shell) hideTerminal() { s.setTermMode(termHidden) }

var sweepTerminalPIDsOnce sync.Once

func sweepStaleTerminalPIDFiles() {
	sweepTerminalPIDsOnce.Do(func() {
		matches, err := filepath.Glob(filepath.Join(os.TempDir(), "solco-git-terminal-*.pid"))
		if err != nil {
			return
		}
		cutoff := time.Now().Add(-24 * time.Hour)
		for _, p := range matches {
			if info, err := os.Stat(p); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(p)
			}
		}
	})
}

// shellPath is the shell new tabs run: the Settings choice, else the login
// shell, else zsh.
func (s *Shell) shellPath() string {
	if p := s.settings.Workbench.ShellPath; p != "" {
		return p
	}
	if p := os.Getenv("SHELL"); p != "" {
		return p
	}
	return "/bin/zsh"
}

// shellBase is the default tab name: the shell's own.
func (s *Shell) shellBase() string { return filepath.Base(s.shellPath()) }

// liveDir is the folder tab x is in now, as far as it has said: its shell's
// own report (OSC 7), what Herdr saw for its pane, or where it started.
func (x *termSession) liveDir() string {
	if p := x.hx.ap(); p != nil && p.cwd != "" {
		return p.cwd
	}
	if x.t != nil {
		if d := x.t.Dir(); d != "" {
			return d
		}
	}
	return x.dir
}

// startDir is where a new tab starts when no folder was chosen: the repository
// root, or — by Settings — the folder the tab in front is in.
func (s *Shell) startDir() string {
	if s.settings.Workbench.ShellStartLast {
		if cur := s.term.cur(); cur != nil {
			if d := cur.liveDir(); d != "" {
				return d
			}
		}
	}
	return s.dir
}

// freshBase is a default tab name no other tab has: "zsh", then "zsh 2".
func (d *termDrawer) freshBase(base string) string {
	taken := map[string]bool{}
	for _, x := range d.sessions {
		taken[x.label()] = true
	}
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		if name := base + " " + strconv.Itoa(n); !taken[name] {
			return name
		}
	}
}

// newTerminal opens another tab running the login shell in dir and brings the
// terminal up (a maximized one stays maximized).
func (s *Shell) newTerminal(dir string) {
	if dir == "" {
		dir = s.startDir()
	}
	if s.herdrWanted() {
		s.newHerdrTerminal(dir)
		return
	}
	s.newLocalTerminal(dir)
}

// newLocalTerminal is a tab on a login shell of our own.
func (s *Shell) newLocalTerminal(dir string) {
	d := &s.term
	x := &termSession{id: d.nextID + 1, dir: dir}
	d.nextID = x.id
	x.base = d.freshBase(s.shellBase())
	d.sessions = append(d.sessions, x)
	d.active = len(d.sessions) - 1
	s.startSession(x)
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	x.focus = true
}

// startSession ends the shell the tab has and starts a fresh one in its folder.
func (s *Shell) startSession(x *termSession) {
	go sweepStaleTerminalPIDFiles()
	x.stop()
	x.closed = false
	x.err, x.title, x.exited, x.busy = "", "", false, false
	file, err := os.CreateTemp("", "solco-git-terminal-*.pid")
	if err != nil {
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		return
	}
	file.Close()
	x.pidFile = file.Name()
	gen := x.gen
	opts := s.baseTerminalOptions(x.liveDir, func() *terminal.Terminal { return x.t })
	opts.Dir = x.dir
	opts.OnTitle = func(title string) {
		s.applyOnUI(func() {
			if x.gen == gen && !x.closed {
				x.title = title
			}
		})
	}
	var ptyConn *localPtyConn
	if conn, perr := newLocalPtyConn(s.shellPath(), x.dir, 100, 24); perr == nil {
		ptyConn = conn
		_ = os.WriteFile(x.pidFile, []byte(strconv.Itoa(conn.Pid())), 0o600)
		opts.Conn = conn
		opts.ShellIntegration = conn.integrated
		opts.OnExit = func(_ int) {
			code := conn.ExitCode()
			s.applyOnUI(func() {
				if x.gen == gen && !x.closed {
					x.exited, x.exitCode, x.busy = true, code, false
				}
			})
		}
	} else {
		opts.Command = []string{"/bin/sh", "-c", termWrapper}
		opts.Env = []string{termPidEnv + "=" + x.pidFile, "SHELL=" + s.shellPath()}
		opts.OnExit = func(code int) {
			s.applyOnUI(func() {
				if x.gen == gen && !x.closed {
					x.exited, x.exitCode, x.busy = true, code, false
				}
			})
		}
	}
	t, err := terminal.New(opts)
	if err != nil {
		if ptyConn != nil {
			ptyConn.Close()
		}
		os.Remove(x.pidFile)
		x.pidFile = ""
		x.err = tNowf("Can't start a terminal: {0}", err.Error())
		slog.Warn("terminal start failed", "err_class", errClass(err))
		return
	}
	x.pty = ptyConn
	x.t = t
	x.focus = true
	if x.pendingCmd != "" {
		cmd := x.pendingCmd
		x.pendingCmd = ""
		t.Send([]byte(cmd))
	}
	slog.Info("terminal started")
}

// stop ends the tab's shell and forgets it.
func (x *termSession) stop() {
	x.closed = true
	x.gen++ // whatever the old terminal still reports is dropped
	if x.hx != nil {
		for _, p := range x.hx.panes {
			p.stop() // the clients end; the panes live on in Herdr
		}
	}
	if x.t != nil {
		x.t.Close() // (a Herdr pane's is closed already: Close is safe twice)
		x.t = nil
		slog.Info("terminal ended")
	}
	if x.pty != nil {
		x.pty.Close()
		x.pty = nil
	}
	if x.pidFile != "" {
		os.Remove(x.pidFile)
		x.pidFile = ""
	}
	x.exited = false
}

// closeTerminal ends every tab and hides the terminal.
func (s *Shell) closeTerminal() {
	d := &s.term
	for _, x := range d.sessions {
		x.stop()
	}
	d.sessions, d.active = nil, 0
	d.mode = termHidden
	d.ask, d.askID, d.askPane = "", 0, ""
	d.hws, d.opening, d.note = nil, false, ""
}

// removeSession ends tab id; the terminal hides when it was the last one.
func (s *Shell) removeSession(id int) {
	d := &s.term
	i, x := d.byID(id)
	if x == nil {
		return
	}
	x.stop()
	d.sessions = append(d.sessions[:i], d.sessions[i+1:]...)
	switch {
	case len(d.sessions) == 0:
		d.active = 0
		s.setTermMode(termHidden)
	case d.active > i, d.active == len(d.sessions):
		d.active--
	}
	if cur := d.cur(); cur != nil {
		cur.focus = true
		s.attachHerdr(cur)
	}
}

// activate brings tab id to the front.
func (s *Shell) activate(id int) {
	d := &s.term
	if i, x := d.byID(id); x != nil {
		d.active = i
		x.focus = true
		s.attachHerdr(x)
	}
}

// sessionBusy reports a process still running under the tab's shell (a
// command, an editor, a background job). It runs pgrep (or asks Herdr), so it
// is asked when the user acts, never per frame.
func (s *Shell) sessionBusy(x *termSession) bool {
	if x != nil && x.hx != nil {
		return s.herdrBusy(x)
	}
	return localBusy(x)
}

func localBusy(x *termSession) bool {
	if x == nil || x.t == nil || x.exited {
		return false
	}
	if x.pty != nil {
		return x.pty.Busy()
	}
	if x.pidFile == "" {
		return false
	}
	data, err := os.ReadFile(x.pidFile)
	if err != nil {
		return false
	}
	pid := strings.TrimSpace(string(data))
	if _, err := strconv.Atoi(pid); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pgrep", "-P", pid).Output()
	return err == nil && len(strings.TrimSpace(string(out))) > 0
}

// termBusy is whether any local tab has a process running (a repository's
// removal and a quit ask on it). Herdr tabs are not counted: leaving them does
// not end them.
func (s *Shell) termBusy() bool {
	for _, x := range s.term.sessions {
		if x.hx == nil && localBusy(x) {
			return true
		}
	}
	return false
}

// termBusyCount is how many local tabs have a process running.
func (s *Shell) termBusyCount() int {
	n := 0
	for _, x := range s.term.sessions {
		if x.hx == nil && localBusy(x) {
			n++
		}
	}
	return n
}

// askTerminal raises the close-tab / restart sheet for tab id, or acts at once
// when nothing runs under its shell.
func (s *Shell) askTerminal(kind string, id int) {
	d := &s.term
	_, x := d.byID(id)
	if x == nil {
		return
	}
	if !s.sessionBusy(x) {
		s.doTerminal(kind, id)
		return
	}
	d.ask, d.askID = kind, id
}

func (s *Shell) doTerminal(kind string, id int) {
	d := &s.term
	pane := d.askPane
	d.ask, d.askID, d.askPane = "", 0, ""
	_, x := d.byID(id)
	if kind == "pane" {
		if x != nil && x.hx != nil {
			s.closeHerdrPane(x, pane)
		}
		return
	}
	if kind == "restart" {
		switch {
		case x == nil:
		case x.hx != nil:
			s.reattachHerdr(x)
		default:
			s.startSession(x)
		}
		return
	}
	if x != nil && x.hx != nil {
		s.closeHerdrTab(x) // ending the tab, not just leaving it
	}
	s.removeSession(id)
}

// renameSession is Rename Tab…; an empty name goes back to the default.
func (s *Shell) renameSession(id, name string) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return
	}
	_, x := s.term.byID(n)
	if x == nil {
		return
	}
	name = strings.TrimSpace(name)
	if x.hx != nil {
		if name != "" {
			x.base = name
			s.renameHerdrTab(x, name)
		}
		return
	}
	x.name = name
}
