package adminassistant

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAssistantChangeBindsModelFieldsAndServerRevision(t *testing.T) {
	item := service.ModelMetadataItem{Name: "example", Revision: "metadata-v1", Metadata: &service.PlazaModelMetadata{
		Vendor: "原厂商", CatalogContext: 200000, Capabilities: []string{"vision"}, TagsZH: []string{"标签"},
	}}
	card := Review{Tool: "admin_model_metadata_save", Preview: map[string]any{}}
	body := map[string]any{"name": "example", "metadata": map[string]any{"vendor": "新厂商", "tags_zh": []any{}}}
	v, err := modelChange(&card, body, item)
	require.NoError(t, err)
	req := v["request"].(map[string]any)
	require.Equal(t, "metadata-v1", req["revision"])
	meta := req["metadata"].(map[string]any)
	require.Equal(t, float64(200000), meta["context_window"])
	require.NotContains(t, meta, "tags_zh")
	require.Equal(t, []any{"vision"}, meta["capabilities"])
	require.Len(t, card.Preview["变更"], 2)

	card = Review{Tool: "admin_model_catalog_price_save", Preview: map[string]any{}}
	input, output, cache := 0.00001, 0.00002, 0.000003
	item.Pricing = service.CatalogPriceItem{Source: "manual", Provider: "vendor", Mode: "chat", BaseHash: "base", Revision: "price-v2", Prices: service.CatalogPrices{Input: &input, Output: &output, ImageRead: &cache}}
	body = map[string]any{"name": "example", "prices": map[string]any{"input_price": 0.000004}}
	v, err = modelChange(&card, body, item)
	require.NoError(t, err)
	require.Len(t, card.Preview["变更"], 1)
	spec, found := agenttools.Find(card.Tool)
	require.True(t, found)
	now := time.Now()
	entry, err := agenttools.BuildApprovalPreview(agenttools.ApprovalPreviewRequest{
		TaskID: uuid.NewString(), InvocationID: uuid.NewString(), AgentID: Meijiaoyang, AdminUserID: 44, SessionID: "managed-session", Tool: spec,
		Arguments: map[string]any{"body": body, "idempotency_key": uuid.NewString()}, Target: card.Preview, ResourceVersion: v, ExpiresAt: now.Add(time.Minute),
	}, now)
	require.NoError(t, err)
	require.NotContains(t, string(entry.ResourceVersionJSON), "confirmed")
	require.NotContains(t, string(entry.TargetJSON), "price-v2")
	req, _, err = approvedChange(card.Tool, entry.ResourceVersionJSON, "")
	require.NoError(t, err)
	require.Equal(t, true, req["confirmed"])
	require.Equal(t, "price-v2", req["revision"])
	require.Equal(t, "base", req["base_hash"])
	prices := req["prices"].(map[string]any)
	require.Equal(t, output, prices["output_price"])
	require.Equal(t, cache, prices["image_cache_read_price"])
	require.Equal(t, 0.000004, prices["input_price"])
	require.NotContains(t, req, "metadata")
	_, err = modelChange(&card, map[string]any{"name": "new", "reset": true}, service.ModelMetadataItem{})
	require.Error(t, err)
	_, err = modelChange(&card, map[string]any{"name": "new", "prices": map[string]any{"input_price": 0.01}}, service.ModelMetadataItem{})
	require.Error(t, err)
}

