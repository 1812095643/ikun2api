package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sync/errgroup"
)

type UpgradeSafety interface {
	Prepare(context.Context, string, string) error
}
type upgradeSafety struct{}

func NewUpgradeSafety() UpgradeSafety { return &upgradeSafety{} }

func (s *upgradeSafety) Prepare(ctx context.Context, binary, backupDir string) error {
	SetUpgradePhase("validating", "")
	preflightCtx, preflightCancel := context.WithTimeout(ctx, 60*time.Second)
	defer preflightCancel()
	cmd := exec.CommandContext(preflightCtx, binary, "--upgrade-preflight")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("candidate compatibility check failed: %s", boundedUpgradeOutput(out))
	}
	// Match the upstream updater: do not drain or cancel active requests here.
	// Replacing the executable is followed by the explicit restart action.
	if err := checkSnapshotSpace(ctx, filepath.Dir(backupDir)); err != nil {
		return err
	}
	SetUpgradePhase("backing_up", "")
	return os.MkdirAll(backupDir, 0700)
}

// WriteUpgradeBackup is a local, privileged CLI helper. It never initializes users
// or rewrites configuration; the switching script has already stopped the old app.
func WriteUpgradeBackup(ctx context.Context, dumper DBDumper, dataDir, backupDir string) error {
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(backupDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("备份路径必须是实际目录")
	}
	if _, err := os.Lstat(filepath.Join(backupDir, "COMPLETE")); err == nil {
		return fmt.Errorf("完整备份已存在，不能覆盖")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Chmod(backupDir, 0700); err != nil {
		return err
	}
	// 未完成快照不能当作完整备份复用；在独立暂存目录重做，全部校验后再替换。
	staging, err := os.MkdirTemp(backupDir, ".snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if dumper == nil {
		return fmt.Errorf("database backup service unavailable")
	}
	// 旧进程已退出，配置和数据库可并行备份。两份快照均落盘后才写入完成标志。
	group, backupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		return backupUpgradeConfigContext(backupCtx, dataDir, filepath.Join(staging, "data"))
	})
	group.Go(func() error {
		return backupUpgradeDatabase(backupCtx, dumper, staging)
	})
	if err := group.Wait(); err != nil {
		return err
	}
	env, _ := json.Marshal(os.Environ())
	if err := os.WriteFile(filepath.Join(staging, "environment.private.json"), env, 0600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, name := range []string{"data", upgradeGzipFile, upgradeSQLHash, "environment.private.json"} {
		// 只替换本次任务名下的未完成快照；不会移除完整备份、清单或旧程序。
		target := filepath.Join(backupDir, name)
		if err := os.RemoveAll(target); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(staging, name), target); err != nil {
			return err
		}
	}
	// 旧版中断后重试，只有新快照就绪才移除同一任务的旧 SQL 残片。
	if err := os.Remove(filepath.Join(backupDir, upgradeSQLFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(filepath.Join(backupDir, "COMPLETE"), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0600)
}

func backupUpgradeDatabase(ctx context.Context, dumper DBDumper, staging string) error {
	stream, err := dumper.Dump(ctx)
	if err != nil {
		return fmt.Errorf("无法开始数据库备份：%w", err)
	}
	target, err := os.OpenFile(filepath.Join(staging, upgradeGzipFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		stream.Close()
		return err
	}
	digest, copyErr := compressUpgradeSQL(ctx, target, stream)
	if err := errors.Join(copyErr, stream.Close(), target.Close(), ctx.Err()); err != nil {
		return fmt.Errorf("数据库备份未完成，更新已停止：%w", err)
	}
	return os.WriteFile(filepath.Join(staging, upgradeSQLHash), []byte(digest), 0600)
}

func boundedUpgradeOutput(b []byte) string {
	if len(b) > 2048 {
		b = b[len(b)-2048:]
	}
	return string(b)
}
func backupUpgradeConfig(source, dest string) error {
	return backupUpgradeConfigContext(context.Background(), source, dest)
}

func backupUpgradeConfigContext(ctx context.Context, source, dest string) error {
	budget := snapshotSpaceGuard{ctx: ctx, dir: dest}
	// 保留配置、密钥和用户附件；日志与可重建的运行程序由各自机制保留，避免每次重复数 GB。
	return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if d.IsDir() && (rel == "logs" || rel == "runtime" || rel == "claude-web-errors") {
			return filepath.SkipDir
		}
		if rel != "." && (d.Name() == "ikun-switch-backups" || d.Name() == "upgrade-backups" || d.Name() == "updates" || d.Name() == "backups" || d.Name() == ".git") && d.IsDir() {
			return filepath.SkipDir
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, filepath.Join(dest, rel))
		}
		to := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0700)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(io.MultiWriter(&budget, out), in)
		if err == nil {
			err = out.Sync()
		}
		closeErr := out.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}
