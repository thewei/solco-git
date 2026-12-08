//go:build !darwin

package nativeui

import "errors"

type localPtyConn struct{}

func newLocalPtyConn(shellPath, dir string, cols, rows int) (*localPtyConn, error) {
	return nil, errors.New("localPtyConn unsupported on this platform")
}

func (c *localPtyConn) Pid() int      { return 0 }
func (c *localPtyConn) ExitCode() int { return 0 }
func (c *localPtyConn) Busy() bool    { return false }
func (c *localPtyConn) Read(p []byte) (int, error) {
	return 0, errors.New("unsupported")
}
func (c *localPtyConn) Write(p []byte) (int, error) {
	return 0, errors.New("unsupported")
}
func (c *localPtyConn) ResizePixels(cols, rows, cellWidth, cellHeight int) error { return nil }
func (c *localPtyConn) Close() error                                             { return nil }
