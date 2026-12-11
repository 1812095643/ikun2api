//go:build integration

package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/stretchr/testify/require"
)

func replayTestScope(t *testing.T) string {
	t.Helper()
	scope := fmt.Sprintf("%s:%d:1:", t.Name(), time.Now().UnixNano())
	t.Cleanup(func() {
		_, err := integrationDB.ExecContext(context.Background(), "DELETE FROM responses_web_search_replays WHERE scope = $1", scope)
		require.NoError(t, err)
	})
	return scope
}

func replayTestEvidence() service.ResponsesWebSearchReplayRecord {
	return service.ResponsesWebSearchReplayRecord{
		Call:        json.RawMessage(`{ "type": "function_call", "call_id": "call_paid", "arguments": "{\"query\":\"fixture\"}" }`),
		Result:      json.RawMessage(`{ "type": "function_call_output", "call_id": "call_paid", "output": "original paid evidence" }`),
		Fingerprint: sha256.Sum256([]byte("public search action")),
	}
}

func TestResponsesWebSearchReplayRestartAndScope(t *testing.T) {
	ctx := context.Background()
	scope := replayTestScope(t)
	entry := replayTestEvidence()
	writer := NewResponsesWebSearchReplayRepository(integrationDB)
	require.NoError(t, writer.Put(ctx, scope, "ws_sub4api_paid", entry))

	// 新仓库实例从数据库恢复结果。
	reader := NewResponsesWebSearchReplayRepository(integrationDB)
	stored, err := reader.Get(ctx, scope, "ws_sub4api_paid")
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, entry.Call, stored.Call)
	require.Equal(t, entry.Result, stored.Result)
	require.Equal(t, entry.Fingerprint, stored.Fingerprint)
	require.Equal(t, 24*time.Hour, stored.ExpiresAt.Sub(stored.CreatedAt))
	for _, otherScope := range []string{"other-user:" + scope, "other-key:" + scope, "other-group:" + scope} {
		missing, err := reader.Get(ctx, otherScope, "ws_sub4api_paid")
		require.NoError(t, err)
		require.Nil(t, missing)
		matches, err := reader.FindByFingerprint(ctx, otherScope, entry.Fingerprint)
		require.NoError(t, err)
		require.Empty(t, matches)
	}
	missing, err := reader.Get(ctx, scope, "ws_sub4api_unknown")
	require.NoError(t, err)
	require.Nil(t, missing)
	matches, err := reader.FindByFingerprint(ctx, scope, entry.Fingerprint)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, "ws_sub4api_paid", matches[0].ID)
}

func TestResponsesWebSearchReplayAliasesPendingAndAmbiguity(t *testing.T) {
	ctx := context.Background()
	scope := replayTestScope(t)
	repo := NewResponsesWebSearchReplayRepository(integrationDB)
	entry := replayTestEvidence()
	pending := []json.RawMessage{entry.Call, entry.Result}
	require.NoError(t, repo.Put(ctx, scope, "resp_pending", service.ResponsesWebSearchReplayRecord{Pending: pending, Fingerprint: entry.Fingerprint}))
	require.NoError(t, repo.Put(ctx, scope, "resp_public", service.ResponsesWebSearchReplayRecord{Alias: "resp_pending", Fingerprint: entry.Fingerprint}))
	restarted := NewResponsesWebSearchReplayRepository(integrationDB)
	alias, err := restarted.Get(ctx, scope, "resp_public")
	require.NoError(t, err)
	require.NotNil(t, alias)
	require.Equal(t, "resp_pending", alias.Alias)
	stored, err := restarted.Get(ctx, scope, alias.Alias)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, pending, stored.Pending)
	matches, err := restarted.FindByFingerprint(ctx, scope, entry.Fingerprint)
	require.NoError(t, err)
	require.Empty(t, matches, "alias and pending records cannot masquerade as evidence")
	for i := range 3 {
		next := entry
		next.Result = json.RawMessage(fmt.Sprintf(`{"type":"function_call_output","call_id":"call_paid","output":"evidence %d"}`, i))
		require.NoError(t, repo.Put(ctx, scope, fmt.Sprintf("ws_sub4api_%d", i), next))
	}
	matches, err = restarted.FindByFingerprint(ctx, scope, entry.Fingerprint)
	require.NoError(t, err)
	require.Len(t, matches, 2, "return enough evidence to reject ambiguity without an unbounded read")
	require.NotEqual(t, matches[0].ID, matches[1].ID)
}

