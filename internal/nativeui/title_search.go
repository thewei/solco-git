package nativeui

/**
 * [INPUT]: 依赖 quick_open.go 的 openQuickTab（⌘P 的 All 标签）、shortcuts.go 的 accel(actGoToFile) 与键帽、tooltip.go 的 tipped、gorex_style.go 的悬停面
 * [OUTPUT]: 对外提供 titleSearch（标题带中央的 ⌘P 搜索框：放大镜、占位文字「Go to file…」与键帽；整块是一个按钮，点一下或 ⌘P 都打开搜索中心的 All 标签；窗口窄时先缩成只剩放大镜与键帽）
 * [POS]: 2026-12-06 界面优化 S1：搜索有一个固定的家，在标题带中央，所有视图一样；侧栏开关旁那颗放大镜仍只过滤侧栏列表（引用或文件），两者不混
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	// titleSearchMaxWidth caps the box on wide windows; it is a launcher, not a
	// field, so it never needs to be wider than its placeholder and keycaps.
	titleSearchMaxWidth float32 = 340
	// titleSearchMinWidth is the narrowest the box shrinks to before it hides
	// its placeholder and keeps the glyph and the keycaps.
	titleSearchMinWidth float32 = 96
)

// titleSearchPlaceholder is what the box says: the search is for files and, from
// the same sheet, text — the Quick Open Files and Text tabs.
var titleSearchPlaceholder = func() string { return tNow("Go to file…") }

// titleSearch is the title band's centre: one button that looks like a search
// field and opens Quick Open on its Files tab, as ⌘P does.
func (w *Window) titleSearch(c *ui.Context, k *gorexColors) {
	t := c.Theme()
	r := designRoles(t.Dark)
	caps := acceleratorKeycaps(accel(actGoToFile))
	narrow := false
	if windowW, _ := c.Size(); windowW > 0 && windowW < titleBandCompactBelow {
		narrow = true
	}
	box := tipped(c, ui.ButtonBase(c.Key("title-search")).Height(Controls().RegularHeight).Padding(0, 10).Gap(7).
		Radius(Radius().Row).AlignItems(ui.Center).Grow(1).MinWidth(titleSearchMinWidth).MaxWidth(titleSearchMaxWidth).
		Background(r.Hover).Border(1, r.LineOnMaterial).Cursor(ui.CursorPointer).
		Label(T(c, "Go to file")), T(c, "Go to file, commit or text"), tipKeys(caps))
	sel, rad := r.Select, Radius().Row
	box.Draw(func(p *ui.Painter, rect ui.Rect) {
		if box.Valid() && (box.Hovered() || box.Pressed()) {
			p.Fill(rect, sel, rad)
		}
	})
	box.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	pressFeedback(box)
	box.Children(func() {
		ui.Icon(c, iconSearch).Size(Controls().IconRegular, Controls().IconRegular).TextColor(t.TextMuted).Shrink(0).PassThrough()
		if !narrow {
			ui.Text(c, titleSearchPlaceholder()).FontSize(Typography().Body).TextColor(t.TextMuted).SingleLine().
				Ellipsis("…").Grow(1).MinWidth(0).PassThrough()
		} else {
			ui.Box(c).Grow(1).PassThrough()
		}
		ui.Text(c, strings.Join(caps, "")).FontSize(Typography().BodySmall).FontWeight(WeightMedium).TextColor(t.TextMuted).
			SingleLine().Shrink(0).PassThrough()
	})
	w.hint(box, actGoToFile, hintBelow)
	if box.Clicked() {
		w.openQuickTab(quickTabAll)
	}
}
