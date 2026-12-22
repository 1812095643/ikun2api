//go:build !windows

package adminassistant

import (
	"context"
	"net"
)

func testPipe(ctx context.Context, pid int, path string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", path)
}
