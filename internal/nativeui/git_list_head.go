package nativeui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// gitListHead is the one-row head of a Git list: the search button, then the
// list's summary. The search field shows beneath the row only once opened.
func (s *Shell) gitListHead(c *ui.Context, search *headerSearch, padX float32, summary func()) {
	k := gorexColorsOf(c.Theme().Dark)
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		ui.Row(c).FillWidth().Height(sectionHeadHeight).Padding(0, padX).Gap(6).AlignItems(ui.Center).Children(func() {
			search.button(c, k)
			summary()
		})
		if *search.Open {
			ui.Row(c).FillWidth().Padding(0, padX, 6).Children(func() { search.field(c) })
		}
	})
}

func sameSlice[T any](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	return len(a) == 0 || &a[0] == &b[0]
}

// filteredCommits is the history the Commits search leaves: subject, author
// or a hash prefix match, within what the Git-side Filters left.
func (s *Shell) filteredCommits() []gitworkbench.CommitInfo {
	base := s.baseCommits()
	q := strings.ToLower(strings.TrimSpace(s.gitCommitFilter))
	if q == "" {
		return base
	}
	if s.git != nil {
		c := &s.git.filteredCache
		if c.valid && c.query == q && sameSlice(c.src, base) {
			return c.out
		}
	}
	var entries []gitworkbench.CommitInfo
	for _, cm := range base {
		if strings.Contains(strings.ToLower(cm.Subject), q) ||
			strings.Contains(strings.ToLower(cm.Author), q) ||
			strings.HasPrefix(cm.Hash, q) {
			entries = append(entries, cm)
		}
	}
	if s.git != nil {
		s.git.filteredCache.src = base
		s.git.filteredCache.query = q
		s.git.filteredCache.out = entries
		s.git.filteredCache.valid = true
	}
	return entries
}

// sortedFilteredCommits returns filteredCommits ordered by sort, cached across
// steady frames so scrolling and hovering never copy or re-sort the history.
func (s *Shell) sortedFilteredCommits(by tableSort) []gitworkbench.CommitInfo {
	rows := s.filteredCommits()
	if !by.Active() {
		return rows
	}
	if s.git != nil {
		c := &s.git.sortedCache
		if c.valid && c.by == by && sameSlice(c.src, rows) {
			return c.out
		}
	}
	out := sortCommits(rows, by)
	if s.git != nil {
		s.git.sortedCache.src = rows
		s.git.sortedCache.by = by
		s.git.sortedCache.out = out
		s.git.sortedCache.valid = true
	}
	return out
}
