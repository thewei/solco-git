package nativeui

/**
 * [INPUT]: terminal_pty_darwin.go 的 macOS PTY 分配、herdr terminal attach 命令
 * [OUTPUT]: herdrAttachConn（io.ReadWriteCloser + ResizePixels）、sgrMouseSplitter、normalizeAttachPaste、writeAttachChunked；物理绝缘 SGR 悬停位移（Button 35）防乱码回显，将滚轮路由到 Herdr pane.scroll，规整多行括号粘贴 CRLF 并按 512B UTF-8 边界分块防双 PTY 丢字节
 * [POS]: terminal_herdr.go 的 Herdr attach 传输层（仅 darwin 启用自定义 PTY，其它平台回落 Command）
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"time"
)

const (
	attachWriteChunkSize  = 512
	attachWriteChunkDelay = 2 * time.Millisecond
	sgrMouseMaxLen        = 32
)

var (
	bracketedPasteStart = []byte("\x1b[200~")
	bracketedPasteEnd   = []byte("\x1b[201~")
)

// sgrMouseSplitter separates SGR mouse sequences (\x1b[<b;x;yM or m) from
// plain typed bytes in the outgoing attach stream.
type sgrMouseSplitter struct {
	pending []byte
}

func (s *sgrMouseSplitter) split(chunk []byte) (plain []byte, mouse [][]byte) {
	s.pending = s.pending[:0]
	buf := s.pending
	flush := func() { plain = append(plain, buf...); buf = buf[:0] }
	for i := 0; i < len(chunk); i++ {
		b := chunk[i]
		switch {
		case len(buf) == 0 && b == 0x1b:
			buf = append(buf, b)
		case len(buf) == 0:
			plain = append(plain, b)
		case len(buf) >= 3 && buf[1] == '[' && buf[2] == '<':
			buf = append(buf, b)
			if b == 'M' || b == 'm' {
				seq := make([]byte, len(buf))
				copy(seq, buf)
				mouse = append(mouse, seq)
				buf = buf[:0]
			} else if len(buf) > sgrMouseMaxLen || !(b == ';' || (b >= '0' && b <= '9')) {
				flush()
			}
		default:
			buf = append(buf, b)
			if (len(buf) == 2 && b != '[') || (len(buf) == 3 && b != '<') {
				flush()
			}
		}
	}
	plain = append(plain, buf...)
	s.pending = buf[:0]
	return plain, mouse
}

// parseSGRMouse decodes "\x1b[<b;x;yM" or "m" into its button code.
func parseSGRMouse(seq string) (button int, wheel bool, ok bool) {
	rest, ok := strings.CutPrefix(seq, "\x1b[<")
	if !ok || len(rest) < 2 {
		return 0, false, false
	}
	final := rest[len(rest)-1]
	if final != 'M' && final != 'm' {
		return 0, false, false
	}
	params := strings.Split(rest[:len(rest)-1], ";")
	if len(params) != 3 {
		return 0, false, false
	}
	button, err := strconv.Atoi(params[0])
	if err != nil {
		return 0, false, false
	}
	return button, button >= 64, true
}

// isHoverMotion reports bare pointer motion with no button pressed (Button 35).
func isHoverMotion(button int) bool {
	return (button &^ 28) == 35
}

// normalizeAttachPaste turns CRLF into LF inside a bracketed paste payload so
// Herdr's double-PTY chain never doubles blank lines.
func normalizeAttachPaste(p []byte) []byte {
	if !bytes.HasPrefix(p, bracketedPasteStart) || !bytes.HasSuffix(p, bracketedPasteEnd) {
		return p
	}
	if !bytes.Contains(p, []byte("\r\n")) {
		return p
	}
	return bytes.ReplaceAll(p, []byte("\r\n"), []byte("\n"))
}

// writeAttachChunked writes p in UTF-8-aligned chunks <= 512 bytes so large
// pastes never overflow the macOS kernel tty input buffer across double PTYs.
func writeAttachChunked(w io.Writer, p []byte, delay time.Duration) error {
	if len(p) <= attachWriteChunkSize {
		_, err := w.Write(p)
		return err
	}
	for i := 0; i < len(p); {
		end := i + attachWriteChunkSize
		if end >= len(p) {
			end = len(p)
		} else {
			for end > i && p[end]&0xC0 == 0x80 {
				end--
			}
			if bytes.HasSuffix(p, bracketedPasteEnd) && end > len(p)-len(bracketedPasteEnd) {
				end = len(p) - len(bracketedPasteEnd)
			}
			if end <= i {
				end = min(i+attachWriteChunkSize, len(p))
			}
		}
		if _, err := w.Write(p[i:end]); err != nil {
			return err
		}
		i = end
		if i < len(p) && delay > 0 {
			time.Sleep(delay)
		}
	}
	return nil
}
