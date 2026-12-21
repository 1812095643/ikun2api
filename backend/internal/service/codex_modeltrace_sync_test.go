package service

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func preserveModelTraceDiagnosticSnapshot(t *testing.T) {
	t.Helper()
	active, checked := modelTraceDiagnosticActive.Swap(nil), modelTraceDiagnosticLastCheck.Swap(nil)
	t.Cleanup(func() {
		modelTraceDiagnosticActive.Store(active)
		modelTraceDiagnosticLastCheck.Store(checked)
	})
}

func TestModelTraceSyncRejectsBadDataWithoutReplacingActiveVersion(t *testing.T) {
	preserveModelTraceDiagnosticSnapshot(t)
	old := &modelTraceDiagnosticSnapshot{commit: modelTraceFallbackCommit}
	modelTraceDiagnosticActive.Store(old)
	repo := &upstreamBillingProbeSettingRepo{}
	svc := &SettingService{settingRepo: repo}
	checks := 0
	fetch := func(_ context.Context, url string, _ int64) ([]byte, error) {
		checks++
		if url == modelTraceDiagnosticHead {
			return []byte(`[{"sha":"09a0ae5009d943aa6cb5dd3c914b83b7e70826ac"}]`), nil
		}
		return []byte(`{"schema":"unrecognized-future-format"}`), nil
	}
	require.Error(t, svc.refreshModelTraceDiagnostics(t.Context(), fetch))
	require.Equal(t, 2, checks)
	require.Same(t, old, modelTraceDiagnosticActive.Load())
	require.True(t, modelTraceDiagnosticLastCheck.Load().failed)
	_, err := repo.GetValue(t.Context(), SettingKeyModelTraceDiagnosticBank)
	require.ErrorIs(t, err, ErrSettingNotFound)
}

func TestModelTraceSyncActivatesAndReloadsValidatedUpstreamVersion(t *testing.T) {
	path := os.Getenv("MODELTRACE_V6_TEST_BANK")
	if path == "" {
		t.Skip("set MODELTRACE_V6_TEST_BANK to a local copy of the upstream bank")
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	preserveModelTraceDiagnosticSnapshot(t)
	repo := &upstreamBillingProbeSettingRepo{}
	svc := &SettingService{settingRepo: repo}
	const commit = "09a0ae5009d943aa6cb5dd3c914b83b7e70826ac"
	downloads := 0
	fetch := func(_ context.Context, url string, _ int64) ([]byte, error) {
		if url == modelTraceDiagnosticHead {
			return []byte(`[{"sha":"` + commit + `"}]`), nil
		}
		require.Equal(t, modelTraceRawEndpoint+commit+"/"+modelTraceDiagnosticBankFile, url)
		downloads++
		return data, nil
	}
	require.NoError(t, svc.refreshModelTraceDiagnostics(t.Context(), fetch))
	active := modelTraceDiagnosticActive.Load()
	require.NotNil(t, active)
	info, err := ModelTraceDiagnosticInfo()
	require.NoError(t, err)
	require.Equal(t, commit, info.Commit)
	require.Contains(t, info.Models, "gpt-6.2-astra")
	require.Contains(t, info.DiagnosticModels, "gpt-6.1-sol")
	require.Equal(t, 1, downloads)
	require.NoError(t, svc.refreshModelTraceDiagnostics(t.Context(), fetch))
	require.Equal(t, 1, downloads)
	require.Error(t, svc.refreshModelTraceDiagnostics(t.Context(), func(context.Context, string, int64) ([]byte, error) {
		return nil, errors.New("source offline")
	}))
	require.Same(t, active, modelTraceDiagnosticActive.Load())

	modelTraceDiagnosticActive.Store(nil)
	require.NoError(t, svc.loadModelTraceDiagnosticBank(t.Context()))
	info, err = ModelTraceDiagnosticInfo()
	require.NoError(t, err)
	require.Equal(t, commit, info.Commit)
	require.NotNil(t, info.LastUpdatedAt)
}
