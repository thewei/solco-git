// Package herdr talks to a Herdr the user already has: it finds the binary,
// asks (or starts) its server, matches a repository folder to a workspace and
// opens, renames, closes and inspects tabs. It never installs or updates Herdr.
//
// Everything goes through the `herdr` command line (JSON on stdout, errors as
// JSON on stderr); a terminal is shown by running `herdr terminal attach` in a
// pty (AttachCommand), so this package draws nothing and parses no VT.
package herdr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// MinMinor is the oldest 0.x Herdr this code was checked against (0.9.5). The
// JSON shapes are still moving, so anything older, or a 1.x we have not seen,
// is not driven.
const MinMinor = 9

// Info is a Herdr found on this Mac.
type Info struct {
	Path    string
	Version string // "0.9.5"
}

// Supported is whether this Herdr is one the client was checked against.
func (i Info) Supported() bool {
	maj, min, ok := parseVersion(i.Version)
	return ok && maj == 0 && min >= MinMinor
}

func parseVersion(v string) (maj, min int, ok bool) {
	parts := strings.SplitN(strings.TrimSpace(v), ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	a, e1 := strconv.Atoi(parts[0])
	b, e2 := strconv.Atoi(parts[1])
	return a, b, e1 == nil && e2 == nil
}

// Dirs are where a GUI app (whose PATH is short) also looks for the binary.
func searchDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		dirs = append([]string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".cargo", "bin")}, dirs...)
	}
	return dirs
}

// Locate finds herdr on PATH or in the usual places and asks it its version.
func Locate(ctx context.Context) (Info, error) {
	path, err := exec.LookPath("herdr")
	if err != nil {
		for _, d := range searchDirs() {
			p := filepath.Join(d, "herdr")
			if st, e := os.Stat(p); e == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				path, err = p, nil
				break
			}
		}
	}
	if err != nil {
		return Info{}, ErrNotFound
	}
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return Info{}, fmt.Errorf("herdr --version: %w", err)
	}
	f := strings.Fields(string(out)) // "herdr 0.9.5"
	if len(f) < 2 {
		return Info{}, fmt.Errorf("herdr --version: unexpected %q", strings.TrimSpace(string(out)))
	}
	return Info{Path: path, Version: f[len(f)-1]}, nil
}

// ErrNotFound is "no herdr on this Mac".
var ErrNotFound = errors.New("herdr is not installed")

// Error is what Herdr itself reported (its JSON error).
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// IsCode is whether err is a Herdr error with that code.
func IsCode(err error, code string) bool {
	var he *Error
	return errors.As(err, &he) && he.Code == code
}

// Client drives one Herdr session ("" is the default one).
type Client struct {
	Bin     string
	Session string
}

func (c *Client) args(a ...string) []string {
	if c.Session != "" {
		return append([]string{"--session", c.Session}, a...)
	}
	return a
}

func (c *Client) session() string {
	if c.Session == "" {
		return "default"
	}
	return c.Session
}