func TestAssistantAffiliatePreservesFieldsAndDistinguishesZero(t *testing.T) {
	card := Review{Tool: "admin_affiliate_first_recharge_update", Preview: map[string]any{}}
	original := map[string]any{"revision": "rev", "enabled": true, "all_inviters": false, "inviter_ids": []any{float64(4)}, "first_rebate_percent": 10.0, "repeat_rebate_percent": 2.0, "pay_percent": 90.0, "max_discount_usd": 50.0, "inviter_users": []any{"private@example.com"}}
	plan, err := affiliateChange(&card, map[string]any{"repeat_rebate_percent": 0.0}, original)
	require.NoError(t, err)
	require.Len(t, card.Preview["变更"], 1)
	data, err := json.Marshal(plan)
	require.NoError(t, err)
	require.NotContains(t, string(data), "private")
	req, match, err := approvedChange(card.Tool, data, "")
	require.NoError(t, err)
	require.Equal(t, "rev", match)
	require.Equal(t, 0.0, req["repeat_rebate_percent"])
	require.Equal(t, original["inviter_ids"], req["inviter_ids"])
	require.Equal(t, 90.0, req["pay_percent"])
	for _, patch := range []map[string]any{{"inviter_ids": []any{}}, {"repeat_rebate_percent": 2.0}, {"repeat_rebate_percent": 1.234}} {
		_, err := affiliateChange(&card, patch, original)
		require.Error(t, err)
	}
	card = Review{Tool: "admin_affiliate_policy_update", Preview: map[string]any{}}
	policy := changeObject(service.AffiliatePolicySnapshot{AffiliatePolicy: service.AffiliatePolicy{RebateRate: 10, PromotionTemplate: "保留原文案"}, Revision: "policy"})
	plan, err = affiliateChange(&card, map[string]any{"admin_recharge": true}, policy)
	require.NoError(t, err)
	require.Equal(t, "保留原文案", plan["request"].(map[string]any)["promotion_template"])
	preview, _ := json.Marshal(card.Preview)
	require.NotContains(t, string(preview), "保留原文案")

	zero := 0.0
	user := service.AffiliateOverrides{First: &zero}
	before, err := userRatesChange(&card, 11, user, map[string]any{"clear_first": true})
	require.NoError(t, err)
	require.Contains(t, before["expected"], "aff_first_rebate_percent")
	_, err = userRatesChange(&card, 11, user, map[string]any{"aff_first_rebate_percent": zero})
	require.Error(t, err)
	_, err = userRatesChange(&card, 11, user, map[string]any{"aff_repeat_rebate_percent": zero})
	require.NoError(t, err)
}

func TestAssistantOrderRequiresIndependentAdminEvidence(t *testing.T) {
	card := Review{Tool: easyPayReviewTool}
	v, err := orderChange(&card, 7, "refunded", service.EasyPayReviewSnapshot{OrderNo: "merchant-7", AttemptID: "batch-4", Amount: 12.5, Currency: "CNY", Status: "REFUND_PENDING", Revision: "v1"})
	require.NoError(t, err)
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	for _, bad := range []string{"", "很短", "bearer abc1234", "<script>"} {
		_, _, err := approvedChange(card.Tool, raw, bad)
		require.Error(t, err)
	}
	req, match, err := approvedChange(card.Tool, raw, "已核对商户后台退款记录")
	require.NoError(t, err)
	require.Equal(t, "v1", match)
	require.Equal(t, "batch-4", req["attempt_id"])
	require.Equal(t, "merchant-7", req["order_no"])
	require.NotContains(t, string(raw), "已核对商户后台退款记录")
	require.True(t, validateEvidence(easyPayReviewTool, false, ""))
	require.False(t, validateEvidence("admin_model_catalog_price_save", true, "已核对商户后台退款记录"))
}

