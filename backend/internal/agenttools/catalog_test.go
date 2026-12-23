package agenttools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCatalogIsExplicitAndBounded(t *testing.T) {
	seen := map[string]bool{}
	tools := Catalog()
	if len(tools) < 240 {
		t.Fatalf("工具覆盖数量过少: %d", len(tools))
	}
	for _, tool := range tools {
		if seen[tool.Name] {
			t.Fatalf("工具名称重复: %s", tool.Name)
		}
		seen[tool.Name] = true
		if !strings.HasPrefix(tool.Name, "admin_") || !strings.HasPrefix(tool.Path, "/api/v1/admin/") {
			t.Fatalf("工具必须是管理员站内路由: %+v", tool)
		}
		if tool.Method != "GET" && tool.Method != "POST" && tool.Method != "PUT" {
			t.Fatalf("不允许的工具方法 %s: %s", tool.Method, tool.Name)
		}
		if tool.Description == "" || tool.Page == "" || len(tool.InputSchema) == 0 {
			t.Fatalf("工具缺少说明、页面或 schema: %s", tool.Name)
		}
		if tool.InputSchema["type"] != "object" || tool.InputSchema["additionalProperties"] != false {
			t.Fatalf("工具参数必须拒绝未知字段: %s", tool.Name)
		}
		if tool.Approval == ApprovalManual {
			t.Fatalf("仅人工操作不能出现在可搜索工具目录: %s", tool.Name)
		}
		validateToolSchema(t, tool.InputSchema, tool.Name)
		if _, err := json.Marshal(tool); err != nil {
			t.Fatalf("工具不能 JSON 编码: %s: %v", tool.Name, err)
		}
		if tool.Risk == RiskReadOnly && tool.Approval != ApprovalNone {
			t.Fatalf("普通只读工具不应要求审批: %s", tool.Name)
		}
	}
}

func validateToolSchema(t *testing.T, schema map[string]any, path string) {
	t.Helper()
	properties, hasProperties := schema["properties"].(map[string]any)
	if schema["type"] == "object" {
		if !hasProperties {
			t.Fatalf("%s: 对象 schema 必须定义 properties", path)
		}
		additional := schema["additionalProperties"]
		additionalSchema, isSchema := additional.(map[string]any)
		if additional != false && !isSchema {
			t.Fatalf("%s: 对象必须拒绝未知字段或为动态字段定义 schema", path)
		}
		for name, field := range properties {
			child, ok := field.(map[string]any)
			if !ok {
				t.Fatalf("%s.%s: 属性必须有 schema", path, name)
			}
			validateToolSchema(t, child, path+"."+name)
		}
		if isSchema {
			validateToolSchema(t, additionalSchema, path+".*")
		}
		return
	}
	if schema["type"] == "array" {
		item, ok := schema["items"].(map[string]any)
		if !ok || schema["maxItems"] == nil {
			t.Fatal("数组必须定义 item schema 和最大长度")
		}
		validateToolSchema(t, item, path+"[]")
		return
	}
	switch schema["type"] {
	case "string", "integer", "number", "boolean":
	default:
		t.Fatalf("%s: 不支持或缺少 schema 类型: %v, schema=%#v", path, schema["type"], schema)
	}
}

func TestCatalogDoesNotExposeDangerousCapabilities(t *testing.T) {
	for _, tool := range Catalog() {
		for _, forbidden := range []string{"/shell", "/ssh", "/sql", "/admin-api-key", "/password", "/totp", "/plugin-ui", "/backups/:id/download-url", "/backups/:id/restore", "/system/update/", "/system/rollback/", "/system/restart"} {
			if strings.Contains(tool.Path, forbidden) {
				t.Fatalf("工具暴露了禁止能力 %q: %s", forbidden, tool.Name)
			}
		}
	}
}

