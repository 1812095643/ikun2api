package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthSnapshotConcurrencyLimitRoundTrip(t *testing.T) {
	svc := &APIKeyService{}
	for _, limit := range []int{0, 7, 2147483647} {
		snapshot := svc.snapshotFromAPIKey(context.Background(), &APIKey{
			ID: 1, UserID: 2, Status: StatusActive, ConcurrencyLimit: limit,
			User: &User{ID: 2, Status: StatusActive, Concurrency: 3},
		})
		data, err := json.Marshal(&APIKeyAuthCacheEntry{Snapshot: snapshot})
		require.NoError(t, err)
		var entry APIKeyAuthCacheEntry
		require.NoError(t, json.Unmarshal(data, &entry))
		key, hit, err := svc.applyAuthCacheEntry("sk-limit", &entry)
		require.NoError(t, err)
		require.True(t, hit)
		require.Equal(t, limit, key.ConcurrencyLimit)
		require.Equal(t, 3, key.User.Concurrency)
	}
}

func TestAPIKeyService_RejectsV35AuthSnapshotWithoutConcurrencyLimit(t *testing.T) {
	svc := &APIKeyService{}
	key, hit, err := svc.applyAuthCacheEntry("sk-limit", &APIKeyAuthCacheEntry{
		Snapshot: &APIKeyAuthSnapshot{Version: 35, APIKeyID: 1},
	})
	require.NoError(t, err)
	require.False(t, hit)
	require.Nil(t, key)
}

func TestAPIKeyService_RejectsV10AuthSnapshotWithoutModelAllowlist(t *testing.T) {
	groupID := int64(9)
	svc := &APIKeyService{}

	apiKey, ok, err := svc.applyAuthCacheEntry("k-legacy-models-list", &APIKeyAuthCacheEntry{
		Snapshot: &APIKeyAuthSnapshot{
			Version:  10,
			APIKeyID: 1,
			UserID:   2,
			GroupID:  &groupID,
			Status:   StatusActive,
			User: APIKeyAuthUserSnapshot{
				ID:          2,
				Status:      StatusActive,
				Role:        RoleUser,
				Balance:     10,
				Concurrency: 3,
			},
			Group: &APIKeyAuthGroupSnapshot{
				ID:               groupID,
				Name:             "openai",
				Platform:         PlatformOpenAI,
				Status:           StatusActive,
				SubscriptionType: SubscriptionTypeStandard,
				RateMultiplier:   1,
			},
		},
	})

	if err != nil {
		t.Fatalf("expected stale snapshot to be ignored without error, got %v", err)
	}
	if ok {
		t.Fatalf("expected v10 auth snapshot to be rejected after model_allowlist was added")
	}
	if apiKey != nil {
		t.Fatalf("expected no API key from stale snapshot, got %#v", apiKey)
	}
}

func TestAPIKeyService_RejectsV15AuthSnapshotWithoutReasoningEffortPolicy(t *testing.T) {
	svc := &APIKeyService{}

	apiKey, ok, err := svc.applyAuthCacheEntry("k-legacy-reasoning-mappings", &APIKeyAuthCacheEntry{
		Snapshot: &APIKeyAuthSnapshot{Version: 15},
	})

	if err != nil {
		t.Fatalf("expected stale snapshot to be ignored without error, got %v", err)
	}
	if ok {
		t.Fatal("expected v15 auth snapshot to be rejected after reasoning effort policy was added")
	}
	if apiKey != nil {
		t.Fatalf("expected no API key from stale snapshot, got %#v", apiKey)
	}
}
