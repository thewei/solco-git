package nativeui

/**
 * [INPUT]: terminal_drawer.go 的 termSession.busy / termDrawer、terminal_herdr.go 的 pollTermBusy（2 s 节流的后台轮询）与 herdrPane.busy / agent、terminal_dock.go 的 terminalToggle、shell.go 的 applyOnWindow
 * [OUTPUT]: 标题栏终端按钮右上角的角标（2026-12-09）：本仓库终端下有几个在跑的服务（`servicesRunning`：有进程在跑的标签各算 1，Herdr 的标签按在跑的 pane 算；空白 shell、已退出的、智能体都不算），0 不画，超过 9 写 9+；悬停提示说"N running"；终端收起时由 `armTermWatch` 的单个定时器每 2 s 触发一次后台轮询，所以收起也不会过期
 * [POS]: 用户要求"Terminal 图标加角标，数字是下面运行的服务数；开一个开发服务器算一个，空白终端不算"；数据与最小化条的 "N running" 同一来源（x.busy），不另起探测
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// servicesRunning is how many things run under this repository's terminal: a
// tab with a process under its shell is one, a Herdr tab counts its busy panes.
// A bare prompt, an exited shell and an agent are none.
func (s *Shell) servicesRunning() int {
	n := 0
	for _, x := range s.term.sessions {
		if x.closed || x.exited || x.connecting {
			continue
		}
		if x.hx == nil {
			if x.busy {
				n++
			}
			continue
		}
		panes := 0
		for _, p := range x.hx.panes {
			if p.busy && p.agent == "" && !p.exited {
				panes++
			}
		}
		if panes == 0 && x.busy && x.hx.agent() == "" {
			panes = 1
		}
		n += panes
	}
	return n
}

// termWatchState is the one timer that keeps the badge fresh while the
// terminal is folded away (nothing else draws frames or polls then).
type termWatchState struct {
	armed bool
	timer *time.Timer
}

// armTermWatch starts the watch when a tab exists and no watch runs. Called
// from the title band's button every frame; cheap.
func (s *Shell) armTermWatch() {
	w := &s.term.watch
	if s.win == nil || w.armed || len(s.term.sessions) == 0 {
		return
	}
	w.armed = true
	w.timer = time.AfterFunc(termBusyEvery+100*time.Millisecond, func() { s.applyOnWindow(s.termWatchTick) })
}

// termWatchTick polls the tabs once if the terminal is folded (a shown one
// polls from its own frames), and goes on while tabs remain.
func (s *Shell) termWatchTick() {
	w := &s.term.watch
	w.armed = false
	if len(s.term.sessions) == 0 {
		return
	}
	if !s.term.shown() {
		s.pollTermBusy()
	}
	s.armTermWatch()
}

// stopTermWatch lets go of the timer (the repository closed).
func (s *Shell) stopTermWatch() {
	w := &s.term.watch
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.armed = false
}

// termBadge draws the count at the corner of the terminal button.
func termBadge(c *ui.Context, n int) {
	r := designRoles(c.Theme().Dark)
	text := strconv.Itoa(n)
	if n > 9 {
		text = "9+"
	}
	ui.Row(c.Key("term-badge")).Absolute().Top(1).Right(0).Height(14).MinWidth(14).Padding(0, 4).Center().Radius(Radius().Pill).
		Background(r.Accent).Role(ui.RoleStatus).Label(tNowf("{0} running", n)).PassThrough().Children(func() {
		ui.Text(c, text).FontSize(10).FontWeight(WeightSemibold).TextColor(r.OnAccent).SingleLine().PassThrough()
	})
}
