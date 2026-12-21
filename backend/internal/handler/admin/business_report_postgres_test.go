package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/adminaccess"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type businessReportSettings struct {
	service.SettingRepository
	rate string
}

func (s *businessReportSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingBalanceRechargeMult: s.rate}, nil
}

func newBusinessReportFixture(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("IKUN_BUSINESS_REPORT_TEST_DSN")
	if dsn == "" {
		t.Skip("需要本地经营报表 PostgreSQL 测试库")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = base.Close() })
	var database string
	require.NoError(t, base.QueryRow("SELECT current_database()").Scan(&database))
	require.Contains(t, []string{"ikun_business_fixture", "ikun_billing_preview_20261209"}, database)
	schema := "business_report_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE accounts(id bigint PRIMARY KEY, name text, platform text, type text, credentials jsonb,
			extra jsonb, parent_account_id bigint, status text DEFAULT 'active', deleted_at timestamptz);
		CREATE TABLE users(id bigint PRIMARY KEY, email text NOT NULL, username text NOT NULL DEFAULT '', deleted_at timestamptz);
		CREATE TABLE api_keys(id bigint PRIMARY KEY, user_id bigint, team_id bigint, name text,
			key text DEFAULT 'fixture-secret-not-for-display', status text DEFAULT 'active',
			created_at timestamptz DEFAULT NOW()-INTERVAL '4 days', deleted_at timestamptz);
		CREATE TABLE proxies(id bigint PRIMARY KEY, name text, deleted_at timestamptz);
		CREATE TABLE usage_logs(created_at timestamptz, user_id bigint, api_key_id bigint, account_id bigint,
			actual_cost numeric, total_cost numeric, account_stats_cost numeric, account_rate_multiplier numeric);
		INSERT INTO accounts(id, name, platform, type, credentials, extra, parent_account_id) VALUES
			(1,'OAuth','openai','oauth','{"email":" A@Example.test  "}','{}',NULL),
			(2,'重复导入','openai','oauth','{}','{"email":"a@example.test"}',NULL),
			(3,'上游代理商','anthropic','apikey','{"email":"a@example.test"}','{}',NULL),
			(4,'缺少邮箱','openai','oauth','{}','{}',NULL),
			(5,'OAuth B','openai','oauth','{"email":"b@example.test"}','{}',NULL),
			(6,'影子账号','openai','oauth','{}','{}',1);
		INSERT INTO users(id,email,username,deleted_at) VALUES
			(9,'admin@example.test','admin',NULL),(10,'member@example.test','member-fixture',NULL),(11,'deleted@example.test','',NOW());
		INSERT INTO api_keys(id,user_id,team_id,name) VALUES
			(10,9,NULL,'业务 Key'),(11,9,NULL,'自用 Key'),(12,10,NULL,'private-demo'),(13,9,1,'团队 Key'),
			(14,10,NULL,'public-demo'),(15,11,NULL,'已删除用户 Key');
		INSERT INTO proxies(id,name) VALUES (20,'本地测试代理');
	`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../../migrations/313_business_report_costs.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db
}

func TestBusinessReportPostgres(t *testing.T) {
	db := newBusinessReportFixture(t)
	ctx := context.Background()
	cfg := &businessReportSettings{rate: "0.5"}
	h := NewBusinessReportHandler(db, service.NewPaymentConfigService(nil, cfg, nil))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 9})
		if c.GetHeader("X-Fixture-Restricted") == "1" {
			c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
		}
	})
	router.Use(h.RequireAdmin)
	router.GET("/overview", h.Overview)
	router.GET("/accounts", h.AccountCosts)
	router.GET("/costs", h.ListCosts)
	router.POST("/costs", h.CreateOperatingExpense)
	router.POST("/costs/:id/void", h.VoidCost)
	router.GET("/costs/:id/history", h.CostHistory)
	router.GET("/keys", h.SelfUseKeys)
	router.PUT("/keys", h.UpdateSelfUseKeys)
	request := func(method, path, body string, restricted bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if restricted {
			req.Header.Set("X-Fixture-Restricted", "1")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	readData := func(rec *httptest.ResponseRecorder, out any) {
		t.Helper()
		require.Equal(t, 200, rec.Code, rec.Body.String())
		var result struct{ Data json.RawMessage }
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		require.NoError(t, json.Unmarshal(result.Data, out))
	}

	day := time.Now().UTC().Format(businessDateLayout)
	draft := businessCostInput{Amount: "10.000001", Currency: "CNY", OccurredAt: day}
	result, err := h.saveAccountPurchases(ctx, 9, draft, []int64{1, 2, 3, 4, 5}, nil)
	require.NoError(t, err)
	require.Equal(t, accountPurchaseResult{Created: 2, Missing: 1}, result)
	var source, credits string
	require.NoError(t, db.QueryRow(`SELECT SUM(source_amount)::text, SUM(credit_amount)::text FROM business_cost_entries`).Scan(&source, &credits))
	require.Equal(t, "10.000001", source)
	require.Equal(t, "5.000001", credits)
	repeat, err := h.saveAccountPurchases(ctx, 9, draft, nil, []string{"A@example.test", " b@example.test "})
	require.NoError(t, err)
	require.Equal(t, 2, repeat.Skipped)
	require.Zero(t, repeat.Created)

	proxy, err := h.saveProxyPurchase(ctx, 20, 9, businessCostInput{Amount: "8", Currency: "CNY", OccurredAt: day})
	require.NoError(t, err)
	require.Equal(t, float64(4), proxy.Credits)
	cfg.rate = "2"
	proxy, err = h.saveProxyPurchase(ctx, 20, 9, businessCostInput{Amount: "12", Currency: "CNY", OccurredAt: day})
	require.NoError(t, err)
	require.Equal(t, float64(6), proxy.Credits)
	var revisions []json.RawMessage
	readData(request("GET", "/costs/"+strconv.FormatInt(proxy.ID, 10)+"/history", "", false), &revisions)
	require.Len(t, revisions, 1)

	expense := request("POST", "/costs", `{"amount":"4","currency":"CREDIT","category":"tax","occurred_at":"`+day+`","description":"测试税费"}`, false)
	var tax businessCostRecord
	readData(expense, &tax)
	var keyPage struct {
		Items []businessSelfUseKey
		Total int
	}
	keys := request("GET", "/keys?search=MEMBER%40EXAMPLE.TEST&page_size=1&page=2", "", false)
	readData(keys, &keyPage)
	require.Equal(t, 2, keyPage.Total)
	require.Len(t, keyPage.Items, 1)
	require.Equal(t, int64(12), keyPage.Items[0].ID)
	require.Equal(t, "member@example.test", keyPage.Items[0].OwnerEmail)
	require.NotContains(t, keys.Body.String(), "fixture-secret-not-for-display")
	readData(request("GET", "/keys?search=member-fixture", "", false), &keyPage)
	require.Equal(t, 2, keyPage.Total)
	readData(request("GET", "/keys?search=private-demo", "", false), &keyPage)
	require.Equal(t, 1, keyPage.Total)
	require.Equal(t, 403, request("PUT", "/keys", `{"key_ids":[11,12,13],"self_use":true}`, false).Code)
	require.Equal(t, 403, request("PUT", "/keys", `{"key_ids":[15],"self_use":true}`, false).Code)
	require.Equal(t, 403, request("GET", "/keys", "", true).Code)
	require.Equal(t, 403, request("PUT", "/keys", `{"key_ids":[12],"self_use":true}`, true).Code)
	require.Equal(t, 403, request("GET", "/overview", "", true).Code)
	readData(request("GET", "/keys?state=self_use", "", false), &keyPage)
	require.Zero(t, keyPage.Total)
	keyDate := time.Now().UTC().AddDate(0, 0, -1).Format(businessDateLayout)
	var keyUpdate struct{ Updated int }
	readData(request("PUT", "/keys", `{"key_ids":[11,12],"self_use":true,"effective_at":"`+keyDate+`","timezone":"UTC"}`, false), &keyUpdate)
	require.Equal(t, 2, keyUpdate.Updated)
	readData(request("PUT", "/keys", `{"key_ids":[12],"self_use":true}`, false), &keyUpdate)
	require.Zero(t, keyUpdate.Updated)
	readData(request("GET", "/keys?state=self_use&search=member-fixture", "", false), &keyPage)
	require.Equal(t, 1, keyPage.Total)
	require.Equal(t, int64(12), keyPage.Items[0].ID)
	var owner, actor int64
	require.NoError(t, db.QueryRow(`SELECT owner_user_id, changed_by FROM business_self_use_api_keys WHERE api_key_id=12`).Scan(&owner, &actor))
	require.Equal(t, int64(10), owner)
	require.Equal(t, int64(9), actor)

	_, err = db.Exec(`
		INSERT INTO usage_logs VALUES
			(NOW()-INTERVAL '5 minutes',9,10,1,12,2,NULL,10),
			(NOW()-INTERVAL '5 minutes',9,10,2,3,2,NULL,10),
			(NOW()-INTERVAL '5 minutes',9,10,6,2,2,NULL,10),
			(NOW()-INTERVAL '5 minutes',9,10,3,5,8,2,0.5),
			(NOW()-INTERVAL '5 minutes',9,11,3,100,14,NULL,0.25),
			(NOW()-INTERVAL '5 minutes',10,12,3,21,4,NULL,0.5),
			(NOW()-INTERVAL '5 minutes',10,14,3,6,2,NULL,1);
		UPDATE accounts SET credentials='{"email":"new@example.test"}' WHERE id=1;
		INSERT INTO usage_logs VALUES (clock_timestamp(),9,10,1,7,4,NULL,1.5);
		UPDATE accounts SET deleted_at=NOW() WHERE id IN (1,2,5);
		UPDATE proxies SET deleted_at=NOW() WHERE id=20;
		UPDATE api_keys SET deleted_at=NOW() WHERE id=11;
	`)
	require.NoError(t, err)
	readData(request("PUT", "/keys", `{"key_ids":[12],"self_use":false}`, false), &keyUpdate)
	require.Equal(t, 1, keyUpdate.Updated)
	readData(request("GET", "/keys?state=revenue&search=private-demo", "", false), &keyPage)
	require.Equal(t, 1, keyPage.Total)
	require.False(t, keyPage.Items[0].SelfUse)
	_, err = db.Exec(`INSERT INTO usage_logs VALUES (clock_timestamp(),10,12,3,9,2,NULL,1)`)
	require.NoError(t, err)
	var totals map[string]float64
	raw := request("GET", "/overview?timezone=Asia%2FSingapore", "", false)
	var report map[string]json.RawMessage
	readData(raw, &report)
	totals = make(map[string]float64)
	for _, key := range []string{"revenue", "usage_cost", "account_purchase_cost", "proxy_purchase_cost", "operating_cost", "total_cost", "profit", "self_use_cost"} {
		var value float64
		require.NoError(t, json.Unmarshal(report[key], &value))
		totals[key] = value
	}
	require.Equal(t, map[string]float64{"revenue": 44, "usage_cost": 16.5, "account_purchase_cost": 5.000001,
		"proxy_purchase_cost": 6, "operating_cost": 4, "total_cost": 31.500001, "profit": 12.499999, "self_use_cost": 5.5}, totals)
	var listed struct {
		Items   []struct{ Email, Status string }
		NoEmail int `json:"no_email"`
	}
	readData(request("GET", "/accounts?state=recorded", "", false), &listed)
	require.Len(t, listed.Items, 2)
	require.Equal(t, "deleted", listed.Items[0].Status)
	require.Equal(t, 1, listed.NoEmail)
	require.Equal(t, 200, request("POST", "/costs/"+strconv.FormatInt(tax.ID, 10)+"/void", `{"reason":"更正重复记账"}`, false).Code)
	var voided int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM business_cost_entries WHERE id=$1 AND voided_at IS NOT NULL", tax.ID).Scan(&voided))
	require.Equal(t, 1, voided)
}
