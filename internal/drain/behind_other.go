//go:build !linux

package drain

import "net"

// behind is only needed on Linux, where the containers are: elsewhere
// connections are closed at once.
func behind(*net.TCPConn, bool) bool { return false }
