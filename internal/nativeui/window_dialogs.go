package nativeui

/**
 * [INPUT]: 依赖 window.go 的设置与仓库、window_repositories.go 的仓库管理与移除确认、settings 包的偏好文档、ds_components 的分组行、quick_launch.go 的浮层
 * [OUTPUT]: 对外提供 Window.windowDialogs（窗口级浮层：Settings 偏好面板、移除有草稿/正在运行的仓库前的确认、Quick Launch）、settingsSheet（Repositories 仓库管理、Appearance 外观/侧栏密度/增强对比度、Window 恢复窗口与仓库、Files 富文本预览（仅当应用内嵌了预览页，`webPageShipped`）、Git 自动抓取）
 * [POS]: 不属于任何一个仓库仓库的浮层；偏好写入走 mutateSettings（落盘、广播给每个仓库、必要时重装已读过的仓库的自动抓取计时器）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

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
	settingsPageAI
	settingsPageGit
)

// settingsPages is the navigation, in order: a label per page.
var settingsPages = []struct {
	page  settingsPage
	label string // the English name (also the nav row's identity)
	key   string // its catalog key: what is drawn is tr(c, key)
}{
	{settingsPageRepositories, "Repositories", "settings.nav.repositories"},
	{settingsPageAppearance, "Appearance", "settings.nav.appearance"},
	{settingsPageLanguage, "Language", "settings.nav.language"},
	{settingsPageEditor, "Editor", "settings.nav.editor"},
	{settingsPageTerminal, "Terminal", "settings.nav.terminal"},
	{settingsPageAI, "AI Commit", "settings.nav.ai"},
	{settingsPageGit, "Window & Git", "settings.nav.gitWindow"},
}

// settingsSheet is the preferences panel (⌘,): what the app itself offers.
// A left navigation picks one page of groups (2026-12-06 S5), so no setting is
// "below the first screen"; the body keeps one height whatever the page.
func (w *Window) settingsSheet(c *ui.Context) {
	if !w.settingsOpen {
		return
	}
	cfg := w.settings
	ui.Modal(c, &w.settingsOpen, func() {
		windowW, windowH := c.Size()
		wCol := float32(700)
		if windowW > 0 {
			wCol = min(wCol, max(windowW-64, 400))
		}
		maxH := float32(520)
		if windowH > 0 {
			maxH = clampF(windowH-180, 260, 720)
		}
		ui.Column(c).Width(wCol).MaxWidth(740).Gap(Spacing().L).Children(func() {
			modalTitle(c, tr(c, "settings.title"))
			ui.Row(c).FillWidth().Height(maxH).Gap(Spacing().L).AlignItems(ui.Stretch).Children(func() {
				w.settingsNav(c)
				ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(Spacing().L).Children(func() {
						switch w.settingsPage {
						case settingsPageAppearance:
							settingsGroup(c, tr(c, "settings.appearance.title"),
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

						default:
							w.repositoriesGroup(c)

						}
					})
				})
			})
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if regularPrimaryButton(c, T(c, "Done")).Clicked() {
					w.settingsOpen = false
				}
			})
		})
	})
}

// settingsNav is the sheet's left column: one row per page, the open one tinted
// the way the sidebar tints its selected row.
func (w *Window) settingsNav(c *ui.Context) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	ui.Column(c).Width(150).Shrink(0).Gap(2).Children(func() {
		for _, p := range settingsPages {
			selected := w.settingsPage == p.page
			label := tr(c, p.key)
			row := ui.ButtonBase(c.Key("settings-nav:"+p.label)).FillWidth().Height(Controls().RegularHeight).Padding(0, 10).
				Radius(Radius().Row).Justify(ui.Start).AlignItems(ui.Center).Label(label)
			if tint, ok := rowTint(tokens, selected, row.Hovered()); ok {
				row.Background(tint)
			}
			row.Children(func() {
				weight := WeightMedium
				if selected {
					weight = WeightSemibold
				}
				ui.Text(c, label).FontSize(Typography().Body).FontWeight(weight).SingleLine().PassThrough()
			})
			if row.Clicked() {
				w.settingsPage = p.page
			}
		}
	})
}

// languageGroup is Settings → Language: the language the window shows. The
// first choice follows the system; the others fix one. The change is applied at
// once (syncLanguage), and the line under the menu says which language is on.
func (w *Window) languageGroup(c *ui.Context, cfg settings.Settings) {
	shown := c.Locale()
	if shown == "" {
		shown = "en"
	}
	settingsGroup(c, tr(c, "settings.language.title"),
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
	settingsGroup(c, T(c, "Terminal"),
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
			w.deferredText(c, "shell-path", wb.ShellPath, false, 220, T(c, "Shell path"), def, func(value string) {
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

// executableFile is whether path is an absolute path to a file that can run.
func executableFile(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0
}

// editorGroup is Settings → Editor: when an edited file is written.
func (w *Window) editorGroup(c *ui.Context, cfg settings.Settings) {
	settingsGroup(c, T(c, "Editor"),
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
