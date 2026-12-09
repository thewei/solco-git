package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// OpenWith hands path to a macOS application by name (`open -a`): a folder to
// an editor or terminal, a project bundle to Xcode. argv only, never a shell.
func OpenWith(app, path string) error {
	if runtime.GOOS != "darwin" {
		return errors.ErrUnsupported
	}
	if app == "" || path == "" {
		return errors.New("nothing to open")
	}
	ctx, cancel := context.WithTimeout(context.Background(), DesktopActionTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "open", "-a", app, path).Run()
}

// OpenFolder shows a folder in Finder (`open <dir>`).
func OpenFolder(dir string) error {
	if runtime.GOOS != "darwin" {
		return errors.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), DesktopActionTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "open", dir).Run()
}

// OpenPath opens a file or bundle with the application of its type
// (`open <path>`): an .xcodeproj opens in Xcode.
func OpenPath(path string) error { return OpenFolder(path) }

// applicationDirs are where an app bundle is looked for, in order.
func applicationDirs() []string {
	dirs := []string{"/Applications", "/System/Applications", "/System/Applications/Utilities", "/Applications/Utilities"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// InstalledApps keeps the names (without ".app") of candidates that exist as a
// bundle in the usual application folders, in the order given.
func InstalledApps(candidates []string) []string {
	return installedAppsIn(candidates, applicationDirs())
}

func installedAppsIn(candidates, dirs []string) []string {
	var out []string
	for _, name := range candidates {
		for _, dir := range dirs {
			if info, err := os.Stat(filepath.Join(dir, name+".app")); err == nil && info.IsDir() {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// XcodeProjects lists the Xcode workspaces and projects at the top of dir
// (workspaces first, then projects; names sorted), at most limit of them. It
// is a one-level read: a project nested in a sub-folder is not offered.
func XcodeProjects(dir string, limit int) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var spaces, projects []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasSuffix(name, ".xcworkspace"):
			spaces = append(spaces, name)
		case strings.HasSuffix(name, ".xcodeproj"):
			projects = append(projects, name)
		}
	}
	sort.Strings(spaces)
	sort.Strings(projects)
	out := append(spaces, projects...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
