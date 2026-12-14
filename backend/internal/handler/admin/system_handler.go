package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/MACOS-DO/sub4api/internal/pkg/sysutil"
	middleware2 "github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"

	"github.com/gin-gonic/gin"
)

// SystemHandler handles system-related operations
type SystemHandler struct {
	backupSvc systemUpgradeBackupService
	updateSvc systemUpdateService
	lockSvc   *service.SystemOperationLockService
	version   string
}

// systemUpdateTimeout bounds a full in-place update or rollback: the release
// manifest fetch, download and compatibility checks. There is no request-drain
// stage; the explicit restart action exits the process as in the upstream UI.
const systemUpdateTimeout = 21 * time.Minute

// systemUpdateContext detaches a long-running update/rollback from the HTTP
// request lifetime. Browsers and reverse proxies commonly abort idle requests
// after 30-60s (axios default, nginx proxy_read_timeout), which canceled
// c.Request.Context() mid-download and killed the update with
// "download failed: context canceled" (#4504). The swap keeps running after a
// client disconnect; a later retry then hits the system operation lock or
// reports "Already up to date".
func systemUpdateContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(base, systemUpdateTimeout)
}

type systemUpdateService interface {
	CheckUpdate(ctx context.Context, force bool) (*service.UpdateInfo, error)
	PerformUpdate(ctx context.Context) error
	Rollback() error
	ListRollbackVersions(ctx context.Context) ([]service.RollbackVersion, error)
	RollbackToVersion(ctx context.Context, version string) error
}

type systemUpgradeBackupService interface {
	GetUpgradeBackups() (*service.UpgradeBackupStatus, error)
	ConfigureUpgradeBackups(service.UpgradeBackupPolicy) (*service.UpgradeBackupStatus, error)
}

// NewSystemHandler creates a new SystemHandler
func NewSystemHandler(updateSvc systemUpdateService, lockSvc *service.SystemOperationLockService) *SystemHandler {
	backupSvc, _ := updateSvc.(systemUpgradeBackupService)
	return &SystemHandler{updateSvc: updateSvc, backupSvc: backupSvc, lockSvc: lockSvc}
}

// GetVersion returns the current version
// GET /api/v1/admin/system/version
func (h *SystemHandler) GetVersion(c *gin.Context) {
	response.Success(c, gin.H{"version": h.version})
}

// CheckUpdates checks for available updates
// GET /api/v1/admin/system/check-updates
func (h *SystemHandler) CheckUpdates(c *gin.Context) {
	force := c.Query("force") == "true"
	info, err := h.updateSvc.CheckUpdate(c.Request.Context(), force)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(c, info)
}

// PerformUpdate downloads and applies the update
// POST /api/v1/admin/system/update
func (h *SystemHandler) PerformUpdate(c *gin.Context) {
	operationID := buildSystemOperationID(c, "update")
	payload := gin.H{"operation_id": operationID}
	executeAdminIdempotentJSON(c, "admin.system.update", payload, service.DefaultSystemOperationIdempotencyTTL(), func(ctx context.Context) (any, error) {
		lock, release, err := h.acquireSystemLock(ctx, operationID)
		if err != nil {
			return nil, err
		}
		var releaseReason string
		succeeded := false
		defer func() {
			release(releaseReason, succeeded)
		}()

		updateCtx, cancel := systemUpdateContext(ctx)
		defer cancel()
		service.SetUpgradePhase("downloading", "")

		if err := h.updateSvc.PerformUpdate(updateCtx); err != nil {
			if errors.Is(err, service.ErrNoUpdateAvailable) {
				service.SetUpgradePhase("idle", "")
				info, checkErr := h.updateSvc.CheckUpdate(updateCtx, false)
				if checkErr != nil {
					releaseReason = "SYSTEM_UPDATE_FAILED"
					return nil, checkErr
				}
				succeeded = true
				return gin.H{
					"message":            "Already up to date",
					"already_up_to_date": true,
					"current_version":    info.CurrentVersion,
					"latest_version":     info.LatestVersion,
					"operation_id":       lock.OperationID(),
				}, nil
			}
			releaseReason = "SYSTEM_UPDATE_FAILED"
			service.SetUpgradePhase("failed", err.Error())
			return nil, err
		}
		succeeded = true

		service.SetUpgradePhase("ready", "")
		return gin.H{
			"message":      "Update completed. Please restart the service.",
			"need_restart": true,
			"operation_id": lock.OperationID(),
		}, nil
	})
}

