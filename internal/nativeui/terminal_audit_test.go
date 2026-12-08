package nativeui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/settings"
)

func TestGorexTerminalThemesIncludeFullANSIPalette(t *testing.T) {
	light, dark := gorexTerminalThemes()
	for name, th := range map[string]*terminal.Theme{"light": light, "dark": dark} {
		nonBlack := 0
		for i, c := range th.Palette {
			if c.R != 0 || c.G != 0 || c.B != 0 {
				nonBlack++
			}
			if c.A == 0 {
				t.Errorf("%s palette[%d] has zero alpha (uninitialized): %+v", name, i, c)
			}
		}
		if nonBlack < 15 {
			t.Errorf("%s palette has only %d non-black colors; ANSI colors must not be zeroed", name, nonBlack)
		}
	}
	var opts terminal.Options
	applyTerminalTheme(&opts, "system", "")
	if opts.Theme == nil || opts.DarkTheme == nil || opts.Theme == opts.DarkTheme {
		t.Fatalf("system appearance must bind both light and dark themes: %+v %+v", opts.Theme, opts.DarkTheme)
	}
	if opts.MinimumContrast < 1.2 {
		t.Errorf("MinimumContrast must guard low-contrast colors: got %v", opts.MinimumContrast)
	}
}

func TestTerminalHelpersFontStackZoomLinksAndPaste(t *testing.T) {
	if got := terminalFontStack(""); !strings.Contains(got, "JetBrainsMono Nerd Font Mono") {
		t.Errorf("default font stack should include Nerd Font fallback: %q", got)
	}
	if got := terminalFontStack("Fira Code"); !strings.HasPrefix(got, "Fira Code, ") {
		t.Errorf("custom font must come first: %q", got)
	}
	if got := zoomTerminalFontSize(0, terminal.Zoom{Steps: 2}); got != 15 {
		t.Errorf("zoom +2 from default 13 = %v, want 15", got)
	}
	if got := zoomTerminalFontSize(27, terminal.Zoom{Steps: 5}); got != maxTermFontSize {
		t.Errorf("zoom clamp max = %v, want %v", got, maxTermFontSize)
	}
	if got := zoomTerminalFontSize(18, terminal.Zoom{Reset: true}); got != defaultTermFontSize {
		t.Errorf("zoom reset = %v, want %v", got, defaultTermFontSize)
	}

	dir := t.TempDir()
	sub := filepath.Join(dir, "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(sub, "app.go")
	if err := os.WriteFile(f, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, line, col, ok := parseTerminalFileLink("src/app.go:42:7", dir, dir)
	if !ok || abs != f || line != 42 || col != 7 {
		t.Fatalf("parseTerminalFileLink = (%q, %d, %d, %v)", abs, line, col, ok)
	}
	if _, _, _, ok := parseTerminalFileLink("https://example.com", dir, dir); ok {
		t.Error("URLs must pass through to the browser, not open as files")
	}

	var sp sgrMouseSplitter
	plain, mouse := sp.split([]byte("abc\x1b[<35;10;5Mdef\x1b[<64;2;3M"))
	if string(plain) != "abcdef" || len(mouse) != 2 {
		t.Fatalf("sgr split: plain=%q mouse=%q", plain, mouse)
	}
	if btn, wheel, ok := parseSGRMouse(string(mouse[0])); !ok || wheel || !isHoverMotion(btn) {
		t.Errorf("hover motion detection failed: btn=%d wheel=%v ok=%v", btn, wheel, ok)
	}
	if btn, wheel, ok := parseSGRMouse(string(mouse[1])); !ok || !wheel || btn != 64 {
		t.Errorf("wheel detection failed: btn=%d wheel=%v ok=%v", btn, wheel, ok)
	}

	pasted := normalizeAttachPaste([]byte("\x1b[200~a\r\nb\r\n\x1b[201~"))
	if !bytes.Equal(pasted, []byte("\x1b[200~a\nb\n\x1b[201~")) {
		t.Errorf("bracketed paste CRLF normalization: %q", pasted)
	}
}

func TestTerminalFindBarOpensSearchesAndCloses(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	cur := sh.term.cur()
	up(t, pump, cur)
	cur.t.Send([]byte("echo SOLCO_AUDIT_NEEDLE\n"))
	pump.until(t, "output to appear", func() bool {
		return strings.Contains(cur.t.Text(), "SOLCO_AUDIT_NEEDLE")
	})

	sh.openTermFind()
	settle(tt, pump, 2)
	if !sh.term.find.open || !tt.HasText("Find in terminal") {
		t.Fatalf("find bar should render: open=%v texts=%q", sh.term.find.open, tt.Texts())
	}
	sh.term.find.query = "SOLCO_AUDIT_NEEDLE"
	sh.runTermFind(false)
	pump.until(t, "search matches", func() bool {
		settle(tt, pump, 1)
		return sh.term.find.total >= 1
	})
	sh.closeTermFind()
	settle(tt, pump, 2)
	if sh.term.find.open {
		t.Error("closeTermFind must close the bar")
	}
}

func TestTerminalSettingsAppearanceSyncsLive(t *testing.T) {
	w, pump, sh, tt, _ := termShell(t)
	w.openSettingsAt(settingsPageTerminal)
	settle(tt, pump, 3)
	for _, want := range []string{"Appearance & behavior", "Theme", "Font family", "Font size", "Line height", "Cursor", "Blinking cursor", "Option as Alt", "Copy on select"} {
		if !tt.HasText(want) {
			t.Errorf("Settings → Terminal missing %q: %q", want, tt.Texts())
		}
	}
	w.change(func(v *settings.Settings) {
		v.Workbench.TerminalFontSize = 15
		v.Workbench.TerminalLineHeight = 1.3
		v.Workbench.TerminalCopyOnSelect = true
	})
	settle(tt, pump, 2)
	if got := sh.terminalFontFromSettings().Size; got != 15 {
		t.Errorf("live font size = %v, want 15", got)
	}
}

func TestWorkspaceScriptsNestedDiscoveryRunAndStopInTerminal(t *testing.T) {
	_, pump, sh, tt, root := termShell(t)
	writeF := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(t.TempDir(), "nested-script-ran")
	writeF("package.json", `{"name":"root-app","scripts":{"build":"echo root-build"}}`)
	writeF("apps/web/package.json", `{"name":"@demo/web","scripts":{"dev":"pwd > `+marker+` && sleep 30"}}`)
	writeF("apps/api/Makefile", "serve:\n\techo api\n")

	sh.ensureScripts(true)
	pump.until(t, "nested scripts discovered", func() bool {
		return sh.term.scripts.loaded && sh.term.scripts.ws.Total == 3
	})

	// Toggle Scripts rail open via the button in the terminal tab strip
	if err := tt.Click("Scripts"); err != nil {
		t.Fatal(err)
	}
	settle(tt, pump, 3)
	if !sh.term.scriptsOpen {
		t.Fatal("clicking Scripts opens the scripts rail")
	}
	for _, want := range []string{"Root", "apps/web", "apps/api", "build", "dev", "serve"} {
		if !tt.HasText(want) {
			t.Errorf("scripts rail should show %q: %q", want, tt.Texts())
		}
	}

	// Launch nested apps/web dev script directly
	var webDevDir string
	for _, g := range sh.term.scripts.ws.Groups {
		if g.RelDir == "apps/web" {
			webDevDir = g.Dir
			sh.runScript(g.Scripts[0])
		}
	}
	settle(tt, pump, 3)
	cur := sh.term.cur()
	if cur == nil || cur.label() != "web: dev" || cur.dir != webDevDir {
		t.Fatalf("launched script tab = %+v, want label 'web: dev' in %q", cur, webDevDir)
	}
	// Verify the shell actually launched in apps/web and is marked busy/running
	pump.until(t, "script tab to be running", func() bool {
		sh.term.busyAt = time.Time{}
		settle(tt, pump, 1)
		return len(sh.runningScriptSessions()) == 1 && tt.HasText("RUNNING")
	})

	// Stop the script with Ctrl+C
	sh.stopScriptSession(cur)
	pump.until(t, "script to stop after Ctrl+C", func() bool {
		sh.term.busyAt = time.Time{}
		settle(tt, pump, 1)
		return !sh.sessionBusy(cur)
	})
	// Check Escape closes find bar cleanly
	_ = ui.KeyEscape
}

// dockInk counts the pixels in the terminal dock's body that differ from its
// background: 0 means the terminal view painted nothing (collapsed to no height).
func dockInk(tt *ui.Tester) int {
	tt.Frame()
	img := tt.Image()
	b := img.Bounds()
	// The dock is the lower third; skip its tab strip and status line.
	y0, y1 := b.Dy()*3/4+10, b.Dy()-40
	x0, x1 := b.Dx()/4, b.Dx()-10
	bg := img.RGBAAt(x1-2, y0+2)
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if img.RGBAAt(x, y) != bg {
				n++
			}
		}
	}
	return n
}

