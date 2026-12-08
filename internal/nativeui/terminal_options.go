package nativeui

/**
 * [INPUT]: settings.WorkbenchSettings、gorex_style.go 的 applyTerminalTheme、mygo/plugins/terminal
 * [OUTPUT]: terminalOptionsFor（字体栈、字号、行高、macOS 字体加粗、最小对比度、PaddingExtend、光标、CopyOnSelect、OptionAsAlt、OnKey ⌘行编辑与⌘F、OpenLink 跳到 Files:line:col、OnZoom 缩放持久化、OnCopy/OnNotify toast）、syncTerminalOptions（热更新全部打开标签）
 * [POS]: terminal_drawer.go（本地标签）与 terminal_herdr.go（Herdr 标签）共用的终端配置与交互层
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

const (
	defaultTermFontSize   = 13.0
	minTermFontSize       = 9.0
	maxTermFontSize       = 28.0
	defaultTermLineHeight = 1.2
)

// terminalFontStack places any user-chosen font first and follows it with
// proven coding + Nerd Font symbol fallbacks so Powerline/Starship/CJK glyphs
// align with the terminal cell grid instead of rendering boxes.
func terminalFontStack(family string) string {
	const fallback = "SF Mono, Menlo, Monaco, JetBrainsMono Nerd Font Mono, MesloLGS NF, Hack Nerd Font Mono, Symbols Nerd Font, monospace"
	family = strings.TrimSpace(family)
	if family == "" {
		return fallback
	}
	return family + ", " + fallback
}

func effectiveTermFontSize(v float64) float64 {
	if v < minTermFontSize || v > maxTermFontSize {
		return defaultTermFontSize
	}
	return v
}

func effectiveTermLineHeight(v float64) float64 {
	if v < 1.0 || v > 2.0 {
		return defaultTermLineHeight
	}
	return v
}

func zoomTerminalFontSize(current float64, z terminal.Zoom) float64 {
	if z.Reset {
		return defaultTermFontSize
	}
	base := effectiveTermFontSize(current)
	next := base + float64(z.Steps)
	if next < minTermFontSize {
		return minTermFontSize
	}
	if next > maxTermFontSize {
		return maxTermFontSize
	}
	return next
}

// terminalFontFromSettings builds the terminal.Font for the current preferences.
func (s *Shell) terminalFontFromSettings() terminal.Font {
	wb := s.settings.Workbench
	return terminal.Font{
		Family:     terminalFontStack(wb.TerminalFontFamily),
		Size:       float32(effectiveTermFontSize(wb.TerminalFontSize)),
		LineHeight: float32(effectiveTermLineHeight(wb.TerminalLineHeight)),
		Thicken:    runtime.GOOS == "darwin",
	}
}

// baseTerminalOptions populates all visual and interactive options shared by
// local tabs and Herdr panes.
func (s *Shell) baseTerminalOptions(cwd func() string, termRef func() *terminal.Terminal) terminal.Options {
	wb := s.settings.Workbench
	cursor := terminal.CursorBlock
	switch wb.TerminalCursorStyle {
	case "bar":
		cursor = terminal.CursorBar
	case "underline":
		cursor = terminal.CursorUnderline
	}
	copyOnSelect := terminal.CopyOnSelectNone
	if wb.TerminalCopyOnSelect {
		copyOnSelect = terminal.CopyOnSelectClipboard
	}
	opts := terminal.Options{
		Font:          s.terminalFontFromSettings(),
		Cursor:        cursor,
		NoBlink:       wb.TerminalNoBlink,
		OptionAsAlt:   wb.TerminalOptionAsAlt,
		CopyOnSelect:  copyOnSelect,
		Padding:       terminal.Padding{X: 8, Y: 6},
		PaddingColor:  terminal.PaddingExtend,
		ClipboardRead: terminal.ClipboardAsk,
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			if mods == ui.Super && key == ui.KeyF {
				s.openTermFind()
				return true
			}
			if mods == ui.Super && key == ui.KeyK {
				if t := termRef(); t != nil {
					t.ClearScreen()
					return true
				}
			}
			if seq := macTerminalLineEditSeq(mods, key); len(seq) > 0 {
				if t := termRef(); t != nil {
					t.Send(seq)
					return true
				}
			}
			return false
		},
		OpenLink: func(link string) bool {
			dir := s.dir
			if cwd != nil {
				if d := cwd(); d != "" {
					dir = d
				}
			}
			abs, line, col, ok := parseTerminalFileLink(link, dir, s.dir)
			if !ok {
				return false
			}
			if line > 0 {
				s.revealFileAt(abs, line-1, max(0, col-1), 0)
			} else {
				s.revealFileAt(abs, 0, 0, 0)
			}
			return true
		},
		OnZoom: func(z terminal.Zoom) bool {
			if s.w == nil {
				return false
			}
			next := zoomTerminalFontSize(s.settings.Workbench.TerminalFontSize, z)
			if next == effectiveTermFontSize(s.settings.Workbench.TerminalFontSize) && !z.Reset {
				return true
			}
			s.w.change(func(v *settings.Settings) {
				if z.Reset {
					v.Workbench.TerminalFontSize = 0
				} else {
					v.Workbench.TerminalFontSize = next
				}
			})
			return true
		},
		OnCopy: func(text string, by terminal.CopySource) {
			if text != "" && by != terminal.CopyProgram {
				s.pendingToast = tNow("Copied to clipboard")
			}
		},
		OnNotify: func(title, body string) {
			msg := strings.TrimSpace(title)
			if b := strings.TrimSpace(body); b != "" {
				if msg != "" {
					msg += ": " + b
				} else {
					msg = b
				}
			}
			if msg == "" {
				return
			}
			s.applyOnUI(func() { s.pendingToast = msg })
		},
		OnSearch: func(st terminal.SearchStatus) {
			if t := termRef(); t != nil && s.term.find.open && s.term.find.term == t {
				s.applyTermFindStatus(st)
			}
		},
	}
	applyTerminalTheme(&opts, s.settings.General.Appearance, wb.TerminalTheme)
	return opts
}

// syncTerminalOptions pushes live-updatable preferences (theme, font,
// contrast, copy-on-select) to every open terminal tab and pane without
// restarting any shell.
func (s *Shell) syncTerminalOptions() {
	opts := s.baseTerminalOptions(nil, nil)
	apply := func(t *terminal.Terminal) {
		if t == nil {
			return
		}
		t.SetFont(opts.Font)
		t.SetCopyOnSelect(opts.CopyOnSelect)
		t.SetMinimumContrast(opts.MinimumContrast)
		t.SetTheme(opts.Theme, opts.DarkTheme)
	}
	for _, x := range s.term.sessions {
		apply(x.t)
		if x.hx != nil {
			for _, p := range x.hx.panes {
				if p.t != x.t {
					apply(p.t)
				}
			}
		}
	}
}

// macTerminalLineEditSeq translates standard macOS Cmd+Arrow / Cmd+Backspace /
// Cmd+Delete shortcuts into readline/zle control bytes.
func macTerminalLineEditSeq(mods ui.Modifiers, key ui.Key) []byte {
	if mods != ui.Super {
		return nil
	}
	switch key {
	case ui.KeyLeft:
		return []byte{0x01} // Ctrl+A: beginning of line
	case ui.KeyRight:
		return []byte{0x05} // Ctrl+E: end of line
	case ui.KeyBackspace:
		return []byte{0x15} // Ctrl+U: kill to start of line
	case ui.KeyDelete:
		return []byte{0x0b} // Ctrl+K: kill to end of line
	default:
		return nil
	}
}

// parseTerminalFileLink resolves a Cmd+clicked file path (with optional :line
// or :line:col suffix) against cwd and repoRoot. URLs with schemes return
// ok=false so MyGo opens them with the system browser.
func parseTerminalFileLink(link, cwd, repoRoot string) (absPath string, line, col int, ok bool) {
	link = strings.TrimSpace(link)
	if link == "" || strings.Contains(link, "://") || strings.HasPrefix(link, "mailto:") {
		return "", 0, 0, false
	}
	rawPath := link
	if i := strings.LastIndexByte(rawPath, ':'); i > 0 {
		if n, err := strconv.Atoi(rawPath[i+1:]); err == nil && n > 0 {
			prefix := rawPath[:i]
			if j := strings.LastIndexByte(prefix, ':'); j > 0 {
				if n2, err2 := strconv.Atoi(prefix[j+1:]); err2 == nil && n2 > 0 {
					rawPath = prefix[:j]
					line, col = n2, n
				} else {
					rawPath = prefix
					line = n
				}
			} else {
				rawPath = prefix
				line = n
			}
		}
	}
	tryResolve := func(candidate string) (string, bool) {
		clean := filepath.Clean(candidate)
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			return "", false
		}
		return clean, true
	}
	if strings.HasPrefix(rawPath, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p, found := tryResolve(filepath.Join(home, rawPath[2:])); found {
				return p, line, col, true
			}
		}
		return "", 0, 0, false
	}
	if filepath.IsAbs(rawPath) {
		if p, found := tryResolve(rawPath); found {
			return p, line, col, true
		}
		return "", 0, 0, false
	}
	for _, base := range []string{cwd, repoRoot} {
		if strings.TrimSpace(base) == "" {
			continue
		}
		if p, found := tryResolve(filepath.Join(base, rawPath)); found {
			return p, line, col, true
		}
	}
	return "", 0, 0, false
}
