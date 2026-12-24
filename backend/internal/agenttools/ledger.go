package agenttools

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	maxTaskGrantLifetime = 15 * time.Minute
	maxApprovalLifetime  = 30 * time.Minute
	maxLedgerJSONBytes   = 64 * 1024
)

var (
	ErrInvalidTaskGrant       = errors.New("AI 助理任务授权无效")
	ErrApprovalUnavailable    = errors.New("审批不存在、已过期或不可由当前管理员操作")
	ErrStepUpRequired         = errors.New("该操作需要通过二次验证")
	ErrApprovalBindingChanged = errors.New("审批参数或目标数据已变化，请重新预览")
	ErrOperationState         = errors.New("执行记录状态不允许此操作")
)

// TaskAuthorization 保存任务范围和凭证哈希，不保存可重放的 Worker 凭证。
type TaskAuthorization struct {
	ID               string    `json:"-"`
	TaskID           string    `json:"-"`
	AgentID          string    `json:"-"`
	AdminUserID      int64     `json:"-"`
	SessionID        string    `json:"-"`
	TokenVersion     int64     `json:"-"`
	SessionExpiresAt time.Time `json:"-"`
	ToolNames        []string  `json:"-"`
	ExpiresAt        time.Time `json:"-"`
	TokenHash        []byte    `json:"-"`
}

// TaskAuthorizationRequest 是协调器从已经认证的管理员会话派生的任务范围。
type TaskAuthorizationRequest struct {
	TaskID           string    `json:"-"`
	AgentID          string    `json:"-"`
	AdminUserID      int64     `json:"-"`
	SessionID        string    `json:"-"`
	TokenVersion     int64     `json:"-"`
	SessionExpiresAt time.Time `json:"-"`
	ToolNames        []string  `json:"-"`
	ExpiresAt        time.Time `json:"-"`
}

