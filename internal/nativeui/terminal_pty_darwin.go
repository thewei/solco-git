//go:build darwin

package nativeui

/**
 * [INPUT]: macOS /dev/ptmx、TIOCSWINSZ / TIOCGPGRP / IUTF8、用户 shell 路径与工作目录
 * [OUTPUT]: localPtyConn（实现 io.ReadWriteCloser + ResizePixels + Busy + Pid + Close）、openDarwinPty / startDarwinPtyProcess / setDarwinPtySizePixels / enableDarwinPtyUTF8；zsh 自动注入 OSC 133 + OSC 7 集成，配合 Options.ShellIntegration 彻底解决缩放时提示符重排乱行，TIOCGPGRP 零子进程检测忙碌状态
 * [POS]: terminal_drawer.go 本地 shell 与 terminal_attach.go Herdr attach 共用的 macOS PTY 传输层
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	darwinTIOCPTYGRANT = 0x20007454 // _IO('t', 84)
	darwinTIOCPTYUNLK  = 0x20007452 // _IO('t', 82)
	darwinTIOCPTYGNAME = 0x40807453 // _IOC(IOC_OUT, 't', 83, 128)
	darwinIUTF8        = 0x4000
)

type darwinWinsize struct {
	rows, cols, xpixel, ypixel uint16
}

func openDarwinPty() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", fmt.Errorf("open /dev/ptmx: %w", err)
	}
	fd := master.Fd()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(darwinTIOCPTYGRANT), 0); errno != 0 {
		master.Close()
		return nil, "", fmt.Errorf("grantpt: %w", errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(darwinTIOCPTYUNLK), 0); errno != 0 {
		master.Close()
		return nil, "", fmt.Errorf("unlockpt: %w", errno)
	}
	var name [128]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(darwinTIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		master.Close()
		return nil, "", fmt.Errorf("ptsname: %w", errno)
	}
	slavePath := strings.TrimRight(string(name[:]), "\x00")
	if slavePath == "" {
		master.Close()
		return nil, "", errors.New("ptsname returned an empty path")
	}
	return master, slavePath, nil
}

func setDarwinPtySizePixels(fd uintptr, cols, rows, widthPx, heightPx int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	clamp16 := func(v int) uint16 {
		if v < 0 {
			return 0
		}
		if v > 0xFFFF {
			return 0xFFFF
		}
		return uint16(v)
	}
	ws := darwinWinsize{
		rows:   clamp16(rows),
		cols:   clamp16(cols),
		xpixel: clamp16(widthPx),
		ypixel: clamp16(heightPx),
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCSWINSZ), uintptr(unsafe.Pointer(&ws))); errno != 0 {
		return fmt.Errorf("tiocswinsz: %w", errno)
	}
	return nil
}

func enableDarwinPtyUTF8(fd uintptr) {
	var t syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGETA), uintptr(unsafe.Pointer(&t))); errno != 0 {
		return
	}
	if t.Iflag&darwinIUTF8 != 0 {
		return
	}
	t.Iflag |= darwinIUTF8
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCSETA), uintptr(unsafe.Pointer(&t)))
}

func startDarwinPtyProcess(slavePath, path string, args []string, dir string, env []string, cols, rows int) (*os.Process, error) {
	slave, err := syscall.Open(slavePath, syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", slavePath, err)
	}
	if err := setDarwinPtySizePixels(uintptr(slave), cols, rows, 0, 0); err != nil {
		syscall.Close(slave)
		return nil, err
	}
	enableDarwinPtyUTF8(uintptr(slave))
	slaveFile := os.NewFile(uintptr(slave), slavePath)
	attr := &os.ProcAttr{
		Dir:   dir,
		Env:   env,
		Files: []*os.File{slaveFile, slaveFile, slaveFile},
		Sys: &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
			Ctty:    0,
		},
	}
	proc, err := os.StartProcess(path, args, attr)
	slaveFile.Close()
	if err != nil {
		return nil, err
	}
	return proc, nil
}

func darwinPtyForegroundPGID(master *os.File) int {
	if master == nil {
		return 0
	}
	var pgrp int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), uintptr(syscall.TIOCGPGRP), uintptr(unsafe.Pointer(&pgrp))); errno != 0 {
		return 0
	}
	return int(pgrp)
}

// terminalShellEnv builds a clean interactive terminal environment: drops
// color-suppression vars (NO_COLOR / FORCE_COLOR), drops dumb TERM, guarantees
// xterm-256color + truecolor and a UTF-8 locale when launched from Finder.
func terminalShellEnv(base []string, extra ...string) []string {
	env := make([]string, 0, len(base)+len(extra)+4)
	hasLocale := false
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch k {
		case "NO_COLOR", "FORCE_COLOR", "TERM", "COLORTERM", "COLUMNS", "LINES":
			continue
		case "LANG", "LC_ALL", "LC_CTYPE":
			if strings.TrimSpace(v) != "" {
				hasLocale = true
			}
		}
		env = append(env, kv)
	}
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	if !hasLocale {
		env = append(env, "LANG=en_US.UTF-8")
	}
	for _, kv := range extra {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		replaced := false
		for i, existing := range env {
			if strings.HasPrefix(existing, k+"=") {
				env[i] = kv
				replaced = true
				break
			}
		}
		if !replaced {
			env = append(env, kv)
		}
	}
	return env
}

// zshShellIntegration injects OSC 133 prompt markers (for clean prompt reflow
// on resize with Options.ShellIntegration) and OSC 7 CWD reporting without
// touching the user's own zsh startup files.
const zshShellIntegrationScript = `if (( ${+SOLCOGIT_ORIG_ZDOTDIR} )); then
  export ZDOTDIR=$SOLCOGIT_ORIG_ZDOTDIR
  unset SOLCOGIT_ORIG_ZDOTDIR
else
  unset ZDOTDIR
fi
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source -- "${ZDOTDIR-$HOME}/.zshenv"
[[ -o interactive ]] || return

typeset -gi __p9k_force_term_shell_integration=1

_solcogit_osc7() {
  emulate -L zsh
  printf '\e]7;file://%s%s\a' "${HOST:-localhost}" "$PWD"
}
_solcogit_mark_prompt() {
  local code=$?
  emulate -L zsh
  if ! zle; then
    printf '\e]133;D;%d\a' $code
  fi
  _solcogit_osc7
  [[ -o promptpercent ]] || return
  local start=$'%{\e]133;A;cl=line;redraw=1\a%}' input=$'%{\e]133;B\a%}'
  local continuation=$'%{\e]133;P;k=s\a%}'
  if [[ $PS1 != *$'\e]133;'* ]]; then
    PS1=$start${PS1//$'\n'/$'\n'$continuation}$input
  fi
  [[ $PS2 == *$'\e]133;'* ]] || PS2=$continuation$PS2$input
}
_solcogit_command_start() {
  printf '\e]133;C\a'
}
_solcogit_install_marks() {
  emulate -L zsh
  autoload -Uz add-zsh-hook
  add-zsh-hook -d precmd _solcogit_install_marks
  add-zsh-hook precmd _solcogit_mark_prompt
  add-zsh-hook preexec _solcogit_command_start
  _solcogit_mark_prompt
}
typeset -ga precmd_functions
precmd_functions+=(_solcogit_install_marks)
`

func prepareZshIntegration(env []string) ([]string, string, error) {
	dir, err := os.MkdirTemp("", "solco-git-zsh-")
	if err != nil {
		return env, "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(zshShellIntegrationScript), 0o600); err != nil {
		os.RemoveAll(dir)
		return env, "", err
	}
	clean := make([]string, 0, len(env)+2)
	var orig string
	var hadOrig bool
	for _, entry := range env {
		if val, ok := strings.CutPrefix(entry, "ZDOTDIR="); ok {
			orig, hadOrig = val, true
		} else if !strings.HasPrefix(entry, "SOLCOGIT_ORIG_ZDOTDIR=") {
			clean = append(clean, entry)
		}
	}
	if hadOrig {
		clean = append(clean, "SOLCOGIT_ORIG_ZDOTDIR="+orig)
	}
	return append(clean, "ZDOTDIR="+dir), dir, nil
}

// localPtyConn runs a local login shell directly on a macOS PTY (no /bin/sh -c
// wrapper): enables IUTF8, supports zsh OSC 133/7 shell integration, delivers
// pixel-accurate TIOCSWINSZ resizes, and answers Busy() in ~2µs via TIOCGPGRP.
type localPtyConn struct {
	proc       *os.Process
	pid        int
	master     *os.File
	slavePath  string
	shellDir   string
	integrated bool

	mu       sync.Mutex
	exited   bool
	exitCode int
	exitedCh chan struct{}

	closeOnce sync.Once
	closeErr  error
}

func newLocalPtyConn(shellPath, dir string, cols, rows int) (*localPtyConn, error) {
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
	env := terminalShellEnv(os.Environ(), "SHELL="+shellPath)
	shellDir := ""
	integrated := false
	if filepath.Base(shellPath) == "zsh" {
		if zenv, zdir, zerr := prepareZshIntegration(env); zerr == nil {
			env, shellDir, integrated = zenv, zdir, true
		}
	}
	args := []string{"-" + filepath.Base(shellPath)}
	proc, err := startDarwinPtyProcess(slavePath, shellPath, args, dir, env, cols, rows)
	if err != nil {
		master.Close()
		if shellDir != "" {
			os.RemoveAll(shellDir)
		}
		return nil, err
	}
	conn := &localPtyConn{
		proc:       proc,
		pid:        proc.Pid,
		master:     master,
		slavePath:  slavePath,
		shellDir:   shellDir,
		integrated: integrated,
		exitedCh:   make(chan struct{}),
	}
	go conn.waitLoop()
	return conn, nil
}

func (c *localPtyConn) waitLoop() {
	ps, err := c.proc.Wait()
	code := 0
	if err == nil && ps != nil {
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal())
		} else {
			code = ps.ExitCode()
		}
	}
	c.mu.Lock()
	c.exited = true
	c.exitCode = code
	c.mu.Unlock()
	close(c.exitedCh)
	if c.shellDir != "" {
		os.RemoveAll(c.shellDir)
	}
}

func (c *localPtyConn) Pid() int { return c.pid }

func (c *localPtyConn) ExitCode() int {
	select {
	case <-c.exitedCh:
	case <-time.After(150 * time.Millisecond):
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.exitCode
}

// Busy reports whether a foreground process group other than the shell itself
// owns the PTY (~2µs TIOCGPGRP ioctl, zero subprocesses).
func (c *localPtyConn) Busy() bool {
	c.mu.Lock()
	exited := c.exited
	c.mu.Unlock()
	if exited || c.pid <= 0 {
		return false
	}
	pgrp := darwinPtyForegroundPGID(c.master)
	return pgrp > 0 && pgrp != c.pid
}

func (c *localPtyConn) Read(p []byte) (int, error) {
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

func (c *localPtyConn) Write(p []byte) (int, error) {
	return c.master.Write(p)
}

// ResizePixels updates both cell dimensions and pixel dimensions on the PTY,
// delivering SIGWINCH to the foreground process group.
func (c *localPtyConn) ResizePixels(cols, rows, cellWidth, cellHeight int) error {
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

func (c *localPtyConn) Close() error {
	c.closeOnce.Do(func() {
		if c.pid > 0 {
			_ = syscall.Kill(-c.pid, syscall.SIGHUP)
		}
		c.closeErr = c.master.Close()
		go func() {
			select {
			case <-c.exitedCh:
			case <-time.After(600 * time.Millisecond):
				if c.pid > 0 {
					_ = syscall.Kill(-c.pid, syscall.SIGKILL)
				}
			}
			if c.shellDir != "" {
				os.RemoveAll(c.shellDir)
			}
		}()
	})
	return c.closeErr
}
