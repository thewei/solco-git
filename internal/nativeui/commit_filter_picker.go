package nativeui

/**
 * [INPUT]: shell.go 的 commitPillOpen / commitPillText / commitPillSel、git_service.go 的 git.commits（已读入的作者）、files_search.go 的文件索引（filesSearchEnsureIndex，路径的来源）、chrome_parts.go 的 crumbItemRow、highlight.go 的 textMatchRanges / pathMatchRanges
 * [OUTPUT]: Commits 列表头 Author / Path 筛选的"输入 + 下拉"：commitPickOptions（作者：已读入提交里出现过的，按提交数多的在前；路径：文件索引里的文件夹在前、文件在后）、matchPickOptions（输入过滤：前缀命中靠前，再是包含，最多 limit 条）、Shell.commitPicker / commitPickerIn（Author / Path 小弹层与 Filters 面板里的 Path 共用的输入框 + 候选列表：↑↓ 走候选、↵ 取所选候选（没走过就取输入的文本）、点一行直接应用（Filters 面板里则只把候选填进输入框，日期可能还没填，Enter 才应用）；没有候选时说明原因，仍可输入任意文本）
 * [POS]: 取代只能盲填的小弹层（2026-12-09 用户要求"输入加 select，把扫描到的已知值放进 dropdown"）；筛选仍是 Git 的查询，候选只是帮用户少打字，所以任意文本照样可以应用；路径候选读的是 Files 同一份索引（不另扫一遍磁盘）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"path"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// commitPickOption is one value the picker offers.
type commitPickOption struct {
	value string
	dir   bool // a folder (paths only)
}

// commitPickRows is how many candidates the list draws at most.
const commitPickRows = 60

// commitAuthorOptions lists the authors of the commits read so far, the most
// active first (ties by name).
func (s *Shell) commitAuthorOptions() []commitPickOption {
	if s.git == nil {
		return nil
	}
	count := map[string]int{}
	for _, cm := range s.git.commits {
		if name := strings.TrimSpace(cm.Author); name != "" {
			count[name]++
		}
	}
	names := make([]string, 0, len(count))
	for name := range count {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] != count[names[j]] {
			return count[names[i]] > count[names[j]]
		}
		return names[i] < names[j]
	})
	out := make([]commitPickOption, len(names))
	for i, name := range names {
		out[i] = commitPickOption{value: name}
	}
	return out
}

// commitPathOptions lists the folders then the files of the repository, from
// the Files search's index (read once per root, shared with ⌘P). ready is
// false while the index is still being read.
func (s *Shell) commitPathOptions() (opts []commitPickOption, ready bool) {
	s.syncRightPanelRoot()
	s.filesSearchEnsureIndex()
	idx := &s.filesSearch
	if !idx.indexReady {
		return nil, false
	}
	cache := &s.commitPathCache
	if cache.root == idx.indexRoot && cache.n == len(idx.index) && cache.opts != nil {
		return cache.opts, true
	}
	dirs := map[string]bool{}
	for _, p := range idx.index {
		for dir := path.Dir(p); dir != "." && dir != "/" && !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	folders := make([]string, 0, len(dirs))
	for dir := range dirs {
		folders = append(folders, dir)
	}
	// Shallow folders first: the ones a person is most likely to mean.
	sort.Slice(folders, func(i, j int) bool {
		di, dj := strings.Count(folders[i], "/"), strings.Count(folders[j], "/")
		if di != dj {
			return di < dj
		}
		return folders[i] < folders[j]
	})
	out := make([]commitPickOption, 0, len(folders)+len(idx.index))
	for _, dir := range folders {
		out = append(out, commitPickOption{value: dir, dir: true})
	}
	for _, p := range idx.index {
		out = append(out, commitPickOption{value: p})
	}
	cache.root, cache.n, cache.opts = idx.indexRoot, len(idx.index), out
	return out, true
}

// matchPickOptions keeps the options that contain every word of query (case
// ignored), those whose text starts with it first, at most limit; everything,
// in order, for a blank query.
func matchPickOptions(opts []commitPickOption, query string, limit int) []commitPickOption {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return opts[:min(len(opts), limit)]
	}
	var starts, rest []commitPickOption
	for _, o := range opts {
		lower := strings.ToLower(o.value)
		ok := true
		for _, w := range words {
			if !strings.Contains(lower, w) {
				ok = false
				break
			}
		}
		switch {
		case !ok:
		case strings.HasPrefix(lower, words[0]):
			starts = append(starts, o)
		default:
			rest = append(rest, o)
		}
		if len(starts) >= limit {
			break
		}
	}
	out := append(starts, rest...)
	return out[:min(len(out), limit)]
}

// commitPathCache keeps the folder and file options of the index it was
// built from.
type commitPathCache struct {
	root string
	n    int
	opts []commitPickOption
}

// commitPickState is what a picker edits: the text in its input and the
// candidate the arrows are on (-1: the typed text).
type commitPickState struct {
	text *string
	sel  *int
}

// commitPicker is the body of an Author / Path popover: the input, the known
// values under it, and Clear / Apply. It returns the text to apply and
// whether to apply now (Enter, a click on a candidate or Apply).
func (s *Shell) commitPicker(c *ui.Context, kind, fieldLabel, placeholder string) (text string, apply bool) {
	return s.commitPickerIn(c, kind, "pill", fieldLabel, placeholder, commitPickState{&s.commitPillText, &s.commitPillSel}, 220, true)
}

// commitPickerIn is the picker over any text: scope tells two pickers of one
// kind apart (their keys), height bounds the candidate list, focus puts the
// caret in the input when it appears.
func (s *Shell) commitPickerIn(c *ui.Context, kind, scope, fieldLabel, placeholder string, st commitPickState, height float32, focus bool) (text string, apply bool) {
	pillText, pillSel := st.text, st.sel
	t := c.Theme()
	sp := Spacing()
	var opts []commitPickOption
	loading := false
	glyph, empty := iconUser, tNow("No authors read yet")
	if kind == "path" {
		var ready bool
		opts, ready = s.commitPathOptions()
		loading, glyph, empty = !ready, iconFolder, tNow("No files found")
	} else {
		opts = s.commitAuthorOptions()
	}
	shown := matchPickOptions(opts, *pillText, commitPickRows)
	input := textField(c.Key("git-commit-"+kind+"-field:"+scope), pillText).FillWidth().
		Label(fieldLabel).Placeholder(placeholder)
	if focus {
		input.AutoFocus()
	}
	if input.Changed() {
		*pillSel = -1
	}
	reveal := false
	switch {
	case input.Shortcut(0, ui.KeyDown):
		*pillSel, reveal = min(*pillSel+1, len(shown)-1), true
	case input.Shortcut(0, ui.KeyUp):
		*pillSel, reveal = max(*pillSel-1, -1), true
	}
	*pillSel = min(*pillSel, len(shown)-1)
	text = *pillText
	if input.Submitted() {
		apply = true
		if *pillSel >= 0 {
			text = shown[*pillSel].value
		}
	}
	switch {
	case loading:
		busyNote(c, tNow("Reading the files…"))
	case len(shown) == 0 && strings.TrimSpace(*pillText) == "":
		ui.Text(c, empty).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(sp.S)
	case len(shown) == 0:
		ui.Text(c, tNow("No known match — Enter applies what you typed")).FontSize(Typography().Caption).TextColor(t.TextMuted).Padding(sp.S)
	default:
		ui.Scroll(c).FillWidth().MaxHeight(height).Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for i, o := range shown {
					g := glyph
					marks := textMatchRanges(o.value, *pillText)
					if kind == "path" {
						g = iconFile
						if o.dir {
							g = iconFolder
						}
						marks = pathMatchRanges(o.value, *pillText)
					}
					row := crumbItemRow(c.Key("git-commit-"+kind+"-opt:"+scope+":"+o.value), g, o.value, i == *pillSel, marks)
					if reveal && i == *pillSel {
						row.ScrollIntoView()
					}
					if row.Clicked() {
						text, apply = o.value, true
					}
				}
			})
		})
	}
	return text, apply
}
