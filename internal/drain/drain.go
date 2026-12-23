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
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// large is the size from which on docker-proxy may hold up a response: it
// takes about 500 KB before anything gets lost in it. The files of the page
// itself are smaller, so that a browser on the same host, which keeps its
// connections open, does not hold up every stop.
const large = 256 << 10

// Listener accepts TCP connections that are closed as described above.
type Listener struct {
	net.Listener
	limit   time.Duration  // how long a client may take for the rest
	proc    string         // where the routes are
	pending sync.WaitGroup // connections that wait for their client
}

// Listen listens on the TCP address addr.
func Listen(addr string) (*Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	// a slow client costs no more than an idle connection
	return &Listener{Listener: ln, limit: 2 * time.Minute, proc: "/proc"}, nil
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

// gateway reports whether ip is the default gateway. In a container that is
// the address docker-proxy connects from.
func (l *Listener) gateway(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		routes, _ := os.ReadFile(l.proc + "/net/route")
		return strings.Contains(string(routes), fmt.Sprintf("\t00000000\t%08X\t", binary.NativeEndian.Uint32(ip4)))
	}
	routes, _ := os.ReadFile(l.proc + "/net/ipv6_route")
	zero := strings.Repeat("0", 32) + " 00 "
	return strings.Contains(string(routes), zero+zero+hex.EncodeToString(ip)+" ")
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
	if !c.behind() || c.CloseWrite() != nil {
		return c.TCPConn.Close()
	}
	c.l.pending.Go(func() {
		defer c.TCPConn.Close()
		c.SetReadDeadline(time.Now().Add(c.l.limit))
		io.Copy(io.Discard, c.TCPConn) // until the client closes its side
	})
	return nil
}

// behind reports whether the client may not have received everything yet:
// something is not acknowledged, or a large response went to docker-proxy,
// which acknowledges what it still holds for its client.
func (c *conn) behind() bool {
	if unsent(c.TCPConn) > 0 {
		return true
	}
	a, ok := c.RemoteAddr().(*net.TCPAddr)
	return ok && c.sent.Load() >= large && c.l.gateway(a.IP)
}
