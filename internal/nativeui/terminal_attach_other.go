//go:build !darwin

package nativeui

import "errors"

type herdrAttachConn struct{}

func newHerdrAttachConn(command []string, dir string, cols, rows int, onMouse func(seq string)) (*herdrAttachConn, error) {
	return nil, errors.New("herdrAttachConn unsupported on this platform")
}

func (c *herdrAttachConn) Read(p []byte) (int, error)                      { return 0, errors.New("unsupported") }
func (c *herdrAttachConn) Write(p []byte) (int, error)                     { return 0, errors.New("unsupported") }
func (c *herdrAttachConn) ResizePixels(cols, rows, cellW, cellH int) error { return nil }
func (c *herdrAttachConn) Close() error                                    { return nil }