func TestPrepareCallUsesOnlyRegisteredRoute(t *testing.T) {
	tool, ok := Find("admin_group_detail")
	if !ok {
		t.Fatal("找不到分组查询工具")
	}
	call, err := PrepareCall(tool, map[string]any{
		"id": float64(8),
	})
	if err != nil {
		t.Fatalf("准备工具调用失败: %v", err)
	}
	if call.Method != "GET" || call.Path != "/api/v1/admin/groups/8" || call.IdempotencyKey != "" {
		t.Fatalf("工具调用没有使用固定路由: %+v", call)
	}
	if len(call.Body) != 0 {
		t.Fatalf("工具请求体不正确: %s", call.Body)
	}
	if _, err := PrepareCall(tool, map[string]any{
		"id":     float64(8),
		"method": "DELETE",
	}); err == nil {
		t.Fatal("工具调用接受了未注册的 HTTP 参数")
	}
}

func TestWriteCallCannotBePreparedWithoutApprovalExecutor(t *testing.T) {
	tool, ok := Find("admin_user_balance_adjust")
	if !ok {
		t.Fatal("找不到余额调整工具定义")
	}
	_, err := PrepareCall(tool, map[string]any{
		"id": float64(8), "body": map[string]any{"balance": float64(5), "operation": "add", "operation_key": "operation-1"},
		"idempotency_key": "operation-1",
	})
	if err == nil {
		t.Fatal("未接入审批账本前不能构造余额变更请求")
	}
}

func TestSensitiveReadCannotBePreparedWithoutApproval(t *testing.T) {
	tool, ok := Find("admin_users_list")
	if !ok {
		t.Fatal("找不到用户查询工具")
	}
	if tool.Risk != RiskSensitiveRead || tool.Approval != ApprovalPreview {
		t.Fatalf("用户隐私读取未标记审批边界: %+v", tool)
	}
	if _, err := PrepareCall(tool, map[string]any{}); err == nil {
		t.Fatal("未完成敏感读取审批前不能构造请求")
	}
}

func TestToolSearchAndStrictValidation(t *testing.T) {
	results := Search("今日流水", 10)
	if len(results) == 0 {
		t.Fatal("搜索今日流水没有返回工具")
	}
	found := false
	for _, tool := range results {
		if tool.Name == "admin_payment_dashboard" {
			found = true
		}
	}
	if !found {
		t.Fatal("支付概览工具没有被自然语言关键词命中")
	}
	tool, ok := Find("admin_user_balance_adjust")
	if !ok {
		t.Fatal("找不到余额调整工具")
	}
	valid := map[string]any{
		"id":              float64(8),
		"body":            map[string]any{"balance": float64(5), "operation": "add", "operation_key": "operation-1"},
		"idempotency_key": "operation-1",
	}
	if err := ValidateCall(tool, valid); err != nil {
		t.Fatalf("合法调用被拒绝: %v", err)
	}
	valid["unexpected"] = true
	if err := ValidateCall(tool, valid); err == nil {
		t.Fatal("未知字段没有被拒绝")
	}
	delete(valid, "unexpected")
	valid["id"] = float64(0)
	if err := ValidateCall(tool, valid); err == nil {
		t.Fatal("路径编号下限没有被校验")
	}
}

