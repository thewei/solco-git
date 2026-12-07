package nativeui

/**
 * [INPUT]: quick_all.go、quick_search_test.go 的 quickGraphShell（三个提交、feature / release/2026 分支、v1.0 标签、src/main.go）、headless ui.Tester
 * [OUTPUT]: 搜索中心 All 标签的合同：一次输入同时问四处（提交 / 引用 / 文件 / 代码各有自己的行）；↑↓ 在四组之间连着走；↵ 按所选行的种类打开（提交 → Commits、文件 → 在 Files 打开）；⌘1–⌘4 跳到各自的标签并保留输入；面板没开或在 Repos 时 quickScope 不接管键；⌘P 与标题搜索框打开的就是 All
 * [POS]: 2026-12-07 搜索中心的防线；匹配规则在各来源的同步里（已各有测试），这里只钉"并排摆出来、统一选择、按种类行动"
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func allKidRows(qo *quickOpenState) [quickKids]int {
	var out [quickKids]int
	for i := range quickKids {
		out[i] = qo.kidCount(i)
	}
	return out
}

func TestQuickAllAsksEverySourceAtOnce(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("main")
	pump.until(t, "every source answered", func() bool {
		settle(tt, pump, 1)
		n := allKidRows(w.quick.qo)
		return n[0] >= 1 && n[1] >= 1 && n[2] >= 1 && n[3] >= 1
	})
	n := allKidRows(w.quick.qo)
	t.Logf("rows per source: %v", n)
	items := w.quick.qo.allItems()
	if len(items) != min(n[0], quickAllRows)+min(n[1], quickAllRows)+min(n[2], quickAllRows)+min(n[3], quickAllRows) {
		t.Errorf("the list is the sources one after another, each capped: %d items for %v", len(items), n)
	}
	for i := 1; i < len(items); i++ {
		if items[i].kid < items[i-1].kid {
			t.Fatalf("sources keep their order (commits, refs, files, code): %v", items)
		}
	}
	for _, head := range []string{"Commits", "Branches & tags", "Files", "Code"} {
		if !tt.HasText(head) {
			t.Errorf("a source with rows has its heading %q: %q", head, tt.Texts())
		}
	}
	saveEvidence(t, "quick-all", tt)
}

func TestQuickAllArrowsWalkAcrossSourcesAndEnterActsByKind(t *testing.T) {
	w, pump, sh, tt, root := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("main")
	pump.until(t, "every source answered", func() bool {
		settle(tt, pump, 1)
		n := allKidRows(w.quick.qo)
		return n[0] >= 1 && n[1] >= 1 && n[2] >= 1
	})
	items := w.quick.qo.allItems()
	file := -1
	for i, it := range items {
		if quickKidTabs[it.kid] == quickTabFiles {
			file = i
			break
		}
	}
	if file < 1 {
		t.Fatalf("a file row after the commit and the ref: %v", items)
	}
	for range file {
		tt.Key(0, ui.KeyDown)
		settle(tt, pump, 1)
	}
	if w.quick.sel != file {
		t.Fatalf("↓ walks from the commits through the refs to the files: sel=%d want %d", w.quick.sel, file)
	}
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "the file opens", func() bool {
		settle(tt, pump, 1)
		return sh.rightPanel.selectedFilePath == filepath.Join(root, "src", "main.go")
	})
	if w.quick.open {
		t.Error("↵ closes the palette")
	}
}

func TestQuickAllEnterOnACommitShowsItInCommits(t *testing.T) {
	w, pump, sh, tt, root := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("#" + gitRun(t, root, "rev-parse", "--short=4", "main~1"))
	pump.until(t, "the commit answered", func() bool {
		settle(tt, pump, 1)
		return w.quick.qo.kidCount(0) >= 1
	})
	want := gitRun(t, root, "rev-parse", "main~1")
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "the commit is selected in Commits", func() bool {
		settle(tt, pump, 1)
		return sh.gdReviewingCommit() && sh.git.commitHash == want
	})
}

func TestQuickScopeKeysJumpToTheSourceAndKeepTheQuery(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	if w.quickScope(1) {
		t.Error("with the palette closed ⌘1 is the menu's")
	}
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type("main")
	settle(tt, pump, 3)
	for key, want := range map[ui.Key]int{ui.Key2: quickTabRefs, ui.Key3: quickTabFiles, ui.Key4: quickTabText, ui.Key1: quickTabCommits} {
		w.quick.tab = quickTabAll
		tt.Key(ui.Super, key)
		settle(tt, pump, 3)
		if w.quick.tab != want || w.quick.query != "main" {
			t.Errorf("⌘%d: tab=%d (want %d) query=%q", int(key-ui.Key0), w.quick.tab, want, w.quick.query)
		}
	}
	w.quick.tab = quickTabRepos
	if w.quickScope(2) {
		t.Error("on Repos ⌘2 is the menu's")
	}
}

// The scope switch sits under the query field with each source's hit count and
// the # / @ syntax hints beside it; the commit preview lists the commit's files
// and carries Show in Commits / Copy hash; ⇥ walks the scopes and keeps the
// query; the footer says how many results there are (design: app-search).
func TestQuickSearchWearsTheDesignsFieldScopeBarPreviewAndFooter(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	if !tt.HasText("esc") {
		t.Errorf("the empty field shows its esc keycap: %q", tt.Texts())
	}
	tt.Type("main")
	pump.until(t, "every source answered", func() bool {
		settle(tt, pump, 1)
		n := allKidRows(w.quick.qo)
		return n[0] >= 1 && n[1] >= 1 && n[2] >= 1 && n[3] >= 1
	})
	settle(tt, pump, 2)

	field, ok := tt.Access("Quick open")
	if !ok {
		t.Fatalf("no query field: %q", tt.Texts())
	}
	all, ok := tt.Find("All")
	if !ok || all.Y <= field.Bounds.Y {
		t.Errorf("the scope switch is under the field: field y=%v, All y=%v (found %v)", field.Bounds.Y, all.Y, ok)
	}
	counts, known := w.quick.quickScopeCounts()
	if !known[quickTabAll] || counts[quickTabAll] < 4 {
		t.Errorf("All counts the four sources: %v %v", counts, known)
	}
	for _, hint := range []string{"commit", "author"} {
		if !tt.HasText(hint) {
			t.Errorf("syntax hint %q missing: %q", hint, tt.Texts())
		}
	}
	for _, key := range []string{"↑↓ select", "↵ open", "⌘↵ reveal in tree", "⇥ next scope"} {
		if !tt.HasText(key) {
			t.Errorf("footer lacks %q: %q", key, tt.Texts())
		}
	}
	if line := quickResultsLine(&w.quick); line == "" || !tt.HasText(line) {
		t.Errorf("footer says how many results: %q", line)
	}
	pump.until(t, "the commit's files", func() bool {
		settle(tt, pump, 1)
		return len(w.quick.qo.files) > 0
	})
	settle(tt, pump, 2)
	for _, want := range []string{"Show in Commits", "Copy hash"} {
		if _, ok := tt.Access(want); !ok && !tt.HasText(want) {
			t.Errorf("commit preview lacks %q: %q", want, tt.Texts())
		}
	}
	saveEvidence(t, "quick-all-design", tt)

	tt.Key(0, ui.KeyTab)
	settle(tt, pump, 2)
	if w.quick.tab != quickTabCommits || w.quick.query != "main" {
		t.Errorf("⇥ moved to the next scope with the query kept: tab=%d query=%q", w.quick.tab, w.quick.query)
	}
}

// A hash prefix goes straight to the commit: the field wears the "hash prefix"
// pill, the row says "exact", the list says what happened, and the footer says
// how long it took (the design's app-search-hash).
func TestQuickSearchRecognisesAHashPrefix(t *testing.T) {
	w, pump, sh, tt, _ := quickGraphShell(t)
	short := sh.git.commits[0].Hash[:7]
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	tt.Type(short)
	pump.until(t, "the commit by its hash", func() bool {
		settle(tt, pump, 1)
		return w.quick.hashHit()
	})
	settle(tt, pump, 2)
	for _, want := range []string{"hash prefix", "exact", "A hash prefix goes straight to the commit. Type more characters to narrow it."} {
		if !tt.HasText(want) {
			t.Errorf("a hash prefix shows %q: %q", want, tt.Texts())
		}
	}
	pump.until(t, "every source answered", func() bool { settle(tt, pump, 1); _, ok := w.quick.qo.answeredIn(); return ok })
	if line := quickResultsLine(&w.quick); line == "" || !tt.HasText(line) || !containsText(tt, " ms") {
		t.Errorf("the footer names the time the answer took: %q", line)
	}
	saveEvidence(t, "quick-hash", tt)

	tt.Type("zz") // no longer a hash prefix
	settle(tt, pump, 2)
	if tt.HasText("hash prefix") {
		t.Error("a query that is not a hash has no hash pill")
	}
}

// "/" asks for a path (Files alone), ">" for an action (the menu's verbs, run
// from the palette).
func TestQuickSearchPathAndActionSyntax(t *testing.T) {
	w, pump, _, tt, _ := quickGraphShell(t)
	w.openQuickTab(quickTabAll)
	settle(tt, pump, 3)
	for _, hint := range []string{"path", "action"} {
		if !tt.HasText(hint) {
			t.Errorf("syntax hint %q missing: %q", hint, tt.Texts())
		}
	}

	tt.Type("/main")
	pump.until(t, "the files", func() bool { settle(tt, pump, 1); return w.quick.qo.kidCount(2) >= 1 })
	n := allKidRows(w.quick.qo)
	if n[0] != 0 || n[1] != 0 || n[3] != 0 {
		t.Errorf("a path asks Files only: rows per source %v", n)
	}
	// a file's row is its name over its folder
	name, ok1 := tt.Find("main.go")
	dir, ok2 := tt.Find("src")
	if !ok1 || !ok2 || dir.Y <= name.Y+10 || name.H < 36 {
		t.Errorf("the file row is two lines, name over folder: %+v %+v", name, dir)
	}
	saveEvidence(t, "quick-path", tt)

	w.quick.query = ">fetch"
	settle(tt, pump, 3)
	if !tt.HasText("Actions") || !tt.HasText("1 action") {
		t.Errorf("'>fetch' lists the actions with that word only: %q", tt.Texts())
	}
	saveEvidence(t, "quick-actions", tt)
	tt.Key(0, ui.KeyEnter)
	settle(tt, pump, 3)
	if w.quick.open {
		t.Error("running an action closes the palette")
	}
}
