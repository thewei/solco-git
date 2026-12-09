package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// CLIBinaryName is the command: the bundled tool and the symlink to it.
	CLIBinaryName = "solco-git"
	// SystemCLIDir is tried first; ~/.local/bin is the fallback when it is
	// not writable.
	SystemCLIDir = "/usr/local/bin"
)

// CLIStatus says where the command was linked and whether that folder is on
// the PATH of this process.
type CLIStatus struct {
	InstallPath string
	TargetPath  string
	InPath      bool
}

// FindBundledCLI locates the `solco-git` tool inside Solco Git.app
// (Contents/Resources, next to Contents/MacOS where the app runs from). It
// errors when this is not the packaged app, so a development run says so
// instead of linking something else.
func FindBundledCLI() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	c := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "Resources", CLIBinaryName))
	if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
		return c, nil
	}
	return "", errors.New("the command line tool is part of the packaged app")
}

// UserCLIDir is ~/.local/bin.
func UserCLIDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("cannot resolve the home folder")
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// InstallCLI links sourceBin as solco-git in /usr/local/bin, or in
// ~/.local/bin when that is not writable.
func InstallCLI(sourceBin string) (CLIStatus, error) {
	userDir, err := UserCLIDir()
	if err != nil {
		return CLIStatus{}, err
	}
	return installCLIToDirs(sourceBin, SystemCLIDir, userDir, os.Getenv("PATH"))
}

func installCLIToDirs(sourceBin, primaryDir, fallbackDir, pathEnv string) (CLIStatus, error) {
	if sourceBin == "" {
		return CLIStatus{}, errors.New("no command line tool to install")
	}
	absSource, err := filepath.Abs(sourceBin)
	if err != nil {
		return CLIStatus{}, err
	}
	if info, err := os.Stat(absSource); err != nil || info.IsDir() {
		return CLIStatus{}, fmt.Errorf("the command line tool is missing: %s", absSource)
	}
	// A link into an app that runs from a disk image or from a quarantine
	// sandbox "succeeds" and then dangles on the next launch: say so now.
	if err := stableAppLocation(absSource); err != nil {
		return CLIStatus{}, err
	}
	dirs := []string{primaryDir}
	if fallbackDir != "" && filepath.Clean(fallbackDir) != filepath.Clean(primaryDir) {
		dirs = append(dirs, fallbackDir)
	}
	var failed []string
	var cause error
	for _, dir := range dirs {
		dest := filepath.Join(dir, CLIBinaryName)
		if err := linkBinary(absSource, dest); err != nil {
			// A real file in the way is the user's: stop, do not fall back
			// and leave two different solco-git commands behind.
			if errors.Is(err, ErrFileInTheWay) {
				return CLIStatus{}, fmt.Errorf("%s: %w — move or delete it, then install again", dest, ErrFileInTheWay)
			}
			failed = append(failed, tildeHome(dir)+": "+reasonOf(err))
			if cause == nil || !errors.Is(err, fs.ErrPermission) {
				cause = err // a permission refusal is the usual one; keep the odd one if there is one
			}
			continue
		}
		return CLIStatus{InstallPath: dest, TargetPath: absSource, InPath: dirInPath(dir, pathEnv)}, nil
	}
	return CLIStatus{}, &linkFailure{msg: strings.Join(failed, "; "), cause: cause}
}

var ErrFileInTheWay = errors.New("is a file, not a link to the app's tool")

// ErrUnstableLocation is returned when the app runs from a disk image or from
// macOS's quarantine copy, so a link to its tool would not last.
var ErrUnstableLocation = errors.New("move Solco Git to the Applications folder and open it from there first")

// linkFailure is "could not link anywhere": one short reason per folder tried
// (not the raw `symlink a b: …` of the system call), and the cause kept for
// errors.Is.
type linkFailure struct {
	msg   string
	cause error
}

func (e *linkFailure) Error() string { return e.msg }
func (e *linkFailure) Unwrap() error { return e.cause }

// reasonOf is the short reason inside a file-system error.
func reasonOf(err error) string {
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.As(err, &pe):
		return pe.Err.Error()
	case errors.As(err, &le):
		return le.Err.Error()
	}
	return err.Error()
}

func tildeHome(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// stableAppLocation is nil when the tool lives where it will be next launch.
func stableAppLocation(tool string) error {
	switch {
	case strings.Contains(tool, "/AppTranslocation/"), strings.HasPrefix(tool, "/Volumes/"):
		return ErrUnstableLocation
	}
	return nil
}

// linkBinary makes dest a symlink to source. An existing symlink is replaced
// (an update moves the app); anything else at dest is the user's and is left
// alone.
func linkBinary(source, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(dest); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s %w", dest, ErrFileInTheWay)
		}
		if err := os.Remove(dest); err != nil {
			return err
		}
	}
	return os.Symlink(source, dest)
}

func dirInPath(dir, pathEnv string) bool {
	dir = filepath.Clean(dir)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry != "" && filepath.Clean(entry) == dir {
			return true
		}
	}
	return false
}