// 使用独立测试库实测调价账本、进程内授权与价格事务；不访问站点或上游。
func TestAssistantCatalogApprovalPostgres(t *testing.T) {
	db := localLedger(t)
	ctx := t.Context()
	raw, err := os.ReadFile("../../migrations/322_model_catalog_prices.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(raw))
	require.NoError(t, err)
	_, err = db.Exec("CREATE TABLE users(id BIGINT PRIMARY KEY, deleted_at TIMESTAMPTZ); INSERT INTO users (id) VALUES(1)")
	require.NoError(t, err)
	s, user, cid := testStore(t)
	_, err = s.dispatch(ctx, user, cid, dispatchTo(Zhengxiatou))
	require.NoError(t, err)
	l, err := s.claim(ctx, Zhengxiatou, 2)
	require.NoError(t, err)
	l.cfg.Permission = "confirm"
	auth := &testSession{}
	ledger, err := agenttools.NewExecutionLedger(db)
	require.NoError(t, err)
	r := &Runtime{store: s, db: db, auth: auth, ledger: ledger, ctx: ctx}
	r.online.Store(true)
	spec, ok := agenttools.Find("admin_model_catalog_price_save")
	require.True(t, ok)
	grant, err := r.issueGrant(ctx, l, []string{spec.Name}, time.Now())
	require.NoError(t, err)
	body := map[string]any{"name": "local-test-model", "provider": "local", "mode": "chat", "prices": map[string]any{"input_price": 0.00001, "output_price": 0.00003}}
	args := map[string]any{"body": body, "idempotency_key": uuid.NewString()}
	card := Review{Tool: spec.Name, Invocation: uuid.NewString(), Preview: map[string]any{}}
	version, err := modelChange(&card, body, service.ModelMetadataItem{})
	require.NoError(t, err)
	// 不限时任务没有 deadline；审批仍按实际执行路径使用独立的短期有效期。
	snap, err := agenttools.BuildApprovalPreview(agenttools.ApprovalPreviewRequest{TaskID: l.task, InvocationID: card.Invocation, AgentID: l.agent, AdminUserID: user.UserID, SessionID: user.ID, Tool: spec, Arguments: args, Target: card.Preview, ResourceVersion: version, ExpiresAt: time.Now().Add(10 * time.Minute)}, time.Now())
	require.NoError(t, err)
	require.NoError(t, ledger.CreateTaskApproval(ctx, auth, grant, snap, time.Now()))
	require.Error(t, ledger.DecideApproval(ctx, snap.ID, user.UserID, user.ID, true, false, time.Now()))
	require.NoError(t, ledger.DecideApproval(ctx, snap.ID, user.UserID, user.ID, true, true, time.Now()))
	_, err = s.db.Exec("UPDATE runs SET state='review_required',phase='confirming' WHERE task=?", l.task)
	require.NoError(t, err)
	application := agenttools.BeginOperationRequest{ApprovalID: snap.ID, TaskID: l.task, AgentID: l.agent, InvocationID: card.Invocation, AdminUserID: user.UserID, Tool: spec, Arguments: args, Target: card.Preview, ResourceVersion: version, Now: time.Now()}
	op, fresh, err := ledger.BeginTaskOperation(ctx, auth, grant, application)
	require.NoError(t, err)
	require.True(t, fresh)
	svc := service.NewModelPlazaService(db, nil, nil, &service.PricingService{}, nil, nil)
	router := gin.New()
	router.PUT(spec.Path, r.BusinessGuard, func(c *gin.Context) {
		require.True(t, ApprovedCatalogPrice(c))
		var req service.CatalogPriceChange
		require.NoError(t, c.ShouldBindJSON(&req))
		require.True(t, req.Confirmed)
		require.NoError(t, svc.SaveCatalogPrice(c.Request.Context(), user.UserID, req))
		c.JSON(200, gin.H{"code": 0, "data": gin.H{"saved": true}})
	})
	r.BindBusiness(router)
	_, err = r.executeReview(ctx, l, spec, args, snap.ResourceVersionJSON, uuid.NewString(), "")
	require.ErrorIs(t, err, errDeclined)
	receipt, err := r.executeReview(ctx, l, spec, args, snap.ResourceVersionJSON, op.ID, "")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"name": "local-test-model", "saved": true}, receipt)
	require.NoError(t, ledger.FinishTaskOperation(ctx, auth, grant, l.task, l.agent, spec.Name, op.ID, agenttools.OperationCompleted, receipt, time.Now()))
	_, fresh, err = ledger.BeginTaskOperation(ctx, auth, grant, application)
	require.NoError(t, err)
	require.False(t, fresh)
	_, err = r.executeReview(ctx, l, spec, args, snap.ResourceVersionJSON, op.ID, "")
	require.ErrorIs(t, err, errDeclined)
	var versionNo int
	require.NoError(t, db.QueryRow("SELECT version FROM model_catalog_version").Scan(&versionNo))
	require.Equal(t, 1, versionNo)
}

func TestBothAgentsDiscoverRecentToolsWithinPermission(t *testing.T) {
	r := &Runtime{registered: map[string]bool{}}
	for _, spec := range agenttools.Catalog() {
		r.registered[spec.Method+" "+spec.Path] = true
	}
	for _, agent := range []string{Meijiaoyang, Zhengxiatou} {
		for q, name := range map[string]string{
			"查服务器的入口流量和带宽":     "admin_ops_dashboard_overview",
			"工单截图":             ticketImageTool,
			"消息头像":             ticketAvatarTool,
			"邮件模板":             "admin_email_templates",
			"接入助手":             "admin_setup_assistant_status",
			"模型调价":             "admin_model_catalog_price_save",
			"专属续充":             "admin_affiliate_user_rates_update",
			"易支付审核":            "admin_payment_easypay_first_recharge_review",
			"Claude OAuth 429": "admin_account_claude_oauth_protection",
		} {
			found := false
			for _, s := range r.search(context.Background(), q, lease{agent: agent, cfg: ModelConfig{Permission: "confirm"}}) {
				if s.Name == name {
					found = true
					require.NotContains(t, discovered(s).Schema["properties"], "idempotency_key")
				}
			}
			require.True(t, found, "%s 没找到 %s", agent, name)
		}
	}
}
