//go:build unit

package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpdateMaintenanceNotificationResetsForRetry(t *testing.T) {
	EndUpgradeMaintenance()
	t.Cleanup(EndUpgradeMaintenance)
	first := UpgradeMaintenanceStarted()
	select {
	case <-first:
		t.Fatal("maintenance signaled before starting")
	default:
	}
	require.NoError(t, BeginUpgradeMaintenance(context.Background()))
	select {
	case <-first:
	default:
		t.Fatal("existing observers were not notified")
	}
	select {
	case <-UpgradeMaintenanceStarted():
	default:
		t.Fatal("late observer missed the active maintenance")
	}
	require.Error(t, BeginUpgradeMaintenance(context.Background()))
	EndUpgradeMaintenance()
	EndUpgradeMaintenance()
	second := UpgradeMaintenanceStarted()
	require.NotEqual(t, first, second)
	select {
	case <-second:
		t.Fatal("retry inherited the previous notification")
	default:
	}
	require.NoError(t, BeginUpgradeMaintenance(context.Background()))
	select {
	case <-second:
	default:
		t.Fatal("retry did not notify its observers")
	}
}

func TestUpdateMaintenanceTimeoutRetainsBusinessRequestProtection(t *testing.T) {
	EndUpgradeMaintenance()
	t.Cleanup(EndUpgradeMaintenance)
	require.True(t, EnterUpgradeRequest())
	defer LeaveUpgradeRequest()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	err := BeginUpgradeMaintenance(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Contains(t, err.Error(), "1 active")
	// A failed drain resumes admission without losing the outstanding request.
	require.True(t, EnterUpgradeRequest())
	LeaveUpgradeRequest()
	upgradeMu.Lock()
	active, requests := upgradeState.Active, upgradeState.Requests
	upgradeMu.Unlock()
	require.False(t, active)
	require.Equal(t, 1, requests)
}

func TestUpdateReadyServesUntilRestart(t *testing.T) {
	binary, err := os.Executable()
	require.NoError(t, err)
	marker := UpgradeJournalPath(binary)
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Remove(marker); SetUpgradePhase("idle", "") })
	require.NoError(t, file.Close())
	t.Setenv("IKUN_MAINTENANCE_FILE", "")
	SetUpgradePhase("idle", "")
	require.False(t, EnterUpgradeRequest(), "新进程须等待监护进程确认")
	SetUpgradePhase("ready", "")
	require.True(t, UpgradeInProgress())
	require.True(t, EnterUpgradeRequest())
	LeaveUpgradeRequest()
	external := filepath.Join(t.TempDir(), "maintenance")
	require.NoError(t, os.WriteFile(external, nil, 0600))
	t.Setenv("IKUN_MAINTENANCE_FILE", external)
	require.False(t, EnterUpgradeRequest(), "外部维护仍应生效")
	t.Setenv("IKUN_MAINTENANCE_FILE", "")
	MarkUpgradeRestarting()
	require.False(t, EnterUpgradeRequest(), "确认重启后应停止受理新请求")
}
