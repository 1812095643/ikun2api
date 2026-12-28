package service

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestAccountStreamTimeoutDefaultsAndIsolation(t *testing.T) {
	for _, seconds := range []int{0, 90, 180, 300} {
		cfg := &config.Config{Gateway: config.GatewayConfig{StreamDataIntervalTimeout: seconds}}
		for _, fallback := range []time.Duration{0, defaultGrokStreamIdleTimeout, 5 * time.Minute} {
			want := fallback
			if seconds > 0 {
				want = time.Duration(seconds) * time.Second
			}
			var absent *Account
			require.Equal(t, want, absent.streamDataInterval(cfg, fallback))
			accountA := &Account{Extra: map[string]any{accountStreamTimeoutEnabledKey: false, accountStreamTimeoutSecondsKey: 240}}
			accountB := &Account{}
			require.Zero(t, accountA.streamDataInterval(cfg, fallback))
			require.Equal(t, want, accountB.streamDataInterval(cfg, fallback))
			require.Equal(t, seconds, cfg.Gateway.StreamDataIntervalTimeout)
			accountA.Extra[accountStreamTimeoutEnabledKey] = true
			require.Equal(t, 240*time.Second, accountA.streamDataInterval(cfg, fallback))
			require.Equal(t, 240, accountA.Extra[accountStreamTimeoutSecondsKey])
		}
	}
}

func TestAccountStreamTimeoutNullableAndPartialOverrides(t *testing.T) {
	cfg := &config.Config{Gateway: config.GatewayConfig{StreamDataIntervalTimeout: 90}}
	cases := []struct {
		name     string
		extra    map[string]any
		cfg      *config.Config
		fallback time.Duration
		want     time.Duration
	}{
		{"nil defaults", nil, nil, 0, 0},
		{"nil provider fallback", nil, nil, 5 * time.Minute, 5 * time.Minute},
		{"null inherits", map[string]any{accountStreamTimeoutEnabledKey: nil, accountStreamTimeoutSecondsKey: nil}, cfg, 0, 90 * time.Second},
		{"enabled default", map[string]any{accountStreamTimeoutEnabledKey: true}, nil, 0, 180 * time.Second},
		{"enabled provider default", map[string]any{accountStreamTimeoutEnabledKey: true}, nil, 5 * time.Minute, 180 * time.Second},
		{"enabled config", map[string]any{accountStreamTimeoutEnabledKey: true}, cfg, 0, 90 * time.Second},
		{"duration only inherits enabled", map[string]any{accountStreamTimeoutSecondsKey: 240}, cfg, 0, 240 * time.Second},
		{"duration only inherits disabled", map[string]any{accountStreamTimeoutSecondsKey: 240}, nil, 0, 0},
		{"credential is not override", nil, cfg, 0, 90 * time.Second},
		{"invalid legacy extra inherits", map[string]any{accountStreamTimeoutEnabledKey: "false", accountStreamTimeoutSecondsKey: 0}, cfg, 0, 90 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{Extra: tc.extra, Credentials: map[string]any{accountStreamTimeoutEnabledKey: false}}
			require.Equal(t, tc.want, account.streamDataInterval(tc.cfg, tc.fallback))
		})
	}
}

func TestValidateAccountStreamTimeoutExtra(t *testing.T) {
	for _, value := range []any{nil, false, true} {
		require.NoError(t, ValidateAccountStreamTimeoutExtra(map[string]any{accountStreamTimeoutEnabledKey: value}))
	}
	for _, value := range []any{"false", 0, 1, []any{}, map[string]any{}} {
		require.ErrorContains(t, ValidateAccountStreamTimeoutExtra(map[string]any{accountStreamTimeoutEnabledKey: value}), "must be a boolean")
	}
	for _, value := range []any{nil, 30, 300, int64(240), float64(180), json.Number("60")} {
		extra := map[string]any{accountStreamTimeoutEnabledKey: false, accountStreamTimeoutSecondsKey: value, "unrelated": "kept"}
		require.NoError(t, ValidateAccountStreamTimeoutExtra(extra))
		require.Equal(t, value, extra[accountStreamTimeoutSecondsKey])
		require.Equal(t, "kept", extra["unrelated"])
	}
	for _, value := range []any{-1, 0, 29, 301, "180", true, 30.5, math.NaN(), math.Inf(1), json.Number("60.5"), []any{}, map[string]any{}} {
		require.ErrorContains(t, ValidateAccountStreamTimeoutExtra(map[string]any{accountStreamTimeoutEnabledKey: false, accountStreamTimeoutSecondsKey: value}), "integer between 30-300")
	}
}

func TestStreamTimeoutPenaltySettingsIgnoreObsoleteGlobalDetection(t *testing.T) {
	var settings StreamTimeoutSettings
	require.NoError(t, json.Unmarshal([]byte(`{"timeout_enabled":false,"timeout_seconds":240,"enabled":true,"action":"temp_unsched","temp_unsched_minutes":5,"threshold_count":3,"threshold_window_minutes":10}`), &settings))
	require.True(t, settings.Enabled)
	require.Equal(t, StreamTimeoutActionTempUnsched, settings.Action)
	require.Equal(t, 5, settings.TempUnschedMinutes)
	require.Equal(t, 3, settings.ThresholdCount)
	require.Equal(t, 10, settings.ThresholdWindowMinutes)
	raw, err := json.Marshal(settings)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "timeout_enabled")
	require.NotContains(t, string(raw), "timeout_seconds")
}
