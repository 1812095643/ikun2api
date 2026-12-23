//go:build !linux

package adminassistant

import (
	"context"
	"net"

	"github.com/shirou/gopsutil/v4/disk"
)

func hasDiskReserve(dir string, minimum uint64) bool {
	usage, err := disk.Usage(dir)
	return err == nil && usage != nil && usage.Free >= minimum
}

// 非 Linux 只支持内置模式，不模拟隔离挂载和进程身份。
func verifyMount(string) bool                              { return false }
func socketPath(string, string) (string, error)            { return "", ErrWorker }
func dialWorker(context.Context, string) (net.Conn, error) { return nil, ErrWorker }
