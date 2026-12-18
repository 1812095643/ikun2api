package workspace

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/stretchr/testify/require"
)

func TestUpstreamBalanceMinimumHandlesSmallDifferencesAndUnlimited(t *testing.T) {
	reading := func(value float64) upstreamBalanceReading {
		return upstreamBalanceReading{Scope: "wallet", Unit: "USD", Balance: &value}
	}
	for _, tc := range []struct {
		name     string
		readings []upstreamBalanceReading
		want     float64
	}{
		{"几毫差异也取最小值", []upstreamBalanceReading{reading(1937.5971), reading(1937.5814), reading(1937.5906)}, 1937.5814},
		{"失败读数不参与", []upstreamBalanceReading{{Error: "不可用"}, reading(12)}, 12},
		{"负余额参与比较", []upstreamBalanceReading{reading(2), reading(-1)}, -1},
		{"无限额度不覆盖有限余额", []upstreamBalanceReading{{Scope: "wallet", Unit: "USD", Unlimited: true}, reading(0)}, 0},
		{"非有限值不参与", []upstreamBalanceReading{reading(math.NaN()), reading(5)}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := summarizeUpstreamBalances(tc.readings, 0)
			require.NotNil(t, s.Balance)
			require.Equal(t, tc.want, *s.Balance)
			require.Empty(t, s.Error)
		})
	}
	a, b := reading(1), reading(7)
	b.Unit = "CNY"
	s := summarizeUpstreamBalances([]upstreamBalanceReading{a, b}, 0)
	require.Nil(t, s.Balance)
	require.NotEmpty(t, s.Error)
}

func TestUpstreamBalanceMonitoringPostgresBulkPreservesSourcesAndRollsBack(t *testing.T) {
	h, router := toolsPostgresFixture(t)
	_, err := h.db.Exec(`ALTER TABLE accounts ADD COLUMN proxy_id bigint;
	INSERT INTO accounts(id,name,platform,type,credentials) VALUES
	 (5,'A','openai','apikey','{"base_url":"https://balance-a.example","api_key":"test-only-a"}'),
	 (6,'B','anthropic','apikey','{"base_url":"https://balance-b.example","api_key":"test-only-b"}');`)
	require.NoError(t, err)
	rawMigration, err := migrations.FS.ReadFile("260_workspace_upstream_balances.sql")
	require.NoError(t, err)
	_, err = h.db.Exec(string(rawMigration))
	require.NoError(t, err)
	_, records, err := h.prepareUpstreamBalances(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 2)
	_, err = h.db.Exec(`UPDATE workspace_upstream_balances SET secret_blob='encrypted-test-only',config=config || '{"preferred_account_id":5,"threshold":99}'::jsonb WHERE id=$1`, records[0].ID)
	require.NoError(t, err)
	router.PUT("/monitoring", h.saveUpstreamBalanceMonitoring)
	payload := map[string]any{"all": true, "monitor_enabled": true, "interval_minutes": 15, "threshold": 10, "recipients": []string{"ADMIN@example.test", "admin@example.test"}}
	status, reply := toolsRequest(t, router, "PUT", "/monitoring", payload)
	require.Equal(t, 200, status, reply)
	require.Equal(t, float64(2), reply["data"].(map[string]any)["affected"])
	var count int
	require.NoError(t, h.db.QueryRow(`SELECT COUNT(*) FROM workspace_upstream_balances WHERE config @> '{"monitor_enabled":true,"interval_minutes":15,"threshold":10,"recipients":["admin@example.test"]}'::jsonb`).Scan(&count))
	require.Equal(t, 2, count)
	var secret string
	var preferred int64
	require.NoError(t, h.db.QueryRow(`SELECT secret_blob,(config->>'preferred_account_id')::bigint FROM workspace_upstream_balances WHERE id=$1`, records[0].ID).Scan(&secret, &preferred))
	require.Equal(t, "encrypted-test-only", secret)
	require.Equal(t, int64(5), preferred)
	// 重试相同配置不清空已发送记录，防止持续低余额时重复通知。
	_, err = h.db.Exec(`UPDATE workspace_upstream_balances SET alert='{"low":true,"recipients_sent":["admin@example.test"]}'`)
	require.NoError(t, err)
	status, reply = toolsRequest(t, router, "PUT", "/monitoring", payload)
	require.Equal(t, 200, status, reply)
	require.Equal(t, float64(0), reply["data"].(map[string]any)["affected"])
	require.NoError(t, h.db.QueryRow(`SELECT COUNT(*) FROM workspace_upstream_balances WHERE alert->>'low'='true'`).Scan(&count))
	require.Equal(t, 2, count)
	delete(payload, "all")
	payload["ids"] = []string{records[0].ID}
	payload["threshold"] = 3
	status, reply = toolsRequest(t, router, "PUT", "/monitoring", payload)
	require.Equal(t, 200, status, reply)
	require.Equal(t, float64(1), reply["data"].(map[string]any)["affected"])
	var stored upstreamBalanceMonitoring
	require.NoError(t, h.getRuntime(context.Background(), "upstream_balance_monitoring", &stored))
	require.Equal(t, float64(3), stored.Threshold)
	_, err = h.db.Exec(`CREATE FUNCTION reject_monitor_defaults() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'test-only rollback'; END $$ LANGUAGE plpgsql;
	CREATE TRIGGER reject_monitor_defaults BEFORE INSERT OR UPDATE ON workspace_runtime FOR EACH ROW EXECUTE FUNCTION reject_monitor_defaults()`)
	require.NoError(t, err)
	payload["threshold"] = 1
	status, _ = toolsRequest(t, router, "PUT", "/monitoring", payload)
	require.Equal(t, 500, status)
	var raw []byte
	require.NoError(t, h.db.QueryRow(`SELECT config FROM workspace_upstream_balances WHERE id=$1`, records[0].ID).Scan(&raw))
	var cfg upstreamBalanceConfig
	require.NoError(t, json.Unmarshal(raw, &cfg))
	require.Equal(t, float64(3), cfg.Threshold)
}

