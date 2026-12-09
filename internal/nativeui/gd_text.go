package nativeui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-git/internal/codehl"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gdTabWidth is the columns a tab takes.
const gdTabWidth = 4

// gdMark is a range of a line drawn with a background: a changed word or a
// match of the find bar.
type gdMark struct {
	start, end int // byte offsets into the line
	color      ui.Color
}

// gdCodeSpans styles a line of code: the colors of its tokens, and the
// backgrounds of its marks, later marks over earlier ones. Tabs become
// spaces up to the next tab stop.
func gdCodeSpans(text string, segs []codehl.Seg, marks []gdMark, pal *gdPalette) []ui.Span {
	if text == "" {
		return []ui.Span{{Text: " "}}
	}
	// The places where the style may change.
	cuts := []int{0, len(text)}
	for _, s := range segs {
		cuts = append(cuts, int(s.Start), int(s.End))
	}
	for _, m := range marks {
		cuts = append(cuts, m.start, m.end)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)

	var spans []ui.Span
	col := 0
	si := 0
	for i := 0; i+1 < len(cuts); i++ {
		start, end := cuts[i], cuts[i+1]
		if start >= len(text) || start < 0 {
			break
		}
		end = min(end, len(text))
		if end <= start {
			continue
		}
		for si < len(segs) && int(segs[si].End) <= start {
			si++
		}
		color := pal.code
		if si < len(segs) && int(segs[si].Start) <= start {
			color = pal.syntax[segs[si].Class]
		}
		var bg ui.Color
		for _, m := range marks {
			if m.start <= start && end <= m.end {
				bg = m.color
			}
		}
		part := text[start:end]
		if strings.IndexByte(part, '\t') >= 0 {
			part, col = gdExpandTabs(part, col)
		} else {
			col += utf8.RuneCountInString(part)
		}
		if n := len(spans); n > 0 && spans[n-1].Color == color && spans[n-1].Background == bg {
			spans[n-1].Text += part
			continue
		}
		spans = append(spans, ui.Span{Text: part, Color: color, Background: bg})
	}
	return spans
}

// gdExpandTabs replaces the tabs of s, which starts at column col, and
// returns the column after it.
func gdExpandTabs(s string, col int) (string, int) {
	var b strings.Builder
	for _, r := range s {
		if r == '\t' {
			n := gdTabWidth - col%gdTabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String(), col
}

// gdWideCols is how many monospace columns one wide glyph (CJK, fullwidth,
// emoji) takes. The code font has no such glyphs, so the system falls back to
// a face one em wide: about 1.67 of a 0.6 em column. 1.7 errs on the side of
// reaching the end of the line rather than stopping short of it.
const gdWideCols float32 = 1.7

// gdColumns returns how many columns a line takes, tabs expanded and wide
// glyphs counted at their real width (a count of runes cut CJK lines short).
func gdColumns(s string) float32 {
	var col float32
	for _, r := range s {
		switch {
		case r == '\t':
			col += float32(gdTabWidth) - float32(int(col)%gdTabWidth)
		case gdIsWide(r):
			col += gdWideCols
		default:
			col++
		}
	}
	return col
}

// gdIsWide reports whether the rune is drawn about an em wide: CJK
// ideographs, kana, Hangul, fullwidth forms and CJK punctuation, emoji.
func gdIsWide(r rune) bool {
	switch {
	case r < 0x1100:
		return false
	case r >= 0x1100 && r <= 0x115F, // Hangul Jamo
		r >= 0x2E80 && r <= 0xA4CF, // CJK radicals .. Yi (incl. kana, punctuation)
		r >= 0xAC00 && r <= 0xD7A3, // Hangul syllables
		r >= 0xF900 && r <= 0xFAFF, // CJK compatibility ideographs
		r >= 0xFE30 && r <= 0xFE6F, // CJK compatibility forms
		r >= 0xFF00 && r <= 0xFF60, // fullwidth forms
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF, // emoji and pictographs
		r >= 0x20000 && r <= 0x3FFFD: // CJK extensions
		return true
	}
	return false
}

// gdCompact writes a count briefly: 999, 1.2k, 15k, 1.2m.
func gdCompact(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 10000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "k"
	case n < 1000000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000000), ".0") + "m"
}

