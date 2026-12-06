package nativeui

/**
 * [INPUT]: design_gen.go 的角色表（designRoles）、theme.go 的 designTokens、gorex_style.go 的按钮色
 * [OUTPUT]: 2026-12-06 界面优化 S0 的合同：文字角色在它实际落脚的底色上，对比度都不低于 WCAG AA 的 4.5:1——正文、次要文字、强调文字、状态色在内容底与卡片底上，侧栏次要文字在不透明侧栏色上，标题带按钮的次要色在内容底上
 * [POS]: 对比度由 WCAG 相对亮度实算，不是目测；一个角色被改暗或改亮到不过线，这里先红。装饰性的 Faint 角色不在内（界面里没有文字用它）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func relLuminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// contrastRatio is the WCAG ratio of two opaque colors.
func contrastRatio(a, b ui.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestContrastRatioIsTheWCAGFormula(t *testing.T) {
	if got := contrastRatio(ui.Hex("#000000"), ui.Hex("#ffffff")); math.Abs(got-21) > 0.01 {
		t.Errorf("black on white = %.2f, want 21", got)
	}
	if got := contrastRatio(ui.Hex("#777777"), ui.Hex("#ffffff")); math.Abs(got-4.48) > 0.02 {
		t.Errorf("#777 on white = %.2f, want about 4.48", got)
	}
}

func TestTextRolesReachAAOnTheirGrounds(t *testing.T) {
	for _, dark := range []bool{true, false} {
		name := "light"
		if dark {
			name = "dark"
		}
		r := designRoles(dark)
		tok := designTokens(dark)
		k := gorexColorsOf(dark)
		type pair struct {
			what   string
			fg, bg ui.Color
		}
		pairs := []pair{
			{"text on canvas", r.Text, r.Canvas},
			{"text on surface", r.Text, r.Surface},
			{"muted on canvas", r.Muted, r.Canvas},
			{"muted on surface", r.Muted, r.Surface},
			{"accent text on canvas", r.AccentText, r.Canvas},
			{"ok on canvas", r.Ok, r.Canvas},
			{"warn on canvas", r.Warn, r.Canvas},
			{"danger on canvas", r.Danger, r.Canvas},
			{"on-accent text on accent", r.OnAccent, r.Accent},
			{"sidebar muted on the sidebar fill", tok.TextMutedOnMaterial, tok.Sidebar},
			{"band button muted on canvas", k.textMuted, r.Canvas},
		}
		for _, p := range pairs {
			if got := contrastRatio(p.fg, p.bg); got < 4.5 {
				t.Errorf("%s, %s: %.2f:1 is under 4.5:1", name, p.what, got)
			}
		}
	}
}
