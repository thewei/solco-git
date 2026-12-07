package nativeui

/**
 * [INPUT]: keymap.go 的 keysIn（键位表）、tooltip.go 的 tipKeycaps（键帽）、dialogs.go 的 modalTitle
 * [OUTPUT]: openKeyHelp（`?`：列出当前上下文的键与到处都能用的键）、openKeyHelpForView（Help 菜单的 Keyboard Shortcuts：按当前视图选上下文，菜单不靠字母键）、keyHelpSheet（浮层本身，由 gitMoreDialogs 挂载）
 * [POS]: LazyGit 的 `?`：键位不靠记，按一下就看到「这个列表里按什么」；读的是 keymap 本身，没有第二份清单
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import "github.com/egoist/mygo/ui"

type keyHelpState struct {
	open bool
	ctx  keyContext
	tab  int // 0: ctx, 1: Diff, 2: References, 3: Global & Editor
}

func (s *Shell) openKeyHelp(ctx keyContext) {
	if s.w != nil {
		if s.w.hasProtectedModal() {
			return
		}
		s.w.dismissTransientModals()
	}
	tab := 0
	switch ctx {
	case keysDiff:
		tab = 1
	case keysRefs:
		tab = 2
	}
	s.gitMore.keys = keyHelpState{open: true, ctx: ctx, tab: tab}
}

// openKeyHelpForView is the Help menu's entry: the keys of the view in front
// (no list holds the keyboard when a menu is used).
func (s *Shell) openKeyHelpForView() {
	ctx := keysChanges
	switch s.currentView() {
	case viewCommits:
		ctx = keysCommits
	case viewFiles:
		ctx = keysFiles
	}
	s.openKeyHelp(ctx)
}

func globalShortcutRows() []keyAction {
	return []keyAction{
		{caps: acceleratorKeycaps(accelChanges), label: N("Changes view")},
		{caps: acceleratorKeycaps(accelCommits), label: N("Commits view")},
		{caps: acceleratorKeycaps(accelFiles), label: N("Files view")},
		{caps: sidebarToggleBinding.keycaps(), label: N("Toggle Sidebar")},
		{caps: acceleratorKeycaps(accelTerminal), label: N("Toggle Terminal")},
		{caps: acceleratorKeycaps(accelNewTerminal), label: N("New Terminal")},
		{caps: acceleratorKeycaps(accelMaxTerminal), label: N("Maximize Terminal")},
		{caps: acceleratorKeycaps(accelSplitRight), label: N("Split Terminal Right")},
		{caps: acceleratorKeycaps(accelSplitDown), label: N("Split Terminal Down")},
		{caps: acceleratorKeycaps(accelGoToFile), label: N("Go to File…")},
		{caps: acceleratorKeycaps(accelFindInFiles), label: N("Find in Files…")},
		{caps: acceleratorKeycaps(accelQuickLaunch), label: N("Quick Launch…")},
		{caps: acceleratorKeycaps(accelRefresh), label: N("Refresh current view")},
		{caps: acceleratorKeycaps(accelBack), label: N("Navigate Back")},
		{caps: acceleratorKeycaps(accelForward), label: N("Navigate Forward")},
		{caps: acceleratorKeycaps(accelNextRepository), label: N("Next Repository")},
		{caps: acceleratorKeycaps(accelPrevRepository), label: N("Previous Repository")},
		{caps: acceleratorKeycaps(accelAICommit), label: N("Generate Commit Message with AI")},
		{caps: acceleratorKeycaps(accelUndoGit), label: N("Undo Git Action…")},
		{caps: acceleratorKeycaps(accelRedoGit), label: N("Redo Git Action…")},
		{caps: acceleratorKeycaps(accelSettings), label: N("Settings…")},
	}
}

func editorShortcutRows() []keyAction {
	return []keyAction{
		{caps: []string{"⌘", "F"}, label: N("Find in Diff / File")},
		{caps: acceleratorKeycaps(accelSave), label: N("Save open file")},
		{caps: acceleratorKeycaps(accelSaveAs), label: N("Save As…")},
		{caps: []string{"F12"}, label: N("Go to Definition (LSP)")},
		{caps: []string{"F2"}, label: N("Rename Symbol (LSP)")},
		{caps: []string{"⌥", "⇧", "F"}, label: N("Format Document (LSP)")},
	}
}

func (s *Shell) keyHelpSheet(c *ui.Context) {
	st := &s.gitMore.keys
	if !st.open {
		return
	}
	t := c.Theme()
	ui.Modal(c, &st.open, func() {
		w, _ := modalBounds(c, 500, 0, 340, 0)
		_, windowH := c.Size()
		maxH := float32(460)
		if windowH > 0 {
			maxH = clampF(windowH-220, 160, 560)
		}
		ui.Column(c).Width(w).MaxWidth(580).MinWidth(0).Gap(Spacing().M).Children(func() {
			modalTitle(c, T(c, "Keyboard Shortcuts"))
			baseTitle := st.ctx.title()
			if st.ctx == keysDiff || st.ctx == keysRefs {
				baseTitle = keysChanges.title()
			}
			segmentedControl(c, &st.tab, baseTitle, T(c, "Diff"), T(c, "References"), T(c, "Global")).FillWidth().Label(T(c, "Shortcut category"))
			ui.Scroll(c).FillWidth().MaxHeight(maxH).Children(func() {
				ui.Column(c).FillWidth().Gap(Spacing().M).Children(func() {
					switch st.tab {
					case 1:
						own, anywhere := keysIn(keysDiff)
						s.keyHelpGroup(c, keysDiff.title(), own)
						s.keyHelpGroup(c, keysAny.title(), anywhere)
					case 2:
						own, anywhere := keysIn(keysRefs)
						s.keyHelpGroup(c, keysRefs.title(), own)
						s.keyHelpGroup(c, keysAny.title(), anywhere)
					case 3:
						s.keyHelpGroup(c, T(c, "Window & Navigation"), globalShortcutRows())
						s.keyHelpGroup(c, T(c, "Editor & LSP"), editorShortcutRows())
					default:
						ctx := st.ctx
						if ctx == keysDiff || ctx == keysRefs {
							ctx = keysChanges
						}
						own, anywhere := keysIn(ctx)
						s.keyHelpGroup(c, ctx.title(), own)
						s.keyHelpGroup(c, keysAny.title(), anywhere)
					}
				})
			})
			ui.Text(c, T(c, "Single-letter keys work while a list or diff holds keyboard focus, not while typing in a field.")).
				FontSize(Typography().BodySmall).TextColor(t.TextMuted)
			ui.Row(c).FillWidth().Children(func() {
				ui.Spacer(c)
				if regularPrimaryButton(c, T(c, "Close")).Clicked() {
					st.open = false
				}
			})
		})
	})
}

func (s *Shell) keyHelpGroup(c *ui.Context, title string, rows []keyAction) {
	if len(rows) == 0 {
		return
	}
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(Spacing().XS).Children(func() {
		ui.Text(c, T(c, title)).FontSize(Typography().BodySmall).FontWeight(WeightMedium).TextColor(t.TextMuted)
		for _, a := range rows {
			ui.Row(c).FillWidth().Gap(Spacing().M).AlignItems(ui.Center).Padding(2, 0).Children(func() {
				ui.Row(c).Width(132).Shrink(0).Children(func() { tipKeycaps(c, a.caps, t.Dark, t.Text) })
				ui.Text(c, T(c, a.label)).FontSize(Typography().Body).Grow(1).MinWidth(0)
			})
		}
	})
}