func TestUpstreamBalanceScopedOperationsPostgres(t *testing.T) {
	h, router := toolsPostgresFixture(t)
	_, err := h.db.Exec(`ALTER TABLE accounts ADD COLUMN proxy_id bigint;
	INSERT INTO accounts(id,name,platform,type,credentials) VALUES
	 (5,'A','openai','apikey','{"base_url":"https://balance-a.example","api_key":"test-only-a"}'),
	 (6,'B','anthropic','apikey','{"base_url":"https://balance-b.example","api_key":"test-only-b"}');`)
	require.NoError(t, err)
	rawMigration, err := migrations.FS.ReadFile("260_workspace_upstream_balances.sql")
	require.NoError(t, err)
	_, err = h.db.Exec(string(rawMigration))
	require.NoError(t, err)
	_, records, err := h.prepareUpstreamBalances(context.Background())
	require.NoError(t, err)
	require.Len(t, records, 2)
	id := records[0].ID
	router.PUT("/monitor/:id", h.toggleUpstreamBalanceMonitoring)
	router.POST("/balance", h.refreshUpstreamBalances)
	_, err = h.db.Exec(`UPDATE workspace_upstream_balances SET config=config || '{"threshold":8,"recipients":["ops@example.test"]}'::jsonb,snapshot='{"balance":9}' WHERE id=$1`, id)
	require.NoError(t, err)
	status, reply := toolsRequest(t, router, "PUT", "/monitor/"+id, map[string]any{"monitor_enabled": true})
	require.Equal(t, 200, status, reply)
	var saved bool
	require.NoError(t, h.db.QueryRow(`SELECT config @> '{"threshold":8,"recipients":["ops@example.test"],"monitor_enabled":true}' AND snapshot->>'balance'='9' FROM workspace_upstream_balances WHERE id=$1`, id).Scan(&saved))
	require.True(t, saved)
	router.PUT("/provider/:id", h.saveUpstreamBalance)
	cfg := records[0].Config
	cfg.MonitorEnabled, cfg.Threshold, cfg.Recipients = true, 8, []string{"ops@example.test"}
	status, _ = toolsRequest(t, router, "PUT", "/provider/"+id, map[string]any{"name": "Renamed", "config": cfg})
	require.Equal(t, 200, status)
	require.NoError(t, h.db.QueryRow(`SELECT name='Renamed' AND snapshot->>'balance'='9' FROM workspace_upstream_balances WHERE id=$1`, id).Scan(&saved))
	require.True(t, saved)
	cfg.Kind = "newapi"
	status, _ = toolsRequest(t, router, "PUT", "/provider/"+id, map[string]any{"name": "Renamed", "config": cfg})
	require.Equal(t, 200, status)
	require.NoError(t, h.db.QueryRow(`SELECT snapshot='{}'::jsonb FROM workspace_upstream_balances WHERE id=$1`, id).Scan(&saved))
	require.True(t, saved)
	status, _ = toolsRequest(t, router, "POST", "/balance", map[string]any{"ids": []string{id, "missing"}})
	require.Equal(t, 404, status)
	var queued int
	require.NoError(t, h.db.QueryRow(`SELECT count(*) FROM workspace_upstream_balances WHERE refresh_requested`).Scan(&queued))
	require.Zero(t, queued)
	status, reply = toolsRequest(t, router, "POST", "/balance", map[string]any{"ids": []string{id, id}})
	require.Equal(t, 202, status, reply)
	require.Equal(t, float64(1), reply["data"].(map[string]any)["queued"])
	var matched bool
	require.NoError(t, h.db.QueryRow(`SELECT bool_and(refresh_requested=(id=$1)) FROM workspace_upstream_balances`, id).Scan(&matched))
	require.True(t, matched)
}