// call runs a herdr command and returns its JSON "result" object.
func (c *Client) call(ctx context.Context, a ...string) (json.RawMessage, error) {
	cmd := exec.CommandContext(ctx, c.Bin, c.args(a...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	raw := stdout.Bytes()
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = stderr.Bytes()
	}
	if err == nil && len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil // some commands (pane run) answer nothing when they work
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if jerr := json.Unmarshal(raw, &env); jerr == nil {
		if env.Error != nil {
			return nil, env.Error
		}
		if err == nil {
			return env.Result, nil
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("herdr %s: %w", firstWord(a), err)
	}
	return nil, fmt.Errorf("herdr %s: unreadable answer", firstWord(a))
}

func firstWord(a []string) string {
	if len(a) == 0 {
		return ""
	}
	return a[0]
}

// Status is what Herdr says of the session's server.
type Status struct {
	Running    bool
	Compatible bool // the running server speaks the client's protocol
	Workspaces int
}

// Status asks whether the session's server runs and how many workspaces it has.
func (c *Client) Status(ctx context.Context) (Status, error) {
	out, err := exec.CommandContext(ctx, c.Bin, "session", "list", "--json").Output()
	if err != nil {
		return Status{}, fmt.Errorf("herdr session list: %w", err)
	}
	var list struct {
		Sessions []struct {
			Name    string `json:"name"`
			Running bool   `json:"running"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return Status{}, fmt.Errorf("herdr session list: %w", err)
	}
	st := Status{}
	for _, s := range list.Sessions {
		if s.Name == c.session() {
			st.Running = s.Running
		}
	}
	if !st.Running {
		return st, nil
	}
	st.Compatible = true
	if text, err := exec.CommandContext(ctx, c.Bin, c.args("status")...).Output(); err == nil {
		for _, line := range strings.Split(string(text), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && k == "endpoint_compatible" {
				st.Compatible = strings.TrimSpace(v) == "yes"
			}
		}
	}
	if ws, err := c.Workspaces(ctx); err == nil {
		st.Workspaces = len(ws)
	}
	return st, nil
}

// StartServer starts the session's headless server detached from this process
// (it must outlive the app: that is what keeps sessions after a quit) and waits
// until it answers.
func (c *Client) StartServer(ctx context.Context) error {
	cmd := exec.Command(c.Bin, c.args("server")...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("herdr server: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	for i := 0; i < 80; i++ {
		if st, err := c.Status(ctx); err == nil && st.Running {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("herdr server did not come up")
}

// EnsureServer starts the server when it is not running.
func (c *Client) EnsureServer(ctx context.Context) error {
	st, err := c.Status(ctx)
	if err != nil {
		return err
	}
	if st.Running {
		if !st.Compatible {
			return errors.New("herdr server speaks another protocol; restart it")
		}
		return nil
	}
	return c.StartServer(ctx)
}

// Workspace, Tab and Pane are what Herdr names them.
type Workspace struct {
	ID    string `json:"workspace_id"`
	Label string `json:"label"`
	Tabs  int    `json:"tab_count"`
	Panes int    `json:"pane_count"`
}

type Tab struct {
	ID          string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	Panes       int    `json:"pane_count"`
	Focused     bool   `json:"focused"`
}

type Pane struct {
	ID            string `json:"pane_id"`
	TabID         string `json:"tab_id"`
	WorkspaceID   string `json:"workspace_id"`
	TerminalID    string `json:"terminal_id"`
	CWD           string `json:"cwd"`
	ForegroundCWD string `json:"foreground_cwd"`
	Focused       bool   `json:"focused"`
}

func decode(raw json.RawMessage, into any) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("herdr: unreadable answer: %w", err)
	}
	return nil
}

// Workspaces lists them all.
func (c *Client) Workspaces(ctx context.Context) ([]Workspace, error) {
	raw, err := c.call(ctx, "workspace", "list")
	if err != nil {
		return nil, err
	}
	var r struct {
		Workspaces []Workspace `json:"workspaces"`
	}
	return r.Workspaces, decode(raw, &r)
}

// Tabs lists a workspace's tabs.
func (c *Client) Tabs(ctx context.Context, workspace string) ([]Tab, error) {
	raw, err := c.call(ctx, "tab", "list", "--workspace", workspace)
	if err != nil {
		return nil, err
	}
	var r struct {
		Tabs []Tab `json:"tabs"`
	}
	return r.Tabs, decode(raw, &r)
}

// Panes lists a workspace's panes ("" lists every workspace's).
func (c *Client) Panes(ctx context.Context, workspace string) ([]Pane, error) {
	a := []string{"pane", "list"}
	if workspace != "" {
		a = append(a, "--workspace", workspace)
	}
	raw, err := c.call(ctx, a...)
	if err != nil {
		return nil, err
	}
	var r struct {
		Panes []Pane `json:"panes"`
	}
	return r.Panes, decode(raw, &r)
}

// real is a folder with symlinks resolved ("/tmp" is "/private/tmp" to Herdr).
func real(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return filepath.Clean(dir)
}

// FindWorkspace is the workspace whose panes started in root (Herdr's
// workspaces have no folder of their own; the panes' working directories say
// where they were opened). ok is false when there is none.
func (c *Client) FindWorkspace(ctx context.Context, root string) (Workspace, bool, error) {
	panes, err := c.Panes(ctx, "")
	if err != nil {
		return Workspace{}, false, err
	}
	want := real(root)
	for _, p := range panes {
		if real(p.CWD) != want {
			continue
		}
		list, err := c.Workspaces(ctx)
		if err != nil {
			return Workspace{}, false, err
		}
		for _, w := range list {
			if w.ID == p.WorkspaceID {
				return w, true, nil
			}
		}
	}
	return Workspace{}, false, nil
}

// envArgs turns KEY=VALUE pairs into --env flags.
func envArgs(env []string) []string {
	var a []string
	for _, kv := range env {
		a = append(a, "--env", kv)
	}
	return a
}

// CreateWorkspace opens a workspace in dir (its first tab is returned too);
// env is extra KEY=VALUE for its shell (SHELL=… picks the shell).
func (c *Client) CreateWorkspace(ctx context.Context, dir, label string, env ...string) (Workspace, Tab, Pane, error) {
	raw, err := c.call(ctx, append([]string{"workspace", "create", "--cwd", dir, "--label", label, "--no-focus"}, envArgs(env)...)...)
	if err != nil {
		return Workspace{}, Tab{}, Pane{}, err
	}
	var r struct {
		Workspace Workspace `json:"workspace"`
		Tab       Tab       `json:"tab"`
		Pane      Pane      `json:"root_pane"`
	}
	err = decode(raw, &r)
	return r.Workspace, r.Tab, r.Pane, err
}

// CreateTab opens a tab (one pane) in the workspace; env as for CreateWorkspace.
func (c *Client) CreateTab(ctx context.Context, workspace, dir, label string, env ...string) (Tab, Pane, error) {
	raw, err := c.call(ctx, append([]string{"tab", "create", "--workspace", workspace, "--cwd", dir, "--label", label, "--no-focus"}, envArgs(env)...)...)
	if err != nil {
		return Tab{}, Pane{}, err
	}
	var r struct {
		Tab  Tab  `json:"tab"`
		Pane Pane `json:"root_pane"`
	}
	err = decode(raw, &r)
	return r.Tab, r.Pane, err
}

// RenameTab gives a tab a name.
func (c *Client) RenameTab(ctx context.Context, tab, label string) error {
	_, err := c.call(ctx, "tab", "rename", tab, label)
	return err
}

// CloseTab ends a tab and what runs in it.
func (c *Client) CloseTab(ctx context.Context, tab string) error {
	_, err := c.call(ctx, "tab", "close", tab)
	return err
}

// PaneExists is whether the pane is still in Herdr.
func (c *Client) PaneExists(ctx context.Context, pane string) (bool, error) {
	_, err := c.call(ctx, "pane", "get", pane)
	if IsCode(err, "pane_not_found") {
		return false, nil
	}
	return err == nil, err
}

// Busy is whether a command runs in the pane's foreground. An idle shell is
// its own foreground process group (it also is while it reads its rc files), a
// command gets a group of its own.
func (c *Client) Busy(ctx context.Context, pane string) (bool, error) {
	raw, err := c.call(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		return false, err
	}
	var r struct {
		Info struct {
			Group    int `json:"foreground_process_group_id"`
			ShellPID int `json:"shell_pid"`
		} `json:"process_info"`
	}
	if err := decode(raw, &r); err != nil {
		return false, err
	}
	return r.Info.Group != 0 && r.Info.ShellPID != 0 && r.Info.Group != r.Info.ShellPID, nil
}

// AttachCommand is the command that shows a terminal in a pty of our own. It
// takes the terminal over, so a stale attach (a crashed run) does not block it;
// ending the command only detaches, the pane keeps running in Herdr.
func (c *Client) AttachCommand(terminalID string) []string {
	return append([]string{c.Bin}, c.args("terminal", "attach", terminalID, "--takeover")...)
}

// StopSession stops and forgets a named session (never the default one); for
// tests that made their own.
func (c *Client) StopSession(ctx context.Context) {
	if c.Session == "" {
		return
	}
	_ = exec.CommandContext(ctx, c.Bin, "session", "stop", c.Session).Run()
	_ = exec.CommandContext(ctx, c.Bin, "session", "delete", c.Session).Run()
}
