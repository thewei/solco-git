package nativeui

/**
 * [INPUT]: commit_time.go、Commits 列表（真实临时仓库 + headless ui.Tester）
 * [OUTPUT]: 提交时间是具体的 "年-月-日 时:分"（本机时区），列表的日期列画的是它而不是相对时间；零值不画
 * [POS]: 2026-12-09 "相对时间不够具体"的防线
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"
	"time"
)

func TestCommitStampIsTheExactMinuteInTheLocalZone(t *testing.T) {
	at := time.Date(2026, 12, 9, 14, 32, 59, 0, time.UTC).In(time.FixedZone("x", 8*3600))
	if got, want := gdCommitStamp(at), at.Local().Format("2006-01-02 15:04"); got != want {
		t.Errorf("stamp = %q, want %q", got, want)
	}
	if got := gdCommitStamp(time.Time{}); got != "" {
		t.Errorf("a zero time draws nothing, got %q", got)
	}
}

func TestCommitsListShowsTheExactTimeNotAnAge(t *testing.T) {
	root := historyRepo(t, "commit-time", 2)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the commits", func() bool { settle(tt, pump, 1); return len(sh.git.commits) == 2 })
	saveEvidence(t, "commit-time-column", tt)
	want := gdCommitStamp(sh.git.commits[0].Time)
	if !tt.HasText(want) {
		t.Errorf("the date column shows %q: %q", want, tt.Texts())
	}
	if tt.HasText("just now") {
		t.Errorf("no relative time in the list: %q", tt.Texts())
	}
}
