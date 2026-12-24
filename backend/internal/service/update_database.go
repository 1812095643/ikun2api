package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
)

const (
	upgradeSQLFile  = "database.sql"
	upgradeGzipFile = upgradeSQLFile + ".gz"
	// 摘要始终针对原始 SQL，旧版快照压缩后无需更换校验记录。
	upgradeSQLHash = upgradeSQLFile + ".sha256"
)

func checkSnapshotSpace(ctx context.Context, dir string) error {
	usage, err := disk.UsageWithContext(ctx, dir)
	if err != nil {
		return fmt.Errorf("无法检查升级备份磁盘空间：%w", err)
	}
	if usage.Free < 512<<20 {
		return fmt.Errorf("升级备份盘可用空间仅剩 %d MiB，请释放空间后重试（预留 512 MiB）", usage.Free>>20)
	}
	return nil
}

// SQL 和附件可能同时写入；按实际落盘量复查，避免用数据库物理大小猜测压缩率。
type snapshotSpaceGuard struct {
	ctx  context.Context
	dir  string
	left int
}

func (g *snapshotSpaceGuard) Write(p []byte) (int, error) {
	if err := g.ctx.Err(); err != nil {
		return 0, err
	}
	if g.left < len(p) {
		if err := checkSnapshotSpace(g.ctx, g.dir); err != nil {
			return 0, err
		}
		g.left = 16 << 20
	}
	g.left -= len(p)
	return len(p), nil
}

func compressUpgradeSQL(ctx context.Context, target *os.File, src io.Reader) (string, error) {
	guard := &snapshotSpaceGuard{ctx: ctx, dir: filepath.Dir(target.Name())}
	// 与 S3 备份使用同一默认 gzip 压缩级别，优先节省磁盘空间。
	gz := gzip.NewWriter(io.MultiWriter(guard, target))
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(gz, hash), src)
	if err := errors.Join(copyErr, gz.Close(), target.Sync(), ctx.Err()); err != nil {
		return "", err
	}
	if n == 0 {
		return "", fmt.Errorf("数据库备份为空，更新已停止")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// 旧 supervisor 和迁入脚本仍传 database.sql；只在原路径不存在时寻找其压缩版。
func upgradeSQLPath(path string) string {
	if filepath.Base(path) == upgradeSQLFile {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return path + ".gz"
		}
	}
	return path
}

// 恢复会重建数据库，必须在执行任何 SQL 前读到流末尾，验证 gzip 校验尾和原始摘要。
func verifyUpgradeSQL(ctx context.Context, file *os.File, compressed bool, checksum string) error {
	if !regularUpgradeFile(checksum) {
		return fmt.Errorf("数据库快照缺少校验记录")
	}
	expected, err := os.ReadFile(checksum)
	if err != nil {
		return err
	}
	var reader io.Reader = file
	if compressed {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return err
		}
		reader = gz
		defer gz.Close()
	}
	hash := sha256.New()
	buf := make([]byte, 128<<10)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := reader.Read(buf)
		hash.Write(buf[:n])
		size += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if size == 0 || hex.EncodeToString(hash.Sum(nil)) != strings.TrimSpace(string(expected)) {
		return fmt.Errorf("数据库快照完整性校验未通过")
	}
	return nil
}

// RestoreUpgradeDatabase 同时支持未压缩的旧快照和新版 gzip 快照，恢复不生成 SQL 临时文件。
func RestoreUpgradeDatabase(ctx context.Context, dumper DBDumper, path string) error {
	path = upgradeSQLPath(path)
	if !regularUpgradeFile(path) {
		return fmt.Errorf("找不到可恢复的数据库快照")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed := strings.HasSuffix(path, ".gz")
	if err := verifyUpgradeSQL(ctx, file, compressed, strings.TrimSuffix(path, ".gz")+".sha256"); err != nil {
		return err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var reader io.Reader = file
	if compressed {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return err
		}
		reader = gz
		defer gz.Close()
	}
	header, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	if err != nil {
		return err
	}
	prefix := "DROP SCHEMA IF EXISTS public CASCADE;\n"
	if !bytes.Contains(header, []byte("CREATE SCHEMA public;")) && !bytes.Contains(header, []byte("CREATE SCHEMA \"public\";")) {
		prefix += "CREATE SCHEMA public;\n"
	}
	return dumper.Restore(ctx, io.MultiReader(strings.NewReader(prefix), bytes.NewReader(header), reader))
}

// 只处理启用自动清理时最新的程序自建快照，不改手工归档或正在回滚的备份。
func legacyUpgradeSQL(binary string) (string, error) {
	if _, err := os.Lstat(UpgradeJournalPath(binary)); !os.IsNotExist(err) {
		return "", err
	}
	root, err := upgradeBackupRoot(binary, false)
	if err != nil {
		return "", err
	}
	policy, err := readUpgradeBackupPolicy(root)
	if err != nil || !policy.AutoCleanup {
		return "", err
	}
	entries, err := scanUpgradeBackups(root)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.complete {
			continue
		}
		path := filepath.Join(entry.path, upgradeSQLFile)
		if !regularUpgradeFile(path) || !regularUpgradeFile(filepath.Join(entry.path, "manifest.json")) {
			break
		}
		if _, err := os.Lstat(path + ".gz"); !os.IsNotExist(err) {
			return "", err
		}
		if verifyUpgradeProgram(entry) {
			return path, nil
		}
		break
	}
	return "", nil
}

func compactLegacyUpgradeBackup(ctx context.Context, binary string) error {
	path, err := legacyUpgradeSQL(binary)
	if err != nil || path == "" {
		return err
	}
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	before, err := in.Stat()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	out, err := os.CreateTemp(dir, ".compress-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	// 压缩和复读在锁外进行，避免大库阻塞版本查询和下次升级。
	defer out.Close()
	if _, err := compressUpgradeSQL(ctx, out, in); err != nil {
		return err
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := verifyUpgradeSQL(ctx, out, true, path+".sha256"); err != nil {
		return err
	}
	if err := errors.Join(in.Close(), out.Close()); err != nil {
		return err
	}
	upgradeFilesMu.Lock()
	defer upgradeFilesMu.Unlock()
	current, err := legacyUpgradeSQL(binary)
	if err != nil || current != path {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, before) || info.Size() != before.Size() || !info.ModTime().Equal(before.ModTime()) {
		return fmt.Errorf("压缩期间原快照发生变化")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(out.Name(), path+".gz"); err != nil {
		return err
	}
	// 先让压缩文件的目录项落盘；即使中断，也至少留下一份完整数据。
	if runtime.GOOS != "windows" {
		parent, err := os.Open(dir)
		if err != nil {
			return err
		}
		defer parent.Close()
		if err := parent.Sync(); err != nil {
			return err
		}
	}
	return os.Remove(path)
}
