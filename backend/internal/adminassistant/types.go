package adminassistant

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/google/uuid"
)

const (
	Meijiaoyang  = "meijiaoyang"
	Zhengxiatou  = "zhengxiatou"
	maxQueue     = 20
	leaseMS      = 12_000
	maxBody      = 1 << 20
	maxText      = 8 << 10
	maxReply     = 256 << 10
	maxRoundBody = 32 << 20
	maxEvents    = 96
	maxResult    = 1 << 20
)

var agents = [...]string{Meijiaoyang, Zhengxiatou}

var (
	ErrUnavailable = errors.New("AI 助理未启用或运行环境暂不可用")
	ErrInput       = errors.New("请检查输入内容及配置范围")
	ErrNotFound    = errors.New("找不到此会话或任务")
	ErrConflict    = errors.New("当前状态已变化，请刷新后再试")
	ErrQueue       = errors.New("等待队列已满，请稍后再试")
	ErrPaused      = errors.New("助理已暂停，请恢复后再派发任务")
	ErrCapacity    = errors.New("助理存储接近上限，请保留历史并清理不再使用的会话")
	ErrBudget      = errors.New("已达到该助理的日或月模型 Token 预算")
	ErrLease       = errors.New("执行槽已释放")
	ErrSteps       = errors.New("任务已达到调用次数上限，请缩小问题范围")
	ErrContext     = errors.New("本轮内容超过上下文上限，请精简任务或调整配置")
	ErrWorker      = errors.New("助理进程未就绪或连接中断，请检查运行状态后重新派发")
	ErrTimeout     = errors.New("任务已达到运行时限，请缩小问题范围")
	ErrTool        = errors.New("工具未授权或参数不匹配，本次操作未执行")
	ErrBusy        = errors.New("助理暂时忙，请稍后重试")
	ErrLarge       = errors.New("请求过长，请精简后再发送")
	ErrSession     = errors.New("管理员会话已失效，请重新登录或在当前设备恢复任务")
	ErrModel       = errors.New("模型暂不可用，请检查当前管理员名下的 Key、分组和模型白名单")
	ErrNoKnowledge = errors.New("已发布知识中没有可用依据，请由管理员人工回复")
)

type Session struct {
	binding   string
	UserID    int64
	ID        string
	Version   int64
	ExpiresAt time.Time
}

func (s Session) check(ctx context.Context, auth agenttools.AdminSessionValidator) error {
	if auth == nil || s.UserID < 1 || s.ID == "" || !s.ExpiresAt.After(time.Now()) ||
		auth.ValidateManagedAdminSession(ctx, s.UserID, s.ID, s.Version, s.ExpiresAt) != nil {
		return ErrSession
	}
	return nil
}

type Conversation struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Seq     int64  `json:"seq"`
	Updated int64  `json:"updated_at_ms"`
}

type Message struct {
	Pos     int64  `json:"pos"`
	TaskID  string `json:"task_id"`
	Agent   string `json:"agent,omitempty"`
	Text    string `json:"text"`
	Created int64  `json:"created_at_ms"`
}

type RunStatus struct {
	Name            string   `json:"name,omitempty"`
	Avatar          string   `json:"avatar,omitempty"`
	Approval        *Review  `json:"approval,omitempty"`
	Agent           string   `json:"agent"`
	State           string   `json:"state"`
	Phase           string   `json:"phase"`
	Question        string   `json:"question,omitempty"`
	QuestionOptions []string `json:"question_options,omitempty"`
	Draft           string   `json:"draft,omitempty"`
	Detail          string   `json:"detail,omitempty"`
	Updated         int64    `json:"updated_at_ms"`
}

type Task struct {
	HistorySeq   int64            `json:"history_seq,omitempty"`
	Platform     string           `json:"platform,omitempty"`
	Report       *ReportReference `json:"report,omitempty"`
	ID           string           `json:"id"`
	Conversation string           `json:"conversation_id"`
	Created      int64            `json:"created_at_ms"`
	Runs         []RunStatus      `json:"runs"`
}

type Snapshot struct {
	Conversation Conversation `json:"conversation"`
	Messages     []Message    `json:"messages"`
	Tasks        []Task       `json:"tasks"`
}