func TestCoverageIncludesEveryAdminArea(t *testing.T) {
	coverage := Coverage()
	if len(coverage) < 30 {
		t.Fatalf("页面覆盖清单过少: %d", len(coverage))
	}
	seen := map[string]bool{}
	for _, page := range coverage {
		if page.Page == "" || page.Label == "" || page.Route == "" || seen[page.Page] {
			t.Fatalf("页面覆盖项不完整或重复: %+v", page)
		}
		seen[page.Page] = true
		if len(page.ManualFunctions) == 0 && len(page.ToolNames) == 0 {
			t.Fatalf("页面没有任何工具或明确的只读入口: %s", page.Page)
		}
		for _, name := range page.ToolNames {
			tool, ok := Find(name)
			if !ok || tool.Page != page.Page {
				t.Fatalf("覆盖清单引用了错误工具: %s/%s", page.Page, name)
			}
		}
	}
	if !seen["settings"] {
		t.Fatal("系统设置页面没有覆盖项")
	}
	manualRoutes := map[string]bool{}
	for _, page := range coverage {
		for _, route := range page.ManualRoutes {
			if manualRoutes[route] {
				t.Fatalf("人工路由重复登记: %s", route)
			}
			manualRoutes[route] = true
		}
	}
	expectedManualRoutes := []string{
		"GET /admin/accounts/data", "GET /admin/accounts/:id/codex-ticket-invalidations/:event_id",
		"GET /admin/backups/s3-config", "GET /admin/backups/image-storage", "GET /admin/backups/:id/download-url",
		"GET /admin/ops/ws/qps", "GET /admin/plugins/:id/config", "GET /admin/proxies/codex-ticket-pool",
		"GET /admin/proxies/data", "GET /admin/redeem-codes/export", "GET /admin/user-request-audit/exports/:job_id/download",
		"GET /admin/settings", "GET /admin/settings/notifications/channels", "GET /admin/settings/admin-api-key", "GET /admin/settings/beta-policy",
		"GET /admin/settings/claude-telemetry",
		"GET /admin/settings/admin-api-keys",
		"GET /admin/settings/openai-images-oauth-unavailable-cooldown", "GET /admin/settings/overload-cooldown",
		"GET /admin/settings/panel-rate-limit", "GET /admin/settings/rectifier",
		"GET /admin/settings/registration-email-blacklist", "GET /admin/settings/stream-timeout", "GET /admin/settings/web-search-emulation",
	}
	if len(manualRoutes) != len(expectedManualRoutes) {
		t.Fatalf("人工 GET 路由覆盖数量不匹配: got=%d want=%d", len(manualRoutes), len(expectedManualRoutes))
	}
	for _, route := range expectedManualRoutes {
		if !manualRoutes[route] {
			t.Errorf("敏感或非工具化路由没有明确登记为人工操作: %s", route)
		}
	}
	coveredRoutes := map[string]bool{}
	for _, page := range coverage {
		coveredRoutes[page.Route] = true
		for _, alias := range page.Aliases {
			coveredRoutes[alias] = true
		}
	}
	menuRoutes := []string{
		"/admin/dashboard", "/admin/ops", "/admin/receivables", "/admin/downstreams", "/admin/users", "/admin/teams",
		"/admin/groups", "/admin/channels", "/admin/channels/pricing", "/admin/channels/metadata", "/admin/channels/monitor", "/admin/subscriptions",
		"/admin/accounts", "/admin/account-vault", "/admin/pool", "/admin/upstream-balances", "/admin/tickets",
		"/admin/lottery", "/admin/checkin", "/admin/plugins", "/admin/announcements", "/admin/proxies",
		"/admin/security-audit", "/admin/redeem", "/admin/affiliates", "/admin/orders", "/admin/orders/dashboard",
		"/admin/business-report", "/admin/orders/invoices", "/admin/ai-assistant", "/admin/usage", "/admin/settings",
	}
	for _, route := range menuRoutes {
		if !coveredRoutes[route] {
			t.Errorf("管理员菜单页面没有覆盖项: %s", route)
		}
	}
}

