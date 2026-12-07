package nativeui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

/**
 * [INPUT]: commits_table.go 的排序 / 计数文案 / 列定义，真实窗口里的 Commits 表（git fast-import 造出的长历史）
 * [OUTPUT]: 合同：排序稳定、只排已载行且不改源；计数如实（不夸大、千分位）；列头点击排序并写进偏好、说明条出现；到列表末尾自动读下一页直到全部载入，期间页脚写「已载 N / 共 M」；有搜索 / 排序时不自动加载
 * [POS]: Commits 数据表与无限加载的回归；拖拽列宽的偏好读写在 datatable_test.go
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

func TestSortCommitsIsStableAndLeavesTheSourceAlone(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 1, 1, 0, m, 0, 0, time.UTC) }
	src := []gitworkbench.CommitInfo{
		{Hash: "a", Subject: "banana", Author: "Zed", Time: at(3)},
		{Hash: "b", Subject: "Apple", Author: "amy", Time: at(1)},
		{Hash: "c", Subject: "cherry", Author: "amy", Time: at(2)},
	}
	order := func(rows []gitworkbench.CommitInfo) string {
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(r.Hash)
		}
		return b.String()
	}
	for _, tc := range []struct {
		by   tableSort
		want string
	}{
		{tableSort{}, "abc"},
		{tableSort{ID: "subject"}, "bac"}, // case-insensitive
		{tableSort{ID: "subject", Desc: true}, "cab"},
		{tableSort{ID: "author"}, "bca"}, // amy, amy (source order b, c), then Zed
		{tableSort{ID: "date"}, "bca"},
		{tableSort{ID: "date", Desc: true}, "acb"},
		{tableSort{ID: "hash"}, "abc"}, // not a sortable column: left as is
	} {
		if got := order(sortCommits(src, tc.by)); got != tc.want {
			t.Errorf("sort %+v = %s, want %s", tc.by, got, tc.want)
		}
	}
	if order(src) != "abc" {
		t.Fatalf("sorting reordered its source: %s", order(src))
	}
}

func TestCommitsCountsNeverClaimMoreThanIsKnown(t *testing.T) {
	for _, tc := range []struct {
		loaded, total, matches int
		want                   string
	}{
		{1, 1, -1, "1 commit"},
		{200, 200, -1, "200 commits"},
		{200, 5321, -1, "200 of 5,321 commits"},
		{20000, 54321, -1, "20,000 of 54,321 commits"},
		{1200, 0, -1, "1,200 commits"}, // total not read yet: only what is loaded
		{200, 200, 12, "12 of 200 commits"},
		{200, 5321, 12, "12 matches in 200 loaded"},
		{200, 5321, 1, "1 match in 200 loaded"},
	} {
		if got := commitsSummary("en", tc.loaded, tc.total, tc.matches); got != tc.want {
			t.Errorf("commitsSummary(en, %d, %d, %d) = %q, want %q", tc.loaded, tc.total, tc.matches, got, tc.want)
		}
	}
	if got := commitsFooterNote("en", 200, 200); got != "" {
		t.Errorf("everything loaded needs no footer, got %q", got)
	}
	if got := commitsFooterNote("en", 200, 5321); got != "200 of 5,321 commits loaded" {
		t.Errorf("footer = %q", got)
	}
	if got := commitsFooterNote("en", gitworkbench.MaxGraphLimit, 54321); !strings.Contains(got, "at most 20,000") {
		t.Errorf("the list's limit is named when it is the reason: %q", got)
	}
	if got := commitsSortNote("en", "Date", true, 200, 5321); !strings.Contains(got, "only the 200 loaded") || !strings.Contains(got, "5,321") {
		t.Errorf("a sort of a partial list says so: %q", got)
	}
	if got := commitsSortNote("en", "Date", false, 200, 200); strings.Contains(got, "only") {
		t.Errorf("a sort of everything claims no limit: %q", got)
	}
}

// longHistory is a repository whose "work" branch holds n commits, c1 … cn,
// written by one git fast-import so a few hundred cost one process.
func longHistory(t *testing.T, name string, n int) string {
	t.Helper()
	root := gitFixture(t, name)
	emptyBranch(t, root, "work")
	var in strings.Builder
	for i := 1; i <= n; i++ {
		msg := fmt.Sprintf("c%d", i)
		fmt.Fprintf(&in, "commit refs/heads/work\ncommitter Test <test@example.com> %d +0000\ndata %d\n%s\n", 1700000000+i, len(msg), msg)
		// A later commit to the same ref continues it: no "from" needed.
		fmt.Fprintf(&in, "M 100644 inline f.txt\ndata %d\nline %d\n\n", len(fmt.Sprintf("line %d\n", i)), i)
	}
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(in.String())
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v: %s", err, out)
	}
	gitRun(t, root, "reset", "-q", "--hard", "work")
	return root
}

func TestTheListLoadsToTheEndAsItIsScrolledAndSaysSoHonestly(t *testing.T) {
	root := longHistory(t, "long-history", 450)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the real total", func() bool { return sh.git.commitTotal == 450 })
	if got := len(sh.git.commits); got != gitGraphDefaultWindow {
		t.Fatalf("the first page is %d commits, got %d", gitGraphDefaultWindow, got)
	}
	settle(tt, pump, 2)
	if !tt.HasText("200 of 450 commits loaded") {
		t.Fatalf("the footer states what is loaded and what is not: %q", tt.Texts())
	}
	if !tt.HasText("200 of 450 commits") {
		t.Fatalf("the head's count is the real one: %q", tt.Texts())
	}

	// Scrolling to the bottom reads the next page, and the next, until all are.
	at, ok := tt.Find("c450")
	if !ok {
		t.Fatalf("the newest commit is a row: %q", tt.Texts())
	}
	for i := 0; i < 40 && len(sh.git.commits) < 450; i++ {
		tt.Scroll(at.X+at.W/2, at.Y+at.H/2, 0, 20000)
		settle(tt, pump, 2)
		time.Sleep(20 * time.Millisecond)
	}
	if got := len(sh.git.commits); got != 450 {
		t.Fatalf("scrolling to the end should have loaded all 450 commits, got %d", got)
	}
	settle(tt, pump, 2)
	if tt.HasText("commits loaded") {
		t.Fatalf("with everything loaded the footer goes: %q", tt.Texts())
	}
	if !tt.HasText("450 commits") {
		t.Fatalf("the head says 450 commits: %q", tt.Texts())
	}
}

func TestSortingTheHeadOrdersOnlyWhatIsLoadedAndSaysSo(t *testing.T) {
	root := longHistory(t, "sort-history", 250)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the real total", func() bool { return sh.git.commitTotal == 250 })

	sh.setTableSort("commits", tableSort{ID: "subject"})
	settle(tt, pump, 3)
	if got := sh.settings.Workbench.Tables["commits"].SortColumn; got != "subject" {
		t.Fatalf("the sort is remembered in the preferences, got %q", got)
	}
	if !tt.HasText("only the 200 loaded commits are ordered, not all 250") {
		t.Fatalf("the sort bar says what the sort covers: %q", tt.Texts())
	}
	if sh.commitsAutoLoads() {
		t.Fatal("a sorted list does not chase more rows by itself")
	}
	if err := tt.Click("Clear Sort"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	if sh.tableLayout(commitsTable, 0).sort.Active() || tt.HasText("loaded commits are ordered") {
		t.Fatalf("Clear Sort returns to the graph order: %+v", sh.settings.Workbench.Tables)
	}
	if !sh.commitsAutoLoads() {
		t.Fatal("the unsorted, unfiltered list loads as it is scrolled")
	}
}

func TestColumnHeadClickCyclesTheSort(t *testing.T) {
	root := longHistory(t, "head-click", 30)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the real total", func() bool { return sh.git.commitTotal == 30 })
	settle(tt, pump, 2)
	for i, want := range []tableSort{{ID: "date"}, {ID: "date", Desc: true}, {}} {
		if err := tt.Click("Date"); err != nil {
			t.Fatalf("click %d: %v", i+1, err)
		}
		settle(tt, pump, 2)
		if got := sh.tableLayout(commitsTable, 0).sort; got != want {
			t.Fatalf("after click %d the sort is %+v, want %+v", i+1, got, want)
		}
	}
}

func TestDraggingAColumnHandleWidensItAndRemembersIt(t *testing.T) {
	root := longHistory(t, "drag-col", 30)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the real total", func() bool { return sh.git.commitTotal == 30 })
	settle(tt, pump, 2)
	author, _ := commitsTable.col("author")
	widthNow := func() float32 { return sh.tableLayout(commitsTable, sh.gitCenterWidth(1280)).width(author) }
	before := widthNow()

	// The head's own Author pill is not the column: the handle is the
	// column's "Resize Author column" grip, just left of its cell.
	grip, ok := tt.Access("Resize Author column")
	if !ok {
		t.Fatalf("no Author column handle: %q", tt.Texts())
	}
	x, y := grip.Bounds.X+grip.Bounds.W/2, grip.Bounds.Y+grip.Bounds.H/2
	tt.Press(x, y)
	tt.Move(x-20, y)
	tt.Frame()
	tt.Move(x-40, y)
	tt.Frame()
	if got := widthNow(); got <= before {
		t.Fatalf("dragging left widens a right-anchored column: %v -> %v", before, got)
	}
	if len(sh.settings.Workbench.Tables) != 0 {
		t.Fatalf("nothing is written while the pointer is down: %+v", sh.settings.Workbench.Tables)
	}
	tt.Release(x-40, y)
	settle(tt, pump, 2)
	saved := sh.settings.Workbench.Tables["commits"].Widths["author"]
	if saved <= int(before) {
		t.Fatalf("letting go writes the width down: saved %d, was %v", saved, before)
	}
	if got := widthNow(); got != float32(saved) {
		t.Fatalf("the layout reads the saved width back: %v vs %d", got, saved)
	}

	// The head's menu resets it.
	if err := tt.RightClick("Sort by author"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Reset Column Widths"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if _, ok := sh.settings.Workbench.Tables["commits"]; ok {
		t.Fatalf("Reset Column Widths forgets the layout: %+v", sh.settings.Workbench.Tables)
	}
	saveEvidence(t, "commits-table", tt)
}

// The Commits head is the design's: the search field, then Branch / Author /
// Path pills, always there; rows are 28 high; the Author pill asks Git for the
// commits of that author and the list shrinks to them (design: app-commits).
func TestCommitsHeadWearsTheDesignsFilterBarAndRowsAre28(t *testing.T) {
	root := gitFixture(t, "bar")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "by ann", "--author", "Ann Lee <ann.lee@example.com>")
	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	sh.showGitCommits()
	pump.until(t, "the commits", func() bool {
		settle(tt, pump, 1)
		return sh.git != nil && len(sh.git.commits) >= 3
	})
	settle(tt, pump, 2)
	for _, name := range []string{"Search commits", "Branch", "Author", "Path"} {
		if _, ok := tt.Access(name); !ok {
			t.Errorf("the Commits head has no %q: %q", name, tt.Texts())
		}
	}
	if !tt.HasText("Branch: ") && !tt.HasText("Branch") {
		t.Errorf("the Branch pill says its scope: %q", tt.Texts())
	}
	if gitGraphRowH != 28 || tableHeadHeight != 28 {
		t.Errorf("row %v / column head %v, the design says 28 / 28", gitGraphRowH, tableHeadHeight)
	}
	saveEvidence(t, "commits-head", tt)

	total := len(sh.git.commits)
	sh.setCommitFilterField(func(f *commitFilterState) { f.author = "ann lee" })
	pump.until(t, "Git's answer", func() bool {
		settle(tt, pump, 1)
		return sh.commitFilterOn() && !sh.gitMore.cfilter.loading && len(sh.gitMore.cfilter.commits) > 0
	})
	got := sh.gitMore.cfilter.commits
	if len(got) != 1 || got[0].Subject != "by ann" || total <= 1 {
		t.Errorf("the author filter keeps only Ann's commit: %d of %d (%v)", len(got), total, got)
	}
	settle(tt, pump, 2)
	saveEvidence(t, "commits-head-author", tt)
}
