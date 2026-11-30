package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type claudeWebBindingKey struct{}
type claudeWebUserScopeKey struct{}
type claudeWebBinding struct {
	ID           string
	Scope        string
	Client       string
	Config       string
	AccountID    int64
	Org          string
	WebID        string
	Parent       string
	Matched      int
	ParentConfig string
	LegacyConfig string
	Identity     claudeWebRequestIdentity
	Source       *ParsedRequest
}

type claudeWebTurn struct {
	StopReason     string
	ID             string
	State          string
	Assistant      string
	Cipher         string
	PromptHash     string
	RequestID      string
	Usage          ClaudeUsage
	Expires        time.Time
	Hash           string
	Logical        string
	Error          string
	Detached       bool
	RecoveryParent string
	RecoveryHash   string
}

func claudeWebBoundAccount(ctx context.Context) int64 {
	if b, ok := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding); ok {
		return b.AccountID
	}
	return 0
}

func (s *ClaudeWebService) historyHash(history []json.RawMessage) string {
	encoded, _ := json.Marshal(history)
	return s.hash(encoded)
}

func (s *ClaudeWebService) binding(ctx context.Context, c *gin.Context, parsed *ParsedRequest, skipNewScope bool) (*claudeWebBinding, error) {
	if parsed.SessionContext == nil || parsed.SessionContext.APIKeyID <= 0 {
		return nil, nil
	}
	b := &claudeWebBinding{Parent: "00000000-0000-4000-8000-000000000000", Source: parsed}
	userID, _ := ctx.Value(claudeWebUserScopeKey{}).(int64)
	b.Scope = s.hash([]byte(fmt.Sprintf("%d:%d:%d", userID, parsed.SessionContext.APIKeyID, derefGroupID(parsed.GroupID))))
	client := ClaudeCodeSessionIDFromHeader(c)
	if client == "" {
		if metadata := ParseMetadataUserID(parsed.MetadataUserID); metadata != nil {
			client = metadata.SessionID
		}
	}
	if client != "" {
		b.Client = s.hash([]byte(b.Scope + ":" + client))
	}
	if s.db == nil {
		return nil, errors.New("Web 会话存储尚未就绪")
	}
	if skipNewScope {
		var exists bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM claude_web_conversations WHERE scope_hash=$1)", b.Scope).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			// 普通账号不遍历 Web 消息历史；真正分配到 Web 后才在会话锁内解析。
			return b, nil
		}
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(parsed.Body.Bytes(), &envelope) != nil {
		return nil, nil
	}
	var messages []json.RawMessage
	if json.Unmarshal(envelope["messages"], &messages) != nil {
		return nil, nil
	}
	for i, raw := range messages {
		canonical, err := claudeweb.CanonicalMessage(raw)
		if err != nil {
			return nil, err
		}
		messages[i] = canonical
	}
	identity, err := s.webRequestIdentity(parsed.Body.Bytes(), messages)
	if err != nil {
		return nil, err
	}
	b.Identity, b.Config = identity, identity.Context
	if b.Client != "" {
		var storedConfig string
		err := s.db.QueryRowContext(ctx, `SELECT id::text,config_hash,account_id,org_uuid,web_uuid::text
          FROM claude_web_conversations WHERE scope_hash=$1 AND client_hash=$2`, b.Scope, b.Client).Scan(&b.ID, &storedConfig, &b.AccountID, &b.Org, &b.WebID)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if err == nil && storedConfig != identity.Context && storedConfig != identity.Legacy {
			return nil, errors.New("这个 Web 会话的模型或系统提示已变化，或旧版配置尚未核对，请新建会话")
		}
		if err == nil && storedConfig != identity.Context {
			b.LegacyConfig = storedConfig
		}
	}
	for count := len(messages) - 1; count > 0; count-- {
		var row struct {
			Role string `json:"role"`
		}
		_ = json.Unmarshal(messages[count-1], &row)
		if row.Role != "assistant" {
			continue
		}
		var candidate claudeWebBinding
		query := `SELECT c.id::text,c.account_id,c.org_uuid,c.web_uuid::text,t.assistant_uuid,t.config_hash,t.detached,c.config_hash
            FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id
            WHERE c.scope_hash=$1 AND c.config_hash IN ($2,$5) AND t.history_hash=$3
              AND t.state IN ('completed','delivered') AND ($4='' OR c.id::text=$4)
            ORDER BY t.updated_at DESC LIMIT 2`
		rows, err := s.db.QueryContext(ctx, query, b.Scope, b.Config, s.historyHash(messages[:count]), b.ID, identity.Legacy)
		if err != nil {
			return nil, err
		}
		matches := 0
		detached := false
		var storedConfig string
		for rows.Next() {
			matches++
			if err := rows.Scan(&candidate.ID, &candidate.AccountID, &candidate.Org, &candidate.WebID, &candidate.Parent, &candidate.ParentConfig, &detached, &storedConfig); err != nil {
				rows.Close()
				return nil, err
			}
		}
		rowErr := rows.Err()
		rows.Close()
		if rowErr != nil {
			return nil, rowErr
		}
		if matches > 1 {
			return nil, errors.New("找到了多个相同历史的 Web 会话，请提供会话 ID")
		}
		if matches == 1 {
			candidate.Scope, candidate.Client, candidate.Config, candidate.Matched = b.Scope, b.Client, b.Config, count
			candidate.Identity = identity
			candidate.Source = parsed
			if storedConfig != identity.Context {
				candidate.LegacyConfig = storedConfig
			}
			if detached {
				// 事实进度与网页原文不同：在同一 chat 新建分支，完整携带客户端已见历史。
				candidate.Parent, candidate.ParentConfig, candidate.Matched = "00000000-0000-4000-8000-000000000000", "", 0
			}
			return &candidate, nil
		}
	}
	// 明确会话 ID 的首轮重试允许回查同一个根轮次；不能把编辑过的完整历史发进旧树。
	if b.ID != "" && len(messages) > 1 {
		return nil, errors.New("消息历史与原 Web 会话不一致，请新建会话")
	}
	return b, nil
}

