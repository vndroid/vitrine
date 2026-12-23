package drain

import (
	"net"

	"golang.org/x/sys/unix"
)

// unsent returns how many bytes the other side has not acknowledged yet.
func unsent(c *net.TCPConn) (n int) {
	rc, err := c.SyscallConn()
	if err != nil {
		return 0
	}
	rc.Control(func(fd uintptr) { n, _ = unix.IoctlGetInt(int(fd), unix.SIOCOUTQ) })
	return n
}
