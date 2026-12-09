package nativeui

/**
 * [INPUT]: 依赖 window.go 的仓库清单与动作（切换并刷新/移除确认/排序/添加）、quick_launch.go 的 quickItems/quickRow（同一套搜索与行）、chrome_parts.go 的 toggleMenu/crumbItemRow、mygo/ui 的 Popover/Scroll/ContextMenu
 * [OUTPUT]: 对外提供 Window.repositorySwitcher（侧栏页脚的仓库芯片，Solco 页脚设备芯片的样子：文件夹字形（有草稿/在跑时带警示点）+ 名字 + 下箭头，铺满一行，下拉向上弹出；始终是当前仓库）、Window.repositoryChip（侧栏收起时才出现在标题带里的同一个下拉，样式同过去被选中的标签，仓库永远够得着）、repositoryPopover（两颗芯片共用一份下拉状态，侧栏滑动的几帧里两颗同屏，只有一颗画下拉——同一滚动状态绑两次会崩）；下拉本体：带搜索、有最大高度、超出滚动的列表——↑↓ 选、↵ 切换并刷新、esc 关，行右键 Show in Finder / Copy Path / Remove from Repositories，底部 Open Repository… 与 Manage Repositories…、repositoryLabels（同名仓库带上父目录区分）、repositoriesGroup（设置里的仓库管理：列表、↑↓ 排序、移除、Add Repository…）、removeConfirm（移除有草稿或在跑操作的仓库前的确认）
 * [POS]: 仓库清单的视图：点选走 chooseRepository、移除走 requestRemoveRepository（含确认）、添加走 addRepositoryPath；自己只保存下拉的开合/查询/高亮，没有仓库状态；「仓库」是 Solco Git 自己的仓库清单，与 Herdr 的 workspace 无关
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
)

const (
	// repositoryChipMax caps the title band's chip: a long repository name
	// ellipsizes instead of pushing the branch chip and the tools away.
	repositoryChipMax float32 = 260
	// repositoryPanelWidth is the pull-down's width: room for a name, its path
	// and the check.
	repositoryPanelWidth float32 = 380
	// repositoryListMaxHeight bounds the Settings list: past it the rows scroll
	// inside the group instead of growing the sheet.
	repositoryListMaxHeight float32 = 216
)

// repositoryPicker is what the pull-down keeps between frames.
type repositoryPicker struct {
	open  bool
	query string
	sel   int
	// scroll is how far the list is scrolled: kept so a new query can start
	// at the top, where its first match is.
	scroll ui.ScrollState
	// reveal asks for the highlighted row to be scrolled into view in the next
	// frame: when the panel opens and when a key moves the highlight — once,
	// since asking in every frame would keep the user from scrolling it away.
	reveal bool
}

// repositoryLabels names each repository by its folder; two repositories with
// the same folder name are told apart by the folder above.
func (w *Window) repositoryLabels() []string {
	labels := make([]string, len(w.repositories))
	seen := map[string]int{}
	for i, ws := range w.repositories {
		labels[i] = pathBase(ws.sh.dir)
		seen[labels[i]]++
	}
	for i, ws := range w.repositories {
		if seen[labels[i]] > 1 {
			labels[i] += " · " + pathBase(filepath.Dir(ws.sh.dir))
		}
	}
	return labels
}

// repositoryItems is the pull-down's rows for a query: the repositories,
// filtered and ordered the way Quick Launch orders its open ones (the user's
// order when the query is empty). A typed path is Quick Launch's business.
func (w *Window) repositoryItems(query string) []quickItem {
	open, _ := w.quickRows()
	items := quickItems(open, nil, query)
	kept := items[:0]
	for _, item := range items {
		if !item.Typed {
			kept = append(kept, item)
		}
	}
	return kept
}

// repositorySwitcher is the sidebar foot's repository chip, in the face of
// Solco's footer chip (the device and session switcher): the folder glyph —
// with a warning dot while something in the repository is unsaved or running —
// the name, the chevron, filling the row; its pull-down opens upward. It
// always names the repository in front.
func (w *Window) repositorySwitcher(c *ui.Context, k *gorexColors) {
	if w.active < 0 || w.active >= len(w.repositories) {
		ui.Spacer(c)
		return
	}
	t := c.Theme()
	front := w.repositories[w.active]
	label := w.repositoryLabels()[w.active]
	var chip ui.Element
	ui.Box(c).Grow(1).MinWidth(0).Children(func() {
		chip = ui.ButtonBase(c.Key("foot-repository")).FillWidth().Height(Controls().RegularHeight).
			Radius(Radius().Row).Padding(0, 8).Gap(6).AlignItems(ui.Center).Label(Tf(c, "Repository: {0}", label))
		parent := w.worktreeCrumb(front)
		tip := tildePath(front.sh.dir)
		if parent != "" {
			tip = Tf(c, "Worktree of {0}", parent) + "\n" + tip
		}
		tipped(c, chip, tip)
		tokens := designTokens(t.Dark)
		open := w.picker.open && !w.sidebarCollapsed
		switch {
		case open:
			chip.Background(tokens.SidebarSelect)
		case parent != "":
			chip.Background(tokens.StatusBackground(ToneInfo, t.Dark)) // a worktree: the whole chip is tinted
		}
		pressed, hover, rad := tokens.SidebarSelectStrong, tokens.SidebarHover, Radius().Row
		chip.Draw(func(p *ui.Painter, r ui.Rect) {
			if !chip.Valid() {
				return
			}
			switch {
			case chip.Pressed():
				p.Fill(r, pressed, rad)
			case !open && chip.Hovered():
				p.Fill(r, hover, rad)
			}
		})
		chip.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
		chip.Children(func() {
			ui.Box(c).Size(14, 14).Shrink(0).Center().Children(func() {
				glyph, ink := iconFolder, t.TextMuted
				if parent != "" {
					glyph, ink = iconWorktree, tokens.StatusColor(ToneInfo, t.Dark)
				}
				ui.Icon(c, glyph).Size(Controls().IconRegular, Controls().IconRegular).TextColor(ink).PassThrough()
				if w.repositoryNeedsConfirm(front) {
					ui.Box(c).Absolute().Left(9).Top(7).Size(7, 7).Radius(Radius().Pill).PassThrough().
						Background(designTokens(t.Dark).StatusColor(ToneWarning, t.Dark))
				}
			})
			if parent != "" {
				// repository › worktree: where it was made from, then which it is
				ui.Text(c, parent).FontSize(Typography().Caption).TextColor(t.TextMuted).
					SingleLine().Ellipsis("…").Shrink(2).MinWidth(0).PassThrough()
				ui.Icon(c, iconChevronRight).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0).PassThrough()
			}
			ui.Text(c, label).FontSize(Typography().Caption).FontWeight(WeightSemibold).TextColor(t.Text).
				SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			ui.Box(c).Grow(1).PassThrough()
			ui.Icon(c, iconChevronDown).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0)
		})
	})
	// While the sidebar slides shut the band's chip is already there beside
	// this one; the pull-down belongs to the band's from that moment.
	w.repositoryPopover(c, k, chip, !w.sidebarCollapsed)
}

// repositoryChip is the title band's repository pull-down, shown only while the
// sidebar is shut (the foot chip is hidden with it), so the repository is never
// out of reach. It keeps the face the selected tab used to have: a dot while
// something in it is unsaved or running, the name, the chevron.
func (w *Window) repositoryChip(c *ui.Context, k *gorexColors) {
	if w.active < 0 || w.active >= len(w.repositories) {
		return
	}
	t := c.Theme()
	front := w.repositories[w.active]
	label := w.repositoryLabels()[w.active]
	chip := tipped(c, ui.ButtonBase(c.Key("band-repository")).Height(Controls().RegularHeight).
		Padding(0, Spacing().S, 0, 10).Gap(7).Radius(Radius().Row).AlignItems(ui.Center).
		Shrink(1).MinWidth(0).MaxWidth(repositoryChipMax).Label(Tf(c, "Repository: {0}", label)), tildePath(front.sh.dir))
	gorexToggleFace(chip, k, true)
	chip.Children(func() {
		if w.repositoryNeedsConfirm(front) {
			ui.Box(c).Size(6, 6).Radius(Radius().Pill).Shrink(0).PassThrough().
				Background(designTokens(t.Dark).StatusColor(ToneWarning, t.Dark))
		}
		if parent := w.worktreeCrumb(front); parent != "" {
			ui.Icon(c, iconWorktree).Size(Controls().IconRegular, Controls().IconRegular).
				TextColor(designTokens(t.Dark).StatusColor(ToneInfo, t.Dark)).Shrink(0).PassThrough()
			ui.Text(c, parent).FontSize(Typography().Body).TextColor(t.TextMuted).
				SingleLine().Ellipsis("…").Shrink(2).MinWidth(0).PassThrough()
			ui.Icon(c, iconChevronRight).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0).PassThrough()
		}
		ui.Text(c, label).FontSize(Typography().Section).FontWeight(WeightSemibold).TextColor(t.Text).
			SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).PassThrough()
		ui.Icon(c, iconChevronDown).Size(Controls().IconSmall, Controls().IconSmall).TextColor(t.TextMuted).Shrink(0).PassThrough()
	})
	w.repositoryPopover(c, k, chip, true)
}

// repositoryPopover opens the pull-down on a click of either chip and draws it
// on the owner: one picker state, so the two chips are one control. Both chips
// are on screen while the sidebar slides, and two popovers on one state would
// bind its scroll twice in one build — so exactly one chip draws it.
func (w *Window) repositoryPopover(c *ui.Context, k *gorexColors, chip ui.Element, owner bool) {
	p := &w.picker
	wasOpen := p.open
	toggleMenu(&p.open, chip)
	if p.open && !wasOpen {
		// A fresh opening starts on the repository in front, scrolled to it.
		p.query, p.sel, p.reveal = "", -1, true // -1: the row in front, found once the tree is built
	}
	if p.open && owner {
		ui.Popover(c, chip, &p.open, func() { w.repositoryPanel(c, k) })
	}
}

// repositoryPanel is the pull-down's body: a search field, the repositories in a
// list that scrolls past repositoryListMaxHeight (↑↓ move, ↵ switches), and two
// footer rows.
func (w *Window) repositoryPanel(c *ui.Context, k *gorexColors) {
	p := &w.picker
	t := c.Theme()
	sp := Spacing()
	items := w.repositoryTree(p.query)
	if p.sel < 0 {
		p.sel = max(slices.IndexFunc(items, func(n repoNode) bool { return n.current }), 0)
	}
	p.sel = clamp(p.sel, 0, max(len(items)-1, 0))
	reveal := p.reveal
	p.reveal = false
	ui.Column(c).Width(repositoryPanelWidth).Padding(sp.S).Gap(sp.XS).Children(func() {
		field := searchField(c, &p.query).FillWidth().AutoFocus().Label(T(c, "Search repositories"))
		if field.Changed() {
			p.sel, p.scroll.Y = 0, 0
		}
		if field.Shortcut(0, ui.KeyDown) {
			p.sel, p.reveal = min(p.sel+1, max(len(items)-1, 0)), true
		}
		if field.Shortcut(0, ui.KeyUp) {
			p.sel, p.reveal = max(p.sel-1, 0), true
		}
		if field.Submitted() && len(items) > 0 {
			p.open = false
			w.pickRepositoryNode(items[p.sel])
			return
		}
		ui.Scroll(c).TrackScroll(&p.scroll).FillWidth().MaxHeight(switcherListMaxHeight).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, item := range items {
					item := item
					row := w.repositoryRow(c, item, p.query, i == p.sel)
					if item.open && !item.worktree {
						w.dragRepositoryRow(c, row, item.id)
					}
					if reveal && i == p.sel {
						row.ScrollIntoView()
					}
					if row.Clicked() {
						p.open = false
						w.pickRepositoryNode(item)
					}
					if item.open {
						row.ContextMenu(func(m *ui.Menu) { w.repositoryMenu(m, item.id) })
					}
				}
				if len(items) == 0 {
					ui.Text(c, T(c, "No matching repositories")).FontSize(Typography().Caption).
						TextColor(t.TextMuted).Padding(sp.S)
				}
			})
		})
		ui.Divider(c)
		if crumbItemRow(c, iconFolderOpen, T(c, "Open Repository…"), false, nil).Clicked() {
			p.open = false
			w.pickRepositoryFolder()
		}
		if crumbItemRow(c, iconSettings, T(c, "Manage Repositories…"), false, nil).Clicked() {
			p.open = false
			w.openSettings()
		}
	})
}

// repositoryDrag is what a dragged repository row carries.
type repositoryDrag struct{ ID int }

// dragRepositoryRow makes row (the repository id) both a handle and a target of
// the list's order: drag it onto another row to take that row's place. The
// row under a drag wears the accent wash, the one being dragged dims.
func (w *Window) dragRepositoryRow(c *ui.Context, row ui.Element, id int) {
	row.Drag(repositoryDrag{id})
	if d, over := ui.DragOver[repositoryDrag](row); over && d.ID != id {
		row.Background(c.Theme().Accent.Alpha(0.16))
	}
	if row.Dragging() {
		row.Opacity(0.5)
	}
	if d, ok := ui.Drop[repositoryDrag](row); ok {
		w.dropRepository(d.ID, w.indexOfID(id))
	}
}

// repositoryMenu is a repository row's context menu. Removing only takes the
// repository out of the list; the folder on disk is untouched.
func (w *Window) repositoryMenu(m *ui.Menu, id int) {
	i := w.indexOfID(id)
	if i < 0 {
		return
	}
	sh := w.repositories[i].sh
	if m.Item(tNow("Show in Finder")).Chosen() {
		sh.openExternalPathParent(sh.dir)
	}
	if m.Item(tNow("Copy Path")).Chosen() {
		sh.copyToClipboard(sh.dir)
	}
	m.Separator()
	if m.Item(tNow("Remove from Repositories")).Chosen() {
		w.picker.open = false
		w.requestRemoveRepository(w.indexOfID(id))
	}
}

// removeConfirm asks before a repository holding a commit message or a running
// Git operation is removed from the list. Cancel is the last button so Enter
// dismisses safely.
func (w *Window) removeConfirm(c *ui.Context) {
	if w.removeAsk == 0 {
		return
	}
	i := w.indexOfID(w.removeAsk)
	if i < 0 {
		w.removeAsk = 0
		return
	}
	id, sh := w.removeAsk, w.repositories[i].sh
	message := tNow("Its Git operation is still running; removing the repository does not stop it.")
	if sh.commitDraftPresent() {
		message = tNow("The commit message you started in it will be lost.")
	}
	if sh.term.askBusy {
		message = tNow("A process is still running in its terminal; removing the repository ends it.")
	}
	if n := sh.dirtyFileName(); n != "" {
		message = tNowf("Your unsaved edits in “{0}” will be lost.", n)
	}
	open := true
	if ui.AlertDialog(c, &open, Tf(c, "Remove “{0}” from Repositories?", pathBase(sh.dir)), message, T(c, "Remove Repository"), T(c, "Cancel")) == 0 {
		w.removeAsk = 0
		w.removeRepository(w.indexOfID(id))
		return
	}
	if !open {
		w.removeAsk = 0
	}
}

// repositoriesGroup is Settings → Repositories: the list the pull-down shows, in
// its order, each row with its move and remove controls (the list scrolls past
// repositoryListMaxHeight), and the way to add one. Adding only joins the list;
// every other way of opening a repository joins it too and shows it.
func (w *Window) repositoriesGroup(c *ui.Context) {
	t := c.Theme()
	sp := Spacing()
	tokens := designTokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	labels := w.repositoryLabels()
	hairline := func() {
		ui.Row(c).FillWidth().Height(1).Shrink(0).Children(func() {
			ui.Box(c).Width(rowInset).Shrink(0)
			ui.Box(c).Grow(1).FillHeight().Background(tokens.BorderSubtle)
		})
	}
	ui.Column(c).FillWidth().Gap(sp.S).Children(func() {
		ui.Column(c).FillWidth().Radius(cardRadius()).Background(tokens.Panel).
			Border(1, tokens.BorderSubtle).Clip().Children(func() {
			if len(w.repositories) > 0 {
				ui.Scroll(c).FillWidth().MaxHeight(repositoryListMaxHeight).Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						for i, ws := range w.repositories {
							if i > 0 {
								hairline()
							}
							w.repositoryManageRow(c, k, i, ws, labels[i])
						}
					})
				})
				hairline()
			}
			formRowLead(c, nil, T(c, "Add repository"), T(c, "Choose Git repositories, or folders inside them."), func() {
				if regularButton(c, T(c, "Add Repository…")).Clicked() {
					w.chooseRepositoriesToAdd()
				}
			})
		})
	})
}

// repositoryManageRow is one Settings row, draggable: the folder, its path, and
// the move up / move down / remove buttons.
func (w *Window) repositoryManageRow(c *ui.Context, k *gorexColors, i int, ws *repository, label string) {
	id := ws.id
	row := ui.Column(c.Key("repository-manage:" + itoa(id))).FillWidth()
	row.Children(func() { w.repositoryManageFace(c, k, i, ws, label) })
	w.dragRepositoryRow(c, row, id)
}

func (w *Window) repositoryManageFace(c *ui.Context, k *gorexColors, i int, ws *repository, label string) {
	t := c.Theme()
	id := ws.id
	formRowLead(c, func() {
		ui.Icon(c, iconFolder).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0)
	}, label, middlePath(tildePath(ws.sh.dir), recentPathMax), func() {
		ui.Row(c.Key("repository-row:" + itoa(id))).Gap(2).Shrink(0).AlignItems(ui.Center).Children(func() {
			up := gorexIconButton(c, k, iconArrowUp, Tf(c, "Move {0} up", label), T(c, "Move Up"), false, gorexRowBtn, gorexRowGlyph)
			down := gorexIconButton(c, k, iconArrowDown, Tf(c, "Move {0} down", label), T(c, "Move Down"), false, gorexRowBtn, gorexRowGlyph)
			remove := gorexIconButton(c, k, iconTrash, Tf(c, "Remove {0}", label), T(c, "Remove from Repositories"), false, gorexRowBtn, gorexRowGlyph)
			up.Disabled(i == 0)
			down.Disabled(i == len(w.repositories)-1)
			switch {
			case up.Clicked() && i > 0:
				w.moveRepository(id, -1)
			case down.Clicked() && i < len(w.repositories)-1:
				w.moveRepository(id, 1)
			case remove.Clicked():
				w.requestRemoveRepository(w.indexOfID(id))
			}
		})
	})
}
