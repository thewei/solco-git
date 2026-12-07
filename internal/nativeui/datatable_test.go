package nativeui

import (
	"testing"

	"github.com/thewei/solco-git/internal/settings"
)

/**
 * [INPUT]: datatable.go 的 tableSpec / tableLayout / nextTableSort / 拖动与重置的偏好读写（无窗口的 Shell，applySettings 落在本地快照）
 * [OUTPUT]: 数据表的合同：排序 无→升→降→无；列宽按列的上下限夹住；偏好里认不得的列与越界的宽度被忽略；拖动中只改临时宽度、松手才进偏好；重置回到默认并清掉偏好里的条目；可选列能关掉、弹性列不能；窄窗口按 ShowFrom 收列
 * [POS]: 与 Commits 的绘制分开：这里只验证"列是什么、记住什么"，绘制由 commits_table_test.go 在真实窗口里验证
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

var testTable = tableSpec{Name: "t", Cols: []tableColumn{
	{ID: "subject", Title: "Subject", Flex: true, Sortable: true},
	{ID: "author", Title: "Author", Width: 90, Min: 60, Max: 200, Sortable: true, Optional: true, ShowFrom: 700},
	{ID: "date", Title: "Date", Width: 62, Sortable: true, Optional: true},
}}

func TestSortCyclesAscendingDescendingOff(t *testing.T) {
	s := tableSort{}
	s = nextTableSort(s, "date")
	if s != (tableSort{ID: "date"}) {
		t.Fatalf("first click sorts ascending, got %+v", s)
	}
	s = nextTableSort(s, "date")
	if s != (tableSort{ID: "date", Desc: true}) {
		t.Fatalf("second click sorts descending, got %+v", s)
	}
	if s = nextTableSort(s, "date"); s.Active() {
		t.Fatalf("third click clears the sort, got %+v", s)
	}
	if s = nextTableSort(tableSort{ID: "date", Desc: true}, "author"); s != (tableSort{ID: "author"}) {
		t.Fatalf("another column starts ascending, got %+v", s)
	}
}

func TestColumnWidthsAreClamped(t *testing.T) {
	author, _ := testTable.col("author")
	date, _ := testTable.col("date")
	for _, tc := range []struct {
		col  tableColumn
		in   float32
		want float32
	}{
		{author, 10, 60}, {author, 120, 120}, {author, 900, 200}, {date, 5, tableMinColumnWidth}, {date, 9999, tableMaxColumnWidth},
	} {
		if got := clampColumnWidth(tc.col, tc.in); got != tc.want {
			t.Errorf("clampColumnWidth(%s, %v) = %v, want %v", tc.col.ID, tc.in, got, tc.want)
		}
	}
}

func TestDraggingChangesTheLiveWidthAndSettlingSavesIt(t *testing.T) {
	s := &Shell{}
	author, _ := testTable.col("author")
	l := s.tableLayout(testTable, 1000)
	if l.width(author) != 90 {
		t.Fatalf("default width is the column's own, got %v", l.width(author))
	}
	s.tableWidthDragged(l, author, -30) // the left edge dragged 30 points left
	if got := s.tableLayout(testTable, 1000).width(author); got != 120 {
		t.Fatalf("a drag widens a right-anchored column: got %v, want 120", got)
	}
	if len(s.settings.Workbench.Tables) != 0 {
		t.Fatal("nothing is written while the drag is in flight")
	}
	s.tableWidthSettled("t", author)
	if got := s.settings.Workbench.Tables["t"].Widths["author"]; got != 120 {
		t.Fatalf("the settled width is saved, got %d", got)
	}
	if got := s.tableLayout(testTable, 1000).width(author); got != 120 {
		t.Fatalf("the saved width survives the next frame, got %v", got)
	}

	// Dragged back to the default, the entry disappears from the preferences.
	l = s.tableLayout(testTable, 1000)
	s.tableWidthDragged(l, author, 30)
	s.tableWidthSettled("t", author)
	if _, ok := s.settings.Workbench.Tables["t"]; ok {
		t.Fatalf("a layout equal to the defaults is not remembered: %+v", s.settings.Workbench.Tables)
	}
}

func TestResetsReturnToTheDefaults(t *testing.T) {
	s := &Shell{}
	author, _ := testTable.col("author")
	s.tableWidthDragged(s.tableLayout(testTable, 1000), author, -40)
	s.tableWidthSettled("t", author)
	s.setTableSort("t", tableSort{ID: "date", Desc: true})
	s.toggleTableColumn("t", "date")

	s.resetTableWidths("t")
	got := s.settings.Workbench.Tables["t"]
	if len(got.Widths) != 0 || got.SortColumn != "date" || len(got.Hidden) != 1 {
		t.Fatalf("Reset Column Widths touches only the widths: %+v", got)
	}
	s.resetTable("t")
	if _, ok := s.settings.Workbench.Tables["t"]; ok {
		t.Fatalf("Reset Columns & Sort forgets the table: %+v", s.settings.Workbench.Tables)
	}
}

func TestSavedNonsenseIsIgnored(t *testing.T) {
	s := &Shell{}
	s.saveTable("t", func(ts *settings.TableSettings) {
		ts.Widths = map[string]int{"author": 9999, "gone": 70}
		ts.SortColumn = "gone"
		ts.Hidden = []string{"subject", "gone", "date"}
	})
	l := s.tableLayout(testTable, 1000)
	author, _ := testTable.col("author")
	if l.width(author) != 200 {
		t.Fatalf("a width past the column's Max is clamped, got %v", l.width(author))
	}
	if l.sort.Active() {
		t.Fatalf("a sort on a column the table no longer has is dropped, got %+v", l.sort)
	}
	subject, _ := testTable.col("subject")
	date, _ := testTable.col("date")
	if !l.shown(subject) {
		t.Fatal("the flexible column can never be hidden")
	}
	if l.shown(date) {
		t.Fatal("an optional column the user turned off stays off")
	}
}

func TestNarrowWindowsDropColumnsByShowFrom(t *testing.T) {
	s := &Shell{}
	author, _ := testTable.col("author")
	if s.tableLayout(testTable, 650).shown(author) {
		t.Fatal("below ShowFrom the author column is dropped")
	}
	if !s.tableLayout(testTable, 700).shown(author) {
		t.Fatal("from ShowFrom on the author column shows")
	}
}
