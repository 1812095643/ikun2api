package service

import (
	"encoding/json"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

const (
	accountStreamTimeoutEnabledKey = "stream_timeout_enabled"
	accountStreamTimeoutSecondsKey = "stream_timeout_seconds"
)

// ValidateAccountStreamTimeoutExtra 关闭时保留时长，但仍校验数值，避免重新开启后读到非法值。
func ValidateAccountStreamTimeoutExtra(extra map[string]any) error {
	if value := extra[accountStreamTimeoutEnabledKey]; value != nil {
		if _, ok := value.(bool); !ok {
			return infraerrors.BadRequest("ACCOUNT_STREAM_TIMEOUT_INVALID", "stream_timeout_enabled must be a boolean or null")
		}
	}
	if value := extra[accountStreamTimeoutSecondsKey]; value != nil {
		if _, ok := accountStreamTimeoutSeconds(value); !ok {
			return infraerrors.BadRequest("ACCOUNT_STREAM_TIMEOUT_INVALID", "stream_timeout_seconds must be an integer between 30-300 or null")
		}
	}
	return nil
}

func accountStreamTimeoutSeconds(value any) (int, bool) {
	var seconds int64
	switch v := value.(type) {
	case int:
		seconds = int64(v)
	case int64:
		seconds = v
	case float64:
		if !(v >= 30 && v <= 300) || v != float64(int64(v)) {
			return 0, false
		}
		seconds = int64(v)
	case json.Number:
		parsed, err := v.Int64()
		if err != nil {
			return 0, false
		}
		seconds = parsed
	default:
		return 0, false
	}
	return int(seconds), seconds >= 30 && seconds <= 300
}

// 未设定时沿用平台配置；显式关闭优先于平台的默认时长，且不改写共享配置。
func (a *Account) streamDataInterval(cfg *config.Config, legacyFallback time.Duration) time.Duration {
	interval := legacyFallback
	if cfg != nil && cfg.Gateway.StreamDataIntervalTimeout > 0 {
		interval = time.Duration(cfg.Gateway.StreamDataIntervalTimeout) * time.Second
	}
	if a == nil {
		return interval
	}
	if enabled, ok := a.Extra[accountStreamTimeoutEnabledKey].(bool); ok {
		if !enabled {
			return 0
		}
		if cfg == nil || cfg.Gateway.StreamDataIntervalTimeout <= 0 {
			interval = 180 * time.Second
		}
	}
	if interval > 0 {
		if seconds, ok := accountStreamTimeoutSeconds(a.Extra[accountStreamTimeoutSecondsKey]); ok {
			return time.Duration(seconds) * time.Second
		}
	}
	return interval
}

func streamAccount(accounts []*Account) *Account {
	if len(accounts) > 0 {
		return accounts[0]
	}
	return nil
}