func (s *GatewayService) PrepareClaudeWebSession(ctx context.Context, c *gin.Context, parsed *ParsedRequest, userID int64) (context.Context, error) {
	if s.settingService == nil || s.settingService.claudeWeb == nil {
		return ctx, nil
	}
	ctx = context.WithValue(ctx, claudeWebUserScopeKey{}, userID)
	b, err := s.settingService.claudeWeb.binding(ctx, c, parsed, true)
	if err != nil {
		return ctx, err
	}
	if b == nil {
		return ctx, nil
	}
	if b.AccountID > 0 && !s.settingService.IsClaudeWebEnabled(ctx) {
		return ctx, ErrClaudeWebDisabled
	}
	return context.WithValue(ctx, claudeWebBindingKey{}, b), nil
}

func (s *ClaudeWebService) conversationLease(ctx context.Context, identity string) (func(), bool, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	discard := func() {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
	}
	sum := sha256.Sum256([]byte("claude-web:" + identity))
	key := int64(binary.BigEndian.Uint64(sum[:8]))
	waitCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	var acquired bool
	if err = conn.QueryRowContext(waitCtx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired); err != nil {
		discard()
		return nil, false, err
	}
	if !acquired {
		if _, err = conn.ExecContext(waitCtx, "SELECT pg_advisory_lock($1)", key); err != nil {
			discard()
			return nil, false, errors.New("这个 Web 会话仍在处理上一轮，请稍后重试")
		}
	}
	return func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(cleanup, "SELECT pg_advisory_unlock($1)", key); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}, !acquired, nil
}

const claudeWebTurnColumns = `id::text,state,assistant_uuid,response_cipher,prompt_hash,request_id,usage,expires_at,
    request_hash,logical_hash,error_message,detached,recovery_parent,recovery_prompt_hash`

