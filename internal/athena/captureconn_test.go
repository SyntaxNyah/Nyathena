package athena

import (
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// captureConn records everything the server writes to a client so tests can
// assert on packet content.
type captureConn struct {
	mu     sync.Mutex
	closed bool
	buf    strings.Builder
}

func (c *captureConn) Read(_ []byte) (int, error) { return 0, io.EOF }

func (c *captureConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	c.buf.Write(p)
	return len(p), nil
}

func (c *captureConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func (c *captureConn) LocalAddr() net.Addr                { return testAddr("local") }
func (c *captureConn) RemoteAddr() net.Addr               { return testAddr("remote") }
func (c *captureConn) SetDeadline(_ time.Time) error      { return nil }
func (c *captureConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *captureConn) SetWriteDeadline(_ time.Time) error { return nil }

func (c *captureConn) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}
