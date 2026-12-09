package nativeui

/**
 * [INPUT]: commit_filter_picker.go、commits_filter_bar.go 的 Author / Path 弹层、真实临时仓库、headless ui.Tester
 * [OUTPUT]: Author / Path 筛选"输入 + 下拉"的合同：弹层列出已知的作者 / 文件夹与文件；输入过滤候选；↓ 走候选、↵ 取所选并应用；点候选直接应用；没走过候选时 ↵ 应用输入的文本（任意文本照样可用）；matchPickOptions 的排序
 * [POS]: 2026-12-09 用户要求"Author / Path 做成输入加 select"的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMatchPickOptionsRanksPrefixFirstAndKeepsOnlyContainingEveryWord(t *testing.T) {
	opts := []commitPickOption{{value: "docs/api"}, {value: "src/api"}, {value: "api"}, {value: "src/lib"}}
	vals := func(os []commitPickOption) []string {
		var out []string
		for _, o := range os {
			out = append(out, o.value)
		}
		return out
	}
	if got, want := vals(matchPickOptions(opts, "api", 10)), []string{"api", "docs/api", "src/api"}; !reflect.DeepEqual(got, want) {
		t.Errorf("api → %q, want %q", got, want)
	}
	if got, want := vals(matchPickOptions(opts, "src api", 10)), []string{"src/api"}; !reflect.DeepEqual(got, want) {
		t.Errorf("src api → %q, want %q", got, want)
	}
	if got := matchPickOptions(opts, "", 2); len(got) != 2 || got[0].value != "docs/api" {
		t.Errorf("a blank query lists in order, capped: %+v", got)
	}
}

func TestAuthorPillOffersKnownAuthorsAndEnterTakesTheChosenOne(t *testing.T) {
	root := gitFixture(t, "pick-author")
	sh, pump, tt := historyShell(t, root)
	if err := tt.Click("Author"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 2)
	if !tt.HasText("Test") {
		t.Fatalf("the Author popover lists the authors read so far: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	settle(tt, pump, 1)
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !sh.gitMore.cfilter.loading && sh.commitFilterOn() })
	if got := sh.gitMore.cfilter.applied.Author; got != "Test" {
		t.Fatalf("↓ ↵ applies the highlighted author, applied %q", got)
	}
}

func TestPathPillListsFoldersThenFilesAndFreeTextStillApplies(t *testing.T) {
	root := gitFixture(t, "pick-path")
	sh, pump, tt := historyShell(t, root)
	if err := tt.Click("Path"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the file index", func() bool { settle(tt, pump, 1); return sh.filesSearch.indexReady })
	settle(tt, pump, 2)
	saveEvidence(t, "commit-filter-path-picker", tt)
	opts, ready := sh.commitPathOptions()
	if !ready || len(opts) < 3 || !opts[0].dir || opts[0].value != "src" {
		t.Fatalf("folders come first, shallowest first: ready=%v %+v", ready, opts)
	}
	if !tt.HasText("src") {
		t.Errorf("the popover draws the candidates: %q", tt.Texts())
	}
	// Free text that matches nothing known still applies.
	tt.Type("zzz-not-known")
	settle(tt, pump, 1)
	if !tt.HasText("No known match — Enter applies what you typed") {
		t.Errorf("an unknown text says Enter applies it: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt, pump, 2)
	if got := sh.gitMore.cfilter.applied.Path; got != "zzz-not-known" {
		t.Errorf("the typed text is applied as the path, got %q", got)
	}
}

func TestFiltersPanelPathOffersTheFoldersAndAFilledCandidateIsNotYetApplied(t *testing.T) {
	root := gitFixture(t, "pick-path-panel")
	sh, pump, tt := historyShell(t, root)
	if err := tt.Click("Commit filters"); err != nil {
		t.Fatal(err)
	}
	pump.until(t, "the file index", func() bool { settle(tt, pump, 1); return sh.filesSearch.indexReady })
	settle(tt, pump, 2)
	if err := tt.Click("Filter path"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 1)
	if !tt.HasText("src") {
		t.Fatalf("the panel's Path lists the repository's folders under the field: %q", tt.Texts())
	}
	saveEvidence(t, "commit-filter-panel-path", tt)

	// ↓ ↵ fills the field with the candidate; the dates may still be to fill in.
	tt.Key(0, ui.KeyDown)
	settle(tt, pump, 1)
	tt.Key(0, ui.KeyEnter)
	settle(tt, pump, 2)
	f := &sh.gitMore.cfilter
	if f.path != "src" || sh.commitFilterOn() || !f.open {
		t.Fatalf("a chosen candidate fills the field and leaves the panel open: path=%q on=%v open=%v", f.path, sh.commitFilterOn(), f.open)
	}
	// Enter on the text as it stands applies.
	tt.Key(0, ui.KeyEnter)
	pump.until(t, "Git's answer", func() bool { settle(tt, pump, 1); return !f.loading && sh.commitFilterOn() })
	if got := f.applied.Path; got != "src" {
		t.Errorf("applied path %q", got)
	}
}
