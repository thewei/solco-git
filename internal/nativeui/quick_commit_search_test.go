package nativeui

/**
 * [INPUT]: quick_commit_search.go 的 quickCommitHits
 * [OUTPUT]: 在已读入的提交里搜的合同：每个词都要在某个字段（说明 / 作者 / 分支或标签名 / 日期）里；"#" 只按哈希前缀、"@" 只按作者；哈希前缀命中排最前；纯数字词不去撞日期；命中分支名的行记下是哪个引用；数量上限不影响总数
 * [POS]: 2026-12-09 ⌘P 的 Commits 不再让 Git 去 --grep 的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

func searchFixture() []gitworkbench.CommitInfo {
	at := func(day int) time.Time { return time.Date(2026, 12, day, 15, 4, 0, 0, time.Local) }
	return []gitworkbench.CommitInfo{
		{Hash: "aaaa111111111111", Short: "aaaa111", Subject: "Fix the queue order", Author: "Ann Lee", Time: at(9),
			Refs: []gitworkbench.CommitRef{{Kind: gitworkbench.RefBranch, Name: "main"}, {Kind: gitworkbench.RefTag, Name: "v1.2"}}},
		{Hash: "bbbb222222222222", Short: "bbbb222", Subject: "Add queue docs, issue 12", Author: "Bob Ray", Time: at(8)},
		{Hash: "cccc333333333333", Short: "cccc333", Subject: "Release notes", Author: "Ann Lee", Time: at(7),
			Refs: []gitworkbench.CommitRef{{Kind: gitworkbench.RefBranch, Name: "release/2026"}}},
	}
}

func hitSubjects(rows []quickCommitRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.c.Subject)
	}
	return strings.Join(out, "|")
}

func TestQuickCommitHitsEveryWordMustBeInSomeField(t *testing.T) {
	cs := searchFixture()
	for _, c := range []struct{ name, query, want string }{
		{"a subject word, any case", "QUEUE", "Fix the queue order|Add queue docs, issue 12"},
		{"words in different fields of one commit", "ann queue", "Fix the queue order"},
		{"the author", "bob", "Add queue docs, issue 12"},
		{"@ is the author only", "@ann", "Fix the queue order|Release notes"},
		{"@ is not a subject word", "@queue", ""},
		{"a branch name", "release/2026", "Release notes"},
		{"a tag name", "v1.2", "Fix the queue order"},
		{"a date", "2026-12-08", "Add queue docs, issue 12"},
		{"a month of dates", "2026-12", "Fix the queue order|Add queue docs, issue 12|Release notes"},
		{"a bare number is a subject word, not a date", "12", "Add queue docs, issue 12"},
		{"a hash prefix", "bbbb22", "Add queue docs, issue 12"},
		{"# is the hash only", "#cccc", "Release notes"},
		{"# is not a subject word", "#queue", ""},
		{"nothing matches", "zzz", ""},
		{"nothing asked", "  ", ""},
	} {
		rows, total := quickCommitHits(cs, c.query, 100)
		if got := hitSubjects(rows); got != c.want || total != len(rows) {
			t.Errorf("%s: %q → %q (total %d), want %q", c.name, c.query, got, total, c.want)
		}
	}
}

func TestQuickCommitHitsHashFirstRefNoted(t *testing.T) {
	cs := searchFixture()
	// "aaaa" is a hash prefix of the oldest-listed commit and a word nowhere else: it leads.
	cs[2].Subject = "aaaa in the subject"
	rows, _ := quickCommitHits(cs, "aaaa", 100)
	if len(rows) != 2 || rows[0].c.Hash != "aaaa111111111111" || !rows[0].exact {
		t.Fatalf("the hash match leads: %q", hitSubjects(rows))
	}

	rows, _ = quickCommitHits(searchFixture(), "main", 100)
	if len(rows) != 1 || rows[0].ref != "main" || !slices.Equal(rows[0].refHL, [][2]int{{0, 4}}) {
		t.Fatalf("a hit made by a branch name says which: %+v", rows)
	}
	rows, _ = quickCommitHits(searchFixture(), "queue", 100)
	if rows[0].ref != "" {
		t.Errorf("a hit the subject explains shows no ref: %q", rows[0].ref)
	}
}

func TestQuickCommitHitsLimitCutsTheRowsNotTheTotal(t *testing.T) {
	rows, total := quickCommitHits(searchFixture(), "ann", 1)
	if len(rows) != 1 || total != 2 {
		t.Errorf("rows %d total %d, want 1 and 2", len(rows), total)
	}
	if rows[0].c.Subject != "Fix the queue order" {
		t.Errorf("newest first: %q", rows[0].c.Subject)
	}
}
