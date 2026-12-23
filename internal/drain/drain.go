// Package drain lets a server stop without cutting off slow downloads.
//
// For net/http a response is finished as soon as the kernel has taken its
// last bytes. A slow client is still several megabytes behind at that
// moment: they wait in the send buffer of the connection and, with Docker,
// in docker-proxy. Usually they still arrive after the process has ended,
// but Docker removes the network of a container and docker-proxy together
// with the process, and the end of the download is lost.
//
// A connection whose client may be behind is therefore closed for sending
// only. The client sees the end after the last byte and closes its side;
// Wait waits for that.
package drain

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// large is the size from which on a response may be held up in a proxy like
// docker-proxy, which took more than 2 MB before anything got lost in it.
const large = 1 << 20

// Listener accepts TCP connections that are closed as described above.
type Listener struct {
	net.Listener
	limit   time.Duration  // how long a client may take for the rest
	pending sync.WaitGroup // connections that wait for their client
}

// Listen listens on the TCP address addr.
func Listen(addr string) (*Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	// a slow client costs no more than an idle connection
	return &Listener{Listener: ln, limit: 2 * time.Minute}, nil
}

// Accept waits for the next connection.
func (l *Listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &conn{TCPConn: c.(*net.TCPConn), l: l}, nil
}

// Wait waits until no client is behind any more or ctx is done. Call it when
// the server has closed its connections, after [net/http.Server.Shutdown].
func (l *Listener) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		l.pending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

type conn struct {
	*net.TCPConn
	l      *Listener
	sent   atomic.Int64 // since the last request
	once   sync.Once
	closed atomic.Bool
}

// Read ends with the connection: while it only waits for the client, a new
// request must not reach the server any more.
func (c *conn) Read(p []byte) (int, error) {
	n, err := c.TCPConn.Read(p)
	if err == nil && c.closed.Load() {
		return 0, io.EOF
	}
	if n > 0 {
		c.sent.Store(0) // who asks again has the last response
	}
	return n, err
}

func (c *conn) Write(p []byte) (int, error) {
	n, err := c.TCPConn.Write(p)
	c.sent.Add(int64(n))
	return n, err
}

// ReadFrom lets net/http send files without copying them (sendfile).
func (c *conn) ReadFrom(r io.Reader) (int64, error) {
	n, err := c.TCPConn.ReadFrom(r)
	c.sent.Add(n)
	return n, err
}

// Close closes the connection once. While it stops, net/http may do that from
// two goroutines: the second one returns when the connection is pending, or
// Wait would miss it.
func (c *conn) Close() error {
	err := net.ErrClosed
	c.once.Do(func() { err = c.close() })
	return err
}

// close does not block: net/http closes idle connections one by one.
func (c *conn) close() error {
	c.closed.Store(true)
	if !behind(c.TCPConn, c.sent.Load() >= large) || c.CloseWrite() != nil {
		return c.TCPConn.Close()
	}
	c.l.pending.Go(func() {
		defer c.TCPConn.Close()
		c.SetReadDeadline(time.Now().Add(c.l.limit))
		io.Copy(io.Discard, c.TCPConn) // until the client closes its side
	})
	return nil
}
