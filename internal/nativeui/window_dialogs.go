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
	settingsPageEditor
	settingsPageTerminal
	settingsPageGit
)

// settingsPages is the navigation, in order: a label per page.
var settingsPages = []struct {
	page  settingsPage
	label string
}{
	{settingsPageRepositories, "Repositories"},
	{settingsPageAppearance, "Appearance"},
	{settingsPageEditor, "Editor"},
	{settingsPageTerminal, "Terminal"},
	{settingsPageGit, "Window & Git"},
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
			modalTitle(c, "Settings")
			ui.Row(c).FillWidth().Height(maxH).Gap(Spacing().L).AlignItems(ui.Stretch).Children(func() {
				w.settingsNav(c)
				ui.Scroll(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(Spacing().L).Children(func() {
						switch w.settingsPage {
						case settingsPageAppearance:
							settingsGroup(c, "Appearance",
								row("Theme", "", func() {
									chosen := appearanceIndex(cfg.General.Appearance)
									if segmentedControl(c, &chosen, appearanceOptions...).Label("Theme").Changed() {
										w.change(func(v *settings.Settings) { v.General.Appearance = appearanceFromIndex(chosen) })
									}
								}),
								row("Sidebar density", "", func() {
									idx := densityIndex(cfg.General.Density)
									if segmentedControl(c, &idx, "Compact", "Default", "Comfortable").Label("Sidebar density").Changed() {
										w.change(func(v *settings.Settings) { v.General.Density = densityFromIndex(idx) })
									}
								}),
								row("Increase contrast", "", func() {
									if on, changed := settingSwitch(c, "Increase contrast", cfg.General.HighContrast); changed {
										w.change(func(v *settings.Settings) { v.General.HighContrast = on })
									}
								}),
								row("Window opacity", "", func() {
									pct := math.Round(cfg.General.EffectiveOpacity() * 100)
									ui.Row(c).AlignItems(ui.Center).Gap(Spacing().M).Children(func() {
										if ui.Slider(c, &pct, 50, 100).Step(1).Width(160).Label("Window opacity").Changed() {
											w.change(func(v *settings.Settings) { v.General.Opacity = pct / 100 })
										}
										ui.Text(c, fmt.Sprintf("%d%%", int(pct))).Width(36).FontSize(Typography().Body).TextColor(c.Theme().TextMuted)
									})
								}),
							)

						case settingsPageEditor:
							w.editorGroup(c, cfg)
							w.languageServersGroup(c)

						case settingsPageTerminal:
							w.terminalGroup(c, cfg)

						case settingsPageGit:
							settingsGroup(c, "Window",
								row("Restore window and repositories", "Reopens your repositories, on the one you left, at the same place on screen.", func() {
									if on, changed := settingSwitch(c, "Restore window and repositories", cfg.General.RestoreWindow); changed {
										w.change(func(v *settings.Settings) { v.General.RestoreWindow = on })
									}
								}),
							)
							settingsGroup(c, "Git",
								row("Fetch when you return", "When you come back to the window and the last fetch is more than ten minutes old, fetches the remote once, quietly. It never merges or pushes.", func() {
									if on, changed := settingSwitch(c, "Fetch when you return", !cfg.Workbench.NoFetchOnFocus); changed {
										w.change(func(v *settings.Settings) { v.Workbench.NoFetchOnFocus = !on })
									}
								}),
								row("Auto-fetch", "Fetches the remote of each repository you have opened this session, quietly, in the background. It never merges or pushes.", func() {
									label := autoFetchLabel(cfg.Workbench.AutoFetchMinutes)
									if selectField(c, &label, autoFetchLabels()).Label("Auto-fetch").Changed() {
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
				if regularPrimaryButton(c, "Done").Clicked() {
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
			row := ui.ButtonBase(c.Key("settings-nav:"+p.label)).FillWidth().Height(Controls().RegularHeight).Padding(0, 10).
				Radius(Radius().Row).Justify(ui.Start).AlignItems(ui.Center).Label(p.label)
			if tint, ok := rowTint(tokens, selected, row.Hovered()); ok {
				row.Background(tint)
			}
			row.Children(func() {
				weight := WeightMedium
				if selected {
					weight = WeightSemibold
				}
				ui.Text(c, p.label).FontSize(Typography().Body).FontWeight(weight).SingleLine().PassThrough()
			})
			if row.Clicked() {
				w.settingsPage = p.page
			}
		}
	})
}

// terminalGroup is Settings → Terminal: whose terminal Open Terminal (⌃`) is.
// In Solco Git is this app's own drawer; In Solco hands the repository to
// Solco, where Herdr owns the terminal.
func (w *Window) terminalGroup(c *ui.Context, cfg settings.Settings) {
	inSolco := cfg.Workbench.TerminalInSolco
	note := "A drawer under the page runs your login shell in the repository folder. Closing it ends its processes; nothing is restored."
	if inSolco {
		note = "Open Terminal hands the repository to Solco, where Herdr owns the terminal. Solco Git draws no terminal of its own."
		if !w.solco.Available() {
			note = "Solco isn't installed, so Open Terminal does nothing until you install it or choose In Solco Git."
		}
	}
	settingsGroup(c, "Terminal",
		row("Where Open Terminal goes", note, func() {
			chosen := 0
			if inSolco {
				chosen = 1
			}
			if segmentedControl(c, &chosen, "In Solco Git", "In Solco").Label("Where Open Terminal goes").Changed() {
				w.change(func(v *settings.Settings) { v.Workbench.TerminalInSolco = chosen == 1 })
			}
		}),
	)
}

// editorGroup is Settings → Editor: when an edited file is written.
func (w *Window) editorGroup(c *ui.Context, cfg settings.Settings) {
	settingsGroup(c, "Editor",
		row("Auto-save", "Writes the open file one second after you stop typing. Never while a Git operation is running; off, ⌘S is the only way.", func() {
			if on, changed := settingSwitch(c, "Auto-save", cfg.Workbench.AutoSave); changed {
				w.change(func(v *settings.Settings) { v.Workbench.AutoSave = on })
			}
		}),
		row("Format on save", "Formats the file through its language server before ⌘S and Save write it. A server that is slow or fails never stops the save.", func() {
			if on, changed := settingSwitch(c, "Format on save", cfg.Workbench.FormatOnSave); changed {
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
				statusPill(c, "Found", ToneSuccess)
			} else {
				statusPill(c, "Not installed", ToneMuted)
			}
		}))
	}
	settingsGroup(c, "Language servers", rows...)
}

// change writes one preference.
func (w *Window) change(edit func(*settings.Settings)) {
	prevAppearance := w.settings.General.Appearance
	prevOpacity := w.settings.General.EffectiveOpacity()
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
		if choice.label == label {
			return choice.minutes
		}
	}
	return 0
}
