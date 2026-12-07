package nativeui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

/**
 * [INPUT]: highlight.go 的 mergeRanges / textMatchRanges / markedSpans
 * [OUTPUT]: 共用高亮的合同：多处出现全部标出、相邻范围合并、范围被切到 [from,to) 之内、没有命中时不产生 Span 噪音
 * [POS]: Quick Open 之外的搜索面（侧栏过滤、提交列表、文件内容、提交内查找）都依赖这几条
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

func TestMarkedSpansCutAtTheRanges(t *testing.T) {
	text := "func (q *Queue) Drain() error"
	ranges := textMatchRanges(text, "queue")
	if len(ranges) != 1 || text[ranges[0][0]:ranges[0][1]] != "Queue" {
		t.Fatalf("ranges = %v", ranges)
	}
	spans := markedSpans(text, 0, len(text), ranges, ui.RGBA(255, 196, 64, 255))
	if len(spans) != 3 || spans[0].Text != "func (q *" || spans[1].Text != "Queue" || spans[2].Text != ") Drain() error" {
		t.Fatalf("spans = %+v", spans)
	}
	if spans[1].Background == spans[0].Background {
		t.Fatal("the marked stretch must be drawn differently from its neighbours")
	}
}

func TestMarkedSpansRespectTheWindow(t *testing.T) {
	text := "internal/sync/queue.go"
	ranges := pathMatchRanges(text, "sync queue")
	// the name only (from the last slash), like the first line of a Quick Open row
	cut := len("internal/sync/")
	spans := markedSpans(text, cut, len(text), ranges, ui.RGBA(255, 196, 64, 255))
	joined := ""
	for _, s := range spans {
		joined += s.Text
	}
	if joined != "queue.go" {
		t.Fatalf("the window [%d:] must cover exactly the name, got %q", cut, joined)
	}
}

func TestAdjacentRangesMergeAndNoQueryMarksNothing(t *testing.T) {
	got := mergeRanges([][2]int{{4, 6}, {0, 2}, {2, 4}})
	if len(got) != 1 || got[0] != [2]int{0, 6} {
		t.Fatalf("mergeRanges = %v", got)
	}
	if r := textMatchRanges("anything", "  "); r != nil {
		t.Fatalf("an empty query marks nothing, got %v", r)
	}
}
