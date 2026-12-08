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
	if c.Bin != "" {
		if _, err := os.Stat(c.Bin); err != nil {
			return Status{}, fmt.Errorf("herdr binary: %w", err)
		}
	}
	// Fast path: direct Unix-socket ping + snapshot (~0.3ms, zero fork+exec).
	if raw, err := c.callRPC(ctx, "ping", nil); err == nil {
		var pong struct {
			Type     string `json:"type"`
			Protocol int    `json:"protocol"`
		}
		if json.Unmarshal(raw, &pong) == nil && pong.Type == "pong" {
			st := Status{Running: true, Compatible: pong.Protocol >= 22}
			if snap, serr := c.Snapshot(ctx); serr == nil {
				st.Workspaces = len(snap.Workspaces)
			}
			return st, nil
		}
	}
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
	ID            string      `json:"pane_id"`
	TabID         string      `json:"tab_id"`
	WorkspaceID   string      `json:"workspace_id"`
	TerminalID    string      `json:"terminal_id"`
	CWD           string      `json:"cwd"`
	ForegroundCWD string      `json:"foreground_cwd"`
	Focused       bool        `json:"focused"`
	Agent         string      `json:"agent"`                   // the agent Herdr knows runs here ("claude"); "" for a plain shell
	AgentStatus   string      `json:"agent_status"`            // idle, working, blocked or unknown
	Label         string      `json:"label"`                   // the name given with pane rename
	Title         string      `json:"terminal_title_stripped"` // what the program set
	Scroll        *PaneScroll `json:"scroll,omitempty"`        // scrollback viewport from session.snapshot
}

func decode(raw json.RawMessage, into any) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("herdr: unreadable answer: %w", err)
	}
	return nil
}

// Workspaces lists them all.
func (c *Client) Workspaces(ctx context.Context) ([]Workspace, error) {
	if snap, err := c.Snapshot(ctx); err == nil {
		return snap.Workspaces, nil
	}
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
	if snap, err := c.Snapshot(ctx); err == nil {
		var out []Tab
		for _, t := range snap.Tabs {
			if workspace == "" || t.WorkspaceID == workspace {
				out = append(out, t)
			}
		}
		return out, nil
	}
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
	if snap, err := c.Snapshot(ctx); err == nil {
		if workspace == "" {
			return snap.Panes, nil
		}
		var out []Pane
		for _, p := range snap.Panes {
			if p.WorkspaceID == workspace {
				out = append(out, p)
			}
		}
		return out, nil
	}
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
	want := real(root)
	if snap, err := c.Snapshot(ctx); err == nil {
		for _, p := range snap.Panes {
			if real(p.CWD) != want {
				continue
			}
			for _, w := range snap.Workspaces {
				if w.ID == p.WorkspaceID {
					return w, true, nil
				}
			}
		}
		return Workspace{}, false, nil
	}
	panes, err := c.Panes(ctx, "")
	if err != nil {
		return Workspace{}, false, err
	}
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
	if _, err := c.callRPC(ctx, "tab.rename", map[string]any{"tab_id": tab, "label": label}); err == nil {
		return nil
	} else if !errors.Is(err, errSocketUnavailable) {
		return err
	}
	_, err := c.call(ctx, "tab", "rename", tab, label)
	return err
}

// CloseTab ends a tab and what runs in it.
func (c *Client) CloseTab(ctx context.Context, tab string) error {
	if _, err := c.callRPC(ctx, "tab.close", map[string]any{"tab_id": tab}); err == nil {
		return nil
	} else if !errors.Is(err, errSocketUnavailable) {
		return err
	}
	_, err := c.call(ctx, "tab", "close", tab)
	return err
}

// PaneExists is whether the pane is still in Herdr.
func (c *Client) PaneExists(ctx context.Context, pane string) (bool, error) {
	if snap, err := c.Snapshot(ctx); err == nil {
		for _, p := range snap.Panes {
			if p.ID == pane {
				return true, nil
			}
		}
		return false, nil
	}
	_, err := c.call(ctx, "pane", "get", pane)
	if IsCode(err, "pane_not_found") {
		return false, nil
	}
	return err == nil, err
}

// Process is what a pane runs in its foreground.
type Process struct {
	Busy    bool   // a command, not the idle shell
	Command string // the command line of the foreground group's leader, when Busy
}

