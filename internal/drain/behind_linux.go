package drain

import (
	"net"

	"golang.org/x/sys/unix"
)

// behind reports whether the client may not have received everything yet:
// something is not acknowledged, or it was a large response and the last of
// it was sent in the last ten seconds. A proxy acknowledges what it still
// holds for its client, so there the kernel can't tell.
func behind(c *net.TCPConn, large bool) (yes bool) {
	rc, err := c.SyscallConn()
	if err != nil {
		return false
	}
	rc.Control(func(fd uintptr) {
		i, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
		yes = err == nil && (i.Unacked > 0 || i.Notsent_bytes > 0 || large && i.Last_data_sent < 10_000)
	})
	return yes
}
