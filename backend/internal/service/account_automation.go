package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const (
	AccountAutomationKey        = "account_automation"
	AccountAutomationStateKey   = "account_automation_state"
	accountModelSyncSettingsKey = "account_model_sync_settings"
)

type AccountAutomationConfig struct {
	RateGuard     string  `json:"rate_guard"`
	MaxRate       float64 `json:"max_rate"`
	AutoResume    bool    `json:"auto_resume"`
	ModelSync     bool    `json:"model_sync"`
	IntervalHours int     `json:"interval_hours"`
}

type ModelSyncSettings struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"interval_hours"`
}

type AccountAutomationState struct {
	RatePaused bool    `json:"rate_paused"`
	Reason     string  `json:"reason,omitempty"`
	Rate       float64 `json:"rate,omitempty"`
	Threshold  float64 `json:"threshold,omitempty"`
	LastStatus string  `json:"last_status,omitempty"`
	LastSync   int64   `json:"last_sync,omitempty"`
	NextSync   int64   `json:"next_sync,omitempty"`
}

type accountAutomationStore interface {
	ListAccountAutomationIDs(context.Context, bool, int64, int64) ([]int64, error)
	UpdateAccountAutomation(context.Context, *Account, map[string]any, map[string]any) (bool, error)
}

var errAccountAutomationChanged = infraerrors.Conflict("ACCOUNT_AUTOMATION_CHANGED", "账号已更新，请刷新后重试")

func decodeAutomation[T any](v any) T {
	var out T
	if raw, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (a *Account) UpstreamRatePaused() bool {
	if a == nil || a.Type != AccountTypeAPIKey {
		return false
	}
	if m, ok := a.Extra[AccountAutomationStateKey].(map[string]any); ok {
		paused, _ := m["rate_paused"].(bool)
		return paused
	}
	// 数据库和缓存都把对象解码成 map；也兼容内存中刚设置的状态。
	st, _ := a.Extra[AccountAutomationStateKey].(AccountAutomationState)
	return st.RatePaused
}

func (s *UpstreamBillingProbeService) ModelSyncSettings(ctx context.Context) (ModelSyncSettings, error) {
	def := ModelSyncSettings{IntervalHours: 24}
	value, err := s.settingService.settingRepo.GetValue(ctx, accountModelSyncSettingsKey)
	if errors.Is(err, ErrSettingNotFound) || (err == nil && value == "") {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	err = json.Unmarshal([]byte(value), &def)
	return def, err
}

func (s *UpstreamBillingProbeService) UpdateModelSyncSettings(ctx context.Context, input ModelSyncSettings) error {
	if input.IntervalHours < 1 || input.IntervalHours > 720 {
		return infraerrors.BadRequest("INVALID_SYNC_INTERVAL", "同步间隔须为 1 到 720 小时")
	}
	value, err := json.Marshal(input)
	if err != nil {
		return err
	}
	return s.settingService.settingRepo.Set(ctx, accountModelSyncSettingsKey, string(value))
}

func (s *UpstreamBillingProbeService) SetAccountAutomation(ctx context.Context, account *Account, config AccountAutomationConfig) (AccountAutomationState, error) {
	var state AccountAutomationState
	if account == nil || account.Type != AccountTypeAPIKey {
		return state, ErrUpstreamBillingProbeAccountInvalid
	}
	switch config.RateGuard {
	case "", "off", "selling_price":
	case "custom", "both":
		if config.MaxRate <= 0 || config.MaxRate > 1e6 || math.IsNaN(config.MaxRate) || math.IsInf(config.MaxRate, 0) {
			return state, infraerrors.BadRequest("INVALID_RATE_GUARD", "请填写大于零的倍率上限")
		}
	default:
		return state, infraerrors.BadRequest("INVALID_RATE_GUARD", "倍率保护模式不受支持")
	}
	if config.IntervalHours < 0 || config.IntervalHours > 720 {
		return state, infraerrors.BadRequest("INVALID_SYNC_INTERVAL", "同步间隔须为 1 到 720 小时，0 表示使用全局设置")
	}
	store, ok := s.accountRepo.(accountAutomationStore)
	if !ok {
		return state, ErrUpstreamBillingProbeUnavailable
	}
	previous := decodeAutomation[AccountAutomationConfig](account.Extra[AccountAutomationKey])
	state = decodeAutomation[AccountAutomationState](account.Extra[AccountAutomationStateKey])
	if previous.ModelSync != config.ModelSync || previous.IntervalHours != config.IntervalHours {
		state.NextSync = 0
	}
	state = evaluateAccountRateGuard(account, config, state, s.currentTime(), true)
	applied, err := store.UpdateAccountAutomation(ctx, account, map[string]any{AccountAutomationKey: config, AccountAutomationStateKey: state}, nil)
	if err == nil && !applied {
		err = errAccountAutomationChanged
	}
	return state, err
}

func evaluateAccountRateGuard(account *Account, config AccountAutomationConfig, state AccountAutomationState, now time.Time, recheck bool) AccountAutomationState {
	paused := state.RatePaused
	state.RatePaused, state.Reason, state.Rate, state.Threshold = false, "", 0, 0
	if config.RateGuard == "off" || config.RateGuard == "" {
		return state
	}
	rate := account.BillingRateMultiplier()
	if snap := decodeUpstreamBillingProbeSnapshot(account.Extra); upstreamBillingProbeEnabled(account) && snap != nil && snap.Status == UpstreamBillingProbeStatusOK &&
		(snap.FreshUntil == nil || now.Before(*snap.FreshUntil)) {
		if value, ok := upstreamBillingRateAt(snap.Data, now); ok {
			rate = value
		}
	}
	threshold := math.Inf(1)
	reason := ""
	if config.RateGuard == "custom" || config.RateGuard == "both" {
		threshold, reason = config.MaxRate, "custom"
	}
	if config.RateGuard == "selling_price" || config.RateGuard == "both" {
		for _, g := range account.Groups {
			if g != nil && g.IsActive() {
				if value := g.RateMultiplier * g.PeakMultiplierAt(now); value < threshold {
					threshold, reason = value, "selling_price"
				}
			}
		}
	}
	if rate > threshold && !equalBillingMultiplier(rate, threshold) {
		state.RatePaused, state.Reason, state.Rate, state.Threshold = true, reason, rate, threshold
	} else if paused && !config.AutoResume && !recheck {
		state.RatePaused, state.Reason = true, "manual_resume"
	}
	return state
}

func syncedModelMapping(current map[string]string, models []string) map[string]any {
	out := make(map[string]any, len(models))
	for name, target := range current {
		if name != target || strings.Contains(name, "*") {
			out[name] = target
		}
	}
	for _, id := range models {
		if _, exists := out[id]; !exists && id != "" && len(id) <= 200 && !strings.ContainsAny(id, "*\r\n\x00") {
			out[id] = id
		}
	}
	return out
}

func (s *UpstreamBillingProbeService) SyncAccountModelsNow(ctx context.Context, account *Account) (AccountAutomationState, error) {
	if account == nil || account.Type != AccountTypeAPIKey {
		return AccountAutomationState{}, ErrUpstreamBillingProbeAccountInvalid
	}
	settings, err := s.ModelSyncSettings(ctx)
	if err != nil {
		return AccountAutomationState{}, err
	}
	return s.applyAccountAutomation(ctx, account, settings, true)
}

func (s *UpstreamBillingProbeService) applyAccountAutomation(ctx context.Context, account *Account, settings ModelSyncSettings, manual bool) (AccountAutomationState, error) {
	config := decodeAutomation[AccountAutomationConfig](account.Extra[AccountAutomationKey])
	previous := decodeAutomation[AccountAutomationState](account.Extra[AccountAutomationStateKey])
	now := s.currentTime()
	state := evaluateAccountRateGuard(account, config, previous, now, false)
	var replacement map[string]any
	if config.ModelSync && (manual || settings.Enabled && state.NextSync <= now.Unix()) {
		interval := config.IntervalHours
		if interval <= 0 {
			interval = settings.IntervalHours
		}
		if interval <= 0 || interval > 720 {
			interval = 24
		}
		state.LastSync, state.NextSync = now.Unix(), now.Add(time.Duration(interval)*time.Hour).Unix()
		// 探测失败或返回空目录都保留原列表；只使用真实目录，不能把配置兜底当成新目录。
		probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		fetched, err := s.accountTestService.fetchUpstreamModelListWithObservation(probeCtx, account)
		cancel()
		if err != nil || fetched == nil || len(fetched.Models) == 0 || len(fetched.Models) > 512 {
			state.LastStatus = "failed"
		} else {
			replacement = syncedModelMapping(decodeAutomation[map[string]string](account.Credentials["model_mapping"]), fetched.Models)
			state.LastStatus = "ok"
			if len(replacement) == 0 {
				replacement = nil
				state.LastStatus = "failed"
			}
		}
	} else if manual {
		return previous, infraerrors.Conflict("MODEL_SYNC_DISABLED", "请先开启该账号的模型自动同步")
	}
	if state == previous && replacement == nil {
		return state, nil
	}
	store, ok := s.accountRepo.(accountAutomationStore)
	if !ok {
		return previous, ErrUpstreamBillingProbeUnavailable
	}
	applied, err := store.UpdateAccountAutomation(ctx, account, map[string]any{AccountAutomationStateKey: state}, replacement)
	if err == nil && !applied {
		err = errAccountAutomationChanged
	}
	return state, err
}

func (s *UpstreamBillingProbeService) runAccountAutomation(ctx context.Context) {
	store, ok := s.accountRepo.(accountAutomationStore)
	if !ok || s.settingService == nil || s.accountTestService == nil {
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, 38*time.Second)
	defer cancel()
	release, ok, err := s.tryAcquireLeaderLock(runCtx, "accounts:automation:leader")
	if err != nil || !ok {
		return
	}
	defer release()
	settings, err := s.ModelSyncSettings(runCtx)
	if err != nil {
		slog.Warn("read model sync policy", "error", err)
	}
	now := s.currentTime().Unix()
	for cursor := int64(0); runCtx.Err() == nil; {
		ids, err := store.ListAccountAutomationIDs(runCtx, settings.Enabled, now, cursor)
		if err != nil {
			slog.Warn("list account automation", "error", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		cursor = ids[len(ids)-1]
		rows, err := s.accountRepo.GetByIDs(runCtx, ids)
		if err != nil {
			return
		}
		for _, a := range rows {
			if a != nil && runCtx.Err() == nil {
				if _, err := s.applyAccountAutomation(runCtx, a, settings, false); err != nil && !errors.Is(err, errAccountAutomationChanged) {
					slog.Warn("evaluate account automation", "account_id", a.ID, "error", err)
				}
			}
		}
	}
}
