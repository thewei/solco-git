package nativeui

/**
 * [INPUT]: filesview.MatchFiles 的匹配规则（逐词：名字前缀 / 名字子串 / 路径子串 / 名字子序列 / 路径子序列）；markdown.DefaultTheme 的 Mark 色
 * [OUTPUT]: 全站共用的搜索高亮：pathMatchRanges（路径的逐词命中，同 MatchFiles 的排序规则）、textMatchRanges（文本里查询的每处出现，大小写不敏感）、tokenMatchRanges（逐词的每处出现，给提交说明）、rangesWithin（把范围裁到一段文字里）、hashMatchRanges（哈希前缀命中）、nameMatchRanges（短名字里的命中：逐词子串，不行就按字母顺序；树行 / 分支 / 表格单元格用）、mergeRanges、markedSpans（按范围切成 RichText 的 Span）、highlightedText（一步画出带高亮的单行文字）、searchMarkColor；Quick Open、侧栏过滤、提交列表、文件内容搜索、提交内查找都用它
 * [POS]: 2026-12-07 从 quick_open_match.go 提出（原先只有 Quick Open 用）；匹配规则在 solco-gitkit 里，这里只重放"命中了哪里"，不改变排序；大小写折叠改变字节数的路径 / 行不标（宁可不标也不标错位置）；颜色与 Markdown 的查找标记同一个
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// searchMarkColor is the one highlight colour of every search surface.
func searchMarkColor(t *ui.Theme) ui.Color { return markdown.DefaultTheme(t).Mark }

// pathMatchRanges is where in path each word of query matched: the same
// rule MatchFiles ranks by, so what is marked is what made the row a hit.
func pathMatchRanges(path, query string) [][2]int {
	lower := strings.ToLower(path)
	if len(lower) != len(path) {
		return nil
	}
	cut := strings.LastIndexByte(lower, '/') + 1
	base := lower[cut:]
	var out [][2]int
	for _, w := range strings.Fields(strings.ToLower(query)) {
		switch {
		case strings.HasPrefix(base, w):
			out = append(out, [2]int{cut, cut + len(w)})
		case strings.Contains(base, w):
			at := cut + strings.Index(base, w)
			out = append(out, [2]int{at, at + len(w)})
		case strings.Contains(lower, w):
			at := strings.Index(lower, w)
			out = append(out, [2]int{at, at + len(w)})
		default:
			if r := subsequenceRanges(w, base, cut); r != nil {
				out = append(out, r...)
			} else if r := subsequenceRanges(w, lower, 0); r != nil {
				out = append(out, r...)
			}
		}
	}
	return mergeRanges(out)
}

// subsequenceRanges places word's runes, in order, in s (offset by off in the
// whole path); nil when they do not all occur.
func subsequenceRanges(word, s string, off int) [][2]int {
	var out [][2]int
	i := 0
	for pos, r := range s {
		if i >= len(word) {
			break
		}
		w, size := utf8.DecodeRuneInString(word[i:])
		if r == w {
			out = append(out, [2]int{off + pos, off + pos + utf8.RuneLen(r)})
			i += size
		}
	}
	if i != len(word) {
		return nil
	}
	return out
}

// textMatchRanges is every case-insensitive occurrence of query in a text
// hit's line.
func textMatchRanges(text, query string) [][2]int {
	q := strings.ToLower(strings.TrimSpace(query))
	lower := strings.ToLower(text)
	if q == "" || len(lower) != len(text) {
		return nil
	}
	var out [][2]int
	for pos := 0; ; {
		j := strings.Index(lower[pos:], q)
		if j < 0 {
			return out
		}
		out = append(out, [2]int{pos + j, pos + j + len(q)})
		pos += j + len(q)
	}
}

// tokenMatchRanges is every occurrence of each whitespace-separated word of
// query in text (case-insensitive): where a commit's words matched.
func tokenMatchRanges(text, query string) [][2]int {
	var out [][2]int
	for _, w := range strings.Fields(query) {
		out = append(out, textMatchRanges(text, w)...)
	}
	return mergeRanges(out)
}

// mergeRanges sorts ranges and joins the ones that touch or overlap.
func mergeRanges(rs [][2]int) [][2]int {
	if len(rs) < 2 {
		return rs
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i][0] < rs[j][0] })
	out := [][2]int{rs[0]}
	for _, r := range rs[1:] {
		last := &out[len(out)-1]
		if r[0] <= last[1] {
			last[1] = max(last[1], r[1])
		} else {
			out = append(out, r)
		}
	}
	return out
}

// markedSpans cuts text[from:to] (of a longer string the ranges index) at the
// ranges: the marked stretches get mark's background and weight.
func markedSpans(text string, from, to int, ranges [][2]int, mark ui.Color) []ui.Span {
	var out []ui.Span
	at := from
	for _, r := range ranges {
		a, b := max(r[0], from), min(r[1], to)
		if a >= b {
			continue
		}
		if a > at {
			out = append(out, ui.Span{Text: text[at:a]})
		}
		out = append(out, ui.Span{Text: text[a:b], Background: mark, Weight: 600})
		at = b
	}
	if at < to {
		out = append(out, ui.Span{Text: text[at:to]})
	}
	return out
}

// highlightedText draws text on one line with the ranges marked; with no
// ranges it is a plain Text, so a caller never branches on "is there a hit".
func highlightedText(c *ui.Context, text string, ranges [][2]int) ui.Element {
	if len(ranges) == 0 {
		return ui.Text(c, text).SingleLine()
	}
	return ui.RichText(c, markedSpans(text, 0, len(text), ranges, searchMarkColor(c.Theme()))...).SingleLine()
}

// nameMatchRanges is where query matched in a short name — the title of a
// tree row, a branch, a table cell: each word as a substring, else its letters
// in order. No match (or an empty query) marks nothing.
func nameMatchRanges(name, query string) [][2]int {
	if strings.TrimSpace(query) == "" {
		return nil
	}
	if _, ranges, ok := refMatch(name, query); ok {
		return ranges
	}
	return nil
}

// rangesWithin keeps the part of rs inside whole[from:to], shifted to index
// that piece: a row that draws a path in two texts (name, folder) marks each.
func rangesWithin(rs [][2]int, from, to int) [][2]int {
	var out [][2]int
	for _, r := range rs {
		a, b := max(r[0], from), min(r[1], to)
		if a < b {
			out = append(out, [2]int{a - from, b - from})
		}
	}
	return out
}

// hashMatchRanges marks the leading characters of a short hash that a
// hex-prefix query typed.
func hashMatchRanges(hash, short, query string) [][2]int {
	q := strings.ToLower(strings.TrimSpace(query))
	if len(q) < 1 || !strings.HasPrefix(hash, q) {
		return nil
	}
	return [][2]int{{0, min(len(q), len(short))}}
}
