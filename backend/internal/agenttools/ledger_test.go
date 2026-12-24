package agenttools

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIssueTaskAuthorizationBindsAgentAndToolScope(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	grant, token, err := IssueTaskAuthorization(TaskAuthorizationRequest{
		TaskID: uuid.NewString(), AgentID: "meijiaoyang", AdminUserID: 7, SessionID: "session-1",
		TokenVersion: 2, SessionExpiresAt: now.Add(time.Hour),
		ToolNames: []string{"admin_announcement_draft", "admin_dashboard_snapshot"}, ExpiresAt: now.Add(5 * time.Minute),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(grant.TokenHash) != 32 || strings.Contains(string(grant.TokenHash), token) {
		t.Fatal("任务授权必须只保存凭证摘要")
	}
	if !grant.allows(token, grant.TaskID, grant.AgentID, "admin_dashboard_snapshot", now.Add(time.Minute)) {
		t.Fatal("合法的任务范围调用被拒绝")
	}
	for _, item := range []struct{ taskID, agentID, toolName string }{
		{uuid.NewString(), grant.AgentID, "admin_dashboard_snapshot"},
		{grant.TaskID, "zhengxiatou", "admin_dashboard_snapshot"},
		{grant.TaskID, grant.AgentID, "admin_user_balance_adjust"},
	} {
		if grant.allows(token, item.taskID, item.agentID, item.toolName, now.Add(time.Minute)) {
			t.Fatalf("授权越过任务、Agent 或工具范围: %+v", item)
		}
	}
	if grant.allows(token, grant.TaskID, grant.AgentID, "admin_dashboard_snapshot", grant.ExpiresAt) {
		t.Fatal("过期任务授权仍可使用")
	}
}

func TestIssueTaskAuthorizationRejectsUnsafeOrExcessiveScope(t *testing.T) {
	now := time.Now().UTC()
	base := TaskAuthorizationRequest{
		TaskID: uuid.NewString(), AgentID: "meijiaoyang", AdminUserID: 7, SessionID: "session-1",
		TokenVersion: 2, SessionExpiresAt: now.Add(time.Hour),
		ToolNames: []string{"admin_dashboard_snapshot"}, ExpiresAt: now.Add(time.Minute),
	}
	for _, mutate := range []func(*TaskAuthorizationRequest){
		func(req *TaskAuthorizationRequest) { req.AgentID = "unknown" },
		func(req *TaskAuthorizationRequest) { req.AdminUserID = 0 },
		func(req *TaskAuthorizationRequest) { req.ExpiresAt = now.Add(maxTaskGrantLifetime + time.Second) },
		func(req *TaskAuthorizationRequest) {
			req.SessionExpiresAt = now.Add(30 * time.Second)
			req.ExpiresAt = now.Add(time.Minute)
		},
		func(req *TaskAuthorizationRequest) { req.ToolNames = []string{"admin_not_registered"} },
		func(req *TaskAuthorizationRequest) {
			req.ToolNames = []string{"admin_dashboard_snapshot", "admin_dashboard_snapshot"}
		},
	} {
		request := base
		request.ToolNames = append([]string(nil), base.ToolNames...)
		mutate(&request)
		if _, _, err := IssueTaskAuthorization(request, now); err == nil {
			t.Fatalf("非法任务授权未被拒绝: %+v", request)
		}
	}
}

func TestTaskAuthorizationExpiryRespectsSessionTaskAndSecurityLimits(t *testing.T) {
	now := time.Date(2026, 12, 24, 13, 26, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		session    time.Time
		deadline   time.Time
		wantExpiry time.Time
	}{
		{name: "long admin session is capped", session: now.Add(20 * time.Hour), wantExpiry: now.Add(maxTaskGrantLifetime)},
		{name: "near session expiry wins", session: now.Add(5 * time.Minute), wantExpiry: now.Add(5 * time.Minute)},
		{name: "earlier task deadline wins", session: now.Add(20 * time.Hour), deadline: now.Add(4 * time.Minute), wantExpiry: now.Add(4 * time.Minute)},
		{name: "later task deadline cannot extend grant", session: now.Add(20 * time.Hour), deadline: now.Add(30 * time.Minute), wantExpiry: now.Add(maxTaskGrantLifetime)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := TaskAuthorizationExpiry(now, tc.session, tc.deadline)
			if !got.Equal(tc.wantExpiry) {
				t.Fatalf("任务凭证到期时间为 %s，预期为 %s", got, tc.wantExpiry)
			}
		})
	}
}

func TestBuildApprovalSnapshotBindsCanonicalInputsAndRegisteredTool(t *testing.T) {
	tool, ok := Find("admin_announcement_draft")
	if !ok {
		t.Fatal("缺少公告草稿工具")
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	request := ApprovalPreviewRequest{
		TaskID: uuid.NewString(), InvocationID: uuid.NewString(), AgentID: "zhengxiatou", AdminUserID: 9,
		SessionID: "session-9", Tool: tool,
		Arguments: map[string]any{
			"body":            map[string]any{"title": "维护公告", "content": "今晚维护", "status": "draft"},
			"idempotency_key": uuid.NewString(),
		},
		Target: map[string]any{"audience": "draft_only"}, ResourceVersion: map[string]any{"announcement_revision": 3},
		ExpiresAt: now.Add(10 * time.Minute),
	}
	snapshot, err := BuildApprovalPreview(request, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.ToolSpecHash) != 32 || len(snapshot.ArgumentsHash) != 32 || len(snapshot.TargetHash) != 32 || len(snapshot.ResourceVersionHash) != 32 {
		t.Fatal("审批快照未绑定工具、参数、目标和资源版本摘要")
	}
	if snapshot.ApprovalMode != ApprovalPreview || !strings.Contains(string(snapshot.ArgumentsJSON), "今晚维护") {
		t.Fatalf("审批快照内容不完整: %+v", snapshot)
	}

	mutated := request
	mutated.Tool.Description = "伪造的工具说明"
	if _, err := BuildApprovalPreview(mutated, now); err == nil {
		t.Fatal("修改过的工具定义被接受")
	}
	readTool, _ := Find("admin_dashboard_snapshot")
	mutated = request
	mutated.Tool = readTool
	if _, err := BuildApprovalPreview(mutated, now); err == nil {
		t.Fatal("只读工具不应进入写操作审批账本")
	}
	mutated = request
	mutated.ExpiresAt = now.Add(maxApprovalLifetime + time.Second)
	if _, err := BuildApprovalPreview(mutated, now); err == nil {
		t.Fatal("超时审批未被拒绝")
	}
}

func TestApprovalBindingsDetectArgumentTargetAndResourceChanges(t *testing.T) {
	tool, ok := Find("admin_announcement_draft")
	if !ok {
		t.Fatal("缺少公告草稿工具")
	}
	arguments := map[string]any{
		"body":            map[string]any{"title": "维护公告", "content": "今晚维护", "status": "draft"},
		"idempotency_key": uuid.NewString(),
	}
	original, err := approvalBindings(tool, arguments, map[string]any{"scope": "all"}, map[string]any{"revision": 1})
	if err != nil {
		t.Fatal(err)
	}
	changedArguments := map[string]any{
		"body":            map[string]any{"title": "新的公告", "content": "今晚维护", "status": "draft"},
		"idempotency_key": arguments["idempotency_key"],
	}
	changed, err := approvalBindings(tool, changedArguments, map[string]any{"scope": "all"}, map[string]any{"revision": 1})
	if err != nil {
		t.Fatal(err)
	}
	if equalHash(original.arguments, changed.arguments) || equalHash(original.request, changed.request) {
		t.Fatal("参数变更未使审批绑定失效")
	}
	changed, err = approvalBindings(tool, arguments, map[string]any{"scope": "one"}, map[string]any{"revision": 1})
	if err != nil || equalHash(original.target, changed.target) {
		t.Fatal("目标变更未使审批绑定失效")
	}
	changed, err = approvalBindings(tool, arguments, map[string]any{"scope": "all"}, map[string]any{"revision": 2})
	if err != nil || equalHash(original.resource, changed.resource) {
		t.Fatal("资源版本变更未使审批绑定失效")
	}
}