// Process says what runs in the pane's foreground. An idle shell is its own
// foreground process group (it also is while it reads its rc files), a command
// gets a group of its own.
func (c *Client) Process(ctx context.Context, pane string) (Process, error) {
	raw, err := c.callRPC(ctx, "pane.process_info", map[string]any{"pane_id": pane})
	if errors.Is(err, errSocketUnavailable) {
		raw, err = c.call(ctx, "pane", "process-info", "--pane", pane)
	}
	if err != nil {
		return Process{}, err
	}
	var r struct {
		Info struct {
			Group    int `json:"foreground_process_group_id"`
			ShellPID int `json:"shell_pid"`
			Procs    []struct {
				PID     int    `json:"pid"`
				Cmdline string `json:"cmdline"`
			} `json:"foreground_processes"`
		} `json:"process_info"`
	}
	if err := decode(raw, &r); err != nil {
		return Process{}, err
	}
	in := r.Info
	if in.Group == 0 || in.ShellPID == 0 || in.Group == in.ShellPID {
		return Process{}, nil
	}
	p := Process{Busy: true}
	for _, q := range in.Procs {
		if q.PID == in.Group {
			p.Command = q.Cmdline
		}
	}
	return p, nil
}

// Busy is whether a command runs in the pane's foreground.
func (c *Client) Busy(ctx context.Context, pane string) (bool, error) {
	p, err := c.Process(ctx, pane)
	return p.Busy, err
}

// Rect is a cell rectangle of Herdr's layout area.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"width"`
	H int `json:"height"`
}

