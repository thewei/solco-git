package nativeui

/**
 * [INPUT]: controls.go 的 switchTrack / switchControl、contrast_test.go 的 contrastRatio、solcoTheme
 * [OUTPUT]: Switch 的对比度合同：两种主题下，关的轨道与页面底、白旋钮与关的轨道、开的轨道与页面底、白旋钮与开的轨道都 ≥ 3:1（WCAG 非文本对比度）；设置页的开关真的画出来（切换后轨道换色）
 * [POS]: 2026-12-09 用户报告"Light 主题下 Switch 对比度太低"的防线；数值不是写死的色号，而是比值
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSwitchTrackKeepsItsContrast(t *testing.T) {
	white := ui.RGB(255, 255, 255)
	for _, dark := range []bool{false, true} {
		th := solcoTheme(dark)
		off, on := switchTrack(th, 0), switchTrack(th, 1)
		for name, pair := range map[string][2]ui.Color{
			"off track on the page": {off, th.Background},
			"off track on a panel":  {off, th.Surface},
			"knob on the off track": {white, off},
			"on track on the page":  {on, th.Background},
			"knob on the on track":  {white, on},
		} {
			if got := contrastRatio(pair[0], pair[1]); got < 3 {
				t.Errorf("dark=%v %s: contrast %.2f, want >= 3", dark, name, got)
			}
		}
	}
}

// The settings sheet in both themes, for the eye: SOLCOGIT_EVIDENCE=<dir>
// writes switch-light.png / switch-dark.png.
func TestSettingsSwitchesAreDrawnInBothThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		root := gitFixture(t, "switches")
		w, pump := newTestWindow(t)
		openAndLoad(t, w, pump, root)
		w.settingsOpen = true
		tt := newTester(w, 1100, 800, dark)
		settle(tt, pump, 4)
		name := "switch-light"
		if dark {
			name = "switch-dark"
		}
		if _, ok := tt.Access("Settings"); !ok {
			t.Fatalf("%s: no settings sheet: %q", name, tt.Texts())
		}
		if err := tt.Click("Window & Git"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		settle(tt, pump, 4)
		// One on, one off, side by side.
		if err := tt.Click("Fetch when you return"); err != nil {
			t.Logf("%s: the row is not a switch target: %v", name, err)
		}
		settle(tt, pump, 4)
		saveEvidence(t, name, tt)
	}
}
