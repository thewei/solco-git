package nativeui

/**
 * [INPUT]: herdr 包（命令行客户端：定位、server、工作区、标签、忙碌）、window.go 的窗口句柄与偏好
 * [OUTPUT]: 对外提供 herdrService（窗口级：找到的 herdr 与它的 server 状态，设置页探测、终端开标签共用）、Window.herdrClient / herdrInfo / probeHerdr
 * [POS]: Terminal 的 Herdr 引擎的窗口侧：只读用户已有的 herdr，从不安装、更新；server 只在用户选了 Herdr 引擎并打开终端时才替他起
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/thewei/solco-git/internal/herdr"
)

// herdrService is what the Window keeps of Herdr. Terminal work also runs off the
// UI lane, so what it finds is kept under mu; the probe's result is UI-lane only.
type herdrService struct {
	mu sync.Mutex
	// locate and session are set by tests (no herdr; a named session of their
	// own); nil / "" means look for the real herdr and use its default session.
	locate  func(context.Context) (herdr.Info, error)
	session string
	info    herdr.Info
	found   bool

	// owned is the workspace this window made for a folder while "Reuse this
	// repository's workspace" is off: opening the terminal again in the same
	// session goes back to it instead of making another.
	owned map[string]string

	status    herdr.Status
	supported bool // the probe's herdr is one this build drives
	probed    bool
	probing   bool
	probeAt   time.Time
}

// herdrLocate is how a window looks for herdr; the tests' init replaces it so
// no test ever reaches the user's real Herdr by accident.
var herdrLocate = herdr.Locate

const herdrProbeEvery = 10 * time.Second

var errHerdrVersion = errors.New("this Herdr version is not supported")

// herdrClient finds herdr (once) and returns a client on the session, or an
// error: herdr.ErrNotFound, or errHerdrVersion for a version not driven.
func (w *Window) herdrClient(ctx context.Context) (*herdr.Client, error) {
	h := w.herdr
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.found {
		locate := herdrLocate
		if h.locate != nil {
			locate = h.locate
		}
		info, err := locate(ctx)
		if err != nil {
			return nil, err
		}
		h.info, h.found = info, true
	}
	if !h.info.Supported() {
		return nil, errHerdrVersion
	}
	return &herdr.Client{Bin: h.info.Path, Session: h.session}, nil
}

// herdrInfo is the herdr the last lookup found; ok is false when none was.
func (w *Window) herdrInfo() (info herdr.Info, ok bool) {
	w.herdr.mu.Lock()
	defer w.herdr.mu.Unlock()
	return w.herdr.info, w.herdr.found
}

// probeHerdr re-reads, at most every herdrProbeEvery, whether herdr is on this
// Mac and its server runs. It starts nothing. When Local shell is chosen and
// Settings → Terminal is not open, periodic re-probing is skipped so local
// users pay zero background work.
func (w *Window) probeHerdr() {
	h := w.herdr
	if w.settings.Workbench.TerminalLocal && !(w.settingsOpen && w.settingsPage == settingsPageTerminal) && h.probed {
		return
	}
	if h.probing || (h.probed && time.Since(h.probeAt) < herdrProbeEvery) {
		return
	}
	h.probing = true
	var (
		status herdr.Status
		err    error
	)
	w.aiAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		var c *herdr.Client
		if c, err = w.herdrClient(ctx); err == nil {
			status, _ = c.Status(ctx)
		}
	}, func() {
		h.probing, h.probed, h.probeAt = false, true, time.Now()
		h.status, h.supported = status, err == nil
	})
}

// herdrUsable is whether the last probe found a herdr this build drives.
func (w *Window) herdrUsable() bool { return w.herdr.probed && w.herdr.supported }

// ownedWorkspace is the workspace this window made for root, or "".
func (w *Window) ownedWorkspace(root string) string {
	w.herdr.mu.Lock()
	defer w.herdr.mu.Unlock()
	return w.herdr.owned[root]
}

// rememberWorkspace notes the workspace made for root ("" forgets it).
func (w *Window) rememberWorkspace(root, id string) {
	w.herdr.mu.Lock()
	defer w.herdr.mu.Unlock()
	if id == "" {
		delete(w.herdr.owned, root)
		return
	}
	if w.herdr.owned == nil {
		w.herdr.owned = map[string]string{}
	}
	w.herdr.owned[root] = id
}