// gdThousands writes a count with separators: 1,234.
func gdThousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// gdCommitTime is how a commit's time reads wherever it shows — the review
// meta line and the commit row's tooltip spell it the same way.
func gdCommitTime(at time.Time) string { return at.Format("Jan 2, 2006 15:04") }

func gdLines(n int, what string) string {
	count := gdThousands(n)
	switch what {
	case "added":
		return tNowf("{0:added line|added lines}", count)
	case "removed":
		return tNowf("{0:removed line|removed lines}", count)
	}
	return tNowf("{0:unmodified line|unmodified lines}", count)
}

// gdFuzzyMatch reports whether the runes of query appear in s in order.
func gdFuzzyMatch(s, query string) bool {
	if query == "" {
		return true
	}
	s = strings.ToLower(s)
	q := []rune(strings.ToLower(query))
	i := 0
	for _, r := range s {
		if i < len(q) && r == q[i] {
			i++
		}
	}
	return i >= len(q)
}

// gdAbbreviateHome writes the home directory as ~.
func gdAbbreviateHome(p string) string {
	home, err := os.UserHomeDir()
	if err == nil && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}
	return p
}

// gdCountable reports whether a file's lines were counted.
func gdCountable(cf *gitworkbench.ChangeFile) bool {
	return !cf.Binary && !cf.TooLarge
}

// gdStatText is a change count as one string — "+A -D" — with a zero side left
// out ("+3", "-5", "" for neither): a "-0" on every added file is noise
// (2026-11-14 UX pass). minus is the glyph in front of the removed count.
func gdStatText(adds, dels int, format func(int) string, minus string) string {
	var parts []string
	if adds > 0 {
		parts = append(parts, "+"+format(adds))
	}
	if dels > 0 {
		parts = append(parts, minus+format(dels))
	}
	return strings.Join(parts, " ")
}

// gdWordMarks converts rune-index word-diff ranges into byte-offset marks.
func gdWordMarks(text string, ranges []gitworkbench.WordRange, color ui.Color) []gdMark {
	if len(ranges) == 0 {
		return nil
	}
	var marks []gdMark
	for _, r := range ranges {
		start, end := gdByteOffset(text, r.Start), gdByteOffset(text, r.End)
		if end > start {
			marks = append(marks, gdMark{start: start, end: end, color: color})
		}
	}
	return marks
}

// itoa writes a small integer (shared by the review and other surfaces).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// statusTone maps a change status to the shared status tone (Commit list).
func statusTone(status gitworkbench.ChangeStatus) StatusTone {
	switch status {
	case gitworkbench.StatusAdded:
		return ToneSuccess
	case gitworkbench.StatusDeleted:
		return ToneError
	case gitworkbench.StatusRenamed, gitworkbench.StatusCopied:
		return ToneInfo
	case gitworkbench.StatusConflicted:
		return ToneAttention
	case gitworkbench.StatusUntracked:
		return ToneWorking
	default:
		return ToneWarning
	}
}

// gdPair is a deleted line and the added line that replaces it, by their
// indices in a hunk's lines.
type gdPair struct{ del, add int }

// gdPairs pairs the deleted lines of each run of changes with the added
// lines that follow them, in order, as a split view shows them side by side.
func gdPairs(lines []gitworkbench.DiffLine) []gdPair {
	var pairs []gdPair
	for i := 0; i < len(lines); {
		if lines[i].Kind != gitworkbench.KindDelete {
			i++
			continue
		}
		start := i
		for i < len(lines) && lines[i].Kind == gitworkbench.KindDelete {
			i++
		}
		dels := i - start
		addStart := i
		for i < len(lines) && lines[i].Kind == gitworkbench.KindAdd {
			i++
		}
		adds := i - addStart
		for k := range min(dels, adds) {
			pairs = append(pairs, gdPair{del: start + k, add: addStart + k})
		}
	}
	return pairs
}

func gdByteOffset(s string, runeIndex int) int {
	n := 0
	i := 0
	for i < len(s) && n < runeIndex {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return i
}
