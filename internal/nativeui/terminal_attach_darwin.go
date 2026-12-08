//go:build darwin

package nativeui

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// herdrAttachConn runs `herdr terminal attach` on a darwin PTY with IUTF8,
// hover-motion isolation, wheel routing to Herdr pane.scroll, and safe
// chunked multiline paste.
type herdrAttachConn struct {
	proc      *os.Process
	master    *os.File
	slavePath string
	splitter  sgrMouseSplitter
	onMouse   func(seq string)
	exitedCh  chan struct{}
	closeOnce sync.Once
	closeErr  error
}

func newHerdrAttachConn(command []string, dir string, cols, rows int, onMouse func(seq string)) (*herdrAttachConn, error) {
	if len(command) == 0 {
		return nil, errors.New("attach command is empty")
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return nil, err
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	master, slavePath, err := openDarwinPty()
	if err != nil {
		return nil, err
	}
	env := terminalShellEnv(os.Environ())
	proc, err := startDarwinPtyProcess(slavePath, path, append([]string{command[0]}, command[1:]...), dir, env, cols, rows)
	if err != nil {
		master.Close()
		return nil, err
	}
	conn := &herdrAttachConn{
		proc:      proc,
		master:    master,
		slavePath: slavePath,
		onMouse:   onMouse,
		exitedCh:  make(chan struct{}),
	}
	go func() {
		_, _ = proc.Wait()
		close(conn.exitedCh)
	}()
	return conn, nil
}

func (c *herdrAttachConn) Read(p []byte) (int, error) {
	for {
		n, err := c.master.Read(p)
		if n > 0 {
			return n, nil
		}
		if err == nil {
			return 0, nil
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed) {
			return 0, io.EOF
		}
		return 0, err
	}
}

func (c *herdrAttachConn) Write(p []byte) (int, error) {
	plain, mouse := c.splitter.split(p)
	if len(plain) > 0 {
		payload := normalizeAttachPaste(plain)
		if err := writeAttachChunked(c.master, payload, attachWriteChunkDelay); err != nil {
			return 0, err
		}
	}
	for _, seq := range mouse {
		s := string(seq)
		if btn, _, ok := parseSGRMouse(s); ok && isHoverMotion(btn) {
			continue // never leak bare hover motion into attached panes
		}
		if c.onMouse != nil {
			c.onMouse(s)
		} else if _, err := c.master.Write(seq); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (c *herdrAttachConn) ResizePixels(cols, rows, cellWidth, cellHeight int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	wPx, hPx := cols*cellWidth, rows*cellHeight
	if err := setDarwinPtySizePixels(c.master.Fd(), cols, rows, wPx, hPx); err == nil {
		return nil
	}
	slave, err := syscall.Open(c.slavePath, syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(slave)
	return setDarwinPtySizePixels(uintptr(slave), cols, rows, wPx, hPx)
}

func (c *herdrAttachConn) Close() error {
	c.closeOnce.Do(func() {
		if c.proc != nil {
			_ = c.proc.Signal(syscall.SIGHUP)
		}
		c.closeErr = c.master.Close()
		go func() {
			select {
			case <-c.exitedCh:
			case <-time.After(400 * time.Millisecond):
				if c.proc != nil {
					_ = c.proc.Kill()
				}
			}
		}()
	})
	return c.closeErr
}
