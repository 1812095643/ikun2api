package adminassistant

import (
	"context"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
)

func testPipe(ctx context.Context, pid int, path string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, fmt.Sprintf(`\\.\pipe\ikun-assistant-%d`, pid))
}
