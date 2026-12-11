package nativeui

/**
 * [INPUT]: 依赖 window.go 的最近列表与 OpenRepository/pickRepositoryFolder、gitworkbench.Runner 的当前分支读取、resources.AppIconPNG
 * [OUTPUT]: 对外提供 Window.welcome（清单为空时显示同一张应用图标、一句话、Open Repository…、最近仓库与拖入提示）、loadRecentBranches（后台读取最近仓库分支）、dropFolders（接收窗口拖入的文件夹）
 * [POS]: 窗口在没有仓库时的唯一内容；拖入、点最近、⌘O、Quick Launch 都汇到 OpenRepository，不在这里开第二条路
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/settings"
	"github.com/thewei/solco-git/resources"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

var welcomeAppIcon = func() ui.ImageSource {
	image, err := ui.DecodeImage(resources.AppIconPNG)
	if err != nil {
		panic("decode Solco Git app icon: " + err.Error())
	}
	return image
}()

// welcomeWidth is the widest the page's block (and the recent card) gets.
const welcomeWidth = float32(560)

// welcome is the page of a window with no repository open.
func (w *Window) welcome(c *ui.Context) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	w.loadRecentBranches()
	bar := titlebarHeight(c.TitleBar().Height)
	_, windowH := c.Size()
	ui.Column(c).Grow(1).MinWidth(0).Background(tokens.Content).Children(func() {
		ui.Box(c).FillWidth().Shrink(0).Height(bar).DragWindow()
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			// The block is centered in what the title bar leaves, both ways; a
			// long recent list grows the column past it and the page scrolls.
			page := ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(48, 24)
			if windowH > 0 {
				page.MinHeight(windowH - bar)
			}
			page.Justify(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(welcomeWidth).AlignItems(ui.Center).Children(func() {
					ui.Image(c, welcomeAppIcon).Size(80, 80).Fit(ui.Cover).Shrink(0)
					ui.Box(c).Height(22).Shrink(0).PassThrough()
					ui.Text(c, "Solco Git").FontSize(Typography().Title).FontWeight(WeightBold)
					ui.Box(c).Height(10).Shrink(0).PassThrough()
					// Two sentences, one line each: as one paragraph the second
					// wrapped to a single orphan word under the centered title.
					ui.Text(c, T(c, "Review changes, browse history, read source.")).
						FontSize(Typography().Body).TextColor(t.TextMuted)
					ui.Box(c).Height(2).Shrink(0).PassThrough()
					ui.Text(c, T(c, "Each repository you open stays in your list.")).
						FontSize(Typography().Body).TextColor(t.TextMuted)
					ui.Box(c).Height(32).Shrink(0).PassThrough()
					open := regularPrimaryButton(c, "").Label(T(c, "Open Repository…")).Gap(Spacing().S)
					open.Children(func() {
						ui.Icon(c, iconFolderOpen).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.AccentText).Shrink(0).PassThrough()
						ui.Text(c, T(c, "Open Repository…")).Shrink(0).PassThrough()
						tipKeycaps(c, acceleratorKeycaps(accel(actOpen)), t.Dark, t.AccentText)
					})
					if open.Clicked() {
						w.pickRepositoryFolder()
					}
					w.recentCard(c)
					ui.Box(c).Height(24).Shrink(0).PassThrough()
					ui.Text(c, T(c, "or drop a folder here")).FontSize(Typography().BodySmall).TextColor(t.TextMuted)
				})
			})
		})
	})
}

// recentCard lists the repositories opened before, newest first; nothing is
// drawn until there is one.
func (w *Window) recentCard(c *ui.Context) {
	recent := w.settings.Window.Recent
	if len(recent) == 0 {
		return
	}
	t := c.Theme()
	tokens := designTokens(t.Dark)
	ui.Box(c).Height(36).Shrink(0).PassThrough()
	ui.Column(c).FillWidth().Radius(cardRadius()).Background(tokens.Panel).Border(1, tokens.BorderSubtle).Clip().Children(func() {
		ui.Text(c, T(c, "Recent")).FontSize(Typography().BodySmall).FontWeight(WeightMedium).TextColor(t.TextMuted).
			Padding(10, 14).FillWidth()
		for _, root := range recent {
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(tokens.BorderSubtle)
			row := tipped(c, ui.ButtonBase(c.Key("recent:"+root)).FillWidth().Height(44).Padding(0, 14).Gap(10).
				AlignItems(ui.Center).Label(pathBase(root)), tildePath(root))
			paintRowTint(row, tokens, false, 0)
			row.Children(func() {
				ui.Icon(c, iconFolder).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
				ui.Text(c, pathBase(root)).FontWeight(WeightSemibold).SingleLine().Shrink(0).PassThrough()
				ui.Text(c, middlePath(tildePath(root), recentPathMax)).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().
					Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
				if branch := w.recentBranch[root]; branch != "" {
					ui.Icon(c, iconBranch).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0).PassThrough()
					ui.Text(c, branch).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().
						Ellipsis("…").Shrink(0).MaxWidth(150).PassThrough()
				}
			})
			if row.Clicked() {
				w.OpenRepository(root, "", "")
			}
			row.ContextMenu(func(m *ui.Menu) {
				if m.Item(T(c, "Remove from Recent")).Chosen() {
					w.forgetRecent(root)
				}
			})
		}
	})
}

// forgetRecent drops one repository from the recent list.
func (w *Window) forgetRecent(root string) {
	_, _ = w.mutateSettings(func(cfg *settings.Settings) error {
		kept := cfg.Window.Recent[:0:0]
		for _, r := range cfg.Window.Recent {
			if r != root {
				kept = append(kept, r)
			}
		}
		cfg.Window.Recent = kept
		return nil
	})
}

// loadRecentBranches reads each recent repository's current branch once, off
// the UI lane; the list shows them as they arrive.
func (w *Window) loadRecentBranches() {
	if w.recentBranch == nil {
		w.recentBranch = map[string]string{}
		w.recentAsked = map[string]bool{}
	}
	for _, root := range w.settings.Window.Recent {
		if w.recentAsked[root] {
			continue
		}
		w.recentAsked[root] = true
		root := root
		read := func() {
			ctx, cancel := context.WithTimeout(context.Background(), gitworkbench.ReadTimeout)
			defer cancel()
			branch := w.runner.CurrentBranch(ctx, root)
			if branch == "" {
				return
			}
			w.onUI(func() {
				w.recentBranch[root] = branch
				if w.win != nil {
					w.win.Invalidate()
				}
			})
		}
		if w.win == nil {
			read() // headless: inline, like OpenRepository
			continue
		}
		go read()
	}
}

// dropFolders opens what was dropped on the window: a folder is a repository
// (or inside one); OpenRepository lets a file stand for the folder it is in.
func (w *Window) dropFolders(paths []string) {
	for _, path := range paths {
		w.OpenRepository(path, "", "")
	}
}

// recentPathMax is how many characters of a repository's path its row shows
// before the middle gives way (middlePath).
const recentPathMax = 46