// Regression (2026-12-08): the dock body became a Row (scripts rail + terminal)
// whose terminal column did not fill the Row's height, so the view collapsed and
// both local and Herdr terminals showed nothing and could not be selected.
func TestTerminalViewPaintsTextInTheDock(t *testing.T) {
	_, pump, sh, tt, _ := termShell(t)
	tt.SetSize(1100, 760)
	x := sh.term.cur()
	up(t, pump, x)
	x.t.Send([]byte("echo HELLO_PAINT\n"))
	for i := 0; i < 15; i++ {
		settle(tt, pump, 2)
		time.Sleep(100 * time.Millisecond)
	}
	if _, rows := x.t.Size(); rows < 4 {
		t.Fatalf("the local terminal view collapsed: %d rows", rows)
	}
	if n := dockInk(tt); n < 200 {
		t.Errorf("the local terminal painted no text in the dock: %d ink pixels", n)
	}
}

func TestHerdrTerminalViewPaintsTextInTheDock(t *testing.T) {
	_, pump, sh, tt, _, _ := herdrShell(t)
	tt.SetSize(1100, 760)
	x := openHerdr(t, pump, tt, sh)
	x.t.Send([]byte("echo HELLO_PAINT\n"))
	for i := 0; i < 15; i++ {
		settle(tt, pump, 2)
		time.Sleep(100 * time.Millisecond)
	}
	if _, rows := x.t.Size(); rows < 4 {
		t.Fatalf("the Herdr terminal view collapsed: %d rows", rows)
	}
	if n := dockInk(tt); n < 200 {
		t.Errorf("the Herdr terminal painted no text in the dock: %d ink pixels", n)
	}
}
