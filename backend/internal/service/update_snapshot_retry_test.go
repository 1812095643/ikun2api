//go:build unit

package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpdateBackupRetriesInterruptedSnapshot(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(source, ".installed"), []byte("installed"), 0600))
	require.NoError(t, os.MkdirAll(filepath.Join(target, "data"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(target, "data", ".installed"), []byte("partial"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(target, "database.sql"), []byte("partial"), 0600))
	dumper := &mockDumper{dumpData: []byte("SELECT 1;")}
	require.NoError(t, WriteUpgradeBackup(context.Background(), dumper, source, target))
	data, err := os.ReadFile(filepath.Join(target, "data", ".installed"))
	require.NoError(t, err)
	require.Equal(t, "installed", string(data))
	require.NoFileExists(t, filepath.Join(target, "database.sql"))
	archive, err := os.ReadFile(filepath.Join(target, "database.sql.gz"))
	require.NoError(t, err)
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	require.NoError(t, err)
	data, err = io.ReadAll(gz)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	require.Equal(t, "SELECT 1;", string(data))
	stored, err := os.ReadFile(filepath.Join(target, "database.sql.sha256"))
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("%x", sha256.Sum256(data)), string(stored))
	require.FileExists(t, filepath.Join(target, "COMPLETE"))
	require.ErrorContains(t, WriteUpgradeBackup(context.Background(), dumper, source, target), "完整备份已存在")
}

func TestUpdateBackupCompressedRestoreAndRetention(t *testing.T) {
	ctx := context.Background()
	binary := filepath.Join(t.TempDir(), "ikun2api")
	old := backupFixture(t, binary, 1, true)
	dumper := &mockDumper{}
	require.NoError(t, RestoreUpgradeDatabase(ctx, dumper, filepath.Join(old, upgradeSQLFile)))
	require.Equal(t, "DROP SCHEMA IF EXISTS public CASCADE;\nCREATE SCHEMA public;\nSELECT 'fixture';", string(dumper.restored))

	snapshot := filepath.Join(filepath.Dir(old), "20261101T000002.000000000Z")
	dumper.dumpData = []byte("CREATE SCHEMA \"public\";\n" + strings.Repeat("SELECT 1;\n", 150000))
	require.NoError(t, WriteUpgradeBackup(ctx, dumper, t.TempDir(), snapshot))
	path := filepath.Join(snapshot, upgradeSQLFile)
	archive, err := os.ReadFile(path + ".gz")
	require.NoError(t, err)
	require.Less(t, len(archive), len(dumper.dumpData)/10)
	status, err := ReadUpgradeBackupStatus(binary)
	require.NoError(t, err)
	require.Equal(t, 2, status.CompleteCount)
	for _, file := range []string{path, path + ".gz"} {
		dumper.restored = nil
		require.NoError(t, RestoreUpgradeDatabase(ctx, dumper, file))
		require.Equal(t, "DROP SCHEMA IF EXISTS public CASCADE;\n"+string(dumper.dumpData), string(dumper.restored))
	}

	// 压缩尾部损坏时不能碰数据库，也不能让它挤掉旧的有效快照。
	require.NoError(t, os.WriteFile(path+".gz", archive[:len(archive)-1], 0600))
	dumper.restored = nil
	require.Error(t, RestoreUpgradeDatabase(ctx, dumper, path))
	require.Nil(t, dumper.restored)
	removed, err := CleanupUpgradeBackups(ctx, binary)
	require.NoError(t, err)
	require.Zero(t, removed)
	require.DirExists(t, old)
	require.NoError(t, os.WriteFile(path+".gz", archive, 0600))
	removed, err = CleanupUpgradeBackups(ctx, binary)
	require.NoError(t, err)
	require.Equal(t, 1, removed)
	require.NoDirExists(t, old)
	require.FileExists(t, path+".gz")
}

func TestUpgradeBackupsCompactOnlyVerifiedLegacySQL(t *testing.T) {
	ctx := context.Background()
	binary := filepath.Join(t.TempDir(), "ikun2api")
	previous := binary + ".backup"
	require.NoError(t, os.WriteFile(previous, []byte("old"), 0700))
	hash, err := UpgradeFileHash(previous)
	require.NoError(t, err)
	dir := backupFixture(t, binary, 1, true)
	file := filepath.Join(dir, upgradeSQLFile)
	require.NoError(t, retainUpgradeExecutable(dir, previous, "2.0.10", "2.0.15", hash, "next"))
	require.NoError(t, os.WriteFile(UpgradeJournalPath(binary), []byte("pending"), 0600))
	require.NoError(t, compactLegacyUpgradeBackup(ctx, binary))
	require.NoFileExists(t, file+".gz")
	require.NoError(t, os.Remove(UpgradeJournalPath(binary)))
	require.NoError(t, SaveUpgradeBackupPolicy(binary, UpgradeBackupPolicy{AutoCleanup: false, Keep: 1}))
	require.NoError(t, compactLegacyUpgradeBackup(ctx, binary))
	require.NoFileExists(t, file+".gz")
	require.NoError(t, SaveUpgradeBackupPolicy(binary, UpgradeBackupPolicy{AutoCleanup: true, Keep: 1}))
	require.NoError(t, os.WriteFile(file, []byte("corrupt"), 0600))
	require.Error(t, compactLegacyUpgradeBackup(ctx, binary))
	require.FileExists(t, file)
	require.NoFileExists(t, file+".gz")
	require.NoError(t, os.WriteFile(file, []byte("SELECT 'fixture';"), 0600))
	require.NoError(t, compactLegacyUpgradeBackup(ctx, binary))
	require.NoFileExists(t, file)
	require.FileExists(t, file+".gz")
	require.NoError(t, RestoreUpgradeDatabase(ctx, &mockDumper{}, file))
}

func TestUpdateBackupEmptyDumpNotPublished(t *testing.T) {
	target := t.TempDir()
	require.Error(t, WriteUpgradeBackup(context.Background(), &mockDumper{}, t.TempDir(), target))
	files, err := os.ReadDir(target)
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestUpdateBackupFailureKeepsOriginalSnapshotAndReason(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(source, ".installed"), []byte("installed"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(target, "database.sql"), []byte("interrupted"), 0600))
	err := WriteUpgradeBackup(context.Background(), &mockDumper{dumpErr: errors.New("backup unavailable")}, source, target)
	require.Error(t, err)
	data, readErr := os.ReadFile(filepath.Join(target, "database.sql"))
	require.NoError(t, readErr)
	require.Equal(t, "interrupted", string(data))
	require.NoFileExists(t, filepath.Join(target, "COMPLETE"))
	names, err := os.ReadDir(target)
	require.NoError(t, err)
	for _, name := range names {
		require.False(t, strings.HasPrefix(name.Name(), ".snapshot-"))
	}
}

func TestUpdateBackupExcludesLogsAndRuntimeKeepsUserData(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	for _, name := range []string{"logs", "runtime", "claude-web-errors", "attachments"} {
		require.NoError(t, os.MkdirAll(filepath.Join(source, name), 0700))
		require.NoError(t, os.WriteFile(filepath.Join(source, name, "payload"), []byte(name), 0600))
	}
	require.NoError(t, backupUpgradeConfig(source, target))
	for _, name := range []string{"logs", "runtime", "claude-web-errors"} {
		require.NoDirExists(t, filepath.Join(target, name))
	}
	require.FileExists(t, filepath.Join(target, "attachments", "payload"))
}