func scanClaudeWebTurn(row interface{ Scan(...any) error }) (*claudeWebTurn, error) {
	turn := &claudeWebTurn{}
	var usage []byte
	err := row.Scan(&turn.ID, &turn.State, &turn.Assistant, &turn.Cipher, &turn.PromptHash, &turn.RequestID, &usage, &turn.Expires,
		&turn.Hash, &turn.Logical, &turn.Error, &turn.Detached, &turn.RecoveryParent, &turn.RecoveryHash)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(usage, &turn.Usage); err != nil {
		return nil, err
	}
	return turn, nil
}

func (s *ClaudeWebService) beginTurn(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages, prompt string, queued bool) (*claudeWebTurn, error) {
	raw, _ := json.Marshal(p.History)
	legacy := s.hash(append([]byte(b.Identity.Legacy+":"), raw...))
	identity := b.Identity
	turn, err := scanClaudeWebTurn(s.db.QueryRowContext(ctx, `SELECT `+claudeWebTurnColumns+` FROM claude_web_turns
      WHERE conversation_id=$1 AND parent_uuid=$2 AND (request_hash IN ($3,$4) OR delivery_aliases ? $3)
      ORDER BY (request_hash=$3) DESC,updated_at DESC LIMIT 1`, b.ID, b.Parent, identity.Delivery, legacy))
	if err != nil {
		return nil, err
	}
	if turn != nil {
		if turn.Cipher != "" && turn.Hash != identity.Delivery && turn.Hash != legacy {
			return nil, &claudeWebTurnError{409, "原轮次已按重试时的输出上限交付，请使用该上限读取结果"}
		}
		if turn.Logical == "" && turn.Hash == legacy {
			// 只有完整旧指纹精确命中时才能补写新身份，不能从旧摘要猜测采样参数。
			if _, err := s.db.ExecContext(ctx, `UPDATE claude_web_turns SET logical_hash=$1,config_hash=$2,
              delivery_aliases=delivery_aliases||to_jsonb(request_hash),request_hash=$3,updated_at=NOW()
              WHERE id=$4 AND logical_hash=''`, identity.Logical, identity.Definition, identity.Delivery, turn.ID); err != nil {
				return nil, err
			}
			turn.Hash, turn.Logical = identity.Delivery, identity.Logical
		}
		return turn, claudeWebTerminalError(turn)
	}
	// 不同输出上限只允许接管尚未交付、且能证明是同一生成的轮次。
	rows, err := s.db.QueryContext(ctx, `SELECT `+claudeWebTurnColumns+` FROM claude_web_turns
      WHERE conversation_id=$1 AND parent_uuid=$2 AND (logical_hash=$3 OR logical_hash='')
        AND state<>'failed' AND (state<>'delivered' OR $4 OR logical_hash='') ORDER BY updated_at DESC`,
		b.ID, b.Parent, identity.Logical, queued)
	if err != nil {
		return nil, err
	}
	var candidates []*claudeWebTurn
	for rows.Next() {
		candidate, readErr := scanClaudeWebTurn(rows)
		if readErr != nil {
			rows.Close()
			return nil, readErr
		}
		candidates = append(candidates, candidate)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(candidates) > 1 {
		return nil, &claudeWebTurnError{409, "同一输入有多个未决轮次，请使用原输出上限核对"}
	}
	if len(candidates) == 1 {
		turn = candidates[0]
		if err := claudeWebTerminalError(turn); err != nil {
			return nil, err
		}
		if turn.Logical == "" || turn.Cipher != "" || turn.State == "delivered" || queued {
			return nil, &claudeWebTurnError{409, "原轮次正在处理或已按原上限完成，请使用原输出上限核对"}
		}
		if _, err = s.db.ExecContext(ctx, `UPDATE claude_web_turns SET delivery_aliases=delivery_aliases||to_jsonb(request_hash),
          request_hash=$1,updated_at=NOW() WHERE id=$2`, identity.Delivery, turn.ID); err != nil {
			return nil, err
		}
		turn.Hash = identity.Delivery
		return turn, nil
	}
	turn = &claudeWebTurn{ID: uuid.NewString()}
	turn.RequestID = "claude_web:" + turn.ID
	_, err = s.db.ExecContext(ctx, `INSERT INTO claude_web_turns(id,conversation_id,parent_uuid,request_hash,prompt_hash,state,request_id,logical_hash,config_hash)
       VALUES($1,$2,$3,$4,$5,'prepared',$6,$7,$8) ON CONFLICT(conversation_id,parent_uuid,request_hash) DO NOTHING`,
		turn.ID, b.ID, b.Parent, identity.Delivery, s.hash([]byte(prompt)), turn.RequestID, identity.Logical, identity.Definition)
	if err != nil {
		return nil, err
	}
	return scanClaudeWebTurn(s.db.QueryRowContext(ctx, `SELECT `+claudeWebTurnColumns+`
       FROM claude_web_turns WHERE conversation_id=$1 AND parent_uuid=$2 AND request_hash=$3`, b.ID, b.Parent, identity.Delivery))
}

func (s *ClaudeWebService) recoverTurn(ctx context.Context, client *claudeweb.ClaudeAI, b *claudeWebBinding, turn *claudeWebTurn) (string, error) {
	conversation, err := client.GetConversation(b.WebID)
	if err != nil {
		return "", errors.New("上一轮网页结果仍待核对，请稍后重试当前会话")
	}
	humans := map[string]bool{}
	parent, promptHash := b.Parent, turn.PromptHash
	if turn.RecoveryParent != "" {
		parent, promptHash = turn.RecoveryParent, turn.RecoveryHash
	}
	for _, message := range conversation.Messages {
		if message.Sender == "human" && message.ParentUUID == parent && s.hash([]byte(message.TextContent())) == promptHash {
			humans[message.UUID] = true
		}
	}
	if len(humans) != 1 {
		return "", errors.New("上一轮出现多个相同请求或尚未出现，请稍后核对；不会重复发送")
	}
	result := ""
	matches := 0
	for _, message := range conversation.Messages {
		if message.Sender != "assistant" || !humans[message.ParentUUID] || message.StopReason == "" {
			continue
		}

		text := message.CompletionText()
		if text != "" || message.StopReason == "refusal" {
			matches++
			turn.StopReason = message.StopReason
			result = text
			turn.Assistant = message.UUID
		}
	}
	if matches != 1 {
		return "", errors.New("上一轮结果尚未确认；已保留原会话，请稍后重试，不会重复发送")
	}
	for _, message := range conversation.Messages {
		if message.Sender == "human" && message.ParentUUID == turn.Assistant {
			return "", errors.New("原轮次已有后续消息，请核对完整历史后继续")
		}
	}
	return result, nil
}

func (s *ClaudeWebService) saveTurn(ctx context.Context, b *claudeWebBinding, t *claudeWebTurn, p *claudeweb.PreparedMessages, response map[string]any) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return err
	}
	cipher, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return err
	}
	assistant, _ := json.Marshal(map[string]any{"role": "assistant", "content": response["content"]})
	history := append(append([]json.RawMessage(nil), p.History...), assistant)
	usageMap := map[string]any{}
	usageRaw, _ := json.Marshal(t.Usage)
	_ = json.Unmarshal(usageRaw, &usageMap)
	usageMap["metering_source"] = "kiro_weighted_v1_estimated"
	usage, _ := json.Marshal(usageMap)
	result, err := s.db.ExecContext(ctx, `UPDATE claude_web_turns SET state='completed',assistant_uuid=$1,response_cipher=$2,
       history_hash=$3,usage=$4::jsonb,detached=$6,error_message='',updated_at=NOW() WHERE id=$5 AND state IN ('sent','unknown','prepared')`,
		t.Assistant, cipher, s.historyHash(history), usage, t.ID, t.Detached)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return errors.New("本轮交付检查点尚未保存，请重试原请求核对")
	}
	t.Cipher = cipher
	t.State = "completed"
	return nil
}

