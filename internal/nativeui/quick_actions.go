package nativeui

/**
 * [INPUT]: quick_open.go 的 quickScopeSplit（">" 前缀）、window_menu.go 里同名菜单项所调的 Shell 方法、shortcuts.go 的加速键、ds_components.go 的 sheetFooter
 * [OUTPUT]: 搜索中心的 "> action" 语法（2026-12-07 设计稿 app-search 的第四个提示）：输入以 ">" 开头时 All 标签不再搜地方，而是列出可执行的动作（Fetch / Pull / Push / New Branch… / New Tag… / Stash… / Refresh / Changes / Commits / Files / Toggle Sidebar / Terminal / Settings… / Reflog… / Command Log… / Keyboard Shortcuts），按 ">" 之后的词过滤，右端是该动作的键帽；↑↓ 选、↵ 或点击执行并关掉面板
 * [POS]: 动作表只是菜单栏同名项的另一个入口（同一个方法、同一个键位），不另造一套行为；没有仓库的动作不列
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// quickAction is one thing the palette can do for ">".
type quickAction struct {
	title string
	glyph *ui.SVG
	accel string // the menu's accelerator, "" for none
	run   func(w *Window, sh *Shell)
}

// quickActions lists the actions, in the menu bar's order.
func quickActions() []quickAction {
	return []quickAction{
		{tNow("Fetch"), iconFetch, "", func(_ *Window, sh *Shell) { sh.fetchRepo() }},
		{tNow("Pull"), iconPull, "", func(_ *Window, sh *Shell) { sh.pullRepo() }},
		{tNow("Push"), iconPush, "", func(_ *Window, sh *Shell) { sh.pushRepo() }},
		{tNow("New Branch…"), iconBranch, "", func(_ *Window, sh *Shell) { sh.openNewBranchDialog() }},
		{tNow("New Tag…"), iconTag, "", func(_ *Window, sh *Shell) { sh.openTagDialog("") }},
		{tNow("Stash…"), iconStash, "", func(_ *Window, sh *Shell) { sh.openSaveStashDialog() }},
		{tNow("Refresh"), iconRefresh, accelRefresh, func(_ *Window, sh *Shell) { sh.refreshCurrent() }},
		{tNow("Changes"), iconFileDiff, accelChanges, func(_ *Window, sh *Shell) { sh.showView(viewChanges) }},
		{tNow("Commits"), iconCommit, accelCommits, func(_ *Window, sh *Shell) { sh.showView(viewCommits) }},
		{tNow("Files"), iconFolder, accelFiles, func(_ *Window, sh *Shell) { sh.showView(viewFiles) }},
		{tNow("Toggle Sidebar"), iconPanel, "", func(w *Window, _ *Shell) { w.toggleSidebar() }},
		{tNow("Show terminal"), iconTerminal, accelTerminal, func(_ *Window, sh *Shell) { sh.toggleTerminal() }},
		{tNow("Settings…"), iconSettings, accelSettings, func(w *Window, _ *Shell) { w.openSettings() }},
		{tNow("Reflog…"), iconHistory, "", func(_ *Window, sh *Shell) { sh.openReflogSheet() }},
		{tNow("Command Log…"), iconActions, "", func(_ *Window, sh *Shell) { sh.openCommandLog() }},
		{tNow("Keyboard Shortcuts"), iconFileText, "", func(_ *Window, sh *Shell) { sh.openKeyHelpForView() }},
	}
}

// quickActionsFor is the actions a query after ">" asks for: every word must be
// in the title.
func quickActionsFor(query string) []quickAction {
	_, rest := quickScopeSplit(query)
	words := strings.Fields(strings.ToLower(rest))
	var out []quickAction
	for _, a := range quickActions() {
		title := strings.ToLower(a.title)
		ok := true
		for _, word := range words {
			ok = ok && strings.Contains(title, word)
		}
		if ok {
			out = append(out, a)
		}
	}
	return out
}

// quickActionsBody is the All tab while the query starts with ">": the field,
// the actions that match, and the footer.
func (w *Window) quickActionsBody(c *ui.Context, q *quickLaunch, sh *Shell, field ui.Element) {
	t := c.Theme()
	actions := quickActionsFor(q.query)
	n := len(actions)
	if field.Shortcut(0, ui.KeyDown) {
		q.sel, q.reveal = min(q.sel+1, max(n-1, 0)), true
	}
	if field.Shortcut(0, ui.KeyUp) {
		q.sel, q.reveal = max(q.sel-1, 0), true
	}
	q.sel = clamp(q.sel, 0, max(n-1, 0))
	run := func(a quickAction) {
		w.quick.open = false
		a.run(w, sh)
	}
	if field.Submitted() && n > 0 {
		run(actions[q.sel])
		return
	}
	reveal := q.reveal
	q.reveal = false
	_, windowH := c.Size()
	listH := float32(switcherListMaxHeight + 120)
	if windowH > 0 {
		listH = clampF(windowH-220, 180, switcherListMaxHeight+120)
	}
	ui.Scroll(c).FillWidth().Height(listH).Children(func() {
		ui.Column(c).FillWidth().Gap(1).Children(func() {
			ui.Row(c).FillWidth().Height(secHeadHeight).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				groupLabel(c, T(c, "Actions"))
			})
			for i, a := range actions {
				row := quickRowButton(c, "qact:"+itoa(i), a.title, i == q.sel, func(t *ui.Theme) {
					ui.Icon(c, a.glyph).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
					ui.Text(c, a.title).FontSize(Typography().Section).FontWeight(WeightMedium).SingleLine().Grow(1).MinWidth(0).PassThrough()
					if a.accel != "" {
						ui.Row(c).Gap(3).PassThrough().Children(func() {
							tipKeycaps(c, acceleratorKeycaps(a.accel), t.Dark, t.Text)
						})
					}
				})
				if reveal && i == q.sel {
					row.ScrollIntoView()
				}
				if row.Clicked() {
					q.sel = i
					run(a)
					return
				}
			}
			if n == 0 {
				ui.Text(c, T(c, "No matching action")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(Spacing().S)
			}
		})
	})
	sheetFooter(c, true, []string{T(c, "↑↓ select"), T(c, "↵ run"), T(c, "⇥ next scope")}, func() {
		ui.Text(c, tNowf("{0:action|actions}", n)).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine()
	})
}