func (r Rect) union(o Rect) Rect {
	x0, y0 := min(r.X, o.X), min(r.Y, o.Y)
	x1, y1 := max(r.X+r.W, o.X+o.W), max(r.Y+r.H, o.Y+o.H)
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Layout is how a tab's panes are split.
type Layout struct {
	Area    Rect         `json:"area"`
	Panes   []LayoutPane `json:"panes"`
	Splits  []Split      `json:"splits"`
	Focused string       `json:"focused_pane_id"`
}

type LayoutPane struct {
	ID      string `json:"pane_id"`
	Rect    Rect   `json:"rect"`
	Focused bool   `json:"focused"`
}

type Split struct {
	ID        string  `json:"id"`
	Direction string  `json:"direction"` // "right": side by side; "down": stacked
	Ratio     float64 `json:"ratio"`     // the first child's share
	Rect      Rect    `json:"rect"`
}

// Layout reads the split layout of the tab the pane is in.
func (c *Client) Layout(ctx context.Context, pane string) (Layout, error) {
	if snap, err := c.Snapshot(ctx); err == nil {
		for _, p := range snap.Panes {
			if p.ID == pane {
				if l, ok := snap.Layouts[p.TabID]; ok {
					return l, nil
				}
			}
		}
	}
	raw, err := c.call(ctx, "pane", "layout", "--pane", pane)
	if err != nil {
		return Layout{}, err
	}
	var r struct {
		Layout Layout `json:"layout"`
	}
	return r.Layout, decode(raw, &r)
}

// Node is the layout as a tree: a leaf is one pane, an inner node is a split
// of two subtrees (A is left / top).
type Node struct {
	Pane      string
	Direction string
	Ratio     float64
	A, B      *Node
}

// Tree rebuilds the split tree from the flat list Herdr answers with: a split's
// rectangle is exactly the bounding box of the panes under it, so each split is
// matched by the box of the panes that fall on one side of it. A layout that
// does not add up (a Herdr that changed shape) degrades to a plain row of the
// panes instead of failing.
func (l Layout) Tree() *Node {
	if len(l.Panes) == 0 {
		return nil
	}
	return l.build(l.Panes)
}

func box(ps []LayoutPane) Rect {
	r := ps[0].Rect
	for _, p := range ps[1:] {
		r = r.union(p.Rect)
	}
	return r
}

func (l Layout) build(ps []LayoutPane) *Node {
	if len(ps) == 1 {
		return &Node{Pane: ps[0].ID}
	}
	b := box(ps)
	for _, sp := range l.Splits {
		if sp.Rect != b {
			continue
		}
		var first, second []LayoutPane
		for _, p := range ps {
			var mid, edge int
			if sp.Direction == "right" {
				mid, edge = p.Rect.X*2+p.Rect.W, 2*b.X+int(float64(b.W)*sp.Ratio*2)
			} else {
				mid, edge = p.Rect.Y*2+p.Rect.H, 2*b.Y+int(float64(b.H)*sp.Ratio*2)
			}
			if mid < edge {
				first = append(first, p)
			} else {
				second = append(second, p)
			}
		}
		if len(first) == 0 || len(second) == 0 {
			continue
		}
		return &Node{Direction: sp.Direction, Ratio: sp.Ratio, A: l.build(first), B: l.build(second)}
	}
	// no split explains this group: a row of equal panes
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	return Row(ids)
}

// Without is the tree with the pane taken out: its sibling takes the room.
// nil when it was the only pane.
func (n *Node) Without(pane string) *Node {
	switch {
	case n == nil:
		return nil
	case n.A == nil:
		if n.Pane == pane {
			return nil
		}
		return n
	}
	a, b := n.A.Without(pane), n.B.Without(pane)
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return &Node{Direction: n.Direction, Ratio: n.Ratio, A: a, B: b}
}

// Graft is the tree with a new pane split off pane (direction as for Split):
// the two share the room the old one had. A tree that does not hold pane comes
// back unchanged.
func (n *Node) Graft(pane, direction, fresh string) *Node {
	switch {
	case n == nil:
		return nil
	case n.A == nil:
		if n.Pane != pane {
			return n
		}
		return &Node{Direction: direction, Ratio: 0.5, A: n, B: &Node{Pane: fresh}}
	}
	return &Node{Direction: n.Direction, Ratio: n.Ratio, A: n.A.Graft(pane, direction, fresh), B: n.B.Graft(pane, direction, fresh)}
}

// Panes lists the tree's panes, first to last.
func (n *Node) Panes() []string {
	switch {
	case n == nil:
		return nil
	case n.A == nil:
		return []string{n.Pane}
	}
	return append(n.A.Panes(), n.B.Panes()...)
}

// Row is the tree of panes side by side, equal; what shows until Herdr's own
// layout has been read.
func Row(panes []string) *Node {
	if len(panes) == 0 {
		return nil
	}
	n := &Node{Pane: panes[len(panes)-1]}
	for i := len(panes) - 2; i >= 0; i-- {
		n = &Node{Direction: "right", Ratio: 1 / float64(len(panes)-i), A: &Node{Pane: panes[i]}, B: n}
	}
	return n
}

// Split opens a pane beside (direction "right") or under ("down") the pane,
// starting in dir; env as for CreateWorkspace.
func (c *Client) Split(ctx context.Context, pane, direction, dir string, env ...string) (Pane, error) {
	a := []string{"pane", "split", pane, "--direction", direction, "--cwd", dir, "--no-focus"}
	raw, err := c.call(ctx, append(a, envArgs(env)...)...)
	if err != nil {
		return Pane{}, err
	}
	var r struct {
		Pane Pane `json:"pane"`
	}
	return r.Pane, decode(raw, &r)
}

// Resize moves the edge of pane's split: direction is the way the edge goes
// (left, right, up, down) and amount the share of the split's room it moves
// (0.1 = a tenth). It answers with the layout as Herdr now has it; Herdr keeps
// every share between 0.1 and 0.9.
func (c *Client) Resize(ctx context.Context, pane, direction string, amount float64) (Layout, error) {
	raw, err := c.call(ctx, "pane", "resize", "--pane", pane, "--direction", direction, "--amount", strconv.FormatFloat(amount, 'f', 3, 64))
	if err != nil {
		return Layout{}, err
	}
	var r struct {
		Resize struct {
			Layout Layout `json:"layout"`
		} `json:"resize"`
	}
	return r.Resize.Layout, decode(raw, &r)
}

// EdgePane is the pane to name when moving the edge between n's two halves: one
// of the first half's panes that touches that edge (the right-most for a split
// side by side, the bottom-most for one stacked).
func (n *Node) EdgePane() string {
	if n == nil || n.A == nil {
		return ""
	}
	leaf := n.A
	for leaf.A != nil {
		if leaf.Direction == n.Direction {
			leaf = leaf.B // a split the same way: its far half is the one at the edge
		} else {
			leaf = leaf.A // across: both halves touch the edge
		}
	}
	return leaf.Pane
}

// ClosePane ends one pane and what runs in it.
func (c *Client) ClosePane(ctx context.Context, pane string) error {
	if _, err := c.callRPC(ctx, "pane.close", map[string]any{"pane_id": pane}); err == nil {
		return nil
	} else if !errors.Is(err, errSocketUnavailable) {
		return err
	}
	_, err := c.call(ctx, "pane", "close", pane)
	return err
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