func TestFollowupFeaturesHaveUsableBoundedTools(t *testing.T) {
	modelPrice, ok := Find("admin_channel_model_pricing")
	if !ok || modelPrice.Path != "/api/v1/admin/channels/model-pricing" {
		t.Fatal("系统默认模型计费价查询未连接原有管理员路由")
	}
	if err := ValidateCall(modelPrice, map[string]any{"query": map[string]any{}}); err == nil {
		t.Fatal("模型定价查询不能接受缺少模型 ID 的请求")
	}
	call, err := PrepareCall(modelPrice, map[string]any{"query": map[string]any{"model": "claude-opus"}})
	if err != nil || call.Query.Get("model") != "claude-opus" {
		t.Fatalf("模型 ID 没有写入真实查询参数: call=%+v err=%v", call, err)
	}
	if _, ok := Find("admin_model_metadata"); !ok {
		t.Fatal("模型广场元数据和独立默认价格没有 Agent 只读工具")
	}
	for _, name := range []string{"admin_channel_model_pricing", "admin_channel_sync_pricing_models", "admin_model_metadata", "admin_affiliate_user_lookup"} {
		spec, ok := Find(name)
		if !ok || ValidateCall(spec, map[string]any{}) == nil || ValidateCall(spec, map[string]any{"query": map[string]any{}}) == nil {
			t.Errorf("缺少必填筛选时应拒绝：%s", name)
		}
	}
	metadata, ok := Find("admin_model_metadata_save")
	if !ok || metadata.Approval != ApprovalPreview || metadata.Risk != RiskWrite {
		t.Fatal("修改模型资料需要确认")
	}
	for _, name := range []string{"admin_model_catalog_price_save", "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update"} {
		tool, ok := Find(name)
		if !ok || tool.Approval != ApprovalStepUp || tool.Risk != RiskHigh {
			t.Fatalf("资金变动需要二次验证: %s", name)
		}
	}
	price, _ := Find("admin_model_catalog_price_save")
	body := map[string]any{"name": "claude-opus", "prices": map[string]any{"input_price": 0.000001}}
	priceInput := map[string]any{"body": body, "idempotency_key": "price-save-operation"}
	if err := ValidateCall(price, priceInput); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"revision": "other", "base_hash": "stale", "confirmed": true, "reset": true, "metadata": map[string]any{}} {
		body[k] = v
		if ValidateCall(price, priceInput) == nil {
			t.Errorf("允许了调价附带字段 %s", k)
		}
		delete(body, k)
	}
	if _, ok := Find("admin_ops_dashboard_overview"); !ok {
		t.Fatal("运维硬盘和主机流量总览没有 Agent 工具")
	}
	if _, ok := Find("admin_account_claude_oauth_protection"); !ok {
		t.Fatal("Claude OAuth 专属防护摘要没有 Agent 工具")
	}
	epay, ok := Find("admin_payment_easypay_first_recharge_review")
	if !ok || epay.Risk != RiskHigh || epay.Approval != ApprovalStepUp {
		t.Fatalf("易支付人工核对没有强审批约束: %+v", epay)
	}
	b := map[string]any{"decision": "closed_unpaid"}
	args := map[string]any{"id": float64(5), "body": b, "idempotency_key": "operation-key"}
	if err := ValidateCall(epay, args); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"order_no": "order-5", "amount": 12.5, "evidence": "未经管理员核实的说明", "attempt_id": "batch"} {
		b[k] = v
		if ValidateCall(epay, args) == nil {
			t.Errorf("不允许模型填写 %s", k)
		}
		delete(b, k)
	}
}

func TestSearchCanReturnEveryPageToolAfterPageFilter(t *testing.T) {
	all := Search("admin", 512)
	if len(all) != len(Catalog()) {
		t.Fatalf("页面工具筛选前搜索提前截断: got=%d want=%d", len(all), len(Catalog()))
	}
	t.Logf("目录 %d 项，页面 %d 个", len(all), len(Coverage()))
	seen := map[string]bool{}
	for _, page := range Coverage() {
		for _, name := range page.ToolNames {
			seen[name] = true
		}
	}
	for _, tool := range all {
		if !seen[tool.Name] {
			t.Errorf("工具未在页面登记: %s / %s", tool.Name, tool.Page)
		}
	}
	for _, page := range []string{"settings", "model_metadata", "ops"} {
		found := SearchPage("", page, 1)
		if len(found) != 1 || found[0].Page != page {
			t.Errorf("按页查找在筛选前被截断: %s", page)
		}
	}
}

func TestUnregisteredToolCannotBePrepared(t *testing.T) {
	tool := ToolSpec{Name: "admin_test_manual", Method: "POST", Path: "/api/v1/admin/test"}
	if err := ValidateCall(tool, map[string]any{}); err == nil {
		t.Fatal("未注册工具不能被准备为 Agent 调用")
	}
}

func TestDateFieldRejectsInvalidDate(t *testing.T) {
	for _, value := range []string{"2026-12-21", "2026-02-30", "26-12-21", "today"} {
		err := validateValue(dateField("date"), value, "date")
		if (value == "2026-12-21") != (err == nil) {
			t.Fatalf("日期校验结果不正确: %q, err=%v", value, err)
		}
	}
}