// GetRollbackVersions lists versions available for rollback
// GET /api/v1/admin/system/rollback-versions
func (h *SystemHandler) GetRollbackVersions(c *gin.Context) {
	versions, err := h.updateSvc.ListRollbackVersions(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(c, gin.H{
		"versions": versions,
	})
}

// Rollback restores a previous version.
// Without a body (or with an empty version) it restores the local .backup binary
// left by the last in-place update. With {"version": "x.y.z"} it downloads and
// installs that specific release (must be one of the recent rollback versions).
// POST /api/v1/admin/system/rollback
func (h *SystemHandler) Rollback(c *gin.Context) {
	var req struct {
		Version string `json:"version"`
	}
	if c.Request.Body != nil && c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid request body")
			return
		}
	}
	targetVersion := strings.TrimSpace(req.Version)

	operation := "rollback"
	if targetVersion != "" {
		operation = "rollback:" + targetVersion
	}
	operationID := buildSystemOperationID(c, operation)
	payload := gin.H{"operation_id": operationID, "version": targetVersion}
	executeAdminIdempotentJSON(c, "admin.system.rollback", payload, service.DefaultSystemOperationIdempotencyTTL(), func(ctx context.Context) (any, error) {
		lock, release, err := h.acquireSystemLock(ctx, operationID)
		if err != nil {
			return nil, err
		}
		var releaseReason string
		succeeded := false
		defer func() {
			release(releaseReason, succeeded)
		}()

		if targetVersion != "" {
			// 指定版本回退同样要下载完整二进制，与更新一样和请求生命周期解耦。
			rollbackCtx, cancel := systemUpdateContext(ctx)
			defer cancel()
			service.SetUpgradePhase("downloading", "")
			err = h.updateSvc.RollbackToVersion(rollbackCtx, targetVersion)
		} else {
			err = h.updateSvc.Rollback()
		}
		if err != nil {
			releaseReason = "SYSTEM_ROLLBACK_FAILED"
			service.SetUpgradePhase("failed", err.Error())
			return nil, err
		}
		succeeded = true

		service.SetUpgradePhase("ready", "")
		return gin.H{
			"message":      "Rollback completed. Please restart the service.",
			"need_restart": true,
			"version":      targetVersion,
			"operation_id": lock.OperationID(),
		}, nil
	})
}

// RestartService restarts the systemd service
// POST /api/v1/admin/system/restart
func (h *SystemHandler) RestartService(c *gin.Context) {
	operationID := buildSystemOperationID(c, "restart")
	payload := gin.H{"operation_id": operationID}
	executeAdminIdempotentJSON(c, "admin.system.restart", payload, service.DefaultSystemOperationIdempotencyTTL(), func(ctx context.Context) (any, error) {
		lock, release, err := h.acquireSystemLock(ctx, operationID)
		if err != nil {
			return nil, err
		}
		succeeded := false
		defer func() {
			release("", succeeded)
		}()

		// Schedule service restart in background after sending response
		// This ensures the client receives the success response before the service restarts
		go func() {
			// Wait a moment to ensure the response is sent
			time.Sleep(500 * time.Millisecond)
			sysutil.RestartServiceAsync()
		}()
		succeeded = true
		return gin.H{
			"message":      "Service restart initiated",
			"operation_id": lock.OperationID(),
		}, nil
	})
}

