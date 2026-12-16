package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

var upgradeMu sync.Mutex

// Closed when maintenance starts so read-only monitoring connections can exit
// without holding the request drain open. Business requests must still finish.
var upgradeMaintenanceStarted = make(chan struct{})

var upgradeState = struct {
	Phase    string `json:"phase"`
	Error    string `json:"error,omitempty"`
	Active   bool   `json:"active"`
	Requests int    `json:"-"`
}{Phase: "idle"}

func SetUpgradePhase(phase, message string) {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	if phase == "downloading" {
		if binary, err := os.Executable(); err == nil {
			_ = os.Remove(binary + ".upgrade-result.json")
		}
	}
	upgradeState.Phase = phase
	upgradeState.Error = message
}

// 只在管理员确认切换已准备好的版本时暂停新业务请求。
func MarkUpgradeRestarting() {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	if upgradeState.Phase == "ready" {
		upgradeState.Phase = "restarting"
	}
}

func UpgradeStatus() any {
	upgradeMu.Lock()
	idle := upgradeState.Phase == "idle"
	upgradeMu.Unlock()
	if idle && (upgradeJournalExists() || externalMaintenanceActive()) {
		return map[string]any{"phase": "restarting", "active": true}
	}

	if binary, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(binary + ".upgrade-result.json"); err == nil {
			var result map[string]any
			if json.Unmarshal(b, &result) == nil {
				upgradeMu.Lock()
				idle := upgradeState.Phase == "idle"
				upgradeMu.Unlock()
				if idle {
					return result
				}
			}
		}
	}
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	return struct {
		Phase  string `json:"phase"`
		Error  string `json:"error,omitempty"`
		Active bool   `json:"active"`
	}{upgradeState.Phase, upgradeState.Error, upgradeState.Active}
}
func EnterUpgradeRequest() bool {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	// 原进程准备完毕后仍可继续服务。新进程启动时处于 idle，仍须等监护进程确认后放行。
	if upgradeState.Active || upgradeState.Phase == "restarting" || externalMaintenanceActive() ||
		(upgradeState.Phase != "ready" && upgradeJournalExists()) {
		return false
	}
	upgradeState.Requests++
	return true
}
func LeaveUpgradeRequest() { upgradeMu.Lock(); defer upgradeMu.Unlock(); upgradeState.Requests-- }

// UpgradeMaintenanceStarted returns the notification for the current maintenance
// cycle. An already-active cycle returns a closed channel, including when a
// monitoring connection finished its handshake just as maintenance began.
func UpgradeMaintenanceStarted() <-chan struct{} {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	return upgradeMaintenanceStarted
}

func BeginUpgradeMaintenance(ctx context.Context) error {
	upgradeMu.Lock()
	if upgradeState.Active {
		upgradeMu.Unlock()
		return fmt.Errorf("upgrade maintenance already active")
	}
	upgradeState.Active = true
	close(upgradeMaintenanceStarted)
	upgradeMu.Unlock()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		upgradeMu.Lock()
		n := upgradeState.Requests
		upgradeMu.Unlock()
		if n == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			EndUpgradeMaintenance()
			return fmt.Errorf("existing requests did not drain (%d active); update stopped: %w", n, ctx.Err())
		case <-ticker.C:
		}
	}
}
func EndUpgradeMaintenance() {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	if upgradeState.Active {
		upgradeState.Active = false
		upgradeMaintenanceStarted = make(chan struct{})
	}
}

func upgradeJournalExists() bool {
	binary, _ := os.Executable()
	_, err := os.Stat(UpgradeJournalPath(binary))
	return err == nil
}

func externalMaintenanceActive() bool {
	path := os.Getenv("IKUN_MAINTENANCE_FILE")
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func UpgradeInProgress() bool {
	upgradeMu.Lock()
	defer upgradeMu.Unlock()
	switch upgradeState.Phase {
	case "downloading", "validating", "backing_up", "restarting":
		return true
	}
	return upgradeState.Active || upgradeJournalExists() || externalMaintenanceActive()
}
