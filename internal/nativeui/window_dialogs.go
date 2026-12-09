package nativeui

/**
 * [INPUT]: 依赖 window.go 的设置与仓库、window_repositories.go 的仓库管理与移除确认、settings 包的偏好文档、ds_components 的分组行、quick_launch.go 的浮层
 * [OUTPUT]: 对外提供 Window.windowDialogs（窗口级浮层：Settings 偏好面板、移除有草稿/正在运行的仓库前的确认、Quick Launch）、settingsSheet（设计稿的 900×620 卡片：左栏图标行 + New 标签、页标题与说明、底栏 Done ↩；About 页；Repositories 仓库管理、Appearance 外观/侧栏密度/增强对比度、Window 恢复窗口与仓库、Files 富文本预览（仅当应用内嵌了预览页，`webPageShipped`）、Git 自动抓取）
 * [POS]: 不属于任何一个仓库仓库的浮层；偏好写入走 mutateSettings（落盘、广播给每个仓库、必要时重装已读过的仓库的自动抓取计时器）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

// windowDialogs renders the window's own modals over whatever repository is in
// front.
func (w *Window) windowDialogs(c *ui.Context) {
	w.settingsSheet(c)
	w.removeConfirm(c)
	w.quitConfirm(c)
	w.quickLaunchView(c)
}

// settingsPage names the pages of the Settings sheet's left navigation.
type settingsPage int

const (
	settingsPageRepositories settingsPage = iota
	settingsPageAppearance
	settingsPageLanguage
	settingsPageEditor
	settingsPageTerminal
	settingsPageShortcuts
	settingsPageAI
	settingsPageGit
	settingsPageAbout
)

// settingsPages is the navigation, in order: a label per page.
var settingsPages = []struct {
	page  settingsPage
	label string // the English name (also the nav row's identity)
	key   string // its catalog key: what is drawn is tr(c, key)
	icon  *ui.SVG
}{
	{settingsPageRepositories, "Repositories", "settings.nav.repositories", iconFolder},
	{settingsPageAppearance, "Appearance", "settings.nav.appearance", iconSettings},
	{settingsPageLanguage, "Language", "settings.nav.language", iconGlobe},
	{settingsPageEditor, "Editor", "settings.nav.editor", iconEdit},
	{settingsPageTerminal, "Terminal", "settings.nav.terminal", iconTerminal},
	{settingsPageShortcuts, "Shortcuts", "settings.nav.shortcuts", iconKeyboard},
	{settingsPageAI, "AI Commit", "settings.nav.ai", iconSparkles},
	{settingsPageGit, "Window & Git", "settings.nav.gitWindow", iconGit},
	{settingsPageAbout, "About", "settings.nav.about", iconInfo},
}

// settingsSheet is the preferences panel (⌘,): what the app itself offers, in
// the design's sheet — 900 × 620, a left rail of icon rows (AI Commit marked
// New), the page on the right under its title and one line, and a footer with
// Done and its ↩ keycap. A rail picks one page of groups (2026-12-06 S5), so no
// setting is "below the first screen"; the body keeps one height whatever the
// page.
func (w *Window) settingsSheet(c *ui.Context) {
	if !w.settingsOpen {
		return
	}
	cfg := w.settings
	t := c.Theme()
	tokens := designTokens(t.Dark)
	r := designRoles(t.Dark)
	ui.DialogBase(c, &w.settingsOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.4))
		pw, ph := modalBounds(c, 900, 620, 480, 360)
		panel.Label(tr(c, "settings.title")).Width(pw).Height(ph).Radius(14).Background(t.Background).Border(1, tokens.BorderSubtle).Clip()
		panel.Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3))
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			w.settingsNav(c)
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(24, 28).Gap(Spacing().L).Children(func() {
						w.settingsPageHead(c)
						w.settingsPageBody(c, cfg)
					})
				})
				ui.Row(c).FillWidth().Shrink(0).Padding(12, 20).Gap(8).Justify(ui.End).AlignItems(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(tokens.BorderSubtle).Background(r.Raised).Children(func() {
					done := regularPrimaryButton(c, T(c, "Done")).Label(T(c, "Done"))
					done.Gap(8).Children(func() {
						ui.Box(c).Height(18).MinWidth(18).Padding(0, 4).Center().Radius(Radius().Control).Background(ui.RGBA(0, 0, 0, 0.22)).PassThrough().Children(func() {
							ui.Text(c, "↩").FontSize(Typography().Caption).PassThrough()
						})
					})
					if done.Clicked() {
						w.settingsOpen = false
					}
				})
			})
		})
	})
}

// settingsPageHead is the page's title and the one line under it.
func (w *Window) settingsPageHead(c *ui.Context) {
	t := c.Theme()
	title, sub := "", ""
	switch w.settingsPage {
	case settingsPageAppearance:
		title, sub = tr(c, "settings.nav.appearance"), T(c, "Applies to every window.")
	case settingsPageLanguage:
		title, sub = tr(c, "settings.nav.language"), T(c, "The language of menus, buttons and messages. Applies at once; no restart.")
	case settingsPageEditor:
		title, sub = tr(c, "settings.nav.editor"), T(c, "When an edited file is saved, and what language servers add to it.")
	case settingsPageTerminal:
		title, sub = tr(c, "settings.nav.terminal"), T(c, "Where shells run, and whether they outlive the window.")
	case settingsPageShortcuts:
		title, sub = tr(c, "settings.nav.shortcuts"), T(c, "Click a key, then press the new one. Hold ⌘ in the window to see these keys on the buttons they work.")
	case settingsPageAI:
		title, sub = tr(c, "settings.nav.ai"), T(c, "Drafts a commit message from your staged changes. You read it, edit it, and press Commit — it never commits by itself.")
	case settingsPageGit:
		title, sub = tr(c, "settings.nav.gitWindow"), T(c, "How the window comes back, and what Git does for you in the background.")
	case settingsPageAbout:
		title, sub = tr(c, "settings.nav.about"), T(c, "This build of Solco Git, and where your data lives.")
	default:
		title, sub = tr(c, "settings.nav.repositories"), T(c, "Every repository you open stays here, in this order.")
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, title).FontSize(20).FontWeight(WeightBold).Label(title)
		if sub != "" {
			ui.Text(c, sub).FontSize(Typography().Body).TextColor(t.TextMuted)
		}
	})
}

// settingsPageBody is the groups of the open page.
func (w *Window) settingsPageBody(c *ui.Context, cfg settings.Settings) {
	switch w.settingsPage {
	case settingsPageAppearance:
		settingsGroup(c, "",
			row(tr(c, "settings.appearance.theme"), "", func() {
				chosen := appearanceIndex(cfg.General.Appearance)
				if segmentedControl(c, &chosen, tr(c, "settings.appearance.theme.system"), tr(c, "settings.appearance.theme.light"), tr(c, "settings.appearance.theme.dark")).
					Label(tr(c, "settings.appearance.theme")).Changed() {
					w.change(func(v *settings.Settings) { v.General.Appearance = appearanceFromIndex(chosen) })
				}
			}),
			row(tr(c, "settings.appearance.density"), "", func() {
				idx := densityIndex(cfg.General.Density)
				if segmentedControl(c, &idx, tr(c, "settings.appearance.density.compact"), tr(c, "settings.appearance.density.default"), tr(c, "settings.appearance.density.comfortable")).
					Label(tr(c, "settings.appearance.density")).Changed() {
					w.change(func(v *settings.Settings) { v.General.Density = densityFromIndex(idx) })
				}
			}),
			row(tr(c, "settings.appearance.contrast"), "", func() {
				if on, changed := settingSwitch(c, tr(c, "settings.appearance.contrast"), cfg.General.HighContrast); changed {
					w.change(func(v *settings.Settings) { v.General.HighContrast = on })
				}
			}),
			row(tr(c, "settings.appearance.opacity"), "", func() {
				pct := math.Round(cfg.General.EffectiveOpacity() * 100)
				ui.Row(c).AlignItems(ui.Center).Gap(Spacing().M).Children(func() {
					if ui.Slider(c, &pct, 50, 100).Step(1).Width(160).Label(tr(c, "settings.appearance.opacity")).Changed() {
						w.change(func(v *settings.Settings) { v.General.Opacity = pct / 100 })
					}
					ui.Text(c, fmt.Sprintf("%d%%", int(pct))).Width(36).FontSize(Typography().Body).TextColor(c.Theme().TextMuted)
				})
			}),
		)

	case settingsPageLanguage:
		w.languageGroup(c, cfg)

	case settingsPageEditor:
		w.editorGroup(c, cfg)
		w.languageServersGroup(c)

	case settingsPageTerminal:
		w.terminalGroup(c, cfg)

	case settingsPageShortcuts:
		w.shortcutsGroups(c, cfg)

	case settingsPageAI:
		w.aiGroups(c)

	case settingsPageGit:
		settingsGroup(c, T(c, "Window"),
			row(T(c, "Restore window and repositories"), T(c, "Reopens your repositories, on the one you left, at the same place on screen."), func() {
				if on, changed := settingSwitch(c, T(c, "Restore window and repositories"), cfg.General.RestoreWindow); changed {
					w.change(func(v *settings.Settings) { v.General.RestoreWindow = on })
				}
			}),
		)
		settingsGroup(c, T(c, "Git"),
			row(T(c, "Fetch when you return"), T(c, "When you come back to the window and the last fetch is more than ten minutes old, fetches the remote once, quietly. It never merges or pushes."), func() {
				if on, changed := settingSwitch(c, T(c, "Fetch when you return"), !cfg.Workbench.NoFetchOnFocus); changed {
					w.change(func(v *settings.Settings) { v.Workbench.NoFetchOnFocus = !on })
				}
			}),
			row(T(c, "Auto-fetch"), T(c, "Fetches the remote of each repository you have opened this session, quietly, in the background. It never merges or pushes."), func() {
				label := autoFetchLabel(cfg.Workbench.AutoFetchMinutes)
				if selectField(c, &label, autoFetchLabels()).Label(T(c, "Auto-fetch")).Changed() {
					w.change(func(v *settings.Settings) { v.Workbench.AutoFetchMinutes = autoFetchMinutes(label) })
					for _, ws := range w.repositories {
						// Only a repository that was read keeps a timer; the
						// ones never shown stay quiet until their first visit.
						if ws.sh.git != nil && ws.sh.git.root != "" {
							ws.sh.rearmAutoFetch()
						}
					}
				}
			}),
		)

	case settingsPageAbout:
		w.aboutGroup(c)

	default:
		w.repositoriesGroup(c)

	}
}

// settingsNav is the sheet's left column: one row per page, the open one tinted
// the way the sidebar tints its selected row.
func (w *Window) settingsNav(c *ui.Context) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	r := designRoles(t.Dark)
	ui.Column(c).Width(210).Shrink(0).FillHeight().Padding(16, 10).Gap(2).Background(tokens.Sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(tokens.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Height(24).Shrink(0).AlignItems(ui.Center).Padding(0, 8).Children(func() {
			ui.Text(c, strings.ToUpper(T(c, "Settings"))).FontSize(Typography().Micro).FontWeight(WeightSemibold).
				TextColor(t.TextMuted).LetterSpacing(0.6)
		})
		for _, p := range settingsPages {
			selected := w.settingsPage == p.page
			label := tr(c, p.key)
			row := ui.ButtonBase(c.Key("settings-nav:"+p.label)).FillWidth().Height(Controls().RegularHeight).Padding(0, 10).Gap(8).
				Radius(Radius().Row).Justify(ui.Start).AlignItems(ui.Center).Label(label)
			paintRowTint(row, tokens, selected, Radius().Row)
			row.Children(func() {
				weight := WeightMedium
				ink := t.Text
				if selected {
					weight = WeightSemibold
				} else {
					ink = t.TextMuted
				}
				ui.Icon(c, p.icon).Size(16, 16).TextColor(ink).PassThrough()
				ui.Text(c, label).FontSize(Typography().Body).FontWeight(weight).SingleLine().PassThrough()
				if p.page == settingsPageAI {
					ui.Box(c).Height(16).Padding(0, 6).Center().Radius(Radius().Pill).Background(r.AccentSoft).PassThrough().Children(func() {
						ui.Text(c, T(c, "New")).FontSize(Typography().Micro).FontWeight(WeightSemibold).TextColor(r.AccentText).PassThrough()
					})
				}
			})
			if row.Clicked() {
				w.settingsPage = p.page
			}
		}
	})
}

// aboutGroup is Settings → About: what this build is.
func (w *Window) aboutGroup(c *ui.Context) {
	t := c.Theme()
	version := mygo.App.Version()
	if version == "" {
		version = "dev"
	}
	settingsGroup(c, "",
		row(T(c, "Version"), "", func() {
			ui.Text(c, version).FontSize(Typography().Body).Font(gdCodeFont()).TextColor(t.TextMuted).SingleLine()
		}),
		row(T(c, "Your data"), T(c, "Settings, logs and AI keys live on this Mac only; nothing is sent anywhere unless you turn AI Commit on."), func() {}),
	)
}

// languageGroup is Settings → Language: the language the window shows. The
// first choice follows the system; the others fix one. The change is applied at
// once (syncLanguage), and the line under the menu says which language is on.
func (w *Window) languageGroup(c *ui.Context, cfg settings.Settings) {
	shown := c.Locale()
	if shown == "" {
		shown = "en"
	}
	settingsGroup(c, "",
		row(tr(c, "settings.language.display"), tr(c, "settings.language.displayNote"), func() {
			label := languageLabel(c, cfg.General.Language)
			if selectField(c, &label, languageLabels(c)).Label(tr(c, "settings.language.display")).Changed() {
				tag := languageTag(c, label)
				w.change(func(v *settings.Settings) { v.General.Language = tag })
			}
		}),
		row(tr(c, "settings.language.status"), "", func() {
			key := "settings.language.fixed"
			if cfg.General.Language == "" {
				key = "settings.language.following"
			}
			ui.Text(c, tr(c, key, "language", i18n.Autonym(shown))).FontSize(Typography().Body).TextColor(c.Theme().TextMuted)
		}),
	)
}

// terminalGroup is Settings → Terminal: which engine runs the tabs (local
// shells, or Herdr's workspace), what was found of Herdr, how a repository is
// matched to its workspace, and whose terminal Open Terminal (⌃`) is. In Solco
// Git is this app's own terminal; In Solco hands the repository to Solco.
func (w *Window) terminalGroup(c *ui.Context, cfg settings.Settings) {
	w.probeHerdr()
	wb := cfg.Workbench
	inSolco := wb.TerminalInSolco
	note := tNow("Tabs run your login shell in the repository folder. Hiding the terminal keeps them running; closing a tab or quitting ends its processes. Nothing is restored.")
	if inSolco {
		note = tNow("Open Terminal hands the repository to Solco, where Herdr owns the terminal. Solco Git draws no terminal of its own.")
		if !w.solco.Available() {
			note = tNow("Solco isn't installed, so Open Terminal does nothing until you install it or choose In Solco Git.")
		}
	}
	engineNote := tNow("Local shells end with the app. Herdr keeps them: sessions survive quitting, and the same tabs show up in Herdr.")
	info, found := w.herdrInfo()
	state := w.herdr
	herdrNote, herdrPill, tone := tNow("Looking for Herdr…"), "", ToneMuted
	switch {
	case !state.probed:
	case !found:
		herdrNote, herdrPill = tNow("Not installed. Solco Git never installs or updates Herdr."), tNow("Not installed")
	case !state.supported:
		herdrNote = tNowf("Found at {0}, but version {1} is older than the one Solco Git was checked against.", info.Path, info.Version)
		herdrPill, tone = tNowf("Unsupported {0}", info.Version), ToneWarning
	case state.status.Running:
		herdrNote = tNowf("Found at {0} · server running · {1:workspace|workspaces}", info.Path, state.status.Workspaces)
		herdrPill, tone = tNowf("Detected {0}", info.Version), ToneSuccess
	default:
		herdrNote = tNowf("Found at {0} · server not running; it starts when you open the terminal.", info.Path)
		herdrPill, tone = tNowf("Detected {0}", info.Version), ToneSuccess
	}
	settingsGroup(c, "",
		row(T(c, "Engine"), engineNote, func() {
			// Herdr is the default; a Mac without it shows (and gets) Local shell.
			chosen := 0
			if wb.TerminalLocal || (state.probed && !state.supported) {
				chosen = 1
			}
			if segmentedControl(c, &chosen, T(c, "Herdr"), T(c, "Local shell")).Label(T(c, "Engine")).Changed() {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalLocal = chosen == 1 })
			}
		}),
		row(T(c, "Herdr"), herdrNote, func() {
			if herdrPill != "" {
				statusPill(c, herdrPill, tone)
			}
		}),
		row(T(c, "Reuse this repository's workspace"), T(c, "Matched by folder: tabs and panes you open here appear in the Herdr workspace opened in the same folder, and the other way round."), func() {
			if on, changed := settingSwitch(c, T(c, "Reuse this repository's workspace"), !wb.HerdrNoReuse); changed {
				w.change(func(v *settings.Settings) { v.Workbench.HerdrNoReuse = !on })
			}
		}),
		row(T(c, "When there is none"), T(c, "Create a workspace named after the folder, or ask first."), func() {
			chosen := 0
			if wb.HerdrAskFirst {
				chosen = 1
			}
			if segmentedControl(c, &chosen, T(c, "Create"), T(c, "Ask")).Label(T(c, "When there is none")).Changed() {
				w.change(func(v *settings.Settings) { v.Workbench.HerdrAskFirst = chosen == 1 })
			}
		}),
		row(T(c, "Where Open Terminal goes"), note, func() {
			chosen := 0
			if inSolco {
				chosen = 1
			}
			if segmentedControl(c, &chosen, T(c, "In Solco Git"), T(c, "In Solco")).Label(T(c, "Where Open Terminal goes")).Changed() {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalInSolco = chosen == 1 })
			}
		}),
	)
	w.shellGroup(c, wb)
	w.openInTerminalGroup(c, wb)
	w.terminalAppearanceGroup(c, wb)
}

// terminalAppearanceGroup is Settings → Terminal → Appearance: Ghostty theme,
// font family, size, line height, cursor style/blink, Option as Alt and copy on
// select. Every change updates live terminals immediately.
func (w *Window) terminalAppearanceGroup(c *ui.Context, wb settings.WorkbenchSettings) {
	themeVal := terminalThemeDisplay(wb.TerminalTheme)
	sizeChoices := []string{"11", "12", "13", "14", "15", "16", "18", "20"}
	sizeVal := strconv.Itoa(int(effectiveTermFontSize(wb.TerminalFontSize)))
	lhChoices := []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"}
	lhVal := strconv.FormatFloat(effectiveTermLineHeight(wb.TerminalLineHeight), 'f', 1, 64)
	settingsGroup(c, T(c, "Appearance & behavior"),
		row(T(c, "Theme"), T(c, "Color palette for the terminal. Default follows the window appearance with a full 16-color ANSI palette."), func() {
			if selectField(c.Key("term-theme"), &themeVal, terminalThemeChoices()).Width(200).Label(T(c, "Theme")).Changed() {
				next := themeVal
				if next == terminalThemeDefault {
					next = ""
				}
				w.change(func(v *settings.Settings) { v.Workbench.TerminalTheme = next })
			}
		}),
		row(T(c, "Font family"), T(c, "Preferred monospace font. Empty uses the system coding & Nerd Font fallback stack."), func() {
			w.deferredText(c, "term-font", wb.TerminalFontFamily, false, 200, T(c, "Font family"), "SF Mono, Menlo", func(value string) {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalFontFamily = strings.TrimSpace(value) })
			})
		}),
		row(T(c, "Font size"), T(c, "Text size in points (⌘+ / ⌘- / ⌘0 also zooms)."), func() {
			if selectField(c.Key("term-font-size"), &sizeVal, sizeChoices).Width(100).Label(T(c, "Font size")).Changed() {
				if n, err := strconv.Atoi(sizeVal); err == nil {
					w.change(func(v *settings.Settings) { v.Workbench.TerminalFontSize = float64(n) })
				}
			}
		}),
		row(T(c, "Line height"), T(c, "Vertical spacing multiplier between terminal rows."), func() {
			if selectField(c.Key("term-line-height"), &lhVal, lhChoices).Width(100).Label(T(c, "Line height")).Changed() {
				if f, err := strconv.ParseFloat(lhVal, 64); err == nil {
					w.change(func(v *settings.Settings) { v.Workbench.TerminalLineHeight = f })
				}
			}
		}),
		row(T(c, "Cursor"), T(c, "Default cursor shape for new tabs."), func() {
			chosen := 0
			switch wb.TerminalCursorStyle {
			case "bar":
				chosen = 1
			case "underline":
				chosen = 2
			}
			if segmentedControl(c, &chosen, T(c, "Block"), T(c, "Bar"), T(c, "Underline")).Label(T(c, "Cursor")).Changed() {
				styles := []string{"", "bar", "underline"}
				w.change(func(v *settings.Settings) { v.Workbench.TerminalCursorStyle = styles[chosen] })
			}
		}),
		row(T(c, "Blinking cursor"), T(c, "Blink the cursor while the terminal has focus."), func() {
			if on, changed := settingSwitch(c, T(c, "Blinking cursor"), !wb.TerminalNoBlink); changed {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalNoBlink = !on })
			}
		}),
		row(T(c, "Option as Alt"), T(c, "Send macOS Option as Meta/Alt for terminal editors and readline shortcuts."), func() {
			if on, changed := settingSwitch(c, T(c, "Option as Alt"), wb.TerminalOptionAsAlt); changed {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalOptionAsAlt = on })
			}
		}),
		row(T(c, "Copy on select"), T(c, "Automatically copy selected terminal text to the clipboard."), func() {
			if on, changed := settingSwitch(c, T(c, "Copy on select"), wb.TerminalCopyOnSelect); changed {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalCopyOnSelect = on })
			}
		}),
	)
}

// shellGroup is the shell new terminal tabs run and where they start. An empty
// shell is the login shell; one that is not an executable file is not kept.
func (w *Window) shellGroup(c *ui.Context, wb settings.WorkbenchSettings) {
	def := os.Getenv("SHELL")
	if def == "" {
		def = "/bin/zsh"
	}
	shellNote := T(c, "Used by the local engine and for new Herdr tabs. Empty runs your login shell. Applies to new tabs.")
	if w.shellErr != "" {
		shellNote = w.shellErr
	}
	settingsGroup(c, T(c, "Shell"),
		row(T(c, "Shell"), shellNote, func() {
			w.deferredText(c, "shell-path", wb.ShellPath, false, 220, T(c, "Shell"), def, func(value string) {
				if value != "" && !executableFile(value) {
					w.shellErr = tNowf("“{0}” is not an executable file.", value)
					return
				}
				w.shellErr = ""
				w.change(func(v *settings.Settings) { v.Workbench.ShellPath = value })
			})
		}),
		row(T(c, "Start in"), T(c, "Where a new tab starts when you did not pick a folder."), func() {
			chosen := 0
			if wb.ShellStartLast {
				chosen = 1
			}
			if segmentedControl(c, &chosen, T(c, "Repository root"), T(c, "Last folder")).Label(T(c, "Start in")).Changed() {
				w.change(func(v *settings.Settings) { v.Workbench.ShellStartLast = chosen == 1 })
			}
		}),
	)
}

// openInTerminalGroup is Settings → Terminal → Open in…: the terminal app the
// Open in… menu offers (this app's own terminal is not affected).
func (w *Window) openInTerminalGroup(c *ui.Context, wb settings.WorkbenchSettings) {
	terminals, _ := installedOpenInApps()
	settingsGroup(c, T(c, "Open in…"),
		w.openInAppRow(c, "open-in-terminal", T(c, "Terminal app"),
			T(c, "The terminal the Open in… menu opens the repository in. System default is macOS's Terminal."),
			T(c, "System default"), terminals, wb.OpenInTerminal,
			func(v *settings.Settings, app string) { v.Workbench.OpenInTerminal = app }),
	)
}

// openInAppRow is one "which app" choice: the automatic entry, then what is
// installed. A stored name that is no longer installed shows as automatic.
func (w *Window) openInAppRow(c *ui.Context, key, title, note, auto string, installed []string, stored string, set func(*settings.Settings, string)) settingsRow {
	return row(title, note, func() {
		shown := auto
		if slices.Contains(installed, stored) {
			shown = stored
		}
		if selectField(c.Key(key), &shown, append([]string{auto}, installed...)).Width(200).Label(title).Changed() {
			app := shown
			if app == auto {
				app = ""
			}
			w.change(func(v *settings.Settings) { set(v, app) })
		}
	})
}

// executableFile is whether path is an absolute path to a file that can run.
func executableFile(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0
}

// editorGroup is Settings → Editor: when an edited file is written, and the
// editor the Open in… menu offers first.
func (w *Window) editorGroup(c *ui.Context, cfg settings.Settings) {
	_, editors := installedOpenInApps()
	settingsGroup(c, "",
		w.openInAppRow(c, "open-in-editor", T(c, "Open in… editor"),
			T(c, "The editor the Open in… menu opens the repository in. Automatic is the first one found on this Mac."),
			T(c, "Automatic"), editors, cfg.Workbench.OpenInEditor,
			func(v *settings.Settings, app string) { v.Workbench.OpenInEditor = app }),
		row(T(c, "Auto-save"), T(c, "Writes the open file one second after you stop typing. Never while a Git operation is running; off, ⌘S is the only way."), func() {
			if on, changed := settingSwitch(c, T(c, "Auto-save"), cfg.Workbench.AutoSave); changed {
				w.change(func(v *settings.Settings) { v.Workbench.AutoSave = on })
			}
		}),
		row(T(c, "Format on save"), T(c, "Formats the file through its language server before ⌘S and Save write it. A server that is slow or fails never stops the save."), func() {
			if on, changed := settingSwitch(c, T(c, "Format on save"), cfg.Workbench.FormatOnSave); changed {
				w.change(func(v *settings.Settings) { v.Workbench.FormatOnSave = on })
			}
		}),
	)
}

// languageServersGroup is Settings → Language servers: what Solco Git found
// on this Mac. It installs nothing; a language with no server just has no
// problems, hover or go to definition.
func (w *Window) languageServersGroup(c *ui.Context) {
	var rows []settingsRow
	for _, d := range w.servers.list() {
		rows = append(rows, row(d.Spec.Name, languageServerNote(d), func() {
			if d.Command != nil {
				statusPill(c, T(c, "Found"), ToneSuccess)
			} else {
				statusPill(c, T(c, "Not installed"), ToneMuted)
			}
		}))
	}
	settingsGroup(c, T(c, "Language servers"), rows...)
}

// change writes one preference.
func (w *Window) change(edit func(*settings.Settings)) {
	prevAppearance := w.settings.General.Appearance
	prevOpacity := w.settings.General.EffectiveOpacity()
	prevLanguage := w.settings.General.Language
	prevWB := w.settings.Workbench
	updated, err := w.mutateSettings(func(cfg *settings.Settings) error {
		edit(cfg)
		return nil
	})
	if err == nil {
		if updated.General.Appearance != prevAppearance {
			w.syncThemeSource()
		}
		if updated.General.EffectiveOpacity() != prevOpacity {
			w.syncWindowOpacity()
		}
		if updated.General.Language != prevLanguage {
			w.syncLanguage()
		}
		ub := updated.Workbench
		if ub.TerminalTheme != prevWB.TerminalTheme ||
			ub.TerminalFontFamily != prevWB.TerminalFontFamily ||
			ub.TerminalFontSize != prevWB.TerminalFontSize ||
			ub.TerminalLineHeight != prevWB.TerminalLineHeight ||
			ub.TerminalCopyOnSelect != prevWB.TerminalCopyOnSelect {
			w.syncTerminalsOptions()
		}
	}
}

// densityIndex and densityFromIndex map the density preference onto its
// segmented control: "" and "default" are the middle one.
func densityIndex(value string) int {
	switch value {
	case "compact":
		return 0
	case "comfortable":
		return 2
	}
	return 1
}

func densityFromIndex(index int) string {
	switch index {
	case 0:
		return "compact"
	case 2:
		return "comfortable"
	}
	return "default"
}

// autoFetchMinutes is the cadence a menu label stands for; unknown means off.
func autoFetchMinutes(label string) int {
	for _, choice := range autoFetchChoices {
		if tNow(choice.label) == label {
			return choice.minutes
		}
	}
	return 0
}