func TestBalanceDefaultsPartialUpdateAndHistory(t *testing.T) {
	h, r := toolsPostgresFixture(t)
	raw, err := migrations.FS.ReadFile("260_workspace_upstream_balances.sql")
	require.NoError(t, err)
	_, err = h.db.Exec(string(raw))
	require.NoError(t, err)
	_, err = h.db.Exec(`ALTER TABLE accounts ADD COLUMN proxy_id bigint;
 INSERT INTO accounts(id,name,platform,type,credentials) VALUES (19,'First','openai','apikey','{"base_url":"https://one.example","api_key":"test"}');`)
	require.NoError(t, err)
	r.PUT("/defaults", h.saveUpstreamBalanceDefaults)
	r.PATCH("/patch", h.patchUpstreamMonitoring)
	code, data := toolsRequest(t, r, "PUT", "/defaults", map[string]any{"monitor_enabled": true, "interval_minutes": 45, "threshold": 10, "thresholds": map[string]any{"CNY": 50}, "recipients": []string{"ops@example.test"}, "first_check": true})
	require.Equal(t, 200, code, data)
	_, err = h.db.Exec(`INSERT INTO accounts(id,name,platform,type,credentials) VALUES (20,'Second','openai','apikey','{"base_url":"https://two.example","api_key":"test"}')`)
	require.NoError(t, err)
	ctx := context.Background()
	_, records, err := h.prepareUpstreamBalances(ctx)
	require.NoError(t, err)
	require.Len(t, records, 2)
	require.False(t, records[0].Config.MonitorEnabled)
	require.False(t, records[0].Queued)
	require.True(t, records[1].Config.MonitorEnabled)
	require.True(t, records[1].Queued)
	require.Equal(t, 50.0, records[1].Config.thresholdFor("CNY"))
	ids := []string{records[1].ID}
	code, data = toolsRequest(t, r, "PATCH", "/patch", map[string]any{"ids": ids, "interval_minutes": 60, "thresholds": map[string]any{"USD": 0}})
	require.Equal(t, 200, code, data)
	_, records, err = h.prepareUpstreamBalances(ctx)
	require.NoError(t, err)
	require.Equal(t, 60, records[1].Config.IntervalMinutes)
	require.True(t, records[1].Config.MonitorEnabled)
	require.Equal(t, []string{"ops@example.test"}, records[1].Config.Recipients)
	require.Equal(t, 0.0, records[1].Config.thresholdFor("USD"))
	require.Equal(t, 50.0, records[1].Config.thresholdFor("CNY"))
	code, _ = toolsRequest(t, r, "PATCH", "/patch", map[string]any{"ids": ids, "interval_minutes": 0})
	require.Equal(t, 400, code)
	code, _ = toolsRequest(t, r, "PATCH", "/patch", map[string]any{"ids": []string{}, "monitor_enabled": false})
	require.Equal(t, 400, code)
	value := 2.3
	old := upstreamBalanceSnapshot{Balance: &value, Scope: "wallet", Unit: "USD"}
	failed := upstreamBalanceSnapshot{Error: "timeout", Readings: []upstreamBalanceReading{{Error: "timeout"}}}
	now := time.Now().UTC()
	failed.keepLastValid(old, &now)
	failed.keepLastValid(failed, &now)
	snapshot, err := json.Marshal(failed)
	require.NoError(t, err)
	_, err = h.db.Exec(`UPDATE workspace_upstream_balances SET snapshot=$1 WHERE id=$2`, string(snapshot), ids[0])
	require.NoError(t, err)
	_, records, err = h.prepareUpstreamBalances(ctx)
	require.NoError(t, err)
	require.Nil(t, records[1].Snapshot.Balance)
	require.NotNil(t, records[1].Snapshot.LastValid)
	require.Equal(t, value, *records[1].Snapshot.LastValid.Balance)
	require.False(t, records[1].Alert.Low)
}

func TestBalancePriorityAndWalletOwners(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	scheduled := upstreamBalanceRecord{ID: "scheduled", Config: upstreamBalanceConfig{MonitorEnabled: true}, NextCheckAt: &past}
	manual := upstreamBalanceRecord{ID: "manual", Queued: true, NextCheckAt: &future}
	blocked := upstreamBalanceRecord{ID: "blocked", Queued: true, leaseUntil: &future}
	queue := pendingUpstreamBalances([]upstreamBalanceRecord{blocked, scheduled, manual}, now)
	require.Len(t, queue, 2)
	require.Equal(t, "manual", queue[0].ID)
	reading, err := parseSubUpstreamBalance(map[string]any{"user_id": "27", "balance": 42.0})
	require.NoError(t, err)
	require.Equal(t, int64(27), reading.WalletUserID)
	reading, err = parseNewAPITokenBalance(map[string]any{"user_id": 38.0, "user_quota": map[string]any{"total_available": 1.0}}, map[string]any{"quota_per_unit": 1.0})
	require.NoError(t, err)
	require.Equal(t, int64(38), reading.WalletUserID)
}
