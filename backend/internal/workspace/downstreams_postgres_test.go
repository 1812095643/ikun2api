package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/adminaccess"
	"github.com/MACOS-DO/sub4api/internal/repository"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func downstreamFixture(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("IKUN_BUSINESS_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated ikun_business_fixture PostgreSQL required")
	}
	base, e := sql.Open("postgres", dsn)
	require.NoError(t, e)
	var name string
	require.NoError(t, base.QueryRow(`SELECT current_database()`).Scan(&name))
	require.Equal(t, "ikun_business_fixture", name)
	schema := "downstream_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, e = base.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, e)
	db, e := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, e)
	t.Cleanup(func() { db.Close(); base.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); base.Close() })
	_, e = db.Exec(`CREATE TABLE users(id bigint PRIMARY KEY,role text DEFAULT 'user',email text,username text DEFAULT '',status text DEFAULT 'active',balance numeric DEFAULT 0,updated_at timestamptz DEFAULT now(),deleted_at timestamptz);
 CREATE TABLE groups(id bigint PRIMARY KEY,name text,deleted_at timestamptz,platform text DEFAULT 'openai',rate_multiplier numeric DEFAULT 1);
 CREATE TABLE user_group_rate_multipliers(user_id bigint,group_id bigint,rate_multiplier numeric(10,4),rpm_override integer,created_at timestamptz,updated_at timestamptz,PRIMARY KEY(user_id,group_id));
 CREATE TABLE redeem_codes(id bigint PRIMARY KEY,credit_source text DEFAULT 'legacy');CREATE TABLE channel_model_pricing(id bigint PRIMARY KEY);
 CREATE TABLE usage_logs(user_id bigint,group_id bigint,model text,inbound_endpoint text,input_tokens integer DEFAULT 0,output_tokens integer DEFAULT 0,cache_creation_tokens integer DEFAULT 0,cache_read_tokens integer DEFAULT 0,actual_cost numeric,created_at timestamptz DEFAULT NOW());
 INSERT INTO users(id,email,balance) VALUES(1,'admin@example.invalid',0),(8,'reseller@example.invalid',40),(9,'regular@example.invalid',20);
 INSERT INTO groups(id,name,deleted_at,platform,rate_multiplier) VALUES(10,'Claude',NULL,'anthropic',1),(11,'GPT',NULL,'openai',0.8);
 INSERT INTO user_group_rate_multipliers VALUES(8,10,0.8,25,NOW(),NOW()),(8,11,0.9,12,NOW(),NOW());`)
	require.NoError(t, e)
	migration, e := os.ReadFile("../../migrations/272_admin_receivables_downstreams.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(migration))
	require.NoError(t, e)
	manualMigration, e := os.ReadFile("../../migrations/275_manual_receivable_entries.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(manualMigration))
	require.NoError(t, e)
	purchaseMigration, e := os.ReadFile("../../migrations/277_downstream_recharge_only.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(purchaseMigration))
	require.NoError(t, e)
	pricingMigration, e := os.ReadFile("../../migrations/308_downstream_pricing_rules.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(pricingMigration))
	require.NoError(t, e)
	overrides, e := os.ReadFile("../../migrations/309_downstream_tier_overrides.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(overrides))
	require.NoError(t, e)
	return db
}
func TestDownstreamPostgresGroupPricingAndAtomicBatch(t *testing.T) {
	db := downstreamFixture(t)
	h := &Handler{db: db}
	ctx := context.Background()
	enable := true
	req := downstreamApply{UserIDs: []int64{8}, IsDownstream: &enable, Key: uuid.NewString()}
	require.NoError(t, normalizeDownstreamApply(&req))
	n, e := h.applyDownstream(ctx, 1, req)
	require.NoError(t, e)
	require.Equal(t, 1, n)
	var rate string
	var rpm int
	require.NoError(t, db.QueryRow(`SELECT rate_multiplier::text,rpm_override FROM user_group_rate_multipliers WHERE user_id=8 AND group_id=10`).Scan(&rate, &rpm))
	require.Equal(t, "0.8000", rate)
	require.Equal(t, 25, rpm)
	// Updating one group preserves other group overrides and RPM limits.
	req.Key = uuid.NewString()
	req.IsDownstream = nil
	newRate := 0.4321
	req.GroupRates = map[int64]*float64{10: &newRate}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := h.applyDownstream(ctx, 1, req); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	require.NoError(t, db.QueryRow(`SELECT rate_multiplier::text,rpm_override FROM user_group_rate_multipliers WHERE user_id=8 AND group_id=10`).Scan(&rate, &rpm))
	require.Equal(t, "0.4321", rate)
	require.Equal(t, 25, rpm)
	require.NoError(t, db.QueryRow(`SELECT rate_multiplier::text,rpm_override FROM user_group_rate_multipliers WHERE user_id=8 AND group_id=11`).Scan(&rate, &rpm))
	require.Equal(t, "0.9000", rate)
	require.Equal(t, 12, rpm)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM admin_downstream_operations`).Scan(&count))
	require.Equal(t, 2, count)
	// A retry with the same operation id and different content is rejected.
	changed := req
	changed.UserIDs = []int64{9}
	_, e = h.applyDownstream(ctx, 1, changed)
	require.Error(t, e)
	// One invalid member must roll back the entire batch.
	value := 0.2
	invalid := downstreamApply{UserIDs: []int64{8, 9}, GroupRates: map[int64]*float64{10: &value}, Key: uuid.NewString()}
	_, e = h.applyDownstream(ctx, 1, invalid)
	require.Error(t, e)
	require.NoError(t, db.QueryRow(`SELECT rate_multiplier::text FROM user_group_rate_multipliers WHERE user_id=8 AND group_id=10`).Scan(&rate))
	require.Equal(t, "0.4321", rate)
	// Restore the default rate without losing the RPM override.
	clear := downstreamApply{UserIDs: []int64{8}, GroupRates: map[int64]*float64{10: nil}, Key: uuid.NewString()}
	_, e = h.applyDownstream(ctx, 1, clear)
	require.NoError(t, e)
	var isNull bool
	require.NoError(t, db.QueryRow(`SELECT rate_multiplier IS NULL,rpm_override FROM user_group_rate_multipliers WHERE user_id=8 AND group_id=10`).Scan(&isNull, &rpm))
	require.True(t, isNull)
	require.Equal(t, 25, rpm)
	disable := false
	_, e = h.applyDownstream(ctx, 1, downstreamApply{UserIDs: []int64{8}, IsDownstream: &disable, Key: uuid.NewString()})
	require.NoError(t, e)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM user_group_rate_multipliers WHERE user_id=8`).Scan(&count))
	require.Equal(t, 2, count)
}
func TestDownstreamPostgresQueriesScopeStatisticsAndReceivables(t *testing.T) {
	db := downstreamFixture(t)
	h := &Handler{db: db}
	_, e := db.Exec(`UPDATE users SET is_downstream=TRUE WHERE id=8;
 INSERT INTO usage_logs(user_id,group_id,model,input_tokens,output_tokens,actual_cost) VALUES(8,10,'claude-fixture',120,30,1.25),(9,10,'claude-fixture',900,100,99);
 INSERT INTO usage_logs(user_id,group_id,model,actual_cost,created_at) VALUES(8,10,'old-model',50,NOW()-INTERVAL '40 days');
 INSERT INTO redeem_codes(id) VALUES(1);
 INSERT INTO admin_receivable_entries(user_id,kind,amount,outstanding_after,credit_record_id,actor_id,operation_key) VALUES(8,'credit',10,10,1,1,'11111111-1111-4111-8111-111111111111');`)
	require.NoError(t, e)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h.registerBusinessAdmin(r.Group("/admin/workspace"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/workspace/downstreams", nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	var payload struct {
		Data struct {
			Items []downstreamUser `json:"items"`
			Total int              `json:"total"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, 1, payload.Data.Total)
	require.Len(t, payload.Data.Items, 1)
	require.Equal(t, int64(1), payload.Data.Items[0].Requests)
	require.Equal(t, "1.25", payload.Data.Items[0].Cost)
	require.Equal(t, int64(150), payload.Data.Items[0].Tokens)
	_, e = db.Exec(`INSERT INTO admin_receivable_entries(user_id,kind,amount,outstanding_after,actor_id,operation_key) VALUES(8,'manual_credit',3.125,13.125,1,'22222222-2222-4222-8222-222222222222')`)
	require.NoError(t, e)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/workspace/downstreams", nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"outstanding":"13.12500000"`)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/workspace/receivables", nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "reseller@example.invalid")
	require.NotContains(t, w.Body.String(), "regular@example.invalid")
	require.Contains(t, w.Body.String(), `"credited":"13.12500000"`)
	// Existing debts remain visible after the user is deleted.
	_, e = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=8`)
	require.NoError(t, e)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/workspace/receivables", nil))
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"deleted":true`)
}
func TestDownstreamPostgresSortBeforePaginationAndBulkPurchasePolicy(t *testing.T) {
	db := downstreamFixture(t)
	h := &Handler{db: db}
	_, err := db.Exec(`UPDATE users SET is_downstream=TRUE WHERE id IN (8,9);
    INSERT INTO users(id,email,balance,is_downstream) VALUES(10,'third@example.test',100,TRUE),(11,'unused@example.test',0,TRUE);
    INSERT INTO usage_logs(user_id,actual_cost) VALUES(8,2),(9,10),(10,1)`)
	require.NoError(t, err)
	router := gin.New()
	router.GET("/downstreams", h.listDownstreams)
	for _, tc := range []struct {
		query string
		id    int64
	}{
		{"sort_by=cost&sort_order=desc&page_size=1", 9},
		{"sort_by=cost&sort_order=desc&page_size=1&page=2", 8},
		{"sort_by=balance&sort_order=desc&page_size=1", 10},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "/downstreams?"+tc.query, nil))
		require.Equal(t, 200, response.Code, response.Body.String())
		var payload struct {
			Data struct {
				Items []downstreamUser `json:"items"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
		require.Len(t, payload.Data.Items, 1)
		require.Equal(t, tc.id, payload.Data.Items[0].ID)
	}
	enabled := true
	req := downstreamApply{UserIDs: []int64{8, 9}, RechargeOnly: &enabled, Key: uuid.NewString()}
	require.NoError(t, normalizeDownstreamApply(&req))
	affected, err := h.applyDownstream(context.Background(), 1, req)
	require.NoError(t, err)
	require.Equal(t, 2, affected)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM users WHERE downstream_recharge_only`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestBusinessAdminRejectsRestrictedAdminKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(adminaccess.WithPrincipal(c.Request.Context(), &adminaccess.Principal{}))
	})
	h := &Handler{}
	h.registerBusinessAdmin(r.Group("/admin/workspace"))
	for _, path := range []string{"/admin/workspace/receivables", "/admin/workspace/downstreams", "/admin/workspace/downstreams/8/usage"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 403, w.Code)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/admin/workspace/receivables/8/credits", strings.NewReader(`{"amount":"10"}`)))
	require.Equal(t, 403, w.Code)
}
func TestDownstreamValidationRejectsSilentPriceRounding(t *testing.T) {
	require.False(t, validDownstreamRate(0.12345))
	require.False(t, validDownstreamRate(1e-100))
	require.False(t, validDownstreamRate(0.123400000001))
	require.True(t, validDownstreamRate(0.1234))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/?from=2026-01-01T00:00:00Z&to=2025-01-01T00:00:00Z", nil)
	_, _, e := downstreamRange(c)
	require.Error(t, e)
}

func TestDownstreamTierRatesUseOnboardingBaselineAndManualOverrides(t *testing.T) {
	db := downstreamFixture(t)
	_, err := db.Exec(`
		INSERT INTO downstream_group_rate_defaults(group_id, rate_multiplier) VALUES(10,0.9),(11,0.7);
		INSERT INTO downstream_rate_tiers(name,spend_threshold,discount_percent,sort_order) VALUES
		('Silver',1,95,0),('Gold',10,80,1);
		INSERT INTO usage_logs(user_id,actual_cost) VALUES(9,5);`)
	require.NoError(t, err)
	h := &Handler{db: db}
	enable := true
	_, err = h.applyDownstream(context.Background(), 1, downstreamApply{UserIDs: []int64{9}, IsDownstream: &enable, Key: uuid.NewString()})
	require.NoError(t, err)

	rateRepo := repository.NewUserGroupRateRepository(db)
	rate, err := rateRepo.GetByUserAndGroup(context.Background(), 9, 10)
	require.NoError(t, err)
	require.NotNil(t, rate)
	require.InDelta(t, 0.855, *rate, 0.00001)

	_, err = db.Exec(`INSERT INTO usage_logs(user_id,actual_cost) VALUES(9,10)`)
	require.NoError(t, err)
	rate, err = rateRepo.GetByUserAndGroup(context.Background(), 9, 10)
	require.NoError(t, err)
	require.NotNil(t, rate)
	require.InDelta(t, 0.72, *rate, 0.00001)

	manual := 0.3333
	_, err = h.applyDownstream(context.Background(), 1, downstreamApply{UserIDs: []int64{9}, GroupRates: map[int64]*float64{10: &manual}, Key: uuid.NewString()})
	require.NoError(t, err)
	rate, err = rateRepo.GetByUserAndGroup(context.Background(), 9, 10)
	require.NoError(t, err)
	require.NotNil(t, rate)
	require.InDelta(t, manual, *rate, 0.00001)
}

func TestNormalizeDownstreamPricingValidatesTierProgression(t *testing.T) {
	req := downstreamPricingUpdate{Tiers: []downstreamPricingTier{
		{Name: "Gold", SpendThreshold: 100, DiscountPercent: 80},
		{Name: "Silver", SpendThreshold: 10, DiscountPercent: 95},
	}}
	require.NoError(t, normalizeDownstreamPricing(&req))
	require.Equal(t, "Silver", req.Tiers[0].Name)
	require.Equal(t, "Gold", req.Tiers[1].Name)

	invalid := downstreamPricingUpdate{Tiers: []downstreamPricingTier{
		{Name: "Silver", SpendThreshold: 10, DiscountPercent: 80},
		{Name: "Gold", SpendThreshold: 100, DiscountPercent: 95},
	}}
	require.Error(t, normalizeDownstreamPricing(&invalid))
}

func TestDownstreamUserManagementSnapshots(t *testing.T) {
	db := downstreamFixture(t)
	_, err := db.Exec(`INSERT INTO downstream_group_rate_defaults(group_id,rate_multiplier) VALUES(10,0.75);
		UPDATE users SET is_downstream=TRUE WHERE id=8;
		INSERT INTO users(id,email,is_downstream) VALUES(12,'new@example.invalid',TRUE);
		UPDATE downstream_group_rate_defaults SET rate_multiplier=0.65 WHERE group_id=10;
		UPDATE users SET is_downstream=TRUE WHERE id=8`)
	require.NoError(t, err)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM downstream_user_group_rate_snapshots WHERE user_id IN (8,12) AND group_id=10 AND base_rate_multiplier=0.75`).Scan(&count))
	require.Equal(t, 2, count)
	_, err = db.Exec(`UPDATE users SET is_downstream=FALSE WHERE id=8`)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM downstream_user_group_rate_snapshots WHERE user_id=8`).Scan(&count))
	require.Zero(t, count)
	_, err = db.Exec(`UPDATE users SET is_downstream=TRUE WHERE id=8`)
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM downstream_user_group_rate_snapshots s JOIN user_group_rate_multipliers m USING(user_id, group_id)
		WHERE user_id=8 AND group_id=10 AND s.base_rate_multiplier=0.65 AND m.rate_multiplier=0.8 AND m.rpm_override=25`).Scan(&count))
	require.Equal(t, 1, count)
}

func TestDownstreamRulesPreviewAndFixedTier(t *testing.T) {
	db := downstreamFixture(t)
	h := &Handler{db: db}
	r := gin.New()
	h.registerBusinessAdmin(r.Group("/admin/workspace"))
	ctx := context.Background()
	request := func(method, path, body string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/admin/workspace/downstreams"+path, strings.NewReader(body)))
		require.Equal(t, code, w.Code, w.Body.String())
		return w.Body.String()
	}
	_, err := db.Exec(`INSERT INTO downstream_rate_tiers(name,spend_threshold,discount_percent) VALUES('Silver',50,95),('Gold',100,90);
	INSERT INTO downstream_group_rate_defaults(group_id,rate_multiplier) VALUES(10,0.7);
	UPDATE users SET status='disabled' WHERE id=8;
	UPDATE users SET role='admin' WHERE id=1;
	INSERT INTO usage_logs(user_id,actual_cost,model,inbound_endpoint) VALUES(9,62,'test','/v1/responses')`)
	require.NoError(t, err)
	var gold int64
	require.NoError(t, db.QueryRow(`SELECT id FROM downstream_rate_tiers WHERE name='Gold'`).Scan(&gold))
	on := true
	apply := func(req downstreamApply) error {
		req.Key = uuid.NewString()
		if err := normalizeDownstreamApply(&req); err != nil {
			return err
		}
		_, err := h.applyDownstream(ctx, 1, req)
		return err
	}
	require.Error(t, apply(downstreamApply{UserIDs: []int64{1, 8}, IsDownstream: &on}))
	require.NoError(t, apply(downstreamApply{UserIDs: []int64{8, 9}, IsDownstream: &on, BaseSource: "group", TierID: &gold}))
	require.Error(t, apply(downstreamApply{UserIDs: []int64{9}, IsDownstream: &on}))
	repo := repository.NewUserGroupRateRepository(db)
	check := func(userID int64, want float64) {
		t.Helper()
		rate, err := repo.GetByUserAndGroup(ctx, userID, 10)
		require.NoError(t, err)
		require.NotNil(t, rate)
		require.InDelta(t, want, *rate, 1e-8)
	}
	check(9, 0.9)
	check(8, 0.8)
	data := request("GET", "?tier_id=2&spend=paid&status=active&page_size=1", "", 200)
	require.Contains(t, data, `"total":1`)
	require.Contains(t, data, `"tier_fixed":true`)
	require.Contains(t, data, `"id":9`)
	require.Contains(t, request("GET", "?spend=unused&page_size=1", "", 200), `"id":8`)
	require.Contains(t, request("GET", "?user_ids=8,9", "", 200), `"total":2`)
	require.Contains(t, request("GET", "/9/usage", "", 200), `"endpoints":["/v1/responses"]`)
	request("GET", "?spend=unknown", "", 400)
	request("GET", "?tier_id=-5", "", 400)
	payload := `{"group_rates":{"10":0.55},"tiers":[{"id":1,"name":"Silver","spend_threshold":50,"discount_percent":95},{"id":2,"name":"Platinum","spend_threshold":200,"discount_percent":80}]}`
	preview := request("POST", "/pricing/preview", payload, 200)
	require.Contains(t, preview, `"tier_changes":2`)
	require.Contains(t, preview, `"price_changes":1`)
	require.Contains(t, preview, `"affected_groups":2`)
	check(9, 0.9)
	request("PUT", "/pricing", payload, 200)
	check(9, 0.8)
	check(8, 0.8)
	request("PUT", "/pricing", `{"tiers":[]}`, 400)
	standard, automatic := int64(0), int64(-1)
	require.NoError(t, apply(downstreamApply{UserIDs: []int64{9}, TierID: &standard}))
	check(9, 1)
	require.NoError(t, apply(downstreamApply{UserIDs: []int64{9}, TierID: &automatic}))
	check(9, 0.95)
	request("PUT", "/pricing", `{"group_rates":{"10":0.5}}`, 400)
	check(9, 0.95)
	require.Contains(t, request("GET", "?user_ids=9", "", 200), `"tier_fixed":false`)
	_, err = db.Exec(`UPDATE users SET is_downstream=false WHERE id=8`)
	require.NoError(t, err)
	require.NoError(t, apply(downstreamApply{UserIDs: []int64{8}, IsDownstream: &on, TierID: &gold, RechargeOnly: &on}))
	require.Contains(t, request("GET", "?user_ids=8", "", 200), `"downstream_recharge_only":true`)
	_, err = db.Exec(`UPDATE users SET deleted_at=NOW() WHERE id=8`)
	require.NoError(t, err)
	request("PUT", "/pricing", `{"tiers":[]}`, 200)
	check(9, 1)
}
