//go:build unit

package service

import (
	"context"
	"errors"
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
	data, err = os.ReadFile(filepath.Join(target, "database.sql"))
	require.NoError(t, err)
	require.Equal(t, "SELECT 1;", string(data))
	digest, err := UpgradeFileHash(filepath.Join(target, "database.sql"))
	require.NoError(t, err)
	stored, err := os.ReadFile(filepath.Join(target, "database.sql.sha256"))
	require.NoError(t, err)
	require.Equal(t, digest, string(stored))
	require.FileExists(t, filepath.Join(target, "COMPLETE"))
	require.ErrorContains(t, WriteUpgradeBackup(context.Background(), dumper, source, target), "完整备份已存在")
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
