package nativeui

/**
 * [INPUT]: internal/settings 的 Workbench.Tables（TableSettings：列宽 / 排序 / 隐藏列）、ds_components.go 的 splitDrag 手势习惯、shell.go 的 applySettings、icons.go
 * [OUTPUT]: 数据表的共用件——tableColumn / tableSpec（列的定义：首列弹性、其余定宽并右锚定，所以每个定宽列的左边缘就是拖拽把手）、tableSort + nextTableSort（无 → 升 → 降 → 无）、tableLayout（把偏好、拖动中的临时宽度与窗口宽度折成这一帧的列宽 / 可见列）、Shell.tableHeader（列头：标题、排序箭头、拖拽把手、右键菜单：显示的列 / 重置列宽 / 重置列与排序；双击把手恢复该列默认）、clampColumnWidth
 * [POS]: 2026-12-07 UI v2：Commits 先用；Reflog、之后的表格走同一件，不再各画各的列头。偏好按表名存（settings.json workbench.tables），不含内容；拖动中只改内存里的临时宽度，松手那一帧才写盘（同 pane_sizes.go 的习惯）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/settings"
)

// Column width bounds when a column does not name its own.
const (
	tableMinColumnWidth float32 = 48
	tableMaxColumnWidth float32 = 480
	// tableHeadHeight is the column head strip: the design's .dt-h, 28.
	tableHeadHeight float32 = 28
)

// tableColumn is one column. Exactly one column per table is Flex: it takes
// what the fixed ones leave. A fixed column is anchored to the right, so the
// drag handle sits on its left edge and dragging it left widens it.
type tableColumn struct {
	ID    string
	Title string
	// TitleKey is the catalog key of the title ("" draws Title as it is).
	TitleKey string
	Flex     bool
	// Width is a fixed column's default; Min and Max bound a dragged one (the
	// package defaults apply when zero).
	Width, Min, Max float32
	// Auto, when set, is the default width for the content width at hand (a
	// column that is only an avatar on a narrow window); a width the user
	// dragged replaces it.
	Auto     func(contentW float32) float32
	Sortable bool
	// ShowFrom is the content width from which the column shows at all (the
	// responsive drop of the old Commits list: author, then age); 0 = always.
	ShowFrom float32
	// Optional columns can be turned off from the head's menu; the flexible
	// column never can.
	Optional bool
}

// tableSpec is a table's name (its key in the preferences) and its columns in
// display order.
type tableSpec struct {
	Name string
	Cols []tableColumn
}

// col finds a column by id.
func (sp tableSpec) col(id string) (tableColumn, bool) {
	for _, col := range sp.Cols {
		if col.ID == id {
			return col, true
		}
	}
	return tableColumn{}, false
}

// tableSort is the column a table is sorted by; the zero value is the source's
// own order.
type tableSort struct {
	ID   string
	Desc bool
}

// Active reports a sorted table.
func (t tableSort) Active() bool { return t.ID != "" }

// nextTableSort is what a click on column id does: another column starts
// ascending; the same column goes ascending → descending → off.
func nextTableSort(cur tableSort, id string) tableSort {
	switch {
	case cur.ID != id:
		return tableSort{ID: id}
	case !cur.Desc:
		return tableSort{ID: id, Desc: true}
	default:
		return tableSort{}
	}
}

// clampColumnWidth keeps a width inside its column's bounds.
func clampColumnWidth(col tableColumn, w float32) float32 {
	lo, hi := col.Min, col.Max
	if lo <= 0 {
		lo = tableMinColumnWidth
	}
	if hi <= 0 {
		hi = tableMaxColumnWidth
	}
	return clampF(w, lo, max(lo, hi))
}

// tableLayout is a table as one frame draws it.
type tableLayout struct {
	spec   tableSpec
	widths map[string]float32
	sort   tableSort
	hidden map[string]bool
	// contentW is the width the columns share, for ShowFrom.
	contentW float32
}

// tableLayout folds the remembered layout, a drag in flight and the content
// width into this frame's columns. A saved id the table no longer has, or a
// width outside its bounds, is ignored rather than trusted.
func (s *Shell) tableLayout(spec tableSpec, contentW float32) tableLayout {
	saved := s.settings.Workbench.Tables[spec.Name]
	l := tableLayout{spec: spec, widths: map[string]float32{}, hidden: map[string]bool{}, contentW: contentW}
	for _, col := range spec.Cols {
		if col.Flex {
			continue
		}
		w, own := col.Width, false
		if v, ok := saved.Widths[col.ID]; ok && v > 0 {
			w, own = float32(v), true
		}
		if v, ok := s.tableLive[spec.Name][col.ID]; ok {
			w, own = v, true
		}
		switch {
		case own:
			w = clampColumnWidth(col, w)
		case col.Auto != nil && contentW > 0:
			w = col.Auto(contentW)
		}
		l.widths[col.ID] = w
	}
	for _, id := range saved.Hidden {
		if col, ok := spec.col(id); ok && col.Optional {
			l.hidden[id] = true
		}
	}
	if col, ok := spec.col(saved.SortColumn); ok && col.Sortable {
		l.sort = tableSort{ID: col.ID, Desc: saved.SortDesc}
	}
	return l
}

// shown reports whether a column is drawn: not turned off, and wide enough
// room for its ShowFrom.
func (l tableLayout) shown(col tableColumn) bool {
	return !l.hidden[col.ID] && (col.ShowFrom <= 0 || l.contentW <= 0 || l.contentW >= col.ShowFrom)
}

// width is a fixed column's width this frame.
func (l tableLayout) width(col tableColumn) float32 { return l.widths[col.ID] }

// saveTable rewrites one table's remembered layout; a layout equal to the
// defaults is deleted so a later change of a default reaches it.
func (s *Shell) saveTable(name string, edit func(*settings.TableSettings)) {
	s.applySettings(func(cfg *settings.Settings) error {
		ts := cfg.Workbench.Tables[name]
		edit(&ts)
		if ts.IsZero() {
			delete(cfg.Workbench.Tables, name)
			return nil
		}
		if cfg.Workbench.Tables == nil {
			cfg.Workbench.Tables = map[string]settings.TableSettings{}
		}
		cfg.Workbench.Tables[name] = ts
		return nil
	})
}

// setTableSort remembers the table's sort (the zero tableSort clears it).
func (s *Shell) setTableSort(name string, to tableSort) {
	s.saveTable(name, func(ts *settings.TableSettings) { ts.SortColumn, ts.SortDesc = to.ID, to.Desc })
}

// resetTableWidths puts every column back to its default width.
func (s *Shell) resetTableWidths(name string) {
	delete(s.tableLive, name)
	s.saveTable(name, func(ts *settings.TableSettings) { ts.Widths = nil })
}

// resetTable returns the whole table (widths, sort, hidden columns) to its defaults.
func (s *Shell) resetTable(name string) {
	delete(s.tableLive, name)
	s.saveTable(name, func(ts *settings.TableSettings) { *ts = settings.TableSettings{} })
}

// toggleTableColumn turns an optional column on or off.
func (s *Shell) toggleTableColumn(name, id string) {
	s.saveTable(name, func(ts *settings.TableSettings) {
		for i, h := range ts.Hidden {
			if h == id {
				ts.Hidden = append(ts.Hidden[:i:i], ts.Hidden[i+1:]...)
				return
			}
		}
		ts.Hidden = append(ts.Hidden, id)
	})
}

// tableWidthDragged records a drag of column col by dx points (left = wider for
// a right-anchored column). It only touches the in-memory width; tableHeader
// writes it down when the drag ends.
func (s *Shell) tableWidthDragged(l tableLayout, col tableColumn, dx float32) {
	if s.tableLive == nil {
		s.tableLive = map[string]map[string]float32{}
	}
	if s.tableLive[l.spec.Name] == nil {
		s.tableLive[l.spec.Name] = map[string]float32{}
	}
	s.tableLive[l.spec.Name][col.ID] = clampColumnWidth(col, l.width(col)-dx)
}

// tableWidthSettled writes a dragged width into the preferences and drops the
// temporary one.
func (s *Shell) tableWidthSettled(name string, col tableColumn) {
	w, ok := s.tableLive[name][col.ID]
	if !ok {
		return
	}
	delete(s.tableLive[name], col.ID)
	s.saveTable(name, func(ts *settings.TableSettings) {
		if ts.Widths == nil {
			ts.Widths = map[string]int{}
		}
		if w == col.Width {
			delete(ts.Widths, col.ID)
		} else {
			ts.Widths[col.ID] = int(w)
		}
	})
}

// tableHeader draws the column head and returns the sort after any click on
// it. pad and gap must be the rows' own horizontal padding and gap, so the
// head's cells and the rows' cells line up column for column.
func (s *Shell) tableHeader(c *ui.Context, l tableLayout, pad, gap float32) tableSort {
	t := c.Theme()
	tokens := s.tokens(t.Dark)
	muted := t.TextMuted
	sort := l.sort
	head := ui.Row(c).FillWidth().Height(tableHeadHeight).Shrink(0).Padding(0, pad).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tokens.BorderSubtle).Label(Tf(c, "{0} columns", l.spec.Name))
	head.ContextMenu(func(m *ui.Menu) { s.tableMenu(c, m, l) })
	head.Children(func() {
		for _, col := range l.spec.Cols {
			if !l.shown(col) {
				continue
			}
			if !col.Flex {
				// The handle takes the gap to the left of its column: the
				// column's left edge is where the pointer takes hold.
				drag := tableHandle(c, tokens, gap, columnTitle(c, col))
				if drag.Reset {
					delete(s.tableLive[l.spec.Name], col.ID)
					s.saveTable(l.spec.Name, func(ts *settings.TableSettings) { delete(ts.Widths, col.ID) })
				} else if drag.Held {
					s.tableWidthDragged(l, col, drag.DX)
				}
				if s.splitFinished("table:"+l.spec.Name+":"+col.ID, drag) && !drag.Reset {
					s.tableWidthSettled(l.spec.Name, col)
				}
			}
			cell := ui.Row(c).Gap(4).AlignItems(ui.Center).MinWidth(0).Height(tableHeadHeight)
			if col.Flex {
				cell.Grow(1)
			} else {
				cell.Width(l.width(col)).Shrink(0)
			}
			if col.Sortable {
				cell.Cursor(ui.CursorPointer).Label(Tf(c, "Sort by {0}", strings.ToLower(columnTitle(c, col))))
			}
			cell.Children(func() {
				ink := muted
				if sort.ID == col.ID {
					ink = t.Text
				}
				ui.Text(c, columnTitle(c, col)).FontSize(Typography().Micro).FontWeight(WeightMedium).TextColor(ink).SingleLine().PassThrough()
				if sort.ID == col.ID {
					glyph := iconChevronUp
					if sort.Desc {
						glyph = iconChevronDown
					}
					ui.Icon(c, glyph).Size(12, 12).TextColor(ink).Shrink(0).PassThrough()
				}
			})
			if col.Sortable && cell.Clicked() {
				sort = nextTableSort(sort, col.ID)
				s.setTableSort(l.spec.Name, sort)
			}
		}
	})
	return sort
}

// columnTitle is a column's title in the language shown.
func columnTitle(c *ui.Context, col tableColumn) string {
	if col.TitleKey != "" {
		return tr(c, col.TitleKey)
	}
	return col.Title
}

// tableHandle is a column's drag handle: a strip as wide as the rows' gap with
// a hairline in the middle that comes forward under the pointer.
func tableHandle(c *ui.Context, tokens DesignTokens, width float32, label string) splitDrag {
	strip := ui.Row(c).Width(width).Height(tableHeadHeight).Shrink(0).Center().Cursor(ui.CursorResizeEW).Label(Tf(c, "Resize {0} column", label))
	rest := tokens.BorderSubtle
	active := designRoles(c.Theme().Dark).LineStrong
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		line := rest
		if strip.Valid() && (strip.Hovered() || strip.Pressed()) {
			line = active
		}
		p.Fill(ui.Rect{X: r.X + (r.W-1)/2, Y: r.Y + (r.H-14)/2, W: 1, H: 14}, line, 0)
	})
	dx, dy, held := strip.Dragged()
	return splitDrag{DX: dx, DY: dy, Held: held, Reset: strip.DoubleClicked()}
}

// tableMenu is the head's context menu: which columns show, and the resets.
func (s *Shell) tableMenu(c *ui.Context, m *ui.Menu, l tableLayout) {
	for _, col := range l.spec.Cols {
		if !col.Optional {
			continue
		}
		if m.Item(columnTitle(c, col)).Checked(!l.hidden[col.ID]).Chosen() {
			s.toggleTableColumn(l.spec.Name, col.ID)
		}
	}
	m.Separator()
	if m.Item(tr(c, "table.menu.resetWidths")).Chosen() {
		s.resetTableWidths(l.spec.Name)
	}
	if m.Item(tr(c, "table.menu.resetAll")).Chosen() {
		s.resetTable(l.spec.Name)
	}
}
