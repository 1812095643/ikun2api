package agenttools

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
)

func TestBeginApprovedOperationConsumesMatchingSnapshotOnce(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ledger, err := NewExecutionLedger(db)
	if err != nil {
		t.Fatal(err)
	}
	request, binding := testBeginOperationRequest(t)
	now := request.Now
	approvalQuery := regexp.QuoteMeta(`SELECT task_id::text,invocation_id::text,admin_user_id,agent_id,tool_name,
		approval_mode,state,tool_spec_hash,arguments_hash,target_hash,resource_version_hash,expires_at,operation_id::text
		FROM admin_ai_tool_approvals WHERE id=$1 FOR UPDATE`)
	mock.ExpectBegin()
	mock.ExpectQuery(approvalQuery).WithArgs(request.ApprovalID).WillReturnRows(sqlmock.NewRows([]string{
		"task_id", "invocation_id", "admin_user_id", "agent_id", "tool_name", "approval_mode", "state",
		"tool_spec_hash", "arguments_hash", "target_hash", "resource_version_hash", "expires_at", "operation_id",
	}).AddRow(request.TaskID, request.InvocationID, request.AdminUserID, "meijiaoyang", request.Tool.Name,
		request.Tool.Approval, "approved", binding.toolSpec, binding.arguments, binding.target, binding.resource,
		now.Add(time.Minute), nil))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO admin_ai_tool_operations
		(id,approval_id,task_id,invocation_id,admin_user_id,agent_id,tool_name,tool_spec_hash,request_hash,status,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'executing',$10,$10)`)).
		WithArgs(sqlmock.AnyArg(), request.ApprovalID, request.TaskID, request.InvocationID, request.AdminUserID,
			"meijiaoyang", request.Tool.Name, binding.toolSpec, binding.request, now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE admin_ai_tool_approvals SET state='consumed',operation_id=$2,
		consumed_at=$3,updated_at=$3 WHERE id=$1 AND state='approved' AND expires_at>$3`)).
		WithArgs(request.ApprovalID, sqlmock.AnyArg(), now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	operation, fresh, err := ledger.beginApprovedOperation(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !fresh || operation.Status != OperationExecuting || operation.ToolName != request.Tool.Name {
		t.Fatalf("审批没有被原子消费并创建执行记录: fresh=%v operation=%+v", fresh, operation)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBeginApprovedOperationRejectsChangedResourceVersion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ledger, err := NewExecutionLedger(db)
	if err != nil {
		t.Fatal(err)
	}
	request, binding := testBeginOperationRequest(t)
	request.ResourceVersion = map[string]any{"revision": 4}
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT task_id::text,invocation_id::text,admin_user_id,agent_id,tool_name,
		approval_mode,state,tool_spec_hash,arguments_hash,target_hash,resource_version_hash,expires_at,operation_id::text
		FROM admin_ai_tool_approvals WHERE id=$1 FOR UPDATE`)).WithArgs(request.ApprovalID).WillReturnRows(sqlmock.NewRows([]string{
		"task_id", "invocation_id", "admin_user_id", "agent_id", "tool_name", "approval_mode", "state",
		"tool_spec_hash", "arguments_hash", "target_hash", "resource_version_hash", "expires_at", "operation_id",
	}).AddRow(request.TaskID, request.InvocationID, request.AdminUserID, "meijiaoyang", request.Tool.Name,
		request.Tool.Approval, "approved", binding.toolSpec, binding.arguments, binding.target, binding.resource,
		request.Now.Add(time.Minute), nil))
	mock.ExpectRollback()

	if _, _, err := ledger.beginApprovedOperation(context.Background(), request); err != ErrApprovalBindingChanged {
		t.Fatalf("资源版本已变化，期望要求重新审批，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBeginApprovedOperationReturnsExistingOperationWithoutReplaying(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ledger, err := NewExecutionLedger(db)
	if err != nil {
		t.Fatal(err)
	}
	request, binding := testBeginOperationRequest(t)
	operationID := uuid.NewString()
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT task_id::text,invocation_id::text,admin_user_id,agent_id,tool_name,
		approval_mode,state,tool_spec_hash,arguments_hash,target_hash,resource_version_hash,expires_at,operation_id::text
		FROM admin_ai_tool_approvals WHERE id=$1 FOR UPDATE`)).WithArgs(request.ApprovalID).WillReturnRows(sqlmock.NewRows([]string{
		"task_id", "invocation_id", "admin_user_id", "agent_id", "tool_name", "approval_mode", "state",
		"tool_spec_hash", "arguments_hash", "target_hash", "resource_version_hash", "expires_at", "operation_id",
	}).AddRow(request.TaskID, request.InvocationID, request.AdminUserID, "meijiaoyang", request.Tool.Name,
		request.Tool.Approval, "consumed", binding.toolSpec, binding.arguments, binding.target, binding.resource,
		request.Now.Add(time.Minute), operationID))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id::text,approval_id::text,task_id::text,
			invocation_id::text,tool_name,status,receipt,created_at,updated_at,request_hash FROM admin_ai_tool_operations WHERE id=$1`)).
		WithArgs(operationID).WillReturnRows(sqlmock.NewRows([]string{"id", "approval_id", "task_id", "invocation_id",
		"tool_name", "status", "receipt", "created_at", "updated_at", "request_hash"}).AddRow(operationID,
		request.ApprovalID, request.TaskID, request.InvocationID, request.Tool.Name, "executing", nil,
		request.Now, request.Now, binding.request))
	mock.ExpectRollback()

	operation, fresh, err := ledger.beginApprovedOperation(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if fresh || operation.ID != operationID || operation.Status != OperationExecuting {
		t.Fatalf("重试没有复用既有记录: fresh=%v operation=%+v", fresh, operation)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDecideApprovalRejectsStepUpWriteWithoutFreshVerification(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ledger, err := NewExecutionLedger(db)
	if err != nil {
		t.Fatal(err)
	}
	approvalID := uuid.NewString()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT approval_mode FROM admin_ai_tool_approvals
		WHERE id=$1 AND admin_user_id=$2`)).WithArgs(approvalID, int64(9)).
		WillReturnRows(sqlmock.NewRows([]string{"approval_mode"}).AddRow(ApprovalStepUp))
	err = ledger.DecideApproval(context.Background(), approvalID, 9, "other-device-session", true, false, time.Now())
	if err != ErrStepUpRequired {
		t.Fatalf("高风险审批未要求二次验证: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorizeTaskToolRevalidatesBoundAdminSession(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ledger, err := NewExecutionLedger(db)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	grant, token, err := IssueTaskAuthorization(TaskAuthorizationRequest{
		TaskID: uuid.NewString(), AgentID: "meijiaoyang", AdminUserID: 9, SessionID: "session-9",
		TokenVersion: 4, SessionExpiresAt: now.Add(time.Hour), ToolNames: []string{"admin_dashboard_snapshot"},
		ExpiresAt: now.Add(5 * time.Minute),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	toolNames, _ := json.Marshal(grant.ToolNames)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id::text, task_id::text, agent_id, admin_user_id, session_id,
		token_version, session_expires_at, tool_names, expires_at, revoked_at FROM admin_ai_task_authorizations
		WHERE token_hash=$1 AND task_id=$2 AND agent_id=$3`)).
		WithArgs(grant.TokenHash, grant.TaskID, grant.AgentID).WillReturnRows(sqlmock.NewRows([]string{
		"id", "task_id", "agent_id", "admin_user_id", "session_id", "token_version", "session_expires_at",
		"tool_names", "expires_at", "revoked_at",
	}).AddRow(grant.ID, grant.TaskID, grant.AgentID, grant.AdminUserID, grant.SessionID, grant.TokenVersion,
		grant.SessionExpiresAt, toolNames, grant.ExpiresAt, nil))
	validator := adminSessionValidatorFunc(func(ctx context.Context, userID int64, sessionID string, tokenVersion int64, expiresAt time.Time) error {
		if userID != grant.AdminUserID || sessionID != grant.SessionID || tokenVersion != grant.TokenVersion || !expiresAt.Equal(grant.SessionExpiresAt) {
			t.Fatalf("管理员会话绑定字段错误: %d %s %d %s", userID, sessionID, tokenVersion, expiresAt)
		}
		return nil
	})
	if _, err := ledger.AuthorizeTaskTool(context.Background(), validator, token, grant.TaskID, grant.AgentID, "admin_dashboard_snapshot", now); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type adminSessionValidatorFunc func(context.Context, int64, string, int64, time.Time) error

func (validate adminSessionValidatorFunc) ValidateManagedAdminSession(ctx context.Context, userID int64, sessionID string, tokenVersion int64, tokenExpiresAt time.Time) error {
	return validate(ctx, userID, sessionID, tokenVersion, tokenExpiresAt)
}

func testBeginOperationRequest(t *testing.T) (BeginOperationRequest, approvalBindingHashes) {
	t.Helper()
	tool, ok := Find("admin_announcement_draft")
	if !ok {
		t.Fatal("缺少公告草稿工具")
	}
	arguments := map[string]any{
		"body":            map[string]any{"title": "维护公告", "content": "今晚维护", "status": "draft"},
		"idempotency_key": uuid.NewString(),
	}
	target := map[string]any{"audience": "draft_only"}
	resourceVersion := map[string]any{"revision": 3}
	binding, err := approvalBindings(tool, arguments, target, resourceVersion)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	return BeginOperationRequest{
		ApprovalID: uuid.NewString(), TaskID: uuid.NewString(), InvocationID: uuid.NewString(), AgentID: "meijiaoyang", AdminUserID: 9,
		Tool: tool, Arguments: arguments, Target: target, ResourceVersion: resourceVersion, Now: now,
	}, binding
}