func (h *SystemHandler) acquireSystemLock(
	ctx context.Context,
	operationID string,
) (*service.SystemOperationLock, func(string, bool), error) {
	if h.lockSvc == nil {
		return nil, nil, service.ErrIdempotencyStoreUnavail
	}
	lock, err := h.lockSvc.Acquire(ctx, operationID)
	if err != nil {
		return nil, nil, err
	}
	release := func(reason string, succeeded bool) {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = h.lockSvc.Release(releaseCtx, lock, succeeded, reason)
	}
	return lock, release, nil
}

func buildSystemOperationID(c *gin.Context, operation string) string {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" {
		return "sysop-" + operation + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	actorScope := "admin:0"
	if subject, ok := middleware2.GetAuthSubjectFromContext(c); ok {
		actorScope = "admin:" + strconv.FormatInt(subject.UserID, 10)
	}
	seed := operation + "|" + actorScope + "|" + c.FullPath() + "|" + key
	hash := service.HashIdempotencyKey(seed)
	if len(hash) > 24 {
		hash = hash[:24]
	}
	return "sysop-" + hash
}

func (h *SystemHandler) SetVersion(version string) { h.version = version }

func (h *SystemHandler) StartUpdate(c *gin.Context) {
	if service.UpgradeInProgress() {
		response.Error(c, http.StatusConflict, "已有更新任务正在执行")
		return
	}
	operationID := buildSystemOperationID(c, "update")
	lock, release, err := h.acquireSystemLock(c.Request.Context(), operationID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	service.SetUpgradePhase("downloading", "")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), systemUpdateTimeout)
		defer cancel()
		err := h.updateSvc.PerformUpdate(ctx)
		if err != nil {
			release("SYSTEM_UPDATE_FAILED", false)
			service.EndUpgradeMaintenance()
			if errors.Is(err, service.ErrNoUpdateAvailable) {
				service.SetUpgradePhase("idle", "")
				return
			}
			service.SetUpgradePhase("failed", err.Error())
			return
		}
		service.SetUpgradePhase("restarting", "")
		release("", true)
		time.Sleep(time.Second)
		sysutil.RestartServiceAsync()
	}()
	response.Success(c, gin.H{"started": true, "operation_id": lock.OperationID(), "need_restart": false, "message": "更新已开始"})
}
func (h *SystemHandler) UpdateStatus(c *gin.Context) { response.Success(c, service.UpgradeStatus()) }

// GetUpgradeBackups is available only behind the existing administrator routes.
func (h *SystemHandler) GetUpgradeBackups(c *gin.Context) {
	if h.backupSvc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Upgrade backup management is unavailable")
		return
	}
	status, err := h.backupSvc.GetUpgradeBackups()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(c, status)
}

func (h *SystemHandler) ConfigureUpgradeBackups(c *gin.Context) {
	var request struct {
		AutoCleanup *bool `json:"auto_cleanup"`
		Keep        int   `json:"keep"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || request.AutoCleanup == nil || request.Keep < 1 || request.Keep > 30 {
		response.Error(c, http.StatusBadRequest, "auto_cleanup and a keep count between 1 and 30 are required")
		return
	}
	if h.backupSvc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Upgrade backup management is unavailable")
		return
	}
	operationID := buildSystemOperationID(c, "upgrade-backup-settings")
	_, release, err := h.acquireSystemLock(c.Request.Context(), operationID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	succeeded := false
	defer func() { release("", succeeded) }()
	if service.UpgradeInProgress() {
		response.Error(c, http.StatusConflict, "An upgrade is in progress")
		return
	}
	status, err := h.backupSvc.ConfigureUpgradeBackups(service.UpgradeBackupPolicy{AutoCleanup: *request.AutoCleanup, Keep: request.Keep})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error())
		return
	}
	succeeded = true
	response.Success(c, status)
}
