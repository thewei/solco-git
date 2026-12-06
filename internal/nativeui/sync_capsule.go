package nativeui

/**
 * [INPUT]: 依赖 chrome_parts.go 的标题带按钮习惯（gorexToggleFace、pressFeedback、tipped）、design_system.go 的圆角与控件高度
 * [OUTPUT]: 对外提供 syncSegment（胶囊里的一段：图形 + 词 + 箭头计数）与 syncCapsule（Fetch | Pull ↓n | Push ↑n 合成的一个胶囊：一圈细边、段间一条分隔线、每段自己的悬停面；窄窗口只留图形与计数，词进提示与无障碍名）
 * [POS]: 2026-12-06 界面优化 S1：同步三键合成一个控件，标题带从三颗并排的按钮变成一个读得出「落后 n、领先 n」的整体；元素键沿用 band:<词>，旧的找法不变
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"github.com/egoist/mygo/ui"
)

// syncSegment is one segment of the capsule. arrow is "↓" for what waits to be
// pulled and "↑" for what waits to be pushed; a zero count shows no number.
type syncSegment struct {
	glyph *ui.SVG
	label string
	tip   string
	arrow string
	count int
	// on lights the segment (a push with commits waiting).
	on bool
	// off disables it: a sequencer is paused, or the branch diverged.
	off bool
	run func()
}

// syncCountText is the segment's number with its direction: "↓3", "↑12", or
// nothing when there is nothing waiting.
func syncCountText(arrow string, count int) string {
	if count <= 0 {
		return ""
	}
	return arrow + itoa(count)
}

// syncCapsule draws the segments inside one outlined capsule. The capsule is
// as tall as a regular control; each segment is an inset chip with its own
// hover and pressed face, so the outline stays round whatever segment is lit.
func syncCapsule(c *ui.Context, k *gorexColors, compact bool, segs []syncSegment) {
	if len(segs) == 0 {
		return
	}
	t := c.Theme()
	line := designRoles(t.Dark).LineStrong
	h := Controls().RegularHeight
	ui.Row(c.Key("sync-capsule")).Height(h).Padding(2).AlignItems(ui.Center).Shrink(0).
		Radius(Radius().Row).Border(1, line).Label("Sync").Children(func() {
		for i, seg := range segs {
			if i > 0 {
				ui.Box(c).Width(1).Height(14).Background(line).Shrink(0).Margin(0, 1)
			}
			syncSegmentButton(c, k, t, h-6, compact, seg)
		}
	})
}

// syncSegmentButton draws one segment and runs it on a click. A disabled
// segment keeps its place and tooltip (the tooltip says why) but never runs.
func syncSegmentButton(c *ui.Context, k *gorexColors, t *ui.Theme, h float32, compact bool, seg syncSegment) {
	padX := float32(8)
	if compact {
		padX = 6
	}
	count := syncCountText(seg.arrow, seg.count)
	b := tipped(c, ui.ButtonBase(c.Key("band:"+seg.label)).Height(h).Padding(0, padX).Gap(5).
		Radius(Radius().Control).AlignItems(ui.Center).Shrink(0).Label(seg.label), seg.tip)
	if seg.off {
		b.Disabled(true)
	}
	gorexToggleFace(b, k, false)
	b.Transition(ui.ElementTransition{Colors: true, Duration: motionColor})
	pressFeedback(b)
	ink := t.TextMuted
	if seg.on || b.Hovered() {
		ink = t.Text
	}
	b.Children(func() {
		ui.Icon(c, seg.glyph).Size(Controls().IconRegular, Controls().IconRegular).TextColor(ink).Shrink(0).PassThrough()
		if !compact {
			ui.Text(c, seg.label).FontSize(Typography().Body).FontWeight(WeightMedium).TextColor(ink).SingleLine().PassThrough()
		}
		if count != "" {
			ui.Text(c, count).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).
				TextColor(designRoles(t.Dark).AccentText).SingleLine().PassThrough()
		}
	})
	if b.Clicked() && !seg.off && seg.run != nil {
		seg.run()
	}
}