// IssueTaskAuthorization 为一个 Worker 任务生成一次性可见的随机凭证。
// 调用方只能在已经重新验证管理员 JWT、登录会话和角色后调用本函数。
func IssueTaskAuthorization(req TaskAuthorizationRequest, now time.Time) (TaskAuthorization, string, error) {
	now = normalizedNow(now)
	if !isCanonicalUUID(req.TaskID) || !validAgentID(req.AgentID) || req.AdminUserID <= 0 || strings.TrimSpace(req.SessionID) == "" || len(req.SessionID) > 128 || req.TokenVersion < 0 || !req.SessionExpiresAt.After(now) {
		return TaskAuthorization{}, "", ErrInvalidTaskGrant
	}
	if !req.ExpiresAt.After(now) || req.ExpiresAt.After(now.Add(maxTaskGrantLifetime)) || req.ExpiresAt.After(req.SessionExpiresAt) {
		return TaskAuthorization{}, "", ErrInvalidTaskGrant
	}
	if len(req.ToolNames) == 0 || len(req.ToolNames) > 128 {
		return TaskAuthorization{}, "", ErrInvalidTaskGrant
	}
	toolNames := append([]string(nil), req.ToolNames...)
	sort.Strings(toolNames)
	if err := validateToolScope(toolNames); err != nil {
		return TaskAuthorization{}, "", err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return TaskAuthorization{}, "", fmt.Errorf("生成任务授权凭证: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	return TaskAuthorization{
		ID: uuid.NewString(), TaskID: req.TaskID, AgentID: req.AgentID, AdminUserID: req.AdminUserID,
		SessionID: req.SessionID, TokenVersion: req.TokenVersion, SessionExpiresAt: req.SessionExpiresAt.UTC(),
		ToolNames: toolNames, ExpiresAt: req.ExpiresAt.UTC(), TokenHash: hash[:],
	}, token, nil
}

// TaskAuthorizationExpiry 限制任务凭证有效期，并服从登录会话与任务截止时间。
func TaskAuthorizationExpiry(now, sessionExpiresAt, taskDeadline time.Time) time.Time {
	now = normalizedNow(now)
	expiresAt := sessionExpiresAt
	if maxExpiry := now.Add(maxTaskGrantLifetime); expiresAt.After(maxExpiry) {
		expiresAt = maxExpiry
	}
	if !taskDeadline.IsZero() && taskDeadline.Before(expiresAt) {
		expiresAt = taskDeadline
	}
	return expiresAt
}

// allows 检查任务凭证、Agent、工具范围和有效期；外部消息不能修改这些字段。
func (grant TaskAuthorization) allows(token, taskID, agentID, toolName string, now time.Time) bool {
	if !grant.matches(token, taskID, agentID, now) {
		return false
	}
	index := sort.SearchStrings(grant.ToolNames, toolName)
	return index < len(grant.ToolNames) && grant.ToolNames[index] == toolName
}

func (grant TaskAuthorization) matches(token, taskID, agentID string, now time.Time) bool {
	if token == "" || len(grant.TokenHash) != sha256.Size || taskID != grant.TaskID || agentID != grant.AgentID || !grant.ExpiresAt.After(normalizedNow(now)) {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(hash[:], grant.TokenHash) != 1 {
		return false
	}
	return true
}

type ApprovalSnapshot struct {
	ID                  string       `json:"-"`
	TaskID              string       `json:"-"`
	InvocationID        string       `json:"-"`
	AgentID             string       `json:"-"`
	AdminUserID         int64        `json:"-"`
	SessionID           string       `json:"-"`
	ToolName            string       `json:"-"`
	ApprovalMode        ApprovalMode `json:"-"`
	ToolSpecHash        []byte       `json:"-"`
	ArgumentsJSON       []byte       `json:"-"`
	ArgumentsHash       []byte       `json:"-"`
	TargetJSON          []byte       `json:"-"`
	TargetHash          []byte       `json:"-"`
	ResourceVersionJSON []byte       `json:"-"`
	ResourceVersionHash []byte       `json:"-"`
	ExpiresAt           time.Time    `json:"-"`
}

type ApprovalPreviewRequest struct {
	TaskID          string         `json:"-"`
	InvocationID    string         `json:"-"`
	AgentID         string         `json:"-"`
	AdminUserID     int64          `json:"-"`
	SessionID       string         `json:"-"`
	Tool            ToolSpec       `json:"-"`
	Arguments       map[string]any `json:"-"`
	Target          any            `json:"-"`
	ResourceVersion any            `json:"-"`
	ExpiresAt       time.Time      `json:"-"`
}

// BuildApprovalPreview 固化一次写操作预览的工具定义、参数、目标和资源版本摘要。
// 只有注册为可审批的工具能建立快照；manual_only 工具没有审批通道。
func BuildApprovalPreview(req ApprovalPreviewRequest, now time.Time) (ApprovalSnapshot, error) {
	now = normalizedNow(now)
	if !isCanonicalUUID(req.TaskID) || !isCanonicalUUID(req.InvocationID) || !validAgentID(req.AgentID) || req.AdminUserID <= 0 || strings.TrimSpace(req.SessionID) == "" || len(req.SessionID) > 128 {
		return ApprovalSnapshot{}, ErrApprovalBindingChanged
	}
	if req.Tool.Risk != RiskWrite && req.Tool.Risk != RiskHigh && req.Tool.Risk != RiskSensitiveRead {
		return ApprovalSnapshot{}, fmt.Errorf("只允许敏感查询或写操作建立审批快照")
	}
	if req.Tool.Approval != ApprovalPreview && req.Tool.Approval != ApprovalStepUp {
		return ApprovalSnapshot{}, fmt.Errorf("该工具没有可用的自动审批执行路径")
	}
	if !req.ExpiresAt.After(now) || req.ExpiresAt.After(now.Add(maxApprovalLifetime)) {
		return ApprovalSnapshot{}, fmt.Errorf("审批有效期必须在 30 分钟以内")
	}
	bindings, err := approvalBindings(req.Tool, req.Arguments, req.Target, req.ResourceVersion)
	if err != nil {
		return ApprovalSnapshot{}, err
	}
	argumentsJSON, err := marshalBounded(req.Arguments)
	if err != nil {
		return ApprovalSnapshot{}, fmt.Errorf("编码审批参数: %w", err)
	}
	targetJSON, err := marshalBounded(req.Target)
	if err != nil {
		return ApprovalSnapshot{}, fmt.Errorf("编码审批目标: %w", err)
	}
	resourceJSON, err := marshalBounded(req.ResourceVersion)
	if err != nil {
		return ApprovalSnapshot{}, fmt.Errorf("编码资源版本: %w", err)
	}
	return ApprovalSnapshot{
		ID: uuid.NewString(), TaskID: req.TaskID, InvocationID: req.InvocationID, AgentID: req.AgentID,
		AdminUserID: req.AdminUserID, SessionID: req.SessionID, ToolName: req.Tool.Name, ApprovalMode: req.Tool.Approval,
		ToolSpecHash: bindings.toolSpec, ArgumentsJSON: argumentsJSON, ArgumentsHash: bindings.arguments,
		TargetJSON: targetJSON, TargetHash: bindings.target, ResourceVersionJSON: resourceJSON,
		ResourceVersionHash: bindings.resource, ExpiresAt: req.ExpiresAt.UTC(),
	}, nil
}

type OperationStatus string

const (
	OperationExecuting OperationStatus = "executing"
	OperationCompleted OperationStatus = "completed"
	OperationFailed    OperationStatus = "failed"
	OperationUncertain OperationStatus = "uncertain"
)

type ToolOperation struct {
	ID           string          `json:"id"`
	ApprovalID   string          `json:"approval_id"`
	TaskID       string          `json:"task_id"`
	InvocationID string          `json:"invocation_id"`
	ToolName     string          `json:"tool_name"`
	Status       OperationStatus `json:"status"`
	Receipt      json.RawMessage `json:"receipt,omitempty"`
	RequestHash  []byte          `json:"-"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type ExecutionLedger struct {
	db *sql.DB
}

type AdminSessionValidator interface {
	ValidateManagedAdminSession(ctx context.Context, userID int64, sessionID string, tokenVersion int64, tokenExpiresAt time.Time) error
}

func NewExecutionLedger(db *sql.DB) (*ExecutionLedger, error) {
	if db == nil {
		return nil, fmt.Errorf("AI 助理执行账本数据库未配置")
	}
	return &ExecutionLedger{db: db}, nil
}

// 每次调用前重新验证任务凭证、固定范围和管理员会话，无法确认身份时拒绝。
func (l *ExecutionLedger) AuthorizeTaskTool(ctx context.Context, validator AdminSessionValidator, token, taskID, agentID, toolName string, now time.Time) (TaskAuthorization, error) {
	if toolName == "" {
		return TaskAuthorization{}, ErrInvalidTaskGrant
	}
	grant, err := l.ValidateTask(ctx, validator, token, taskID, agentID, now)
	if err != nil {
		return TaskAuthorization{}, err
	}
	if !grant.allows(token, taskID, agentID, toolName, now) {
		return TaskAuthorization{}, ErrInvalidTaskGrant
	}
	return grant, nil
}

// ValidateTask 只核对任务身份和有效期，用于搜索及群内协作；业务调用还必须验证具体工具。
func (l *ExecutionLedger) ValidateTask(ctx context.Context, validator AdminSessionValidator, token, taskID, agentID string, now time.Time) (TaskAuthorization, error) {
	if validator == nil {
		return TaskAuthorization{}, ErrInvalidTaskGrant
	}
	grant, err := l.checkTaskAuthorization(ctx, token, taskID, agentID, now)
	if err != nil {
		return TaskAuthorization{}, err
	}
	if err := validator.ValidateManagedAdminSession(ctx, grant.AdminUserID, grant.SessionID, grant.TokenVersion, grant.SessionExpiresAt); err != nil {
		return TaskAuthorization{}, err
	}
	return grant, nil
}

func (l *ExecutionLedger) CreateTaskAuthorization(ctx context.Context, validator AdminSessionValidator, grant TaskAuthorization) error {
	if validator == nil {
		return ErrInvalidTaskGrant
	}
	if err := validator.ValidateManagedAdminSession(ctx, grant.AdminUserID, grant.SessionID, grant.TokenVersion, grant.SessionExpiresAt); err != nil {
		return err
	}
	return l.saveTaskAuthorization(ctx, grant)
}

func (l *ExecutionLedger) saveTaskAuthorization(ctx context.Context, grant TaskAuthorization) error {
	now := time.Now().UTC()
	if l == nil || l.db == nil || !isCanonicalUUID(grant.ID) || !isCanonicalUUID(grant.TaskID) || !validAgentID(grant.AgentID) || grant.AdminUserID <= 0 || grant.SessionID == "" || len(grant.SessionID) > 128 || grant.TokenVersion < 0 || !grant.SessionExpiresAt.After(now) || len(grant.TokenHash) != sha256.Size || !grant.ExpiresAt.After(now) || grant.ExpiresAt.After(now.Add(maxTaskGrantLifetime)) || grant.ExpiresAt.After(grant.SessionExpiresAt) {
		return ErrInvalidTaskGrant
	}
	if err := validateToolScope(grant.ToolNames); err != nil {
		return err
	}
	toolNames, err := json.Marshal(grant.ToolNames)
	if err != nil {
		return err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启 AI 助理任务授权事务: %w", err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE admin_ai_task_authorizations SET revoked_at=$3
		WHERE task_id=$1 AND agent_id=$2 AND revoked_at IS NULL`, grant.TaskID, grant.AgentID, now); err != nil {
		return fmt.Errorf("轮换 AI 助理任务授权: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_ai_task_authorizations
		(id, task_id, agent_id, admin_user_id, session_id, token_version, session_expires_at, token_hash, tool_names, expires_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,NOW())`, grant.ID, grant.TaskID, grant.AgentID,
		grant.AdminUserID, grant.SessionID, grant.TokenVersion, grant.SessionExpiresAt, grant.TokenHash, string(toolNames), grant.ExpiresAt)
	if err != nil {
		return fmt.Errorf("保存 AI 助理任务授权: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 AI 助理任务授权: %w", err)
	}
	return nil
}

// CheckTaskAuthorization 验证 Worker 凭证和固定工具范围。调用方仍须按返回身份
// 重新验证管理员、登录会话和任务状态，数据库授权记录本身不能替代登录校验。
func (l *ExecutionLedger) checkTaskAuthorization(ctx context.Context, token, taskID, agentID string, now time.Time) (TaskAuthorization, error) {
	if l == nil || l.db == nil || token == "" || len(token) > 128 || !isCanonicalUUID(taskID) || !validAgentID(agentID) {
		return TaskAuthorization{}, ErrInvalidTaskGrant
	}
	hash := sha256.Sum256([]byte(token))
	var grant TaskAuthorization
	var toolNamesJSON []byte
	var revokedAt sql.NullTime
	err := l.db.QueryRowContext(ctx, `SELECT id::text, task_id::text, agent_id, admin_user_id, session_id,
		token_version, session_expires_at, tool_names, expires_at, revoked_at FROM admin_ai_task_authorizations
		WHERE token_hash=$1 AND task_id=$2 AND agent_id=$3`, hash[:], taskID, agentID).Scan(
		&grant.ID, &grant.TaskID, &grant.AgentID, &grant.AdminUserID, &grant.SessionID,
		&grant.TokenVersion, &grant.SessionExpiresAt, &toolNamesJSON, &grant.ExpiresAt, &revokedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TaskAuthorization{}, ErrInvalidTaskGrant
		}
		return TaskAuthorization{}, fmt.Errorf("读取 AI 助理任务授权: %w", err)
	}
	grant.TokenHash = append([]byte(nil), hash[:]...)
	if revokedAt.Valid || !grant.SessionExpiresAt.After(normalizedNow(now)) || grant.ExpiresAt.After(grant.SessionExpiresAt) || json.Unmarshal(toolNamesJSON, &grant.ToolNames) != nil || !grant.matches(token, taskID, agentID, now) {
		return TaskAuthorization{}, ErrInvalidTaskGrant
	}
	return grant, nil
}

// 旧代次退出时只撤销自己持有的凭证，避免误伤同任务刚刚恢复的执行者。
func (l *ExecutionLedger) RevokeIssuedGrant(ctx context.Context, taskID, agentID, token string, now time.Time) error {
	if l == nil || l.db == nil || token == "" || len(token) > 128 || !isCanonicalUUID(taskID) || !validAgentID(agentID) {
		return ErrInvalidTaskGrant
	}
	hash := sha256.Sum256([]byte(token))
	_, err := l.db.ExecContext(ctx, `UPDATE admin_ai_task_authorizations SET revoked_at=$4
		WHERE task_id=$1 AND agent_id=$2 AND token_hash=$3 AND revoked_at IS NULL`, taskID, agentID, hash[:], normalizedNow(now))
	return err
}

func (l *ExecutionLedger) RevokeTaskAuthorization(ctx context.Context, taskID, agentID string, now time.Time) error {
	if l == nil || l.db == nil || !isCanonicalUUID(taskID) || !validAgentID(agentID) {
		return ErrInvalidTaskGrant
	}
	_, err := l.db.ExecContext(ctx, `UPDATE admin_ai_task_authorizations SET revoked_at=COALESCE(revoked_at,$3)
		WHERE task_id=$1 AND agent_id=$2 AND revoked_at IS NULL`, taskID, agentID, normalizedNow(now))
	if err != nil {
		return fmt.Errorf("撤销 AI 助理任务授权: %w", err)
	}
	return nil
}

func (l *ExecutionLedger) CreateTaskApproval(ctx context.Context, validator AdminSessionValidator, token string, preview ApprovalSnapshot, now time.Time) error {
	grant, err := l.AuthorizeTaskTool(ctx, validator, token, preview.TaskID, preview.AgentID, preview.ToolName, now)
	if err != nil {
		return err
	}
	if grant.AdminUserID != preview.AdminUserID || grant.SessionID != preview.SessionID || preview.ExpiresAt.After(grant.ExpiresAt) || preview.ExpiresAt.After(grant.SessionExpiresAt) {
		return ErrApprovalUnavailable
	}
	return l.createApproval(ctx, preview)
}

func (l *ExecutionLedger) createApproval(ctx context.Context, preview ApprovalSnapshot) error {
	now := time.Now().UTC()
	if l == nil || l.db == nil || !isCanonicalUUID(preview.ID) || !isCanonicalUUID(preview.TaskID) || !isCanonicalUUID(preview.InvocationID) || preview.AdminUserID <= 0 || !validAgentID(preview.AgentID) || strings.TrimSpace(preview.SessionID) == "" || len(preview.SessionID) > 128 || len(preview.ToolSpecHash) != sha256.Size || len(preview.ArgumentsHash) != sha256.Size || len(preview.TargetHash) != sha256.Size || len(preview.ResourceVersionHash) != sha256.Size {
		return ErrApprovalBindingChanged
	}
	if preview.ToolName == "" || (preview.ApprovalMode != ApprovalPreview && preview.ApprovalMode != ApprovalStepUp) || !preview.ExpiresAt.After(now) || preview.ExpiresAt.After(now.Add(maxApprovalLifetime)) {
		return ErrApprovalBindingChanged
	}
	if !validBoundJSON(preview.ArgumentsJSON, preview.ArgumentsHash) || !validBoundJSON(preview.TargetJSON, preview.TargetHash) || !validBoundJSON(preview.ResourceVersionJSON, preview.ResourceVersionHash) {
		return ErrApprovalBindingChanged
	}
	tool, ok := Find(preview.ToolName)
	if !ok {
		return ErrApprovalBindingChanged
	}
	var arguments map[string]any
	var target, resourceVersion any
	if json.Unmarshal(preview.ArgumentsJSON, &arguments) != nil || json.Unmarshal(preview.TargetJSON, &target) != nil || json.Unmarshal(preview.ResourceVersionJSON, &resourceVersion) != nil {
		return ErrApprovalBindingChanged
	}
	bindings, err := approvalBindings(tool, arguments, target, resourceVersion)
	if err != nil || tool.Approval != preview.ApprovalMode || !equalHash(preview.ToolSpecHash, bindings.toolSpec) || !equalHash(preview.ArgumentsHash, bindings.arguments) || !equalHash(preview.TargetHash, bindings.target) || !equalHash(preview.ResourceVersionHash, bindings.resource) {
		return ErrApprovalBindingChanged
	}
	_, err = l.db.ExecContext(ctx, `INSERT INTO admin_ai_tool_approvals
		(id,task_id,invocation_id,agent_id,admin_user_id,session_id,tool_name,approval_mode,
		 tool_spec_hash,arguments_json,arguments_hash,target_json,target_hash,resource_version_json,
		 resource_version_hash,state,expires_at,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12::jsonb,$13,$14::jsonb,$15,'pending',$16,NOW(),NOW())`,
		preview.ID, preview.TaskID, preview.InvocationID, preview.AgentID, preview.AdminUserID, preview.SessionID,
		preview.ToolName, preview.ApprovalMode, preview.ToolSpecHash, string(preview.ArgumentsJSON), preview.ArgumentsHash,
		string(preview.TargetJSON), preview.TargetHash, string(preview.ResourceVersionJSON), preview.ResourceVersionHash, preview.ExpiresAt)
	if err != nil {
		return fmt.Errorf("保存 AI 助理审批快照: %w", err)
	}
	return nil
}

// DecideApproval 只能由站内 JWT 认证后的管理员路由调用。相同管理员可在另一设备
// 使用自己的有效会话审批；不同管理员不能代批。高风险工具须由门控路由确认 step-up，
// stepUpVerified 只能来自 EnforceStepUpAlways 或等价的服务端验证结果。
func (l *ExecutionLedger) DecideApproval(ctx context.Context, approvalID string, adminUserID int64, sessionID string, approve, stepUpVerified bool, now time.Time) error {
	if l == nil || l.db == nil || !isCanonicalUUID(approvalID) || adminUserID <= 0 || strings.TrimSpace(sessionID) == "" || len(sessionID) > 128 {
		return ErrApprovalUnavailable
	}
	var mode ApprovalMode
	if err := l.db.QueryRowContext(ctx, `SELECT approval_mode FROM admin_ai_tool_approvals
		WHERE id=$1 AND admin_user_id=$2`, approvalID, adminUserID).Scan(&mode); err != nil {
		return approvalLookupError(err)
	}
	if approve && mode == ApprovalStepUp && !stepUpVerified {
		return ErrStepUpRequired
	}
	state := "rejected"
	if approve {
		state = "approved"
	}
	result, err := l.db.ExecContext(ctx, `UPDATE admin_ai_tool_approvals SET state=$3,decided_by=$2,
		decision_session_id=$4,decided_at=$5,updated_at=$5 WHERE id=$1 AND admin_user_id=$2
		AND state='pending' AND expires_at>$5`, approvalID, adminUserID, state, sessionID, normalizedNow(now))
	if err != nil {
		return fmt.Errorf("更新 AI 助理审批状态: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrApprovalUnavailable
	}
	return nil
}

type BeginOperationRequest struct {
	ApprovalID      string         `json:"-"`
	TaskID          string         `json:"-"`
	InvocationID    string         `json:"-"`
	AgentID         string         `json:"-"`
	AdminUserID     int64          `json:"-"`
	Tool            ToolSpec       `json:"-"`
	Arguments       map[string]any `json:"-"`
	Target          any            `json:"-"`
	ResourceVersion any            `json:"-"`
	Now             time.Time      `json:"-"`
}

// BeginApprovedOperation 原子消费审批并创建唯一执行记录。调用方只有在 New=true 时
// 才可进入业务事务；重试返回旧记录，不得重放操作。调用方还必须在业务事务内重查资源版本。
func (l *ExecutionLedger) BeginTaskOperation(ctx context.Context, validator AdminSessionValidator, token string, req BeginOperationRequest) (ToolOperation, bool, error) {
	grant, err := l.AuthorizeTaskTool(ctx, validator, token, req.TaskID, req.AgentID, req.Tool.Name, req.Now)
	if err != nil {
		return ToolOperation{}, false, err
	}
	if grant.AdminUserID != req.AdminUserID {
		return ToolOperation{}, false, ErrApprovalUnavailable
	}
	return l.beginApprovedOperation(ctx, req)
}

func (l *ExecutionLedger) beginApprovedOperation(ctx context.Context, req BeginOperationRequest) (ToolOperation, bool, error) {
	if l == nil || l.db == nil || !isCanonicalUUID(req.ApprovalID) || !isCanonicalUUID(req.TaskID) || !isCanonicalUUID(req.InvocationID) || !validAgentID(req.AgentID) || req.AdminUserID <= 0 {
		return ToolOperation{}, false, ErrApprovalUnavailable
	}
	bindings, err := approvalBindings(req.Tool, req.Arguments, req.Target, req.ResourceVersion)
	if err != nil {
		return ToolOperation{}, false, err
	}
	now := normalizedNow(req.Now)
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return ToolOperation{}, false, fmt.Errorf("开启 AI 助理执行账本事务: %w", err)
	}
	defer tx.Rollback()

	var taskID, invocationID string
	var adminID int64
	var agentID, toolName string
	var mode ApprovalMode
	var state string
	var toolHash, argumentsHash, targetHash, resourceHash []byte
	var expiresAt time.Time
	var operationID sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT task_id::text,invocation_id::text,admin_user_id,agent_id,tool_name,
		approval_mode,state,tool_spec_hash,arguments_hash,target_hash,resource_version_hash,expires_at,operation_id::text
		FROM admin_ai_tool_approvals WHERE id=$1 FOR UPDATE`, req.ApprovalID).Scan(
		&taskID, &invocationID, &adminID, &agentID, &toolName, &mode, &state, &toolHash, &argumentsHash,
		&targetHash, &resourceHash, &expiresAt, &operationID)
	if err != nil {
		return ToolOperation{}, false, approvalLookupError(err)
	}
	if taskID != req.TaskID || invocationID != req.InvocationID || adminID != req.AdminUserID || agentID != req.AgentID || toolName != req.Tool.Name {
		return ToolOperation{}, false, ErrApprovalUnavailable
	}
	if state == "consumed" && operationID.Valid {
		operation, loadErr := scanOperation(tx.QueryRowContext(ctx, `SELECT id::text,approval_id::text,task_id::text,
			invocation_id::text,tool_name,status,receipt,created_at,updated_at,request_hash FROM admin_ai_tool_operations WHERE id=$1`, operationID.String))
		if loadErr == nil && !equalHash(operation.RequestHash, bindings.request) {
			return ToolOperation{}, false, ErrApprovalBindingChanged
		}
		return operation, false, loadErr
	}
	if state != "approved" || !expiresAt.After(now) {
		return ToolOperation{}, false, ErrApprovalUnavailable
	}
	if mode != req.Tool.Approval || !equalHash(toolHash, bindings.toolSpec) || !equalHash(argumentsHash, bindings.arguments) || !equalHash(targetHash, bindings.target) || !equalHash(resourceHash, bindings.resource) {
		return ToolOperation{}, false, ErrApprovalBindingChanged
	}
	operationIDValue := uuid.NewString()
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_ai_tool_operations
		(id,approval_id,task_id,invocation_id,admin_user_id,agent_id,tool_name,tool_spec_hash,request_hash,status,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'executing',$10,$10)`, operationIDValue, req.ApprovalID, req.TaskID,
		req.InvocationID, req.AdminUserID, agentID, toolName, bindings.toolSpec, bindings.request, now)
	if err != nil {
		return ToolOperation{}, false, fmt.Errorf("创建唯一 AI 助理执行记录: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE admin_ai_tool_approvals SET state='consumed',operation_id=$2,
		consumed_at=$3,updated_at=$3 WHERE id=$1 AND state='approved' AND expires_at>$3`, req.ApprovalID, operationIDValue, now)
	if err != nil {
		return ToolOperation{}, false, fmt.Errorf("消费 AI 助理审批: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil || rows != 1 {
		if err != nil {
			return ToolOperation{}, false, err
		}
		return ToolOperation{}, false, ErrApprovalUnavailable
	}
	if err := tx.Commit(); err != nil {
		return ToolOperation{}, false, fmt.Errorf("提交 AI 助理执行账本: %w", err)
	}
	return ToolOperation{ID: operationIDValue, ApprovalID: req.ApprovalID, TaskID: req.TaskID,
		InvocationID: req.InvocationID, ToolName: toolName, Status: OperationExecuting, CreatedAt: now, UpdatedAt: now}, true, nil
}

// FinishTaskOperation 只记录已脱敏的结构化收据；不能传入原始请求、凭据或模型推理。
func (l *ExecutionLedger) FinishTaskOperation(ctx context.Context, validator AdminSessionValidator, token, taskID, agentID, toolName, operationID string, status OperationStatus, receipt any, now time.Time) error {
	if _, err := l.AuthorizeTaskTool(ctx, validator, token, taskID, agentID, toolName, now); err != nil {
		return err
	}
	return l.finishOperation(ctx, taskID, agentID, toolName, operationID, status, receipt, now)
}

func (l *ExecutionLedger) finishOperation(ctx context.Context, taskID, agentID, toolName, operationID string, status OperationStatus, receipt any, now time.Time) error {
	if l == nil || l.db == nil || !isCanonicalUUID(operationID) || !isCanonicalUUID(taskID) || !validAgentID(agentID) || (status != OperationCompleted && status != OperationFailed && status != OperationUncertain) {
		return ErrOperationState
	}
	if strings.TrimSpace(toolName) == "" {
		return ErrOperationState
	}
	receiptJSON, err := marshalBounded(receipt)
	if err != nil {
		return fmt.Errorf("编码执行回执: %w", err)
	}
	result, err := l.db.ExecContext(ctx, `UPDATE admin_ai_tool_operations SET status=$5,receipt=$6::jsonb,updated_at=$7
		WHERE id=$1 AND task_id=$2 AND agent_id=$3 AND tool_name=$4 AND status='executing'`, operationID, taskID, agentID, toolName, status, string(receiptJSON), normalizedNow(now))
	if err != nil {
		return fmt.Errorf("记录 AI 助理执行结果: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrOperationState
	}
	return nil
}

type approvalBindingHashes struct {
	toolSpec  []byte
	arguments []byte
	target    []byte
	resource  []byte
	request   []byte
}

func approvalBindings(tool ToolSpec, arguments map[string]any, target, resourceVersion any) (approvalBindingHashes, error) {
	if tool.Risk != RiskWrite && tool.Risk != RiskHigh && tool.Risk != RiskSensitiveRead || (tool.Approval != ApprovalPreview && tool.Approval != ApprovalStepUp) {
		return approvalBindingHashes{}, ErrApprovalBindingChanged
	}
	registered, ok := Find(tool.Name)
	if !ok {
		return approvalBindingHashes{}, ErrApprovalBindingChanged
	}
	registeredJSON, err := json.Marshal(registered)
	if err != nil {
		return approvalBindingHashes{}, err
	}
	toolJSON, err := json.Marshal(tool)
	if err != nil {
		return approvalBindingHashes{}, err
	}
	registeredHash := sha256.Sum256(registeredJSON)
	toolHash := sha256.Sum256(toolJSON)
	if subtle.ConstantTimeCompare(registeredHash[:], toolHash[:]) != 1 {
		return approvalBindingHashes{}, ErrApprovalBindingChanged
	}
	if err := ValidateCall(tool, arguments); err != nil {
		return approvalBindingHashes{}, err
	}
	if !strings.HasPrefix(tool.Name, "admin_lottery_") && containsSensitiveInputKey(arguments) {
		return approvalBindingHashes{}, fmt.Errorf("涉及密钥或凭据的参数只能由管理员在页面中人工操作")
	}
	argumentsJSON, err := marshalBounded(arguments)
	if err != nil {
		return approvalBindingHashes{}, err
	}
	targetJSON, err := marshalBounded(target)
	if err != nil {
		return approvalBindingHashes{}, err
	}
	resourceJSON, err := marshalBounded(resourceVersion)
	if err != nil {
		return approvalBindingHashes{}, err
	}
	argumentsHash := sha256.Sum256(argumentsJSON)
	targetHash := sha256.Sum256(targetJSON)
	resourceHash := sha256.Sum256(resourceJSON)
	requestHash := sha256.Sum256(append(append(append(append([]byte(tool.Name+"\x00"), toolHash[:]...), argumentsHash[:]...), targetHash[:]...), resourceHash[:]...))
	return approvalBindingHashes{toolSpec: toolHash[:], arguments: argumentsHash[:], target: targetHash[:], resource: resourceHash[:], request: requestHash[:]}, nil
}

func marshalBounded(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxLedgerJSONBytes {
		return nil, fmt.Errorf("审批数据不能超过 %d 字节", maxLedgerJSONBytes)
	}
	return encoded, nil
}

func validBoundJSON(encoded, expectedHash []byte) bool {
	if len(encoded) == 0 || len(encoded) > maxLedgerJSONBytes || len(expectedHash) != sha256.Size || !json.Valid(encoded) {
		return false
	}
	var value any
	if err := json.Unmarshal(encoded, &value); err != nil {
		return false
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return false
	}
	hash := sha256.Sum256(canonical)
	return subtle.ConstantTimeCompare(hash[:], expectedHash) == 1
}

func containsSensitiveInputKey(value any) bool {
	sensitive := map[string]struct{}{
		"key": {}, "api_key": {}, "api_key_value": {}, "access_token": {}, "refresh_token": {},
		"token": {}, "password": {}, "secret": {}, "client_secret": {}, "authorization": {},
		"credential": {}, "private_key": {},
	}
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if _, ok := sensitive[strings.ToLower(strings.TrimSpace(key))]; ok || containsSensitiveInputKey(nested) {
				return true
			}
		}
	case []any:
		for _, nested := range typed {
			if containsSensitiveInputKey(nested) {
				return true
			}
		}
	}
	return false
}

func validateToolScope(toolNames []string) error {
	if len(toolNames) == 0 || len(toolNames) > 128 {
		return ErrInvalidTaskGrant
	}
	for index, name := range toolNames {
		tool, ok := Find(name)
		if !ok || tool.Approval == ApprovalManual || (index > 0 && toolNames[index-1] >= name) {
			return ErrInvalidTaskGrant
		}
	}
	return nil
}

func scanOperation(row interface{ Scan(...any) error }) (ToolOperation, error) {
	var operation ToolOperation
	var receipt []byte
	err := row.Scan(&operation.ID, &operation.ApprovalID, &operation.TaskID, &operation.InvocationID,
		&operation.ToolName, &operation.Status, &receipt, &operation.CreatedAt, &operation.UpdatedAt, &operation.RequestHash)
	if err != nil {
		return ToolOperation{}, err
	}
	operation.Receipt = append(json.RawMessage(nil), receipt...)
	return operation, nil
}

func approvalLookupError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrApprovalUnavailable
	}
	return fmt.Errorf("读取 AI 助理审批: %w", err)
}

func equalHash(left, right []byte) bool {
	return len(left) == sha256.Size && len(right) == sha256.Size && subtle.ConstantTimeCompare(left, right) == 1
}

func isCanonicalUUID(value string) bool {
	parsed, err := uuid.Parse(value)
	return err == nil && parsed.String() == value
}

func validAgentID(value string) bool {
	return value == "meijiaoyang" || value == "zhengxiatou"
}

func normalizedNow(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value.UTC()
}
