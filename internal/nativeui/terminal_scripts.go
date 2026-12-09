package nativeui

/**
 * [INPUT]: internal/scripts（Discover 嵌套工作区脚本嗅探）、terminal_drawer.go 的会话生命周期、terminal_herdr.go 的 Herdr 标签创建
 * [OUTPUT]: termScriptsState、ensureScripts（异步扫描+15s缓存）、runScript/stopScriptSession/restartScript/stopAllScripts、termScriptsButton（标签栏入口+运行计数）、termScriptsRail（可折叠脚本侧栏：模糊搜索、运行中置顶区、多目录分组折叠、一键启动/停止/重启/跳转标签）
 * [POS]: 集成在终端抽屉内的工作区脚本启动器；所有脚本都在真实交互终端标签中运行，兼容本地 shell 与 Herdr 双引擎
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/herdr"
	"github.com/thewei/solco-git/internal/scripts"
)

const (
	termScriptsTTL       = 15 * time.Second
	termScriptsRailWidth = float32(256)
)

type termScriptsState struct {
	ws       scripts.Workspace
	loadedAt time.Time
	loading  bool
	loaded   bool
}

// ensureScripts refreshes the cached workspace script discovery off the UI
// thread when empty, stale, or forced.
func (s *Shell) ensureScripts(force bool) {
	st := &s.term.scripts
	if s.dir == "" || st.loading {
		return
	}
	if !force && st.loaded && timeNow().Sub(st.loadedAt) < termScriptsTTL && st.ws.Root == s.dir {
		return
	}
	st.loading = true
	root := s.dir
	var found scripts.Workspace
	s.pollAsync(func(_ context.Context) {
		found = scripts.Discover(root)
	}, func() {
		st.loading = false
		if s.dir != root {
			return
		}
		st.ws = found
		st.loaded = true
		st.loadedAt = timeNow()
	})
}

func (s *Shell) sessionForScript(scriptID string) *termSession {
	if scriptID == "" {
		return nil
	}
	for _, x := range s.term.sessions {
		if !x.closed && x.scriptID == scriptID {
			return x
		}
	}
	return nil
}

func (s *Shell) scriptByID(scriptID string) (scripts.Script, bool) {
	for _, g := range s.term.scripts.ws.Groups {
		for _, sc := range g.Scripts {
			if sc.ID == scriptID {
				return sc, true
			}
		}
	}
	return scripts.Script{}, false
}

func (s *Shell) runningScriptSessions() []*termSession {
	var out []*termSession
	for _, x := range s.term.sessions {
		if !x.closed && x.scriptID != "" && x.busy && !x.exited {
			out = append(out, x)
		}
	}
	return out
}

// runScript launches sc in a dedicated terminal tab in sc.Dir (or reuses an
// idle/exited tab for the same script; if already running, jumps straight to
// that tab). Works in both Local shell and Herdr modes.
func (s *Shell) runScript(sc scripts.Script) {
	if sc.Command == "" {
		return
	}
	d := &s.term
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	cmdLine := sc.Command + "\n"
	if existing := s.sessionForScript(sc.ID); existing != nil {
		s.activate(existing.id)
		if existing.busy && !existing.exited {
			return // already running: focus its live output
		}
		if existing.exited {
			existing.pendingCmd = cmdLine
			if existing.hx != nil {
				s.reattachHerdr(existing)
			} else {
				s.startSession(existing)
			}
			existing.busy = true
			d.busyAt = time.Time{}
			return
		}
		if existing.t != nil {
			existing.t.Send([]byte(cmdLine))
			existing.busy = true
			d.busyAt = time.Time{}
			return
		}
	}
	label := sc.TabLabel()
	if s.herdrWanted() && d.hws != nil {
		s.newHerdrScriptTerminal(sc, label, cmdLine)
		return
	}
	s.newLocalScriptTerminal(sc, label, cmdLine)
}

func (s *Shell) newLocalScriptTerminal(sc scripts.Script, label, cmdLine string) {
	d := &s.term
	x := &termSession{
		id:         d.nextID + 1,
		dir:        sc.Dir,
		base:       label,
		name:       label,
		scriptID:   sc.ID,
		pendingCmd: cmdLine,
	}
	d.nextID = x.id
	d.sessions = append(d.sessions, x)
	d.active = len(d.sessions) - 1
	s.startSession(x)
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	x.busy = true
	x.focus = true
	d.busyAt = time.Time{}
}

func (s *Shell) newHerdrScriptTerminal(sc scripts.Script, label, cmdLine string) {
	d := &s.term
	x := &termSession{
		id:         d.nextID + 1,
		dir:        sc.Dir,
		base:       label,
		scriptID:   sc.ID,
		connecting: true,
		pendingCmd: cmdLine,
	}
	d.nextID = x.id
	d.sessions = append(d.sessions, x)
	d.active = len(d.sessions) - 1
	if d.mode == termHidden || d.mode == termMin {
		s.setTermMode(termDock)
	}
	x.focus = true
	ws, env := d.hws.id, s.herdrEnv()
	var (
		tab  herdr.Tab
		pane herdr.Pane
		err  error
	)
	s.herdrAsync(func(ctx context.Context) {
		var c *herdr.Client
		if c, err = s.w.herdrClient(ctx); err == nil {
			tab, pane, err = c.CreateTab(ctx, ws, sc.Dir, label, env...)
		}
	}, func() {
		if x.closed || !s.hasSession(x) {
			return
		}
		x.connecting = false
		if err != nil {
			slog.Warn("herdr script tab failed", "err_class", errClass(err))
			d.note = tNow("Herdr isn't available — using the local shell.")
			s.startSession(x)
			return
		}
		x.hx = herdrTabOf(tab, []herdr.Pane{pane})
		x.hx.byUs = true
		x.base = tab.Label
		s.attachHerdr(x)
		x.busy = true
		d.busyAt = time.Time{}
	})
}

// stopScriptSession sends Ctrl+C (ETX) to interrupt the running script.
func (s *Shell) stopScriptSession(x *termSession) {
	if x == nil || x.closed {
		return
	}
	if x.t != nil {
		x.t.Send([]byte{0x03})
	} else if x.hx != nil && x.hx.ap() != nil && s.w != nil {
		paneID := x.hx.ap().id
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if c, err := s.w.herdrClient(ctx); err == nil {
				_ = c.SendText(ctx, paneID, "\x03")
			}
		}()
	}
	s.term.busyAt = time.Time{}
}

// restartScript stops a running script tab and re-runs its command in the same
// tab after a brief settle pause.
func (s *Shell) restartScript(sc scripts.Script) {
	existing := s.sessionForScript(sc.ID)
	if existing == nil || !existing.busy || existing.exited {
		s.runScript(sc)
		return
	}
	s.activate(existing.id)
	s.stopScriptSession(existing)
	cmdLine := sc.Command + "\n"
	gen := existing.gen
	go func() {
		time.Sleep(180 * time.Millisecond)
		s.applyOnUI(func() {
			if existing.closed || existing.gen != gen || existing.t == nil {
				return
			}
			existing.t.Send([]byte(cmdLine))
			existing.busy = true
			s.term.busyAt = time.Time{}
		})
	}()
}

func (s *Shell) stopAllScripts() {
	for _, x := range s.runningScriptSessions() {
		s.stopScriptSession(x)
	}
}

// termScriptsButton is the Scripts toggle pill in the terminal tab strip.
func (s *Shell) termScriptsButton(c *ui.Context, k *gorexColors) {
	s.ensureScripts(false)
	d := &s.term
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	running := len(s.runningScriptSessions())
	total := d.scripts.ws.Total

	btn := ui.ButtonBase(c.Key("term-scripts-btn")).Height(24).Padding(0, 7).Gap(5).
		Radius(Radius().Row).AlignItems(ui.Center).Shrink(0).Label(T(c, "Scripts"))
	gorexToggleFace(btn, k, d.scriptsOpen)
	btn.Children(func() {
		glyphCol := k.iconMuted
		if d.scriptsOpen || running > 0 {
			glyphCol = tokens.StatusColor(ToneWarning, t.Dark)
			if running == 0 {
				glyphCol = k.text
			}
		}
		ui.Icon(c, iconPlay).Size(11, 11).TextColor(glyphCol).Shrink(0).PassThrough()
		ui.Text(c, T(c, "Scripts")).FontSize(Typography().Caption).FontWeight(WeightMedium).
			TextColor(t.Text).SingleLine().PassThrough()
		if running > 0 {
			ui.Row(c).Height(16).Padding(0, 5).Radius(Radius().Pill).AlignItems(ui.Center).
				Background(tokens.StatusBackground(ToneWarning, t.Dark)).PassThrough().Children(func() {
				ui.Text(c, strconv.Itoa(running)).FontSize(Typography().Micro).FontWeight(WeightSemibold).
					TextColor(tokens.StatusColor(ToneWarning, t.Dark)).SingleLine().PassThrough()
			})
		} else if total > 0 {
			neutralCountBadge(c, strconv.Itoa(total)).PassThrough()
		}
	})
	tip := T(c, "Workspace scripts")
	if total > 0 {
		tip = tNowf("Workspace scripts ({0})", total)
	}
	tipped(c, btn, tip)
	if btn.Clicked() {
		d.scriptsOpen = !d.scriptsOpen
		if d.scriptsOpen {
			s.ensureScripts(false)
		}
	}
}

// termScriptsRail is the collapsible workspace-scripts panel docked on the
// left side of the terminal body.
func (s *Shell) termScriptsRail(c *ui.Context) {
	d := &s.term
	if !d.scriptsOpen {
		return
	}
	s.ensureScripts(false)
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	running := s.runningScriptSessions()

	ui.Column(c.Key("term-scripts-rail")).Width(termScriptsRailWidth).FillHeight().Shrink(0).MinHeight(0).
		BorderWidth(0, 1, 0, 0).BorderColor(tokens.BorderSubtle).Children(func() {
		// Search + Refresh + Stop All bar
		ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 8).Gap(4).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tokens.BorderSubtle).Children(func() {
			searchField(c.Key("term-scripts-filter"), &d.scriptsFilter).Grow(1).MinWidth(0).
				Label(T(c, "Filter scripts")).Placeholder(T(c, "Filter scripts…"))
			if gorexIconButton(c, k, iconRefresh, T(c, "Refresh scripts"), T(c, "Rescan workspace scripts"), false, 22, 12).Clicked() {
				s.ensureScripts(true)
			}
			if len(running) > 0 {
				if gorexIconButton(c, k, iconSquare, T(c, "Stop all scripts"), T(c, "Stop all running scripts"), false, 22, 11).Clicked() {
					s.stopAllScripts()
				}
			}
		})

		// Scrollable body
		ui.Scroll(c.Key("term-scripts-scroll")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(6, 6).Gap(4).Children(func() {
				// Pinned RUNNING section
				if len(running) > 0 {
					ui.Row(c).FillWidth().Height(20).Padding(0, 4).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, T(c, "RUNNING")).FontSize(Typography().Micro).FontWeight(WeightSemibold).
							TextColor(tokens.StatusColor(ToneWarning, t.Dark)).SingleLine()
						ui.Text(c, strconv.Itoa(len(running))).FontSize(Typography().Micro).TextColor(t.TextMuted).SingleLine()
					})
					for _, x := range running {
						sess := x
						sc, hasSc := s.scriptByID(sess.scriptID)
						ui.Row(c.Key("script-run:"+strconv.Itoa(sess.id))).FillWidth().Height(26).
							Padding(0, 4, 0, 6).Gap(5).AlignItems(ui.Center).Radius(Radius().Row).Children(func() {
							face := ui.ButtonBase(c.Key("script-run-face:"+strconv.Itoa(sess.id))).Grow(1).MinWidth(0).Height(24).
								Padding(0, 4).Gap(6).Radius(Radius().Row).AlignItems(ui.Center).Justify(ui.Start).Label(sess.label())
							paintRowTint(face, tokens, d.cur() == sess, Radius().Row)
							face.Children(func() {
								ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(ToneWarning, t.Dark)).Shrink(0)
								ui.Text(c, sess.label()).FontSize(Typography().Caption).FontWeight(WeightMedium).
									SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
							})
							if face.Clicked() {
								s.activate(sess.id)
							}
							if hasSc {
								if gorexIconButton(c, k, iconRefresh, T(c, "Restart script"), T(c, "Restart script"), false, 20, 11).Clicked() {
									s.restartScript(sc)
								}
							}
							if gorexIconButton(c, k, iconSquare, T(c, "Stop script"), T(c, "Stop script (Ctrl+C)"), false, 20, 10).Clicked() {
								s.stopScriptSession(sess)
							}
						})
					}
					ui.Divider(c)
				}

				if d.scripts.loading && !d.scripts.loaded {
					ui.Row(c).FillWidth().Padding(8, 6).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Spinner(c).Size(12, 12)
						ui.Text(c, T(c, "Scanning workspace…")).FontSize(Typography().Caption).TextColor(t.TextMuted)
					})
					return
				}

				q := strings.ToLower(strings.TrimSpace(d.scriptsFilter))
				groups := d.scripts.ws.Groups
				multiGroup := len(groups) > 1
				matchedTotal := 0

				for _, g := range groups {
					filtered := filterGroupScripts(g, q)
					if len(filtered) == 0 {
						continue
					}
					matchedTotal += len(filtered)
					collapsed := q == "" && d.scriptsCollapsed != nil && d.scriptsCollapsed[g.RelDir]

					if multiGroup {
						chev := iconChevronDown
						if collapsed {
							chev = iconChevronRight
						}
						hdr := ui.ButtonBase(c.Key("script-grp:"+g.RelDir)).FillWidth().Height(24).
							Padding(0, 4).Gap(5).Radius(Radius().Row).AlignItems(ui.Center).Justify(ui.Start).Label(g.DisplayName())
						paintRowTint(hdr, tokens, false, Radius().Row)
						hdr.Children(func() {
							ui.Icon(c, chev).Size(11, 11).TextColor(t.TextMuted).Shrink(0).PassThrough()
							ui.Icon(c, iconFolder).Size(12, 12).TextColor(t.TextMuted).Shrink(0).PassThrough()
							ui.Text(c, g.DisplayName()).FontSize(Typography().Caption).FontWeight(WeightSemibold).
								TextColor(t.Text).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
							if g.PackageName != "" && g.PackageName != g.DisplayName() {
								ui.Text(c, g.PackageName).FontSize(Typography().Micro).TextColor(t.TextMuted).
									SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).PassThrough()
							}
							ui.Spacer(c)
							ui.Text(c, strconv.Itoa(len(filtered))).FontSize(Typography().Micro).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
						})
						if hdr.Clicked() {
							if d.scriptsCollapsed == nil {
								d.scriptsCollapsed = map[string]bool{}
							}
							d.scriptsCollapsed[g.RelDir] = !d.scriptsCollapsed[g.RelDir]
						}
					} else {
						// Single root directory: compact non-collapsible source subtitle
						sub := g.DisplayName()
						if g.Runner != "" {
							sub = g.Runner
						}
						if g.PackageName != "" {
							sub = g.PackageName + " · " + sub
						}
						ui.Row(c).FillWidth().Height(20).Padding(0, 6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, sub).FontSize(Typography().Micro).FontWeight(WeightMedium).
								TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
							ui.Spacer(c)
							ui.Text(c, strconv.Itoa(len(filtered))).FontSize(Typography().Micro).TextColor(t.TextMuted).SingleLine().Shrink(0)
						})
					}

					if collapsed {
						continue
					}

					for _, sc := range filtered {
						s.termScriptRow(c, k, tokens, sc, multiGroup)
					}
				}

				if matchedTotal == 0 {
					msg := T(c, "No scripts found in this workspace.")
					if q != "" {
						msg = T(c, "No matching scripts")
					}
					ui.Text(c, msg).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(10, 6)
				}
			})
		})
	})
}

func (s *Shell) termScriptRow(c *ui.Context, k *gorexColors, tokens DesignTokens, sc scripts.Script, indented bool) {
	t := c.Theme()
	sess := s.sessionForScript(sc.ID)
	isRunning := sess != nil && sess.busy && !sess.exited
	leftPad := float32(6)
	if indented {
		leftPad = 18
	}
	tip := sc.Command
	if sc.Body != "" {
		tip += "  —  " + sc.Body
	}
	ui.Row(c.Key("script-item:"+sc.ID)).FillWidth().Height(26).Padding(0, 2, 0, leftPad).Gap(4).AlignItems(ui.Center).Children(func() {
		face := ui.ButtonBase(c.Key("script-face:"+sc.ID)).Grow(1).MinWidth(0).Height(24).
			Padding(0, 6).Gap(6).Radius(Radius().Row).AlignItems(ui.Center).Justify(ui.Start).Label(sc.Name)
		paintRowTint(face, tokens, sess != nil && s.term.cur() == sess, Radius().Row)
		face.Children(func() {
			switch {
			case isRunning:
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(ToneWarning, t.Dark)).Shrink(0)
			case sess != nil && sess.exited && sess.exitCode != 0:
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(ToneError, t.Dark)).Shrink(0)
			case sess != nil && sess.exited:
				ui.Box(c).Size(6, 6).Radius(Radius().Pill).Background(tokens.StatusColor(ToneSuccess, t.Dark)).Shrink(0)
			default:
				// Not the play triangle: that is the Run button at the row's
				// right edge, and two of them read as two ways to start.
				ui.Icon(c, iconTerminal).Size(11, 11).TextColor(t.TextMuted).Shrink(0).PassThrough()
			}
			ui.Text(c, sc.Name).FontSize(Typography().Caption).FontWeight(WeightMedium).
				TextColor(t.Text).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
			if sc.Source != "package.json" {
				ui.Spacer(c)
				ui.Text(c, sc.Source).FontSize(Typography().Micro).TextColor(t.TextMuted).SingleLine().Shrink(0).PassThrough()
			}
		})
		tipped(c, face, tip)
		if face.Clicked() {
			s.runScript(sc)
		}
		if isRunning {
			if gorexIconButton(c, k, iconSquare, tNowf("Stop {0}", sc.Name), T(c, "Stop script (Ctrl+C)"), false, 20, 10).Clicked() {
				s.stopScriptSession(sess)
			}
		} else {
			if gorexIconButton(c, k, iconPlay, tNowf("Run {0}", sc.Name), tip, false, 20, 10).Clicked() {
				s.runScript(sc)
			}
		}
	})
}

func filterGroupScripts(g scripts.Group, q string) []scripts.Script {
	if q == "" {
		return g.Scripts
	}
	dirMatch := strings.Contains(strings.ToLower(g.DisplayName()), q) ||
		strings.Contains(strings.ToLower(g.PackageName), q)
	if dirMatch {
		return g.Scripts
	}
	var out []scripts.Script
	for _, sc := range g.Scripts {
		if strings.Contains(strings.ToLower(sc.Name), q) ||
			strings.Contains(strings.ToLower(sc.Command), q) ||
			strings.Contains(strings.ToLower(sc.Body), q) ||
			strings.Contains(strings.ToLower(sc.Source), q) {
			out = append(out, sc)
		}
	}
	return out
}
