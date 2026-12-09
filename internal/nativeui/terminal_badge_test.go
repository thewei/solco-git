package nativeui

/**
 * [INPUT]: terminal_badge.go、terminal_drawer_test.go 的 termShell / runSleep、真实 /bin/sh 标签
 * [OUTPUT]: 终端按钮角标的合同：空白 shell 不算（不画角标）；标签里跑一个长进程算 1，角标在标题栏上；两个标签各跑一个算 2；收起终端后进程还在，角标仍在，并由收起时的定时 tick 刷新（不靠终端画面）；进程结束后角标消失；智能体 / 已退出的标签不算
 * [POS]: 2026-12-09 "Terminal 图标加角标，开发服务器算一个，空白终端不算"的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func hasBadge(tt *ui.Tester, label string) bool {
	_, ok := tt.AccessByRole(ui.RoleStatus, label)
	return ok
}

func TestServicesRunningCountsLiveProcessesNotPrompts(t *testing.T) {
	sh := &Shell{}
	prompt := &termSession{id: 1}
	server := &termSession{id: 2, busy: true}
	exited := &termSession{id: 3, busy: true, exited: true}
	closed := &termSession{id: 4, busy: true, closed: true}
	sh.term.sessions = []*termSession{prompt, server, exited, closed}
	if got := sh.servicesRunning(); got != 1 {
		t.Errorf("a prompt, an exited and a closed tab are none, a server is one: %d", got)
	}
	// a Herdr tab counts its busy panes; an agent is not a service
	hx := &termSession{id: 5, hx: &herdrTab{panes: []*herdrPane{{busy: true}, {busy: true}, {busy: true, agent: "claude"}, {}}}}
	sh.term.sessions = []*termSession{hx}
	if got := sh.servicesRunning(); got != 2 {
		t.Errorf("two busy panes and one agent: %d, want 2", got)
	}
}

func TestTheTerminalButtonShowsHowManyServicesRun(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	d := &sh.term
	first := d.cur()
	up(t, pump, first)
	settle(tt, pump, 2)
	if got := sh.servicesRunning(); got != 0 || hasBadge(tt, "1 running") {
		t.Fatalf("a blank terminal is not a service: count=%d texts=%q", got, tt.Texts())
	}

	runSleep(t, pump, sh, first, "31.81")
	d.busyAt = time.Time{}
	for i := 0; i < 30 && sh.servicesRunning() == 0; i++ {
		settle(tt, pump, 1)
		time.Sleep(20 * time.Millisecond)
		d.busyAt = time.Time{}
	}
	settle(tt, pump, 2)
	if got := sh.servicesRunning(); got != 1 || !hasBadge(tt, "1 running") {
		t.Fatalf("one running process is one service: count=%d", got)
	}
	saveEvidence(t, "terminal-badge", tt)

	// folded away: the process and the badge stay, and the watch refreshes it
	sh.hideTerminal()
	settle(tt, pump, 2)
	if d.mode != termHidden || !hasBadge(tt, "1 running") {
		t.Fatalf("hiding keeps the badge: mode=%v", d.mode)
	}
	sh.newTerminal("")
	second := d.cur()
	up(t, pump, second)
	runSleep(t, pump, sh, second, "31.82")
	sh.hideTerminal()
	for i := 0; i < 30 && sh.servicesRunning() < 2; i++ {
		d.busyAt = time.Time{}
		sh.termWatchTick() // what the folded terminal's timer does
		settle(tt, pump, 1)
		time.Sleep(20 * time.Millisecond)
	}
	settle(tt, pump, 2)
	if got := sh.servicesRunning(); got != 2 || !hasBadge(tt, "2 running") {
		t.Fatalf("the folded terminal's tick finds the second service: count=%d", got)
	}

	// the process ends → the badge goes
	for _, x := range d.sessions {
		x.t.Send([]byte{3}) // ^C
	}
	for i := 0; i < 60 && sh.servicesRunning() > 0; i++ {
		d.busyAt = time.Time{}
		sh.termWatchTick()
		settle(tt, pump, 1)
		time.Sleep(30 * time.Millisecond)
	}
	settle(tt, pump, 2)
	if got := sh.servicesRunning(); got != 0 || strings.Contains(strings.Join(tt.Texts(), "|"), "running") {
		t.Errorf("nothing runs, no badge: count=%d", got)
	}
}
