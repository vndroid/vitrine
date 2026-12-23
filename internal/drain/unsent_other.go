//go:build !linux

package drain

import "net"

// unsent is only needed on Linux, where the containers are: elsewhere
// connections are closed at once.
func unsent(*net.TCPConn) int { return 0 }
