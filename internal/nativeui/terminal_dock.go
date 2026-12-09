package nativeui

/**
 * [INPUT]: terminal_drawer.go 的会话与形态、gorex_style.go 的图标按钮、design_system.go 的状态色、dialogs.go 的单字段对话框、window.go 的文件夹选择
 * [OUTPUT]: 终端的画面（设计稿 app-terminal）：dock / 最大化共用的「标签条 + 终端 + 状态行」（标签：图标（有 agent 为 sparkles）、名字、pane 数 tag、运行点（忙=Warning、agent=强调色）、×；＋、向右 / 向下拆分按钮与 ▾ 菜单：New Terminal / in Folder… / Split Right·Down / Herdr 工作区各 tab（标 Solco / agent）/ Rename Tab… / Restart Terminal；引擎徽标 Local / herdr · 工作区；最大化 / 还原、最小化、× 隐藏）、最小化的单行条（标签 chip 点一下回到 dock）、关标签 / 重启前的询问、标题带的终端按钮
 * [POS]: 只画界面；会话、形态切换、pgrep 都在 terminal_drawer.go。× 只是隐藏，会话继续跑；关某个标签才结束它的 shell
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// terminalDrawer is the terminal under the page (or over the stage, maximized,
// or as a strip); the stage skips the page card while it is maximized.
func (s *Shell) terminalDrawer(c *ui.Context, pageH float32) {
	d := &s.term
	switch d.mode {
	case termMin:
		s.pollTermBusy()
		s.termStrip(c)
	case termMax:
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() { s.termPanel(c) })
	case termDock:
		t := c.Theme()
		tokens := s.tokens(t.Dark)
		if d.height == 0 {
			d.height = termDefaultHeight
		}
		maxH := max(pageH-termMinAbove, termMinHeight)
		height := clampF(d.height, termMinHeight, maxH)
		drag := splitHandle(c, tokens, splitHorizontal, T(c, "Resize terminal"))
		if drag.Reset {
			d.height = clampF(termDefaultHeight, termMinHeight, maxH)
			height = d.height
		} else if drag.Held {
			d.height = clampF(height-drag.DY, termMinHeight, maxH)
			height = d.height
		}
		if s.splitFinished("terminal", drag) {
			s.savePaneSize("terminal")
		}
		ui.Column(c).FillWidth().Height(height).Shrink(0).MinHeight(0).Children(func() { s.termPanel(c) })
	default:
		return
	}
	s.terminalAsk(c)
}

// termPanel is the dock's body: the tab strip, optional find bar, optional
// scripts rail beside the terminal view, and the status line.
func (s *Shell) termPanel(c *ui.Context) {
	d := &s.term
	t := c.Theme()
	s.pollTermBusy()
	s.termTabs(c)
	s.termFindBar(c)
	cur := d.cur()
	ui.Row(c).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		s.termScriptsRail(c)
		// 行内的列必须显式 FillHeight：Row 默认不拉伸交叉轴，终端 View 的 100% 高度会塌成 0（空白终端）
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().MinHeight(0).Children(func() {
			switch {
			case cur == nil && d.opening, cur != nil && cur.connecting:
				ui.Text(c, T(c, "Connecting to Herdr…")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S, 12)
			case cur == nil:
			case cur.err != "":
				ui.Text(c, cur.err).FontSize(Typography().Caption).TextColor(t.Danger).Padding(Spacing().S, 12)
			case cur.hx != nil && len(cur.hx.panes) > 0:
				ui.Column(c.Key("term-view:" + strconv.Itoa(cur.id))).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Children(func() { s.herdrPanes(c, cur) })
			case cur.t != nil:
				ui.Column(c.Key("term-view:" + strconv.Itoa(cur.id))).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
					view := terminal.View(c, cur.t).Fill()
					if cur.focus {
						view.AutoFocus()
						cur.focus = false
					}
				})
			}
		})
	})
	s.termStatus(c, cur)
}

// termDot is a tab's running light: busy while a process runs under its shell,
// quiet once the shell has exited.
func (s *Shell) termDot(c *ui.Context, x *termSession) {
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	tone := ToneSuccess
	switch {
	case x.connecting:
		tone = ToneMuted
	case x.hx != nil && x.hx.anyExited():
		tone = ToneError
	case x.exited && x.exitCode != 0:
		tone = ToneError
	case x.exited:
		tone = ToneMuted
	case x.hx.agent() != "":
		tone = ToneInfo // the design's agent light: the accent
	case x.busy:
		tone = ToneWarning // and a running command is the warm one
	}
	ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(tone, t.Dark)).Shrink(0)
}

// termTabs is the strip over the terminal: the tabs, ＋ with its menu, the
// engine chip, and maximize / minimize / hide.
func (s *Shell) termTabs(c *ui.Context) {
	d := &s.term
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	ui.Row(c).FillWidth().Height(termBarHeight).Shrink(0).Padding(0, 6).Gap(2).AlignItems(ui.Center).Children(func() {
		for i, x := range d.sessions {
			selected := i == d.active
			ui.Row(c.Key("term-tab:"+strconv.Itoa(x.id))).Height(termTabHeight).MinWidth(0).Shrink(1).AlignItems(ui.Center).Padding(0, 2, 0, 0).
				Radius(Radius().Row).Children(func() {
				tab := ui.ButtonBase(c.Key("term-tab-face:"+strconv.Itoa(x.id))).Height(termTabHeight).MinWidth(0).Shrink(1).Padding(0, 4, 0, 8).Gap(6).
					Radius(Radius().Row).AlignItems(ui.Center).Label(x.label())
				paintRowTint(tab, tokens, selected, Radius().Row)
				tab.Children(func() {
					tabIcon := iconTerminal
					if x.hx.agent() != "" {
						tabIcon = iconSparkles
					}
					ui.Icon(c, tabIcon).Size(14, 14).TextColor(t.TextMuted).Shrink(0)
					weight := WeightMedium
					if selected {
						weight = WeightSemibold
					}
					ui.Text(c, x.label()).FontSize(Typography().BodySmall).FontWeight(weight).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
					if x.hx != nil && len(x.hx.panes) > 1 {
						neutralCountBadge(c, strconv.Itoa(len(x.hx.panes))).PassThrough()
					}
					s.termDot(c, x)
				})
				tip := x.title
				if tip == "" {
					tip = x.dir
				}
				tipped(c, tab, tip)
				if tab.Clicked() {
					s.activate(x.id)
				}
				if tab.DoubleClicked() {
					s.openTextDialog("term-rename", strconv.Itoa(x.id), tNow("Rename Tab"), tNow("Tab name"), x.label())
					s.dialogAction = "Rename"
				}
				session := x
				tab.ContextMenu(func(m *ui.Menu) {
					if m.Item(T(c, "Rename Tab…")).Icon(menuIconOf(iconEdit)).Chosen() {
						s.openTextDialog("term-rename", strconv.Itoa(session.id), tNow("Rename Tab"), tNow("Tab name"), session.label())
						s.dialogAction = "Rename"
					}
					if session.t != nil && m.Item(T(c, "Clear Terminal")).Chosen() {
						if session.hx != nil {
							session.t.Send([]byte{0x0c})
						} else {
							session.t.ClearScreen()
						}
					}
					if m.Item(T(c, "New Terminal in Same Folder")).Icon(menuIconOf(iconFolderOpen)).Chosen() {
						s.newTerminal(session.liveDir())
					}
					if session.hx == nil && m.Item(T(c, "Restart Terminal")).Icon(menuIconOf(iconRefresh)).Chosen() {
						s.askTerminal("restart", session.id)
					}
					m.Separator()
					if m.Item(T(c, "Close Tab")).Icon(menuIconOf(iconClose)).Chosen() {
						s.askTerminal("close", session.id)
					}
				})
				if gorexIconButton(c, k, iconClose, tNowf("Close {0}", x.label()), T(c, "Close tab"), false, 18, 12).Clicked() {
					s.askTerminal("close", x.id)
				}
			})
		}
		plus := gorexIconButton(c, k, iconPlus, T(c, "New terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
		tipped(c, plus, T(c, "New terminal"), tipKeys(acceleratorKeycaps(accel(actNewTerminal))))
		if s.w != nil {
			s.w.hint(plus, actNewTerminal, hintAbove)
		}
		if plus.Clicked() {
			s.newTerminal("")
		}
		s.termSplitButtons(c, k)
		more := gorexIconButton(c, k, iconChevronDown, T(c, "Terminal options"), T(c, "Terminal options"), false, 18, 12)
		more.Menu(func(m *ui.Menu) {
			if m.Item(T(c, "New Terminal")).Icon(menuIconOf(iconTerminal)).Shortcut(ui.Ctrl|ui.Shift, ui.KeyBackquote).Chosen() {
				s.newTerminal("")
			}
			if m.Item(T(c, "New Terminal in Folder…")).Icon(menuIconOf(iconFolderOpen)).Chosen() {
				s.newTerminalInFolder()
			}
			m.Separator()
			if m.Item(T(c, "Split Right")).Icon(menuIconOf(iconSplit)).Shortcut(ui.Super, ui.KeyD).Disabled(!s.canSplit()).Chosen() {
				s.splitTerminal("right")
			}
			if m.Item(T(c, "Split Down")).Icon(menuIconOf(iconSplitDown)).Shortcut(ui.Super|ui.Shift, ui.KeyD).Disabled(!s.canSplit()).Chosen() {
				s.splitTerminal("down")
			}
			m.Separator()
			s.termMenuTabs(c, m)
			if cur := d.cur(); cur != nil {
				if m.Item(T(c, "Rename Tab…")).Icon(menuIconOf(iconEdit)).Chosen() {
					s.openTextDialog("term-rename", strconv.Itoa(cur.id), tNow("Rename Tab"), tNow("Tab name"), cur.label())
					s.dialogAction = "Rename"
				}
				if cur.hx == nil && m.Item(T(c, "Restart Terminal")).Chosen() {
					s.askTerminal("restart", cur.id)
				}
			}
		})
		ui.Spacer(c)
		s.termScriptsButton(c, k)
		if cur := d.cur(); cur != nil && cur.t != nil {
			findBtn := gorexIconButton(c, k, iconSearch, T(c, "Find in terminal"), "", d.find.open, gorexPaneBtn, gorexPaneGlyph)
			tipped(c, findBtn, T(c, "Find in terminal"), tipKeys([]string{"⌘", "F"}))
			if findBtn.Clicked() {
				if d.find.open {
					s.closeTermFind()
				} else {
					s.openTermFind()
				}
			}
		}
		s.termEngineChip(c)
		ui.Box(c).Width(1).Height(16).Shrink(0).Background(tokens.BorderSubtle)
		if d.mode == termMax {
			restore := gorexIconButton(c, k, iconRestore, T(c, "Restore terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
			tipped(c, restore, T(c, "Restore terminal"), tipKeys(acceleratorKeycaps(accel(actMaxTerminal))))
			if restore.Clicked() {
				s.toggleTerminalMax()
			}
		} else {
			maximize := gorexIconButton(c, k, iconZoom, T(c, "Maximize terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
			tipped(c, maximize, T(c, "Maximize terminal"), tipKeys(acceleratorKeycaps(accel(actMaxTerminal))))
			if s.w != nil {
				s.w.hint(maximize, actMaxTerminal, hintAbove)
			}
			if maximize.Clicked() {
				s.toggleTerminalMax()
			}
		}
		minimize := gorexIconButton(c, k, iconChevronDown, T(c, "Minimize terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
		tipped(c, minimize, T(c, "Minimize terminal"), tipKeys(acceleratorKeycaps(accel(actTerminal))))
		if minimize.Clicked() {
			s.setTermMode(termMin)
		}
		if gorexIconButton(c, k, iconClose, T(c, "Hide terminal"), T(c, "Hide terminal — sessions keep running"), false, gorexPaneBtn, gorexPaneGlyph).Clicked() {
			s.hideTerminal()
		}
	})
}

// termEngineChip says whose shell this is: Herdr's workspace, or Solco Git's
// own shell that ends with the app.
func (s *Shell) termEngineChip(c *ui.Context) {
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	d := &s.term
	if cur := d.cur(); cur != nil && cur.hx != nil && d.hws != nil {
		label := "herdr · " + d.hws.label
		chip := ui.Row(c).Height(20).Padding(0, 7).Gap(4).AlignItems(ui.Center).Radius(Radius().Pill).Shrink(1).MinWidth(0).
			Background(tokens.StatusBackground(ToneInfo, t.Dark)).Children(func() {
			ui.Icon(c, iconLayoutBoard).Size(12, 12).TextColor(tokens.StatusColor(ToneInfo, t.Dark)).Shrink(0)
			ui.Text(c, label).FontSize(Typography().Caption).FontWeight(WeightMedium).TextColor(tokens.StatusColor(ToneInfo, t.Dark)).
				SingleLine().Ellipsis("…").MinWidth(0)
		})
		info, _ := s.w.herdrInfo()
		tipped(c, chip, tNowf("Herdr {0} · workspace {1}", info.Version, d.hws.label))
		return
	}
	chip := ui.Row(c).Height(20).Padding(0, 7).Gap(4).AlignItems(ui.Center).Radius(Radius().Pill).Shrink(0).
		Background(tokens.SidebarSelect).Children(func() {
		ui.Icon(c, iconTerminal).Size(12, 12).TextColor(t.TextMuted)
		ui.Text(c, T(c, "Local")).FontSize(Typography().Caption).FontWeight(WeightMedium).TextColor(t.TextMuted).SingleLine()
	})
	tipped(c, chip, T(c, "Local shell · closes with the app"))
}

// termStatus is the line under the terminal: what the tab runs on, and — for a
// local shell — the way to Herdr.
func (s *Shell) termStatus(c *ui.Context, cur *termSession) {
	d := &s.term
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	caption := func(text string) {
		ui.Text(c, text).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
	}
	ui.Row(c).FillWidth().Height(26).Shrink(0).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(tokens.BorderSubtle).Children(func() {
		statusIcon := iconInfo
		if cur != nil && cur.hx != nil && d.hws != nil && !cur.hx.anyExited() {
			statusIcon = iconLayoutBoard
		}
		ui.Icon(c, statusIcon).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
		switch {
		case cur != nil && cur.hx != nil && cur.hx.anyExited():
			caption(T(c, "Disconnected from Herdr"))
			if compactButton(c, T(c, "Reattach")).KeepFocus().Clicked() {
				s.doTerminal("restart", cur.id)
			}
		case cur != nil && cur.hx != nil && d.hws != nil:
			line := tNowf("workspace {0} · {1:tab|tabs} · {2:pane|panes}", d.hws.label, max(d.hws.tabs, len(d.sessions)), max(d.hws.panes, len(d.sessions)))
			if d.hws.created {
				line += " · " + tNow("opened by Solco")
			}
			if d.note != "" {
				line += " · " + d.note
			}
			caption(line)
			ui.Spacer(c)
			caption(T(c, "Sessions keep running when you quit"))
		case cur != nil && cur.exited:
			caption(tNowf("exited {0}", strconv.Itoa(cur.exitCode)))
			if compactButton(c, T(c, "Restart")).KeepFocus().Clicked() {
				if cur.scriptID != "" {
					if sc, ok := s.scriptByID(cur.scriptID); ok {
						s.runScript(sc)
						return
					}
				}
				s.askTerminal("restart", cur.id)
			}
		default:
			note := d.note
			if note == "" && s.w != nil && !s.settings.Workbench.TerminalLocal && s.w.herdr.probed && !s.w.herdr.supported {
				if info, found := s.w.herdrInfo(); found {
					note = tNowf("Herdr {0} is older than Solco Git supports — using the local shell.", info.Version)
				}
			}
			if note != "" {
				caption(note)
			} else {
				caption(T(c, "Local shell · closes with the app."))
			}
			if s.w != nil {
				label := T(c, "Install Herdr to keep sessions…")
				if note != "" {
					label = T(c, "Terminal settings…")
				}
				if compactButton(c, label).KeepFocus().Clicked() {
					s.w.openSettingsAt(settingsPageTerminal)
				}
			}
			if cur != nil && cur.scriptID != "" {
				ui.Spacer(c)
				if cur.busy {
					if compactButton(c, T(c, "Stop")).KeepFocus().Clicked() {
						s.stopScriptSession(cur)
					}
				} else if sc, ok := s.scriptByID(cur.scriptID); ok {
					if compactButton(c, T(c, "Re-run")).KeepFocus().Clicked() {
						s.runScript(sc)
					}
				}
			}
		}
	})
}

// termStrip is the minimized terminal: one line with a chip per tab — a click
// brings the dock back on that tab.
func (s *Shell) termStrip(c *ui.Context) {
	d := &s.term
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	running, agents := 0, 0
	for _, x := range d.sessions {
		switch {
		case x.hx.agent() != "":
			agents++
		case x.busy:
			running++
		}
	}
	ui.Row(c).FillWidth().Height(termStripHeight).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(tokens.BorderSubtle).Children(func() {
		ui.Icon(c, iconTerminal).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, T(c, "Terminal")).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).SingleLine().Shrink(0)
		for _, x := range d.sessions {
			chip := ui.ButtonBase(c.Key("term-chip:"+strconv.Itoa(x.id))).Height(22).MinWidth(0).Shrink(1).Padding(0, 8, 0, 7).Gap(5).
				Radius(Radius().Pill).AlignItems(ui.Center).Background(tokens.SidebarSelect).Label(x.label())
			chip.Children(func() {
				ui.Icon(c, iconTerminal).Size(12, 12).TextColor(t.TextMuted).Shrink(0)
				ui.Text(c, x.label()).FontSize(Typography().Caption).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
				s.termDot(c, x)
			})
			if chip.Clicked() {
				s.activate(x.id)
				s.setTermMode(termDock)
			}
		}
		var counts []string
		if running > 0 {
			counts = append(counts, tNowf("{0} running", running))
		}
		if agents > 0 {
			counts = append(counts, tNowf("{0:agent|agents}", agents))
		}
		if len(counts) > 0 {
			ui.Text(c, strings.Join(counts, " · ")).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0)
		}
		ui.Spacer(c)
		restore := gorexIconButton(c, k, iconChevronUp, T(c, "Restore terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
		tipped(c, restore, T(c, "Restore terminal"), tipKeys(acceleratorKeycaps(accel(actTerminal))))
		if restore.Clicked() {
			s.setTermMode(termDock)
		}
		maximize := gorexIconButton(c, k, iconZoom, T(c, "Maximize terminal"), "", false, gorexPaneBtn, gorexPaneGlyph)
		tipped(c, maximize, T(c, "Maximize terminal"), tipKeys(acceleratorKeycaps(accel(actMaxTerminal))))
		if maximize.Clicked() {
			s.toggleTerminalMax()
		}
		if gorexIconButton(c, k, iconClose, T(c, "Hide terminal"), T(c, "Hide terminal — sessions keep running"), false, gorexPaneBtn, gorexPaneGlyph).Clicked() {
			s.hideTerminal()
		}
	})
}

// newTerminalInFolder asks for a folder and opens a tab there.
func (s *Shell) newTerminalInFolder() {
	if s.w == nil {
		return
	}
	s.w.pickFolders("New Terminal in Folder", "Choose the folder the terminal starts in.", false, func(path string) {
		s.onUI(func() { s.newTerminal(path) })
	})
}

// terminalAsk is the sheet before a running process is ended (Cancel last:
// Enter dismisses safely).
func (s *Shell) terminalAsk(c *ui.Context) {
	d := &s.term
	if d.ask == "" {
		return
	}
	if d.ask == "herdr-ws" {
		open := true
		msg := tNowf("Herdr has no workspace for this folder yet. Create “{0}” in Herdr, or use the local shell.", d.hws.label)
		if ui.AlertDialog(c, &open, tNow("Create a Herdr workspace?"), msg, tNow("Create Workspace"), T(c, "Use Local Shell")) == 0 {
			s.createHerdrWorkspace()
		} else if !open {
			s.declineHerdrWorkspace()
		}
		return
	}
	title, verb := tNow("Close the terminal?"), tNow("Close Terminal")
	if d.ask == "pane" {
		title, verb = tNow("Close the pane?"), tNow("Close Pane")
	}
	if d.ask == "restart" {
		title, verb = tNow("Restart the terminal?"), tNow("Restart Terminal")
	}
	open := true
	msg := tNow("A process is still running in it; ending the terminal ends the process.")
	if d.ask == "pane" {
		msg = tNow("A process is still running in it; closing the pane ends the process.")
	}
	if ui.AlertDialog(c, &open, title, msg, verb, T(c, "Cancel")) == 0 {
		s.doTerminal(d.ask, d.askID)
		return
	}
	if !open {
		d.ask, d.askID, d.askPane = "", 0, ""
	}
}

// termSplitButtons are Split Right / Split Down in the tab strip: for Herdr
// tabs; a local tab has no splits, and says why.
func (s *Shell) termSplitButtons(c *ui.Context, k *gorexColors) {
	for _, b := range []struct {
		icon              *ui.SVG
		label, dir, accel string
	}{
		{iconSplit, T(c, "Split right"), "right", accel(actSplitRight)},
		{iconSplitDown, T(c, "Split down"), "down", accel(actSplitDown)},
	} {
		if !s.canSplit() {
			gorexIconButtonDisabled(c.Key("term-split:"+b.dir), k, b.icon, b.label, T(c, "Splitting needs a Herdr terminal"), gorexPaneBtn, gorexPaneGlyph)
			continue
		}
		btn := gorexIconButton(c.Key("term-split:"+b.dir), k, b.icon, b.label, "", false, gorexPaneBtn, gorexPaneGlyph)
		tipped(c, btn, b.label, tipKeys(acceleratorKeycaps(b.accel)))
		if btn.Clicked() {
			s.splitTerminal(b.dir)
		}
	}
}

// terminalToggle is the title band's button: the terminal's switch — show it,
// hide it — or "Open in Solco" when that is where the terminal lives (disabled,
// with the reason, while Solco is not installed).
func (s *Shell) terminalToggle(c *ui.Context) {
	if s.w != nil {
		s.w.probeHerdr() // throttled; the first frame finds out whether Herdr is there
	}
	k := gorexColorsOf(c.Theme().Dark)
	if s.terminalInSolco() {
		if !s.solcoLink().Available() {
			gorexIconButtonDisabled(c, k, iconTerminal, T(c, "Open terminal in Solco"), T(c, "Solco isn't installed"), gorexIconBtn, gorexIconGlyph)
			return
		}
		if gorexIconButton(c, k, iconTerminal, T(c, "Open terminal in Solco"), T(c, "Open terminal in Solco"), false, gorexIconBtn, gorexIconGlyph).Clicked() {
			s.openTerminal()
		}
		return
	}
	label := tNow("Show terminal")
	if s.term.shown() {
		label = tNow("Hide terminal")
	}
	s.armTermWatch()
	running := s.servicesRunning()
	tip := label
	if running > 0 {
		tip += " · " + tNowf("{0} running", running)
	}
	var btn ui.Element
	ui.Box(c.Key("term-toggle")).Size(gorexIconBtn, gorexIconBtn).Shrink(0).Children(func() {
		btn = gorexIconButton(c, k, iconTerminal, label, "", s.term.shown(), gorexIconBtn, gorexIconGlyph)
		if running > 0 {
			termBadge(c, running)
		}
	})
	tipped(c, btn, tip, tipKeys(acceleratorKeycaps(accel(actTerminal))))
	if s.w != nil {
		s.w.hint(btn, actTerminal, hintBelow)
	}
	if btn.Clicked() {
		if s.term.shown() {
			s.hideTerminal()
		} else {
			s.showTerminal()
		}
	}
}

// termMenuTabs is the ▾ menu's section for a Herdr workspace: its heading and
// its tabs, each with a mark for who made it (Solco) or what runs in it (an
// agent), a click brings the tab up. Local tabs have no such section.
func (s *Shell) termMenuTabs(c *ui.Context, m *ui.Menu) {
	d := &s.term
	if d.hws == nil {
		return
	}
	any := false
	for _, x := range d.sessions {
		if x.hx != nil {
			any = true
		}
	}
	if !any {
		return
	}
	m.Item(tNowf("Herdr · workspace {0}", d.hws.label)).Disabled(true)
	for _, x := range d.sessions {
		if x.hx == nil {
			continue
		}
		icon, tag := iconLayoutBoard, ""
		switch {
		case x.hx.agent() != "":
			icon, tag = iconSparkles, tNow("agent")
		case x.hx.byUs:
			tag = "Solco"
		}
		item := m.Item(x.label()).Icon(menuIconOf(icon))
		if tag != "" {
			item.Trailing(tag)
		}
		if item.Chosen() {
			s.activate(x.id)
		}
	}
	m.Separator()
}