func TestResponsesWebSearchReplayFixedExpiryAndCleanup(t *testing.T) {
	ctx := context.Background()
	scope := replayTestScope(t)
	repo := NewResponsesWebSearchReplayRepository(integrationDB)
	entry := replayTestEvidence()
	require.NoError(t, repo.Put(ctx, scope, "ws_sub4api_fixed", entry))
	_, err := integrationDB.ExecContext(ctx, `UPDATE responses_web_search_replays
		SET created_at = CURRENT_TIMESTAMP - INTERVAL '23 hours', expires_at = CURRENT_TIMESTAMP + INTERVAL '1 hour'
		WHERE scope = $1`, scope)
	require.NoError(t, err)
	before, err := repo.Get(ctx, scope, "ws_sub4api_fixed")
	require.NoError(t, err)
	require.NotNil(t, before)
	require.NoError(t, repo.Put(ctx, scope, "ws_sub4api_fixed", entry))
	after, err := repo.Get(ctx, scope, "ws_sub4api_fixed")
	require.NoError(t, err)
	require.NotNil(t, after)
	require.Equal(t, before.CreatedAt, after.CreatedAt)
	require.Equal(t, before.ExpiresAt, after.ExpiresAt)
	changed := entry
	changed.Result = json.RawMessage(`{"output":"changed result"}`)
	require.Error(t, repo.Put(ctx, scope, "ws_sub4api_fixed", changed))
	after, err = repo.Get(ctx, scope, "ws_sub4api_fixed")
	require.NoError(t, err)
	require.Equal(t, entry.Result, after.Result)
	require.Equal(t, before.ExpiresAt, after.ExpiresAt)
	for i := range 3 {
		require.NoError(t, repo.Put(ctx, scope, fmt.Sprintf("ws_sub4api_expired_%d", i), entry))
	}
	_, err = integrationDB.ExecContext(ctx, `UPDATE responses_web_search_replays
		SET created_at = CURRENT_TIMESTAMP - INTERVAL '25 hours', expires_at = CURRENT_TIMESTAMP - INTERVAL '1 hour'
		WHERE scope = $1 AND replay_id <> 'ws_sub4api_fixed'`, scope)
	require.NoError(t, err)
	missing, err := repo.Get(ctx, scope, "ws_sub4api_expired_0")
	require.NoError(t, err)
	require.Nil(t, missing)
	require.Error(t, repo.Put(ctx, scope, "ws_sub4api_expired_0", entry), "upsert must not revive an expired id")
	matches, err := repo.FindByFingerprint(ctx, scope, entry.Fingerprint)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	deleted, err := repo.DeleteExpired(ctx, 2)
	require.NoError(t, err)
	require.EqualValues(t, 2, deleted)
	deleted, err = repo.DeleteExpired(ctx, 2)
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	stillPresent, err := repo.Get(ctx, scope, "ws_sub4api_fixed")
	require.NoError(t, err)
	require.NotNil(t, stillPresent)
}

func TestResponsesWebSearchReplayMigrationIdempotent(t *testing.T) {
	script, err := migrations.FS.ReadFile("303_responses_web_search_replays.sql")
	require.NoError(t, err)
	for range 2 {
		_, err := integrationDB.ExecContext(context.Background(), string(script))
		require.NoError(t, err)
	}
}

func TestResponsesWebSearchReplayStorageErrors(t *testing.T) {
	repo := NewResponsesWebSearchReplayRepository(integrationDB)
	scope := replayTestScope(t)
	entry := replayTestEvidence()
	require.Error(t, repo.Put(context.Background(), "", "ws_sub4api_paid", entry))
	require.Error(t, repo.Put(context.Background(), scope, "", entry))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Error(t, repo.Put(ctx, scope, "ws_sub4api_paid", entry))
	_, err := repo.Get(ctx, scope, "ws_sub4api_paid")
	require.Error(t, err)
	_, err = repo.FindByFingerprint(ctx, scope, entry.Fingerprint)
	require.Error(t, err)
	_, err = repo.DeleteExpired(ctx, 1000)
	require.Error(t, err)
}
