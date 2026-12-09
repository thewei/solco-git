package nativeui

/**
 * [INPUT]: window_view.go 的窗口级快捷键位置（在 stage 之后问，所以 Markdown / 终端 / diff 自己的 ⌘F 先拿到键）、shell.go 的 gitCommitSearchOpen / changesSearchOpen / filesSearch.open、list_nav.go 的 listNav.enter、keymap_nav.go 的 commitMoveTo、mygo/ui 的 Painter.Stroke
 * [OUTPUT]: 对外提供键盘流的 ⌘F（Window.findShortcut → Shell.findHere：Commits 聚焦提交搜索框，Changes 聚焦文件筛选，Files 聚焦文件树搜索；侧栏收起会先展开），目标输入框的"脉冲圈"（Shell.findGlow：⌘F 后 450 ms 内一圈扩散变淡的强调色环，不遮内容），以及输入框到列表的交接（Shell.findHandoff / findTakeHandoff：搜索框里 ↓ 或 ↵ 把键盘交给列表并落在第一行，Esc 清空后再按一次 Esc 也交回列表）
 * [POS]: 取代只有 Markdown 预览与终端响应 ⌘F 的局面（2026-12-09 用户报告"⌘F 没反应、没聚焦、没动画、搜完不能用上下键"）；动作只改既有的"打开 / 聚焦"标志（各搜索框自己 Focus），不另起一套搜索；窗口级键放在 stage 之后：先问的先拿到，所以带自己查找条的表面不被抢
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// findPulseFor is how long the glow around a field ⌘F just focused plays.
const findPulseFor = 450 * time.Millisecond

// findFlow is the ⌘F flow's state on a Shell: the field last asked for, and
// the list the keyboard is to move into once it is built.
type findFlow struct {
	pulseKey  string
	pulseAt   time.Time
	handoff   string
	handoffAt time.Time
}

// findHandoffFor is how long a request for a list to take the keyboard stays
// good: a list with no rows yet (still reading) must not take it minutes later.
const findHandoffFor = 1500 * time.Millisecond

// findShortcut is ⌘F, asked after the page is built: a surface with a find of
// its own (rendered Markdown, the terminal, the diff) has already taken the
// key this frame, so only a ⌘F nobody claimed gets here.
func (w *Window) findShortcut(c *ui.Context) {
	if !c.Shortcut(ui.Super, ui.KeyF) {
		return
	}
	if sh := w.activeShell(); sh != nil && !w.quick.open && !sh.hasProtectedModal() {
		sh.findHere()
	}
}

// findHere points the keyboard at the search of the view in front.
func (s *Shell) findHere() {
	switch s.currentView() {
	case viewCommits:
		s.gitCommitSearchOpen = true
		s.findPulse("commits")
	case viewFiles:
		s.showSidebar()
		s.filesSearch.open = true
		s.findPulse("files")
	default:
		s.showSidebar()
		s.changesSearchOpen = true
		s.findPulse("changes")
	}
}

// showSidebar opens the sidebar when it is shut: the search it holds must be
// seen to be typed in.
func (s *Shell) showSidebar() {
	if s.w != nil && s.w.sidebarCollapsed {
		s.w.toggleSidebar()
	}
}

// findPulse starts the glow of the field named key.
func (s *Shell) findPulse(key string) {
	s.find.pulseKey, s.find.pulseAt = key, timeNow()
}

// findGlow paints the pulse around field while its key is the one ⌘F asked
// for: a ring that grows a few points and fades, drawn over the field's own
// border and outside it, so no content is covered.
func (s *Shell) findGlow(c *ui.Context, field ui.Element, key string) {
	if s.find.pulseKey != key || s.find.pulseAt.IsZero() {
		return
	}
	age := timeSince(s.find.pulseAt)
	if age >= findPulseFor {
		return
	}
	progress := float32(age) / float32(findPulseFor)
	accent := c.Theme().Accent
	c.AnimationFrame()
	field.Draw(func(p *ui.Painter, r ui.Rect) {
		grow := 1 + 5*progress
		ring := ui.Rect{X: r.X - grow, Y: r.Y - grow, W: r.W + 2*grow, H: r.H + 2*grow}
		p.Stroke(ring, accent.Alpha(0.75*(1-progress)), Radius().Control+grow, 2)
	})
}

// findHandoff asks for the keyboard to move into the list named key once it
// is built (the field's ↓ and Enter).
func (s *Shell) findHandoff(key string) { s.find.handoff, s.find.handoffAt = key, timeNow() }

// findTakeHandoff reports, once, that the list named key is to take the
// keyboard now; the list calls it after it is built.
func (s *Shell) findTakeHandoff(key string) bool {
	if s.find.handoff != key {
		return false
	}
	fresh := timeSince(s.find.handoffAt) < findHandoffFor
	s.find.handoff = ""
	return fresh
}
