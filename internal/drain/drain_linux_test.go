package drain

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var _ io.ReaderFrom = (*conn)(nil) // sendfile

const sendBuffer = 256 << 10

func listen(t *testing.T) *Listener {
	t.Helper()
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

// dial returns a client with a small receive buffer.
func dial(t *testing.T, ln *Listener) net.Conn {
	t.Helper()
	d := net.Dialer{Control: func(_, _ string, rc syscall.RawConn) error {
		return rc.Control(func(fd uintptr) {
			unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVBUF, 16<<10)
		})
	}}
	c, err := d.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(20 * time.Second))
	t.Cleanup(func() { c.Close() })
	return c
}

func pair(t *testing.T) (ln *Listener, client net.Conn, server *conn) {
	t.Helper()
	ln = listen(t)
	client = dial(t, ln)
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	server = c.(*conn)
	server.SetWriteBuffer(sendBuffer)
	t.Cleanup(func() { server.TCPConn.Close() })
	return ln, client, server
}

// size returns the size of a response that the server is done with while the
// client has read nothing: it fits into the buffers of both, but not into
// that of the client alone.
func size(t *testing.T) int {
	t.Helper()
	_, _, server := pair(t)
	written := 0
	for {
		server.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		n, err := server.Write(make([]byte, 16<<10))
		written += n
		if err != nil {
			return written - unsent(server.TCPConn)/2
		}
	}
}

// unsent returns how many bytes the other side has not acknowledged.
func unsent(c *net.TCPConn) (n int) {
	rc, _ := c.SyscallConn()
	rc.Control(func(fd uintptr) { n, _ = unix.IoctlGetInt(int(fd), unix.SIOCOUTQ) })
	return n
}

// ended reports whether Wait ends within d.
func ended(ln *Listener, d time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	ln.Wait(ctx)
	return ctx.Err() == nil
}

func TestSlowClient(t *testing.T) {
	body := strings.Repeat("x", size(t))
	for name, header := range map[string]string{"idle": "", "closed by the server": "Connection: close\r\n"} {
		t.Run(name, func(t *testing.T) {
			ln, written := listen(t), make(chan error, 1)
			srv := &http.Server{
				ConnState: func(c net.Conn, s http.ConnState) {
					if s == http.StateNew {
						c.(*conn).SetWriteBuffer(sendBuffer)
					}
				},
				Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Length", strconv.Itoa(len(body)))
					_, err := io.WriteString(w, body)
					written <- err
				}),
			}
			go srv.Serve(ln)
			client := dial(t, ln)
			fmt.Fprintf(client, "GET / HTTP/1.1\r\nHost: x\r\n%s\r\n", header)
			select {
			case err := <-written:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("the response does not fit into the buffers")
			}

			// the server is done, the client has read nothing
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				t.Fatal(err)
			}
			if ended(ln, 100*time.Millisecond) {
				t.Fatal("did not wait for the client")
			}
			res, err := http.ReadResponse(bufio.NewReader(client), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := io.ReadAll(res.Body); err != nil || string(got) != body {
				t.Fatalf("client got %d of %d bytes, %v", len(got), len(body), err)
			}
			client.Close()
			if !ended(ln, 10*time.Second) {
				t.Error("still waits after the client has closed")
			}
		})
	}
}

// While it stops, net/http may close a connection from two goroutines:
// neither may go on before Wait knows the connection.
func TestConcurrentClose(t *testing.T) {
	body := make([]byte, size(t))
	for range 100 {
		ln, _, server := pair(t)
		if _, err := server.Write(body); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 4 {
			wg.Go(func() {
				<-start
				server.Close()
				if ended(ln, 2*time.Millisecond) {
					t.Error("did not wait for the client")
				}
			})
		}
		close(start)
		wg.Wait()
	}
}

// Connections without a request or with everything delivered hold up nothing.
func TestNothingToDeliver(t *testing.T) {
	for _, sent := range []string{"", "hello"} {
		ln, client, server := pair(t)
		io.WriteString(server, sent)
		if _, err := io.ReadFull(client, make([]byte, len(sent))); err != nil {
			t.Fatal(err)
		}
		for i := 0; unsent(server.TCPConn) > 0 && i < 500; i++ {
			time.Sleep(10 * time.Millisecond) // the acknowledgement may be delayed
		}
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if !ended(ln, 2*time.Second) {
			t.Errorf("waits for a client that has everything (%q)", sent)
		}
	}
}

// A proxy takes everything at once, but its client may still be receiving.
func TestLargeResponse(t *testing.T) {
	for _, again := range []bool{false, true} {
		ln, client, server := pair(t)
		go server.Write(make([]byte, large))
		if _, err := io.ReadFull(client, make([]byte, large)); err != nil {
			t.Fatal(err)
		}
		if again { // the next request: the large response has arrived
			io.WriteString(client, "GET")
			io.ReadFull(server, make([]byte, 3))
		}
		for i := 0; unsent(server.TCPConn) > 0 && i < 500; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		server.Close()
		if got := ended(ln, 200*time.Millisecond); got != again {
			t.Errorf("next request %t: ended %t", again, got)
		}
		client.Close()
		if !ended(ln, 10*time.Second) {
			t.Error("still waits after the client has closed")
		}
	}
}

func TestClientReadsNothing(t *testing.T) {
	body := make([]byte, size(t))
	ln, _, server := pair(t)
	ln.limit = 50 * time.Millisecond
	server.Write(body)
	server.Close()
	if !ended(ln, 10*time.Second) {
		t.Error("the limit of a connection is ignored")
	}
}

func TestNoRequestAfterClose(t *testing.T) {
	body := make([]byte, size(t))
	ln, client, server := pair(t)
	server.Write(body)
	got := make(chan string, 1)
	go func() { // like net/http, which waits for the next request
		b := make([]byte, 64)
		n, err := server.Read(b)
		got <- fmt.Sprintf("%q %t", b[:n], err != nil)
	}()
	time.Sleep(50 * time.Millisecond)
	server.Close()
	io.WriteString(client, "GET / HTTP/1.1\r\n\r\n")
	if n, err := io.Copy(io.Discard, client); err != nil || int(n) != len(body) {
		t.Errorf("client got %d of %d bytes, %v", n, len(body), err)
	}
	client.Close()
	if s := <-got; s != `"" true` {
		t.Errorf("the server read %s", s)
	}
	if !ended(ln, 10*time.Second) {
		t.Error("still waits after the client has closed")
	}
}
