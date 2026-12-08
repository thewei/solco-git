package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// PaneScroll is Herdr's authoritative scrollback viewport for a pane.
type PaneScroll struct {
	OffsetFromBottom    uint64 `json:"offset_from_bottom"`
	MaxOffsetFromBottom uint64 `json:"max_offset_from_bottom"`
	ViewportRows        uint64 `json:"viewport_rows"`
}

// TabLayout ties a tab's split layout to its workspace and tab ids from
// session.snapshot.
type TabLayout struct {
	WorkspaceID string `json:"workspace_id"`
	TabID       string `json:"tab_id"`
	Zoomed      bool   `json:"zoomed"`
	Layout
}

// SessionSnapshot is the complete state of a Herdr session read in a single
// Unix-socket RPC (session.snapshot) instead of N separate CLI invocations.
type SessionSnapshot struct {
	Version    string
	Protocol   uint32
	Workspaces []Workspace
	Tabs       []Tab
	Panes      []Pane
	Layouts    map[string]Layout // keyed by tab_id
}

// errSocketUnavailable marks a local transport miss so callers can fall back
// to the CLI transparently when a session uses a non-standard socket path.
var errSocketUnavailable = errors.New("herdr socket unavailable")

func (c *Client) socketPath() string {
	if c.Session == "" {
		if env := os.Getenv("HERDR_SOCKET_PATH"); env != "" {
			return env
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	base := filepath.Join(home, ".config", "herdr")
	if c.Session == "" || c.Session == "default" {
		return filepath.Join(base, "herdr.sock")
	}
	return filepath.Join(base, "sessions", c.Session, "herdr.sock")
}

// callRPC talks directly to Herdr's Unix socket (protocol 22 JSON-RPC),
// avoiding fork+exec overhead (~0.2ms vs ~25-40ms per CLI call).
func (c *Client) callRPC(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if runtime.GOOS == "windows" {
		return nil, errSocketUnavailable
	}
	sock := c.socketPath()
	if sock == "" {
		return nil, errSocketUnavailable
	}
	dialTimeout := 250 * time.Millisecond
	if dl, ok := ctx.Deadline(); ok {
		if rem := time.Until(dl); rem < dialTimeout {
			dialTimeout = max(rem, 10*time.Millisecond)
		}
	}
	var dialer net.Dialer
	dialer.Timeout = dialTimeout
	conn, err := dialer.DialContext(ctx, "unix", sock)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errSocketUnavailable, err)
	}
	defer conn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	}

	if params == nil {
		params = map[string]any{}
	}
	req, err := json.Marshal(map[string]any{
		"id":     "solco-git",
		"method": method,
		"params": params,
	})
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return nil, fmt.Errorf("%w: write %s: %v", errSocketUnavailable, method, err)
	}

	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %v", errSocketUnavailable, method, err)
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *Error          `json:"error"`
	}
	if err := json.Unmarshal(line, &env); err != nil {
		return nil, fmt.Errorf("%w: decode %s: %v", errSocketUnavailable, method, err)
	}
	if env.Error != nil {
		return nil, env.Error
	}
	return env.Result, nil
}

// Snapshot reads all workspaces, tabs, panes and split layouts in a single
// socket RPC.
func (c *Client) Snapshot(ctx context.Context) (SessionSnapshot, error) {
	raw, err := c.callRPC(ctx, "session.snapshot", nil)
	if err != nil {
		return SessionSnapshot{}, err
	}
	var res struct {
		Type     string `json:"type"`
		Snapshot struct {
			Version    string      `json:"version"`
			Protocol   uint32      `json:"protocol"`
			Workspaces []Workspace `json:"workspaces"`
			Tabs       []Tab       `json:"tabs"`
			Panes      []Pane      `json:"panes"`
			Layouts    []TabLayout `json:"layouts"`
		} `json:"snapshot"`
	}
	if err := decode(raw, &res); err != nil {
		return SessionSnapshot{}, err
	}
	if res.Type != "session_snapshot" {
		return SessionSnapshot{}, fmt.Errorf("%w: unexpected snapshot type %q", errSocketUnavailable, res.Type)
	}
	layouts := make(map[string]Layout, len(res.Snapshot.Layouts))
	for _, l := range res.Snapshot.Layouts {
		layouts[l.TabID] = l.Layout
	}
	return SessionSnapshot{
		Version:    res.Snapshot.Version,
		Protocol:   res.Snapshot.Protocol,
		Workspaces: res.Snapshot.Workspaces,
		Tabs:       res.Snapshot.Tabs,
		Panes:      res.Snapshot.Panes,
		Layouts:    layouts,
	}, nil
}

// SendText writes literal bytes (e.g. a command line or Ctrl+C \x03) to a pane.
func (c *Client) SendText(ctx context.Context, pane, text string) error {
	if _, err := c.callRPC(ctx, "pane.send_text", map[string]any{
		"pane_id": pane,
		"text":    text,
	}); err == nil {
		return nil
	} else if !errors.Is(err, errSocketUnavailable) {
		return err
	}
	_, err := c.call(ctx, "pane", "send-text", pane, text)
	return err
}

// ScrollPane moves Herdr's authoritative scrollback viewport for pane to
// offsetFromBottom rows above the bottom (0 = live bottom).
func (c *Client) ScrollPane(ctx context.Context, pane string, offsetFromBottom int) error {
	if offsetFromBottom < 0 {
		offsetFromBottom = 0
	}
	_, err := c.callRPC(ctx, "pane.scroll", map[string]any{
		"pane_id":            pane,
		"offset_from_bottom": offsetFromBottom,
	})
	return err
}
