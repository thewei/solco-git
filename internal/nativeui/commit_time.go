package nativeui

/**
 * [INPUT]: gitworkbench.CommitInfo.Time、sidebar.go 的 gdRelativeTime（提示里仍给相对时间）
 * [OUTPUT]: gdCommitStamp（提交时间的具体写法 "2026-12-09 14:32"，本机时区、24 小时制、与界面语言无关，列里按字符对齐）、commitTimeText（列 / 行里的文字元素：具体时间，悬停提示给"5 分钟前"这种相对说法与带秒的完整时刻）
 * [POS]: 2026-12-09 用户要求"提交的时间改成更具体的时间，相对时间不够具体"：Commits 列表的日期列、⌘P 的提交行与提交选择表用它（审阅信息行的 gdCommitTime 是另一种写法，不动）；其余地方（blame、reflog、Recovery）仍是相对时间
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// gdCommitStamp writes when a commit was made as "2026-12-09 14:32" in the
// machine's zone.
func gdCommitStamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// commitTimeText is the time of a commit as a column cell: the exact minute,
// and on hover the second, the zone and how long ago that was.
func commitTimeText(c *ui.Context, t time.Time, size float32, ink ui.Color) ui.Element {
	tip := ""
	if !t.IsZero() {
		tip = t.Local().Format("2006-01-02 15:04:05 MST") + " · " + gdRelativeTime(c.Locale(), t)
	}
	return tipped(c, ui.Text(c, gdCommitStamp(t)).FontSize(size).TextColor(ink).SingleLine().Shrink(0), tip)
}