// pruneResponses 仅清除超过重放期限的密文，不删除会话与父节点绑定。
func (s *ClaudeWebService) pruneResponses(ctx context.Context) {
	now := time.Now().Unix()
	previous := s.lastPrune.Load()
	if now-previous < 600 || !s.lastPrune.CompareAndSwap(previous, now) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()

	_, _ = s.db.ExecContext(ctx, `UPDATE claude_web_turns SET response_cipher='' WHERE expires_at<NOW() AND response_cipher<>''`)
}

func (s *ClaudeWebService) forward(ctx context.Context, c *gin.Context, account *Account, parsed *ParsedRequest) (result *ForwardResult, retErr error) {
	ctx, diagnostic := s.startDiagnostic(ctx, account, "messages")
	defer func() { diagnostic.finish(ctx, c, account, retErr) }()
	if diagnostic != nil {
		diagnostic.GroupID, diagnostic.Model, diagnostic.Stream = parsed.GroupID, parsed.Model, parsed.Stream
		if parsed.SessionContext != nil {
			diagnostic.APIKeyID = parsed.SessionContext.APIKeyID
		}
		diagnostic.ClientRequest = diagnostic.body()
		_, _ = diagnostic.ClientRequest.Write(parsed.Body.Bytes())
	}
	start := time.Now()
	s.pruneResponses(ctx)
	prepared, err := claudeweb.PrepareMessages(parsed.Body.Bytes())
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	if err := claudeweb.ValidateParameters(account.GetMappedModel(parsed.Model), claudeweb.Prompt{Temperature: prepared.Request.Temperature, TopP: prepared.Request.TopP, Stop: prepared.Request.Stop}); err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	b, _ := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding)
	if b == nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, errors.New("缺少已鉴权的 Web 会话范围"))
	}
	copyBinding := *b
	b = &copyBinding
	if b.AccountID > 0 && b.AccountID != account.ID {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("这个 Web 会话需要由原账号继续"))
	}
	identity := claudeWebLockIdentity(b)
	if identity == "" {
		identity = uuid.NewString()
	}
	release, queued, err := s.conversationLease(ctx, identity)
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusConflict, err)
	}
	defer release()
	if b.Client != "" || b.Config == "" {
		// 锁内补齐新范围的请求身份，并重读首轮并发刚建立的绑定。
		// 渠道模型映射会改写转发体，绑定重读仍使用原客户端请求的身份。
		latestBinding, readErr := s.binding(ctx, c, b.sourceRequest(parsed), false)
		if readErr != nil {
			return nil, claudeWebResponseError(c, http.StatusConflict, readErr)
		}
		if latestBinding == nil {
			return nil, claudeWebResponseError(c, http.StatusBadRequest, errors.New("无法识别当前 Web 消息会话"))
		}
		if latestBinding.ID != "" || b.Config == "" {
			b = latestBinding
		}
	}
	// 排队后重新核对总开关、持久停调和原分组资格，旧调度快照不能放行。
	latest, err := s.accounts.GetByID(ctx, account.ID)
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
	}
	if !s.settings.IsClaudeWebEnabled(ctx) {
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, ErrClaudeWebDisabled)
	}
	if !latest.IsClaudeWeb() || !latest.IsSchedulable() {
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, errors.New("Web 原账号当前不可调度"))
	}
	if parsed.GroupID != nil {
		allowed := false
		for _, id := range latest.GroupIDs {
			if id == *parsed.GroupID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, claudeWebResponseError(c, http.StatusForbidden, errors.New("Web 原账号已不属于当前分组"))
		}
	}
	account = latest
	if !account.claudeWebSupportsModel(parsed.Model) {
		return nil, claudeWebResponseError(c, http.StatusForbidden, errors.New("Web 账号当前不支持此模型"))
	}
	client, err := s.client(ctx, account, "")
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
	}
	if b.ID == "" {
		b.ID, b.WebID, b.AccountID, b.Org = uuid.NewString(), uuid.NewString(), account.ID, account.GetCredential("org_uuid")
		if b.Org == "" {
			return nil, claudeWebResponseError(c, http.StatusBadRequest, errors.New("Web 组织尚未核实，请更新 SK 并验证"))
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid)
              VALUES($1,$2,$3,$4,$5,$6,$7)`, b.ID, b.Scope, b.Client, b.Config, b.AccountID, b.Org, b.WebID)
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("Web 会话绑定未保存，请重试"))
		}
	}
	if b.AccountID != account.ID || b.Org != account.GetCredential("org_uuid") {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("原账号或组织已变化，请在原会话核对"))
	}
	if b.LegacyConfig != "" {
		if _, err := s.db.ExecContext(ctx, `UPDATE claude_web_conversations SET config_hash=$1,updated_at=NOW()
          WHERE id=$2 AND config_hash=$3`, b.Config, b.ID, b.LegacyConfig); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
		}
	}
	prompt, err := prepared.Prompt(prepared.History[b.Matched:], b.ParentConfig != "" && b.ParentConfig == b.Identity.Definition, b.ParentConfig != "")
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	prompt.Context = ctx
	prompt.OnAccepted = parsed.OnUpstreamAccepted
	turn, err := s.beginTurn(ctx, b, prepared, prompt.Text, queued)
	if err != nil {
		return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
	}
	if diagnostic != nil {
		diagnostic.ConversationID, diagnostic.TurnID = b.WebID, turn.ID
	}
	if turn.Cipher != "" && turn.Expires.After(time.Now()) {
		raw, err := s.encryptor.Decrypt(turn.Cipher)
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("本轮保存的响应无法读取"))
		}
		var response map[string]any
		if err = json.Unmarshal([]byte(raw), &response); err != nil {
			return nil, err
		}
		if err = deliverClaudeWeb(c, prepared.Request.Stream, response, nil); err != nil {
			return nil, err
		}
		return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start)}, nil
	}
	if turn.State == "completed" || turn.State == "delivered" {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("本轮响应已超过重放期限，请新建会话"))
	}
	var output strings.Builder
	filter := claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
	filtered := func(text string, final bool) string {
		if len(prepared.Request.Tools) > 0 {
			return text
		}
		return filter.Push(text, final)
	}
	var record *claudeweb.UsageRecord
	var stream *claudeWebStream
	if prepared.Request.Stream {
		stream = &claudeWebStream{c: c, id: "msg_" + turn.ID, model: parsed.Model}
		c.Set("claude_web_stream", stream)
	}
	var stopHeartbeat func()
	if stream != nil {
		stopHeartbeat = stream.heartbeat()
		defer func() {
			if stopHeartbeat != nil {
				stopHeartbeat()
			}
		}()
	}
	var validationErr error
	claimCorrection := false
	prompt.OutputValid = func(text string) bool {
		if ctx.Err() != nil {
			return true
		}
		validationErr = prepared.ValidateOutput(text)
		claimCorrection = prepared.MisattributesBashFailure(text, prompt.BashReceiptCount)
		return validationErr == nil && !claimCorrection
	}
	prompt.RecoveryInstruction = func() string { return prepared.RecoveryInstruction(validationErr, prompt.BashReceiptCount) }
	prompt.ResetOutput = func() {
		output.Reset()
		filter = claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
	}
	prompt.BeforeRecovery = func(parent, text string) error {
		if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
			return err
		}
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		result, err := s.db.ExecContext(checkpoint, `UPDATE claude_web_turns SET recovery_parent=$1,recovery_prompt_hash=$2,updated_at=NOW()
          WHERE id=$3 AND state='sent'`, parent, s.hash([]byte(text)), turn.ID)
		if err != nil {
			return err
		}
		changed, _ := result.RowsAffected()
		if changed != 1 {
			return errors.New("纠正请求的检查点未保存，本轮不会重复生成")
		}
		turn.RecoveryParent, turn.RecoveryHash = parent, s.hash([]byte(text))
		return nil
	}
	if turn.State == "sent" || turn.State == "unknown" {
		text, recoverErr := s.recoverTurn(ctx, client, b, turn)
		if recoverErr != nil {
			return nil, claudeWebResponseError(c, http.StatusConflict, recoverErr)
		}
		output.WriteString(filtered(text, true))
	} else {
		_, readErr := client.GetConversation(b.WebID)
		var missing *claudeweb.ConversationMissingError
		if errors.As(readErr, &missing) {
			if _, err = client.CreateConversationWithID(account.GetMappedModel(parsed.Model), false, b.WebID); err != nil {
				return nil, claudeWebResponseError(c, http.StatusBadGateway, err)
			}
		} else if readErr != nil {
			return nil, claudeWebResponseError(c, http.StatusBadGateway, readErr)
		}
		// 只读核对和创建聊天也可能排队；发送本轮生成前再次核对当前配置。
		if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
		}
		result, err := s.db.ExecContext(ctx, "UPDATE claude_web_turns SET state='sent',updated_at=NOW() WHERE id=$1 AND state='prepared'", turn.ID)
		if err != nil {
			return nil, err
		}
		changed, _ := result.RowsAffected()
		if changed != 1 {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("本轮已由另一个请求处理"))
		}
		prompt.ParentUUID = b.Parent
		_, record, err = client.SendMessage("", b.WebID, account.GetMappedModel(parsed.Model), prompt, nil, nil, func(text string) {
			visible := filtered(text, false)
			output.WriteString(visible)
			if stream != nil && len(prepared.Request.Tools) == 0 && visible != "" {
				stream.text(visible)
			}
		})
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			nextState := "unknown"
			var rejected *claudeweb.CompletionError
			if errors.As(err, &rejected) && rejected.UpstreamStage == "completion" && (rejected.StatusCode == 400 || rejected.StatusCode == 401 || rejected.StatusCode == 403 || rejected.StatusCode == 429) {
				nextState = "prepared"
			}
			var refusal *claudeweb.UpstreamRefusalError
			if errors.Is(err, claudeweb.ErrUnsupportedWebParameter) {
				nextState = "parameter_rejected"
			} else if errors.As(err, &refusal) {
				nextState = "refused"
			}
			_, _ = s.db.ExecContext(cleanup, "UPDATE claude_web_turns SET state=$1,error_message=$3,updated_at=NOW() WHERE id=$2 AND state='sent'", nextState, turn.ID, err.Error())
			_ = s.persistRotation(cleanup, account, client)
			s.applyWebAccountError(cleanup, account, err)
			if stream != nil && stream.hasStarted() {
				stream.fail(err)
				return nil, err
			}
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadGateway), err)
		}
		if !client.LastCompletion.Completed || client.LastCompletion.AssistantUUID == "" {
			return nil, claudeWebResponseError(c, http.StatusBadGateway, errors.New("网页响应缺少完成节点，请重试当前请求核对"))
		}
		final := filtered("", true)
		output.WriteString(final)
		if stream != nil && len(prepared.Request.Tools) == 0 && final != "" {
			stream.text(final)
		}
		turn.Assistant = client.LastCompletion.AssistantUUID
	}
	if turn.StopReason == "refusal" {
		refusal := &claudeweb.UpstreamRefusalError{}
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(checkpoint, "UPDATE claude_web_turns SET state='refused',error_message=$1,updated_at=NOW() WHERE id=$2", refusal.Error(), turn.ID)
		return nil, claudeWebResponseError(c, http.StatusBadRequest, refusal)
	}
	if len(prepared.Request.Tools) > 0 && prompt.BashReceiptCount > 0 &&
		(prepared.MisattributesBashFailure(output.String(), prompt.BashReceiptCount) || claimCorrection && prepared.ValidateOutput(output.String()) != nil) {
		// 工具输出在整批校验前不会写给客户端，因此直接替换为有回执证明的事实进度。
		progress := fmt.Sprintf("本轮客户端已回传 %d 次 Bash 调用结果。尚未收到下一条命令的执行回执，后续操作未核实。", prompt.BashReceiptCount)
		output.Reset()
		output.WriteString("<final_answer>" + progress + "</final_answer>")
		turn.Detached = true
	}
	blocks, stop, err := prepared.DecodeOutput(output.String())
	if err == nil && len(prepared.Request.Tools) > 0 && len(blocks) == 1 && blocks[0]["type"] == "text" {
		text, _ := blocks[0]["text"].(string)
		filter = claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
		blocks[0]["text"] = filter.Push(text, true)
	}
	var stopSequence any
	if filter.StopReason() != "" {
		stop, turn.Detached = filter.StopReason(), true
		if matched := filter.MatchedStop(); matched != "" {
			stopSequence = matched
		}
	}

	if err != nil {
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(checkpoint, `UPDATE claude_web_turns SET state='invalid_output',assistant_uuid=$1,error_message=$2,updated_at=NOW()
          WHERE id=$3 AND state IN ('sent','unknown')`, turn.Assistant, err.Error(), turn.ID)
		if stream != nil && stream.hasStarted() {
			stream.fail(err)
			return nil, err
		}
		return nil, claudeWebResponseError(c, http.StatusBadGateway, err)
	}
	outputTokens := claudeweb.EstimateContentTokens(blocks)
	// 与原协议采集保持一致：非空输出只在完整汇总后保底一次，不按流式片段累加。
	if outputTokens == 0 && output.Len() > 0 {
		outputTokens = 1
	}
	turn.Usage = ClaudeUsage{InputTokens: claudeweb.EstimateRequestTokens(prepared.Raw), OutputTokens: outputTokens}
	display := claudeweb.TextUsage{InputTokens: turn.Usage.InputTokens, OutputTokens: turn.Usage.OutputTokens}
	claudeweb.MeasurePromptCache(b.Scope, b.ID, parsed.Model, prepared.Raw, &display)
	displayUsage := map[string]any{"input_tokens": max(0, display.InputTokens-display.CacheReadInputTokens-display.CacheCreationInputTokens), "output_tokens": display.OutputTokens, "usage_source": "estimated"}
	if display.CacheUsageSource == "simulated" {
		displayUsage["cache_read_input_tokens"] = display.CacheReadInputTokens
		displayUsage["cache_creation_input_tokens"] = display.CacheCreationInputTokens
		displayUsage["cache_usage_source"] = "simulated"
	}
	response := map[string]any{"id": "msg_" + turn.ID, "type": "message", "role": "assistant", "model": parsed.Model, "content": blocks, "stop_reason": stop, "stop_sequence": stopSequence,
		"usage": displayUsage}
	checkpointCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err = s.saveTurn(checkpointCtx, b, turn, prepared, response); err != nil {
		if stream != nil && stream.hasStarted() {
			stream.fail(err)
			return nil, err
		}
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
	}
	if record != nil {
		s.captureWebQuota(checkpointCtx, account, record.Quota)
	}
	_ = s.persistRotation(checkpointCtx, account, client)
	if stopHeartbeat != nil {
		stopHeartbeat()
		stopHeartbeat = nil
	}
	if err = deliverClaudeWeb(c, prepared.Request.Stream, response, stream); err != nil {
		return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start), ClientDisconnect: true}, err
	}
	_, err = s.db.ExecContext(checkpointCtx, "UPDATE claude_web_turns SET state='delivered',updated_at=NOW() WHERE id=$1 AND state='completed'", turn.ID)
	if err != nil {
		slog.Warn("Web 交付状态更新未完成，已保留本轮完成检查点", "turn_id", turn.ID)
	}
	var first *int
	if record != nil && record.FirstTokenMs > 0 {
		value := int(record.FirstTokenMs)
		first = &value
	}
	return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start), FirstTokenMs: first}, nil
}

func claudeWebResponseError(c *gin.Context, status int, err error) error {
	message := err.Error()
	var application *infraerrors.ApplicationError
	if errors.As(err, &application) {
		message = application.Message
	}
	if value, ok := c.Get("claude_web_stream"); ok {
		if stream, ok := value.(*claudeWebStream); ok {
			stream.respondError(status, message)
			return err
		}
	}
	c.JSON(status, gin.H{"type": "error", "error": gin.H{"type": claudeWebErrorType(status), "message": message}})
	return err
}

func sameClaudeWebProxy(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
