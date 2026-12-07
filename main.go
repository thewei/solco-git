// Solco Git — a native macOS Git client with an in-place Files editor, LSP
// diagnostics/hover/definition, Quick Open, and a local terminal drawer on
// MyGo Native UI: one window, all your repositories. It reads and changes
// repositories through the git CLI only; there is no Herdr or Pane runtime.
package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaterNative "github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
	"github.com/thewei/solco-gitkit/engine"

	// MyGo's own strings (the controls and menus: Cut, Copy, Cancel…) in the
	// languages Solco Git ships; the app's own are internal/nativeui/locales.
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"

	"github.com/thewei/solco-git/internal/applog"
	"github.com/thewei/solco-git/internal/nativeui"
	"github.com/thewei/solco-git/internal/settings"
)

// devAppName keeps an unpackaged run's data and logs apart from the installed
// app's, and gives MyGo's temporary build binaries one stable name.
const devAppName = "Solco-Git-dev"

func main() {
	// Git runs this very program as its editor while the LazyGit engine
	// rewrites history: do that one job and leave, before anything else (a
	// lock, a log file, a window) is touched.
	if engine.RunDaemon() {
		return
	}
	if !mygo.App.IsPackaged() {
		mygo.App.SetName(devAppName)
	}

	// `mygo generate` runs the app just far enough to write the TypeScript
	// client; it must reach App.Run even while the real app holds the lock.
	generating := os.Getenv("MYGO_GENERATE") != ""
	if !generating && !mygo.App.RequestSingleInstanceLock() {
		return
	}

	// The updater window is drawn in native UI. Without an `updates` block in
	// mygo.config.ts it truthfully reports that this build cannot check; it
	// goes live once signed releases are published (docs/releasing.md).
	mygo.Use(updaterNative.Plugin)

	userDataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		slog.Error("resolve user data dir", "error", err)
		os.Exit(1)
	}
	logsDir := mustLogsDir(userDataDir)
	if _, err := applog.Setup(logsDir); err != nil {
		slog.Error("setup application logging", "error", err)
	} else if stop, err := applog.CaptureStderr(logsDir); err != nil {
		slog.Warn("capture stderr failed; runtime panics stay invisible", "error", err)
	} else {
		defer stop()
	}

	window := nativeui.NewWindow(settings.NewFileStore(userDataDir))
	window.SetUpdateItem(updater.MenuItem)

	var raiseMain func()
	raise := func() {
		if raiseMain != nil {
			raiseMain()
		}
	}

	// solcogit://open?repo=&view=&file= — Solco's link into this app, and
	// `open -a "Solco Git" <folder>`. A link that arrives before the window
	// exists waits inside the Window; neither is ever logged.
	mygo.App.OnOpenURL(func(raw string) {
		window.OpenURL(raw)
		raise()
	})
	mygo.App.OnOpenFile(func(path string) {
		window.OpenPath(path)
		raise()
	})

	var closeOnce sync.Once
	closeWindow := func() { closeOnce.Do(window.Close) }

	// The close button only hides the window (its repositories stay); a real quit
	// comes from the app menu (RoleQuit → App.Quit), which fires OnBeforeQuit
	// before closing windows. The flag tells OnClose the two apart.
	quitting := false
	forceQuit := false
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		// Unsaved edits in a Files buffer, or a process running in a terminal
		// drawer, would be lost: hold the quit, bring the window forward and ask (Quit Anyway comes back through here).
		if !forceQuit && window.QuitNeedsAsk() {
			e.PreventDefault()
			window.AskQuit(func() { forceQuit = true; mygo.App.Quit() })
			raise()
			return
		}
		quitting = true
	})

	mygo.App.WhenReady(func() {
		slog.Info("application ready", "log_path", applog.Path())
		opts := mygo.WindowOptions{
			Title:  "Solco Git",
			Width:  1280,
			Height: 800,
			// A usable content column with the sidebar folded: the window folds
			// the sidebar automatically below windowCompactBelow (responsive.go),
			// matching Solco.app's 600x420 floor.
			MinWidth:  600,
			MinHeight: 420,
			// The last bounds (position, size, maximized) come back unless
			// Settings turned restoration off.
			StateKey: window.WindowStateKey(),
			// The sidebar runs under the traffic lights and the title band
			// draws itself beside them: hidden title bar, lights at the
			// band's height, and a base color matching the content canvas so
			// the first frame does not flash.
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 16, Y: 15},
			BackgroundColor:      "light-dark(#fcfcfc, #0a0a0a)",
			Opacity:              window.EffectiveOpacity(),
			Content:              ui.View(window.View),
		}
		if runtime.GOOS == "darwin" {
			// The sidebar is the system's translucent material: it shows
			// wherever the view draws no background.
			opts.Vibrancy = mygo.VibrancySidebar
		}
		win := mygo.NewWindow(opts)
		window.AttachWindow(win)
		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				window.SaveState()
				e.PreventDefault()
				win.Hide()
				return
			}
			closeWindow()
		})
		// Re-open surfaces: Dock-icon clicks and a second launch both unhide
		// the window.
		showMain := func() {
			if !win.IsVisible() {
				win.Show()
			}
			win.Focus()
		}
		raiseMain = showMain
		window.SetRaise(showMain)
		mygo.App.OnActivate(func(hasVisibleWindows bool) { showMain() })
		mygo.App.OnSecondInstance(func(args []string, workingDir string) {
			routeArgs(window, args, workingDir)
			showMain()
		})
		routeArgs(window, os.Args[1:], "")
		slog.Info("main window shown", "bounds", win.Bounds())
	})

	if err := mygo.App.Run(); err != nil {
		slog.Error("application run", "error", err)
	}
	closeWindow()
	if err := applog.Close(); err != nil {
		slog.Warn("close application log", "error", err)
	}
}

func routeArgs(window *nativeui.Window, args []string, workingDir string) {
	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		if strings.HasPrefix(a, "solcogit://") {
			window.OpenURL(a)
			continue
		}
		p := a
		if !filepath.IsAbs(p) && workingDir != "" {
			p = filepath.Join(workingDir, p)
		} else if !filepath.IsAbs(p) {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
		}
		window.OpenPath(p)
	}
}

// mustLogsDir resolves the platform log directory (~/Library/Logs/Solco Git on
// macOS), falling back to a folder next to the user data.
func mustLogsDir(userDataDir string) string {
	if dir, err := mygo.App.Path(mygo.PathLogs); err == nil && dir != "" {
		return dir
	}
	slog.Warn("resolve log dir failed; logging next to the user data")
	if userDataDir == "" {
		return os.TempDir()
	}
	return userDataDir + string(os.PathSeparator) + "logs"
}
