package drain

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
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

// delivered waits until the client has acknowledged everything: that may be
// delayed.
func delivered(t *testing.T, server *conn) {
	t.Helper()
	for i := 0; unsent(server.TCPConn) > 0; i++ {
		if i == 500 {
			t.Fatal("the client does not acknowledge the response")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// routes writes the routing tables of a container with the gateway 127.0.0.1
// and fd00::1.
func routes(t *testing.T) (proc string) {
	t.Helper()
	proc = t.TempDir()
	if err := os.Mkdir(proc+"/net", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, table := range map[string]string{
		"route": "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT       \n" +
			"eth0\t00000000\t0100007F\t0003\t0\t0\t0\t00000000\t0\t0\t0                                \n" +
			"eth0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0                                \n",
		"ipv6_route": "fd000000000000000000000000000000 40 00000000000000000000000000000000 00 00000000000000000000000000000000 00000100 00000001 00000000 00000001     eth0\n" +
			"00000000000000000000000000000000 00 00000000000000000000000000000000 00 fd000000000000000000000000000001 00000400 00000001 00000000 00000003     eth0\n",
	} {
		if err := os.WriteFile(proc+"/net/"+name, []byte(table), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return proc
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
		delivered(t, server)
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if !ended(ln, 2*time.Second) {
			t.Errorf("waits for a client that has everything (%q)", sent)
		}
	}
}

// docker-proxy takes everything at once, but its client may still be
// receiving. Who is connected directly has what it has acknowledged.
func TestLargeResponse(t *testing.T) {
	for name, c := range map[string]struct {
		size         int
		proxy, again bool // again: the client has sent another request
		waits        bool
	}{
		"docker-proxy":       {size: large, proxy: true, waits: true},
		"next request":       {size: large, proxy: true, again: true},
		"small":              {size: large - 1, proxy: true},
		"connected directly": {size: large},
	} {
		t.Run(name, func(t *testing.T) {
			ln, client, server := pair(t)
			if c.proxy {
				ln.proc = routes(t)
			}
			written := make(chan struct{})
			go func() {
				server.Write(make([]byte, c.size))
				close(written)
			}()
			if _, err := io.ReadFull(client, make([]byte, c.size)); err != nil {
				t.Fatal(err)
			}
			<-written
			if c.again {
				io.WriteString(client, "GET")
				io.ReadFull(server, make([]byte, 3))
			}
			delivered(t, server)
			server.Close()
			if waits := !ended(ln, 200*time.Millisecond); waits != c.waits {
				t.Errorf("waits for the client: %t, want %t", waits, c.waits)
			}
			client.Close()
			if !ended(ln, 10*time.Second) {
				t.Error("still waits after the client has closed")
			}
		})
	}
}

func TestGateway(t *testing.T) {
	ln := &Listener{proc: routes(t)}
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "::ffff:127.0.0.1": true, "fd00::1": true,
		"127.0.0.2": false, "172.17.0.0": false, "0.0.0.0": false, "fd00::": false, "fd00::2": false, "::": false,
	} {
		if got := ln.gateway(net.ParseIP(ip)); got != want {
			t.Errorf("%s: %t", ip, got)
		}
	}
	if ln.proc = t.TempDir(); ln.gateway(net.ParseIP("127.0.0.1")) || ln.gateway(net.ParseIP("fd00::1")) {
		t.Error("a gateway without routes")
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
