//go:build !linux

package adminassistant

import (
	"context"
	"net"
)

// 其他平台不能激活正式运行环境；存储测试仍可单独打开临时 SQLite。
func verifyMount(string) bool                              { return false }
func hasDiskReserve(string, uint64) bool                   { return true }
func socketPath(string, string) (string, error)            { return "", ErrWorker }
func dialWorker(context.Context, string) (net.Conn, error) { return nil, ErrWorker }
