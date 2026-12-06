package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	dirs := []string{primaryDir}
	if fallbackDir != "" && filepath.Clean(fallbackDir) != filepath.Clean(primaryDir) {
		dirs = append(dirs, fallbackDir)
	}
	var lastErr error
	for _, dir := range dirs {
		dest := filepath.Join(dir, CLIBinaryName)
		if err := linkBinary(absSource, dest); err != nil {
			lastErr = err
			// A real file in the way is the user's: stop, do not fall back
			// and leave two different solco-git commands behind.
			if errors.Is(err, errNotASymlink) {
				return CLIStatus{}, err
			}
			continue
		}
		return CLIStatus{InstallPath: dest, TargetPath: absSource, InPath: dirInPath(dir, pathEnv)}, nil
	}
	return CLIStatus{}, lastErr
}

var errNotASymlink = errors.New("exists and is not a link to the app's tool")

// linkBinary makes dest a symlink to source. An existing symlink is replaced
// (an update moves the app); anything else at dest is the user's and is left
// alone.
func linkBinary(source, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(dest); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s %w", dest, errNotASymlink)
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
