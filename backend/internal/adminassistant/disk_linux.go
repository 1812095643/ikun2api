package adminassistant

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const maxDataMountBytes = 4_800_000_000

func hasDiskReserve(dir string, minimum uint64) bool {
	var fs unix.Statfs_t
	return unix.Statfs(dir, &fs) == nil && uint64(fs.Bavail)*uint64(fs.Bsize) >= minimum
}

func verifyMount(dir string) bool {
	parent, err := os.Stat(filepath.Dir(dir))
	if err != nil {
		return false
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return false
	}
	actual, err := filepath.EvalSymlinks(dir)
	if err != nil || actual != dir {
		return false
	}
	// 拒绝目录配额未知的普通宿主路径；要求单独挂载并核对实际文件系统容量。
	var fs unix.Statfs_t
	p, ok1 := parent.Sys().(*syscall.Stat_t)
	d, ok2 := info.Sys().(*syscall.Stat_t)
	if !ok1 || !ok2 || p.Dev == d.Dev || d.Uid != 0 || os.Geteuid() == 0 || unix.Statfs(dir, &fs) != nil {
		return false
	}
	size := uint64(fs.Blocks) * uint64(fs.Bsize)
	// 只接受本地持久文件系统，防止误挂网络盘或重启消失的 tmpfs。
	local := fs.Type == unix.EXT4_SUPER_MAGIC || fs.Type == unix.XFS_SUPER_MAGIC
	if !local || size < 256<<20 || size > maxDataMountBytes {
		return false
	}
	for _, name := range []string{"data", "rootfs", "ipc"} {
		entry, e := os.Lstat(filepath.Join(dir, name))
		if e != nil || !entry.IsDir() || entry.Mode().Perm()&0022 != 0 || entry.Sys().(*syscall.Stat_t).Dev != d.Dev {
			return false
		}
		if name == "data" && (entry.Mode().Perm()&0077 != 0 || entry.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid())) {
			return false
		}
		if name != "data" && entry.Sys().(*syscall.Stat_t).Uid != 0 {
			return false
		}
	}
	// 两位助理共用只读运行根；部署时导出的程序也必须在限额盘内。
	for _, name := range []string{"usr/local/bin/node", "opt/assistant/worker.mjs"} {
		path := filepath.Join(dir, "rootfs", name)
		resolved, e := filepath.EvalSymlinks(path)
		if e != nil || resolved != path {
			return false
		}
		file, e := os.Stat(path)
		if e != nil || !file.Mode().IsRegular() || file.Mode().Perm()&0022 != 0 || file.Sys().(*syscall.Stat_t).Dev != d.Dev || file.Sys().(*syscall.Stat_t).Uid != 0 {
			return false
		}
	}
	return true
}

func socketPath(data, name string) (string, error) {
	if name == "shared" {
		name = Meijiaoyang
	}
	p := filepath.Join(filepath.Dir(data), "ipc", name)
	info, err := os.Lstat(p)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0750 || info.Sys().(*syscall.Stat_t).Gid != uint32(os.Getegid()) {
		return "", ErrWorker
	}
	if resolved, err := filepath.EvalSymlinks(p); err != nil || resolved != p {
		return "", ErrWorker
	}
	uid := info.Sys().(*syscall.Stat_t).Uid
	if uid == 0 || uid == uint32(os.Geteuid()) {
		return "", ErrWorker
	}
	return filepath.Join(p, "worker.sock"), nil
}

func dialWorker(ctx context.Context, path string) (net.Conn, error) {
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return nil, ErrWorker
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0660 || info.Sys().(*syscall.Stat_t).Gid != uint32(os.Getegid()) || info.Sys().(*syscall.Stat_t).Uid != dir.Sys().(*syscall.Stat_t).Uid {
		return nil, ErrWorker
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	raw, err := conn.(*net.UnixConn).SyscallConn()
	if err != nil {
		conn.Close()
		return nil, err
	}
	var peer *unix.Ucred
	if e := raw.Control(func(fd uintptr) { peer, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); e != nil || err != nil || peer == nil || peer.Uid != dir.Sys().(*syscall.Stat_t).Uid {
		conn.Close()
		return nil, ErrWorker
	}
	return conn, nil
}