type Event struct {
	Seq  int64           `json:"seq"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

type Dispatch struct {
	RequestID    string   `json:"request_id"`
	Text         string   `json:"text"`
	Agents       []string `json:"agents"`
	AllowHandoff bool     `json:"allow_handoff"`
	// 只由已验证的飞书事件提供，网页与模型均不能指定回复地址。
	groupHash, replyTo string
}

type ModelConfig struct {
	LimitsVersion  int    `json:"limits_version,omitempty"`
	Avatar         string `json:"avatar,omitempty"`
	Permission     string `json:"permission,omitempty"`
	KeyID          int64  `json:"key_id"`
	GroupID        int64  `json:"group_id"`
	Model          string `json:"model"`
	Name           string `json:"name"`
	Personality    string `json:"personality"`
	Address        string `json:"address"`
	ContextTokens  int    `json:"context_tokens"`
	OutputTokens   int    `json:"output_tokens"`
	MaxSteps       int    `json:"max_steps"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	DailyTokens    int64  `json:"daily_tokens"`
	MonthlyTokens  int64  `json:"monthly_tokens"`
}

func normalizeModelConfigLimits(cfg *ModelConfig) {
	if cfg == nil || cfg.LimitsVersion >= 1 {
		return
	}
	// 旧版模型与任务上限改为自动或不限；日月预算可能是管理员主动设置，不能自动放开。
	if cfg.ContextTokens == 65536 {
		cfg.ContextTokens = 0
	}
	if cfg.OutputTokens == 4096 {
		cfg.OutputTokens = 0
	}
	if cfg.MaxSteps == 30 {
		cfg.MaxSteps = 0
	}
	if cfg.TimeoutSeconds == 180 {
		cfg.TimeoutSeconds = 0
	}
	cfg.LimitsVersion = 1
}

var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/@-]{0,127}$`)
var credentialMemoryPattern = regexp.MustCompile(`(?i)(?:(?:api[_ -]?key|password|passwd|secret|bearer|access[_ -]?token|refresh[_ -]?token)\s*[:=]\s*[^\s]+|(?:sk|ghp|gho|github_pat|xox[baprs])[-_][A-Za-z0-9_-]{16,}|eyJ[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{8,})`)

func (c ModelConfig) valid() bool {
	return (c.Permission == "" || c.Permission == "chat" || c.Permission == "read" || c.Permission == "confirm" || c.Permission == "full") && (c.Avatar == "" || validID(c.Avatar)) && c.KeyID > 0 && c.GroupID > 0 && modelPattern.MatchString(c.Model) &&
		validText(c.Name, 96, true) && validText(c.Personality, 2048, true) && validText(c.Address, 96, true) &&
		c.ContextTokens >= 1 && c.OutputTokens >= 0 &&
		(c.OutputTokens == 0 || c.OutputTokens <= c.ContextTokens) &&
		c.MaxSteps >= 0 &&
		c.TimeoutSeconds >= 0 &&
		c.DailyTokens >= 0 && c.MonthlyTokens >= 0 &&
		(c.DailyTokens == 0 || c.MonthlyTokens == 0 || c.MonthlyTokens >= c.DailyTokens)
}

func isAgent(id string) bool { return id == Meijiaoyang || id == Zhengxiatou }
func validID(id string) bool {
	v, err := uuid.Parse(id)
	return err == nil && v.String() == id
}
func validText(s string, max int, empty bool) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && (empty || strings.TrimSpace(s) != "")
}
func nowMS() int64 { return time.Now().UnixMilli() }

// lease 只存在于协调器，跨进程回调只拿单轮凭据；Worker 无权直接写表。
type lease struct {
	terminal                  bool
	group                     bool
	handoff                   bool
	task, conversation, agent string
	session                   Session
	cfg                       ModelConfig
	revision, generation      int64
	deadline                  int64
	questionOptions           []string
	creditChoice              bool
}

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"parameters"`
}
type toolCall struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}
type transcriptLine struct {
	Role string    `json:"role"`
	Text string    `json:"text,omitempty"`
	Call *toolCall `json:"call,omitempty"`
}
type roundRequest struct {
	visual   ticketVisuals    // 仅协调器持有，不序列化到 Worker 协议。
	Prompt   string           `json:"prompt"`
	Messages []transcriptLine `json:"messages"`
	Tools    []Tool           `json:"tools"`
	Model    string           `json:"model"`
	Context  int              `json:"context_tokens"`
	Output   int              `json:"output_tokens"`
	Token    string           `json:"round_token"`
}
type roundResult struct {
	Token string          `json:"round_token,omitempty"`
	Body  json.RawMessage `json:"body,omitempty"`
	Kind  string          `json:"kind"`
	Text  string          `json:"text,omitempty"`
	Call  *toolCall       `json:"call,omitempty"`
}
