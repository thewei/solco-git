package nativeui

import "github.com/egoist/mygo/ui"

// Responsive breakpoints and hysteresis auto-fold aligned with Solco.app.
const (
	// windowCompactBelow: under this width the sidebar auto-folds so the
	// content column stays usable on half-screen laptop layouts.
	windowCompactBelow float32 = 880
	// windowRestoreAbove: widening past this restores an auto-folded sidebar;
	// the 80pt gap prevents flicker at the boundary.
	windowRestoreAbove float32 = 960
	// titleBandCompactBelow: under this width the title band degrades sync
	// buttons (Fetch / Pull / Push) from icon+label to icon+count.
	titleBandCompactBelow float32 = 1040
)

// autoFold folds a panel when the window narrows past collapseBelow and gives
// it back when the window passes restoreAbove — but only if the fold was
// automatic. A manual toggle disarms automatic restoration until the next
// crossing.
type autoFold struct {
	narrow bool
	auto   bool
}

func (f *autoFold) step(w, collapseBelow, restoreAbove float32, collapsed *bool) {
	if w <= 0 {
		return
	}
	switch {
	case !f.narrow && w < collapseBelow:
		f.narrow = true
		if !*collapsed {
			*collapsed = true
			f.auto = true
		}
	case f.narrow && w > restoreAbove:
		f.narrow = false
		if f.auto && *collapsed {
			*collapsed = false
		}
		f.auto = false
	}
}

func (f *autoFold) userToggled() { f.auto = false }

// modalBounds clamps a modal's preferred width and height to the current
// window so no sheet overflows or clips its footer on compact windows.
func modalBounds(c *ui.Context, wantW, wantH, minW, minH float32) (w, h float32) {
	windowW, windowH := c.Size()
	w, h = wantW, wantH
	if windowW > 0 {
		w = min(wantW, max(windowW-64, minW))
	}
	if windowH > 0 && wantH > 0 {
		h = min(wantH, max(windowH-80, minH))
	}
	return w, h
}
