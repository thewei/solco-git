package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// A GUI app's PATH is launchd's (/usr/bin:/bin:…), not the one a terminal
// has, so "is it on the PATH" asked of this process says no for ~/.local/bin
// on almost every Mac. The honest answer is the PATH a terminal starts with.

const (
	pathMarkBegin = "<<solco-path:"
	pathMarkEnd   = ":solco-path>>"
	// loginPathTimeout bounds the shell start; a slow profile is "unknown".
	loginPathTimeout = 4 * time.Second
)

// TerminalPathHas asks whether a terminal would find a command in dir. First
// the login shell alone (~40 ms: /etc/paths and .zprofile); only when that
// does not have it, the interactive one too (it reads .zshrc, where most
// people put their PATH, and can take seconds). known is false when the
// shell could not be read in time — "no" is then not an answer.
func TerminalPathHas(dir string) (has, known bool) {
	if p, ok := shellPath(false); ok && PathHasDir(dir, p) {
		return true, true
	}
	p, ok := shellPath(true)
	if !ok {
		return false, false
	}
	return PathHasDir(dir, p), true
}

// shellPath is the PATH the user's shell starts with.
func shellPath(interactive bool) (path string, ok bool) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginPathTimeout)
	defer cancel()
	flags := "-lc"
	if interactive {
		flags = "-ilc"
	}
	cmd := exec.CommandContext(ctx, shell, flags, `printf '%s%s%s' '`+pathMarkBegin+`' "$PATH" '`+pathMarkEnd+`'`)
	cmd.Stdin = nil // /dev/null: a profile that asks something gets EOF
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return extractMarkedPath(string(out))
}

// extractMarkedPath finds the marked PATH in a shell's output (a profile may
// print its own banner before it).
func extractMarkedPath(out string) (string, bool) {
	i := strings.LastIndex(out, pathMarkBegin)
	if i < 0 {
		return "", false
	}
	rest := out[i+len(pathMarkBegin):]
	j := strings.Index(rest, pathMarkEnd)
	if j < 0 {
		return "", false
	}
	return rest[:j], true
}

// PathHasDir reports whether dir is one of pathEnv's entries (~ and $HOME
// spelled out in the entry count).
func PathHasDir(dir, pathEnv string) bool {
	return dirInPath(dir, expandHome(pathEnv))
}

func expandHome(pathEnv string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return pathEnv
	}
	parts := filepath.SplitList(pathEnv)
	for i, p := range parts {
		switch {
		case p == "~":
			parts[i] = home
		case strings.HasPrefix(p, "~/"):
			parts[i] = filepath.Join(home, p[2:])
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}
