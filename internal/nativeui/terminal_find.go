package nativeui

/**
 * [INPUT]: mygo/plugins/terminal 的 Search/SearchNext/SearchPrevious/EndSearch、terminal_drawer.go 的 termDrawer
 * [OUTPUT]: termFindState、openTermFind/closeTermFind/runTermFind/applyTermFindStatus/termFindBar（终端内 ⌘F 原生高亮搜索条，支持上/下一个匹配、Enter/Shift+Enter、Esc 关闭）
 * [POS]: terminal_dock.go 的标签条下方浮条；与 libghostty-vt 原生搜索直接对接
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type termFindState struct {
	open      bool
	focus     bool
	query     string
	lastQuery string
	term      *terminal.Terminal
	total     int
	selected  int
	searching bool
	searched  bool
}

func (s *Shell) openTermFind() {
	cur := s.term.cur()
	if cur == nil || cur.t == nil {
		return
	}
	f := &s.term.find
	if f.term != nil && f.term != cur.t {
		f.term.EndSearch()
	}
	f.open = true
	f.focus = true
	f.term = cur.t
	if strings.TrimSpace(f.query) != "" {
		s.runTermFind(false)
	}
}

func (s *Shell) closeTermFind() {
	f := &s.term.find
	if f.term != nil {
		f.term.EndSearch()
	}
	f.open = false
	f.focus = false
	f.lastQuery = ""
	f.term = nil
	f.total = 0
	f.selected = 0
	f.searching = false
	f.searched = false
	if cur := s.term.cur(); cur != nil {
		cur.focus = true
	}
}

func (s *Shell) applyTermFindStatus(st terminal.SearchStatus) {
	f := &s.term.find
	f.searching = st.Searching
	f.searched = st.Text != ""
	f.total = st.Total
	f.selected = st.Selected
}

func (s *Shell) runTermFind(backward bool) {
	f := &s.term.find
	cur := s.term.cur()
	if cur == nil || cur.t == nil {
		return
	}
	if f.term != nil && f.term != cur.t {
		f.term.EndSearch()
	}
	f.term = cur.t
	q := f.query
	if strings.TrimSpace(q) == "" {
		f.term.EndSearch()
		f.lastQuery = ""
		f.total, f.selected, f.searching, f.searched = 0, 0, false, false
		return
	}
	if f.lastQuery != q {
		f.lastQuery = q
		f.term.Search(q)
	} else if backward {
		f.term.SearchPrevious()
	} else {
		f.term.SearchNext()
	}
	s.applyTermFindStatus(f.term.SearchStatus())
}

func (s *Shell) termFindBar(c *ui.Context) {
	f := &s.term.find
	if !f.open {
		return
	}
	cur := s.term.cur()
	if cur == nil || cur.t == nil {
		s.closeTermFind()
		return
	}
	if f.term != cur.t {
		if f.term != nil {
			f.term.EndSearch()
		}
		f.term = cur.t
		f.lastQuery = ""
		if strings.TrimSpace(f.query) != "" {
			s.runTermFind(false)
		}
	}
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	k := gorexColorsOf(t.Dark)
	row := ui.Row(c.Key("term-find-bar")).FillWidth().Height(32).Shrink(0).Padding(0, 10).Gap(6).AlignItems(ui.Center).
		Background(designRoles(t.Dark).Surface).BorderWidth(0, 0, 1, 0).BorderColor(tokens.BorderSubtle)
	if row.Shortcut(0, ui.KeyEscape) {
		s.closeTermFind()
		return
	}
	row.Children(func() {
		field := searchField(c.Key("term-find-input"), &f.query).Width(240).Label(T(c, "Find in terminal")).Placeholder(T(c, "Find in terminal"))
		if f.focus {
			field.AutoFocus()
			f.focus = false
		}
		if field.Changed() {
			s.runTermFind(false)
		}
		if strings.TrimSpace(f.query) != "" {
			if field.Shortcut(ui.Shift, ui.KeyEnter) {
				s.runTermFind(true)
			} else if field.Shortcut(0, ui.KeyEnter) {
				s.runTermFind(false)
			}
		}
		countText := ""
		if strings.TrimSpace(f.query) != "" && f.searched {
			if f.total > 0 {
				sel := f.selected
				if sel <= 0 {
					sel = 1
				}
				countText = strconv.Itoa(sel) + " / " + strconv.Itoa(f.total)
			} else {
				countText = tNow("No matches")
			}
		}
		if countText != "" {
			ui.Text(c, countText).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Shrink(0)
		}
		if f.searching {
			ui.Spinner(c).Size(12, 12)
		}
		if gorexIconButton(c, k, iconChevronUp, T(c, "Previous match"), T(c, "Previous match"), false, gorexPaneBtn, 12).Clicked() {
			s.runTermFind(true)
		}
		if gorexIconButton(c, k, iconChevronDown, T(c, "Next match"), T(c, "Next match"), false, gorexPaneBtn, 12).Clicked() {
			s.runTermFind(false)
		}
		ui.Spacer(c)
		if gorexIconButton(c, k, iconClose, T(c, "Close find"), T(c, "Close find"), false, gorexPaneBtn, 12).Clicked() {
			s.closeTermFind()
		}
	})
}
