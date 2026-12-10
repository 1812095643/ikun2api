package service

import (
	"bytes"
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
	"github.com/lib/pq"
	"golang.org/x/sync/semaphore"
)

type claudeWebBindingKey struct{}
type claudeWebUserScopeKey struct{}
type claudeWebTokenCountKey struct{}

func WithClaudeWebTokenCount(ctx context.Context) context.Context {
	return context.WithValue(ctx, claudeWebTokenCountKey{}, true)
}

func claudeWebRequestAdmitted(ctx context.Context) bool {
	return ctx.Value(claudeWebBindingKey{}) != nil || ctx.Value(claudeWebTokenCountKey{}) == true
}

const claudeWebRootParent = "00000000-0000-4000-8000-000000000000"

var errClaudeWebQueueTimeout = errors.New("conversation queue timeout")

var errClaudeWebSessionClosed = infraerrors.Conflict("CLAUDE_WEB_SESSION_CLOSED", "此 Web 会话已结束，请在客户端新建会话")

type claudeWebBinding struct {
	ID                  string
	NewID               string
	Scope               string
	Client              string
	Config              string
	AccountID           int64
	Org                 string
	WebID               string
	Parent              string
	Matched             int
	ParentConfig        string
	LegacyConfig        string
	Compacted           bool
	SummaryHash         string
	SeedHash            string
	Superseded          bool
	Rotate              bool
	ReplaceAccount      bool
	ReplacementCooldown *claudeWebCooldown
	ReplacementCause    error
	CarryIDs            []string
	RebuildHistory      bool
	Identity            claudeWebRequestIdentity
	Source              *ParsedRequest
}

type claudeWebTurn struct {
	EmptyRetryUsed     bool
	StopReason         string
	ID                 string
	State              string
	Assistant          string
	Cipher             string
	PromptHash         string
	RequestID          string
	Usage              ClaudeUsage
	ReasoningEffort    *string
	Expires            time.Time
	Hash               string
	Logical            string
	Error              string
	Detached           bool
	RecoveryParent     string
	RecoveryHash       string
	CompactSummaryHash string
}

func claudeWebBoundAccount(ctx context.Context) int64 {
	if b, ok := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding); ok && !b.ReplaceAccount {
		return b.AccountID
	}
	return 0
}

func claudeWebAccountMatchesBinding(ctx context.Context, account *Account) bool {
	b, _ := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding)
	if b == nil {
		return true
	}
	if b.ReplaceAccount {
		return account != nil && account.IsClaudeWeb() && account.ID != b.AccountID
	}
	return b.AccountID == 0 || (account != nil && account.ID == b.AccountID)
}

func claudeWebSchedulingSessionID(ctx context.Context) string {
	b, _ := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding)
	if b == nil {
		return ""
	}
	if b.Client != "" {
		// 同一客户端并发首轮共用调度槽，也与旧版本的槽键兼容；数据库主键不能随客户端标识复用。
		return "claude-web:" + uuid.NewSHA1(uuid.NameSpaceOID, []byte("ikun:claude-web:"+b.Client)).String()
	}
	if b.ID != "" {
		return "claude-web:" + b.ID
	}
	if b.NewID != "" {
		return "claude-web:" + b.NewID
	}
	return ""
}

func (s *ClaudeWebService) historyHash(history []json.RawMessage) string {
	encoded, _ := json.Marshal(history)
	return s.hash(encoded)
}

func (s *ClaudeWebService) binding(ctx context.Context, c *gin.Context, parsed *ParsedRequest, skipNewScope bool) (*claudeWebBinding, error) {
	if parsed.SessionContext == nil || parsed.SessionContext.APIKeyID <= 0 {
		return nil, nil
	}
	b := &claudeWebBinding{Parent: claudeWebRootParent, Source: parsed}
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
		if !exists && (!claudeWebCodeMessages(c) || !bytes.Contains(parsed.Body.Bytes(), []byte(claudeCodeCompactedPrefix))) {
			// 普通账号不遍历 Web 消息历史；真正分配到 Web 后才在会话锁内解析。
			return b, nil
		}
	}
	clean, err := prepareClaudeWebRequest(parsed)
	if err != nil {
		return nil, err
	}
	parsed, b.Source = clean, clean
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
	historyConfig, historyLegacy := b.Config, identity.Legacy
	var contextChanged bool
	if claudeWebCodeMessages(c) {
		if summary, marked := claudeWebCompactedSummary(parsed.Body.Bytes()); marked {
			if summary == "" {
				return nil, errClaudeWebCompactionUnverified
			}
			b.SummaryHash = s.hash([]byte(summary))
			b.Compacted = true
		}
	}
	// 匿名客户端只按完全相同的生成请求合并首轮，不能仅凭相同摘要接到别人的聊天。
	lookupClient := b.Client
	if lookupClient == "" && b.Compacted {
		lookupClient = s.hash([]byte("compact-request:" + b.Scope + ":" + identity.Logical))
	}
	if lookupClient != "" {
		var storedConfig, storedModel string
		var closed bool
		err := s.db.QueryRowContext(ctx, `SELECT id::text,config_hash,account_id,org_uuid,web_uuid::text,closed_at IS NOT NULL,model,compact_seed_hash,compact_carry_ids
            FROM claude_web_conversations WHERE scope_hash=$1 AND client_hash=$2 AND NOT compact_retired`, b.Scope, lookupClient).Scan(&b.ID, &storedConfig, &b.AccountID, &b.Org, &b.WebID, &closed, &storedModel, &b.SeedHash, pq.Array(&b.CarryIDs))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if closed {
			return nil, errClaudeWebSessionClosed
		}
		if err == nil {
			b.Client = lookupClient
			if b.Compacted {
				changed, err := s.resolveCompactTarget(ctx, b, c, parsed.Body.Bytes())
				if err != nil {
					return nil, err
				}
				if changed {
					return b, nil
				}
			}
			switch {
			case storedConfig == identity.Context:
			case storedConfig == identity.Legacy:
				b.LegacyConfig = storedConfig
			case b.Compacted && storedModel == parsed.Model:
				// 在本代内查找已核实的历史，绝不跨到压缩之前的聊天。
				historyConfig, historyLegacy = storedConfig, storedConfig
			default:
				// 显式绑定允许在已核实的历史上切换上下文，新分支从根节点带入完整历史。
				contextChanged = true
				historyConfig, historyLegacy = storedConfig, storedConfig
			}
		}
	}
	visibleHistory, echoes := claudeWebCheckpointHistory(messages)
	var unmatchedEcho bool
	for count := len(messages) - 1; count > 0; count-- {
		var row struct {
			Role string `json:"role"`
			ID   string `json:"id"`
		}
		_ = json.Unmarshal(messages[count-1], &row)
		if row.Role != "assistant" {
			continue
		}
		var candidate claudeWebBinding
		query := `SELECT DISTINCT ON (c.id) c.id::text,c.account_id,c.org_uuid,c.web_uuid::text,t.assistant_uuid,t.config_hash,t.detached,c.config_hash,t.context_hash,
			c.client_hash,c.closed_at IS NOT NULL,count(*) OVER (PARTITION BY c.id)>1,t.id::text,t.history_hash,c.compact_seed_hash,c.compact_carry_ids
            FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id
            WHERE c.scope_hash=$1 AND NOT c.compact_retired AND ($10='' OR c.compact_seed_hash=$10) AND (c.config_hash IN ($2,$5) OR t.context_hash=$2) AND (t.history_hash=$3 OR ($6<>'' AND t.history_hash=$6) OR ($9<>'' AND t.history_hash=$9))
              AND ($7='' OR 'msg_'||t.id::text=$7)
              AND t.state IN ('completed','delivered') AND ($4='' OR c.id::text=$4) AND ($8='' OR c.client_hash='' OR c.client_hash=$8)
            ORDER BY c.id,t.updated_at DESC LIMIT 2`
		rawHash := s.historyHash(messages[:count])
		var visibleHash, legacyEchoHash string
		if visibleHistory != nil {
			visibleHash = s.historyHash(visibleHistory[:count])
			// 旧检查点保留了前序回复的外层字段，只将最后一条回复保存为 role/content。
			if len(messages[count-1]) != len(visibleHistory[count-1]) {
				prefix := append([]json.RawMessage(nil), messages[:count]...)
				prefix[count-1] = visibleHistory[count-1]
				legacyEchoHash = s.historyHash(prefix)
			}
		}
		rows, err := s.db.QueryContext(ctx, query, b.Scope, historyConfig, rawHash, b.ID, historyLegacy, legacyEchoHash, row.ID, b.Client, visibleHash, b.SummaryHash)
		if err != nil {
			return nil, err
		}
		matches := 0
		var detached, closed, multipleParents bool
		var storedConfig, turnContext, candidateTurn, savedHash string
		for rows.Next() {
			matches++
			if err := rows.Scan(&candidate.ID, &candidate.AccountID, &candidate.Org, &candidate.WebID, &candidate.Parent, &candidate.ParentConfig, &detached, &storedConfig, &turnContext, &candidate.Client, &closed, &multipleParents, &candidateTurn, &savedHash, &candidate.SeedHash, pq.Array(&candidate.CarryIDs)); err != nil {
				rows.Close()
				return nil, err
			}
		}
		rowErr := rows.Err()
		rows.Close()
		if rowErr != nil {
			return nil, rowErr
		}
		if matches == 0 {
			unmatchedEcho = unmatchedEcho || len(row.ID) > 0
			continue
		}
		if matches > 1 {
			return nil, errClaudeWebAmbiguousHistory
		}
		if closed {
			return nil, errClaudeWebSessionClosed
		}
		// 剥离响应信封后，相同正文不能替代客户端选中的版本；逐个核对所选分支的祖先。
		if !multipleParents && !unmatchedEcho && savedHash != rawHash && savedHash != legacyEchoHash {
			ok, err := s.matchesEchoedBranch(ctx, &candidate, candidateTurn, echoes, count-1)
			if err != nil {
				return nil, err
			}
			// 根节点重建的本地历史可含更早分支的回执。交给已有重建流程核对所有 ID，绝不继承未核实的上文。
			unmatchedEcho = !ok
		}
		// 用持久绑定的会话键加锁，即使客户端这次只发了历史。
		candidate.Scope, candidate.Config, candidate.Matched = b.Scope, b.Config, count
		candidate.Identity = identity
		candidate.Source = parsed
		candidate.Compacted = b.Compacted
		candidate.SummaryHash = b.SummaryHash
		if storedConfig != identity.Context && storedConfig == identity.Legacy {
			candidate.LegacyConfig = storedConfig
		}
		if turnContext == "" {
			turnContext = storedConfig
		}
		// 只要候选都属于同一会话，就能用原账号恢复。较早前缀命中也不能跳过较新的显式 ID 核对。
		if multipleParents || unmatchedEcho {
			candidate.Parent, candidate.ParentConfig, candidate.Matched = claudeWebRootParent, "", 0
			candidate.RebuildHistory = !b.Compacted || unmatchedEcho
		} else if detached || (!b.Compacted && turnContext != identity.Context && turnContext != identity.Legacy) {
			// 历史已核实，但正文或系统上下文不同：从同一会话根节点发送客户端已见的完整内容。
			candidate.Parent, candidate.ParentConfig, candidate.Matched = claudeWebRootParent, "", 0
		}
		return &candidate, nil
	}
	if b.Client == "" && b.Compacted {
		b.Client = lookupClient
	}
	// 仅本代检查点可以用作父节点。没有匹配时走原来的完整历史/精确重放路径。
	b.RebuildHistory = b.ID != "" && (contextChanged || len(messages) > 1 || b.Compacted)
	return b, nil
}

func (s *GatewayService) PrepareClaudeWebSession(ctx context.Context, c *gin.Context, parsed *ParsedRequest, userID int64) (context.Context, error) {
	if s.settingService == nil || s.settingService.claudeWeb == nil {
		return ctx, nil
	}
	ctx = context.WithValue(ctx, claudeWebUserScopeKey{}, userID)
	web := s.settingService.claudeWeb
	for attempt := 0; attempt < 2; attempt++ {
		b, err := web.binding(ctx, c, parsed, true)
		if err != nil {
			setOpsUpstreamError(c, 0, "", claudeWebDiagnosticText(err.Error()))
			return ctx, err
		}
		if b == nil {
			return ctx, nil
		}
		if b.AccountID > 0 {
			_, err = web.eligibleGenerationAccount(ctx, b.AccountID, parsed.GroupID, parsed.Model)
			if claudeWebAccountCanMove(err) {
				err = web.prepareWebAccountReplacement(ctx, c, b, err)
			}
			if err != nil {
				setClaudeWebRetryAfter(c, err)
				if _, recorded := c.Get(OpsUpstreamErrorDetailKey); !recorded {
					setOpsUpstreamError(c, 0, "", claudeWebDiagnosticText(err.Error()))
				}
				return ctx, err
			}
			if !b.Superseded {
				// 还未进入账号队列，先刷新最后请求时间，避免空闲清理抢先删除。
				err = web.touchSessionRequest(ctx, b)
			}
			// 临界点由清理先完成时，按已过期的历史重新解析一次。
			if errors.Is(err, errClaudeWebSessionExpired) && attempt == 0 {
				continue
			}
			if err != nil {
				return ctx, err
			}
		}
		if b.ID == "" {
			b.NewID = uuid.NewString()
		}
		return context.WithValue(ctx, claudeWebBindingKey{}, b), nil
	}
	return ctx, errClaudeWebSessionExpired
}

func claudeWebAdvisoryKey(identity string) int64 {
	sum := sha256.Sum256([]byte("claude-web:" + identity))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

func claudeWebConversationHasParent(conversation *claudeweb.WebConversation, parent string) bool {
	if conversation == nil {
		return false
	}
	if parent == claudeWebRootParent {
		return true
	}
	for _, message := range conversation.Messages {
		if message.UUID == parent && message.Sender == "assistant" {
			return true
		}
	}
	return false
}

type webConversationQueue struct {
	gate  *semaphore.Weighted
	users int
}

// 同进程的同会话请求按到达顺序交接，排队者不占数据库连接；跨实例仍以数据库锁为准。
func (s *ClaudeWebService) enterConversationQueue(ctx context.Context, key int64) (func(), bool, error) {
	s.queueMu.Lock()
	if s.queues == nil {
		s.queues = make(map[int64]*webConversationQueue)
	}
	q := s.queues[key]
	if q == nil {
		q = &webConversationQueue{gate: semaphore.NewWeighted(1)}
		s.queues[key] = q
	}
	q.users++
	immediate := q.gate.TryAcquire(1)
	s.queueMu.Unlock()
	leave := func() {
		s.queueMu.Lock()
		defer s.queueMu.Unlock()
		q.users--
		if q.users == 0 {
			delete(s.queues, key)
		}
	}
	if !immediate {
		if err := q.gate.Acquire(ctx, 1); err != nil {
			leave()
			return nil, true, err
		}
	}
	return func() { q.gate.Release(1); leave() }, !immediate, nil
}

func (s *ClaudeWebService) conversationLease(ctx context.Context, identity string) (release func(), queued bool, err error) {
	waitCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	defer func() {
		if err != nil && ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			err = errClaudeWebQueueTimeout
		}
	}()
	key := claudeWebAdvisoryKey(identity)
	leave, queued, err := s.enterConversationQueue(waitCtx, key)
	if err != nil {
		return nil, queued, err
	}
	defer func() {
		if err != nil {
			leave()
		}
	}()
	for {
		conn, err := s.db.Conn(waitCtx)
		if err != nil {
			return nil, queued, err
		}
		var acquired bool
		if err := conn.QueryRowContext(waitCtx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			_ = conn.Close()
			return nil, queued, err
		}
		if acquired {
			return func() {
				defer leave()
				cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
				defer stop()
				if _, err := conn.ExecContext(cleanup, "SELECT pg_advisory_unlock($1)", key); err != nil {
					_ = conn.Raw(func(any) error { return driver.ErrBadConn })
				}
				_ = conn.Close()
			}, queued, nil
		}
		// 等待同一会话的请求要把连接还给池，持锁请求仍要查询账号和写入轮次才能结束。
		_ = conn.Close()
		queued = true
		if err := sleepWithContext(waitCtx, 150*time.Millisecond); err != nil {
			if ctx.Err() != nil {
				return nil, true, ctx.Err()
			}
			return nil, true, errClaudeWebQueueTimeout
		}
	}
}

const claudeWebTurnColumns = `id::text,state,assistant_uuid,response_cipher,prompt_hash,request_id,usage,expires_at,
    request_hash,logical_hash,error_message,detached,recovery_parent,recovery_prompt_hash,empty_retry_used`

func scanClaudeWebTurn(row interface{ Scan(...any) error }) (*claudeWebTurn, error) {
	turn := &claudeWebTurn{}
	var usage []byte
	err := row.Scan(&turn.ID, &turn.State, &turn.Assistant, &turn.Cipher, &turn.PromptHash, &turn.RequestID, &usage, &turn.Expires,
		&turn.Hash, &turn.Logical, &turn.Error, &turn.Detached, &turn.RecoveryParent, &turn.RecoveryHash, &turn.EmptyRetryUsed)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var savedUsage struct {
		ClaudeUsage
		ReasoningEffort *string `json:"reasoning_effort"`
	}
	if err = json.Unmarshal(usage, &savedUsage); err != nil {
		return nil, err
	}
	turn.Usage, turn.ReasoningEffort = savedUsage.ClaudeUsage, savedUsage.ReasoningEffort
	return turn, nil
}

func (s *ClaudeWebService) legacyWebTurnHash(config string, history []json.RawMessage) string {
	raw, _ := json.Marshal(history)
	return s.hash(append([]byte(config+":"), raw...))
}

func (s *ClaudeWebService) beginTurn(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages, prompt string, queued bool) (*claudeWebTurn, error) {
	identity := b.Identity
	legacy := s.legacyWebTurnHash(identity.Legacy, p.History)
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
		now := time.Now()
		if turn.Hash == identity.Delivery && (turn.canRetryEmptyOutput(now) || turn.canReparseToolOutput(now) || turn.canRecheckToolSchema(now)) {
			return turn, nil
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
	_, err = s.db.ExecContext(ctx, `INSERT INTO claude_web_turns(id,conversation_id,parent_uuid,request_hash,prompt_hash,state,request_id,logical_hash,config_hash,context_hash)
       VALUES($1,$2,$3,$4,$5,'prepared',$6,$7,$8,$9) ON CONFLICT(conversation_id,parent_uuid,request_hash) DO NOTHING`,
		turn.ID, b.ID, b.Parent, identity.Delivery, s.hash([]byte(prompt)), turn.RequestID, identity.Logical, identity.Definition, identity.Context)
	if err != nil {
		return nil, err
	}
	return scanClaudeWebTurn(s.db.QueryRowContext(ctx, `SELECT `+claudeWebTurnColumns+`
       FROM claude_web_turns WHERE conversation_id=$1 AND parent_uuid=$2 AND request_hash=$3`, b.ID, b.Parent, identity.Delivery))
}

func (s *ClaudeWebService) recoverTurn(ctx context.Context, client *claudeweb.ClaudeAI, b *claudeWebBinding, turn *claudeWebTurn, snapshot *claudeweb.WebConversation) (string, error) {
	// 断流后消息树可能稍晚可见。只在节点尚未出现时补读两次，始终使用原会话。
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if snapshot == nil {
			var err error
			snapshot, err = client.GetConversationContext(ctx, b.WebID)
			if err != nil {
				return "", fmt.Errorf("上一轮结果仍待核对: %w", err)
			}
		}
		text, err := s.recoverTurnFromConversation(snapshot, b, turn)
		if !errors.Is(err, errClaudeWebTurnNotVisible) || attempt == 2 {
			return text, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After((200 * time.Millisecond) << attempt):
			snapshot = nil
		}
	}
}

func (s *ClaudeWebService) recoverTurnFromConversation(conversation *claudeweb.WebConversation, b *claudeWebBinding, turn *claudeWebTurn) (string, error) {
	return s.matchCompletedTurn(conversation, b, turn, "")
}

// 发送纠正请求前原子占用一次预算，精确重试与进程重启后只能读取这次纠正的结果。
func (s *ClaudeWebService) checkpointWebRecovery(ctx context.Context, turn *claudeWebTurn, parent, text string, empty bool) error {
	checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	hash := s.hash([]byte(text))
	r, err := s.db.ExecContext(checkpoint, `UPDATE claude_web_turns SET state='sent',recovery_parent=$1,recovery_prompt_hash=$2,
        empty_retry_used=$4,updated_at=NOW() WHERE id=$3 AND response_cipher='' AND NOT empty_retry_used
        AND ($4 OR (recovery_parent='' AND recovery_prompt_hash=''))
        AND (state IN ('sent','unknown') OR (state='invalid_output' AND error_message=$5 AND assistant_uuid=$1))`, parent, hash, turn.ID, empty, turn.Error)
	if err != nil {
		return err
	}
	changed, err := r.RowsAffected()
	if err != nil || changed != 1 {
		return errClaudeWebHistoryConflict
	}
	turn.State, turn.RecoveryParent, turn.RecoveryHash, turn.EmptyRetryUsed = "sent", parent, hash, empty
	return nil
}

// 旧协议错误允许读取准确记录的纠正轮之前的原输出；普通断流恢复仍禁止跨过任何后续消息。
func (s *ClaudeWebService) matchCompletedTurn(conversation *claudeweb.WebConversation, b *claudeWebBinding, turn *claudeWebTurn, correctionHash string) (string, error) {
	if conversation == nil {
		return "", errClaudeWebTurnNotVisible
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
	if len(humans) == 0 {
		return "", errClaudeWebTurnNotVisible
	}
	if len(humans) > 1 {
		return "", errClaudeWebHistoryConflict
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
	if matches == 0 {
		return "", errClaudeWebTurnNotVisible
	}
	if matches > 1 {
		return "", errClaudeWebHistoryConflict
	}
	for _, message := range conversation.Messages {
		if message.Sender != "human" || message.ParentUUID != turn.Assistant {
			continue
		}
		if correctionHash != "" && s.hash([]byte(message.TextContent())) == correctionHash {
			correctionHash = ""
			continue
		}
		return "", errors.New("原轮次已有后续消息，请核对完整历史后继续")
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
	if b.Parent != claudeWebRootParent {
		if visible, _ := claudeWebCheckpointHistory(history); visible != nil {
			history = visible
		}
	}
	usageMap := map[string]any{}
	usageRaw, _ := json.Marshal(t.Usage)
	_ = json.Unmarshal(usageRaw, &usageMap)
	usageMap["metering_source"] = "kiro_weighted_v1_estimated"
	if t.ReasoningEffort != nil {
		usageMap["reasoning_effort"] = *t.ReasoningEffort
	}
	usage, _ := json.Marshal(usageMap)
	result, err := s.db.ExecContext(ctx, `UPDATE claude_web_turns SET state='completed',assistant_uuid=$1,response_cipher=$2,
       history_hash=$3,usage=$4::jsonb,detached=$6,compact_summary_hash=$7,error_message='',updated_at=NOW() WHERE id=$5 AND (state IN ('sent','unknown','prepared') OR (state='invalid_output' AND error_message=$8 AND response_cipher=''))`,
		t.Assistant, cipher, s.historyHash(history), usage, t.ID, t.Detached, t.CompactSummaryHash, t.Error)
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

func (s *ClaudeWebService) forward(ctx context.Context, c *gin.Context, account *Account, parsed *ParsedRequest, turnEffortOverride bool) (result *ForwardResult, retErr error) {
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
	c.Set("claude_web_stream", nil)
	s.pruneResponses(ctx)
	parsed, err := prepareClaudeWebRequest(parsed)
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	prepared, err := claudeweb.PrepareMessages(parsed.Body.Bytes())
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	if err := claudeweb.ValidateParameters(strings.TrimSuffix(account.GetMappedModel(parsed.Model), "-thinking"), claudeweb.Prompt{Temperature: prepared.Request.Temperature, TopP: prepared.Request.TopP, Stop: prepared.Request.Stop}); err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	compactRequest := claudeWebCompactionRequest(c, prepared.Raw)
	if compactRequest {
		// 摘要仍需要历史工具回执，但不应触发新的客户端工具操作。
		prepared.Request.ToolChoice = json.RawMessage(`{"type":"none"}`)
	}
	b, _ := ctx.Value(claudeWebBindingKey{}).(*claudeWebBinding)
	if b == nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, errors.New("缺少已鉴权的 Web 会话范围"))
	}
	copyBinding := *b
	b = &copyBinding
	newID := b.NewID
	if b.ID == "" && newID == "" {
		newID = uuid.NewString()
	}
	if !claudeWebAccountMatchesBinding(ctx, account) {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("这个 Web 会话需要由原账号继续"))
	}
	identity := claudeWebLockIdentity(b)
	if identity == "" {
		identity = newID
	}
	release, queued, err := s.conversationLease(ctx, identity)
	if err != nil {
		if errors.Is(err, errClaudeWebQueueTimeout) {
			c.Header("Retry-After", "5")
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
	}
	defer release()
	defer func() {
		if retErr != nil {
			s.applyWebAccountError(ctx, account, parsed.Model, retErr)
		}
	}()
	var stream *claudeWebStream
	switchAccount := func(cause error) (*ForwardResult, error) {
		status := claudeWebErrorStatus(cause, http.StatusBadGateway)
		if ctx.Err() == nil && (stream == nil || !stream.hasStarted()) {
			if checkErr := s.checkWebReplacement(ctx, b, prepared); checkErr == nil {
				candidate := *b
				candidate.ReplaceAccount = true
				candidate.ReplacementCause = cause
				if candidate.AccountID == 0 {
					candidate.AccountID = account.ID
				}
				return nil, newClaudeWebAccountSwitch(candidate, status, cause)
			} else {
				setOpsUpstreamError(c, 0, "", claudeWebDiagnosticText("会话换号检查："+checkErr.Error()))
			}
		}
		return nil, claudeWebResponseError(c, status, cause)
	}
	preparationError := func(err error) (*ForwardResult, error) {
		if claudeWebPreparationCanSwitch(err) {
			return switchAccount(err)
		}
		return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadGateway), err)
	}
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
		if latestBinding.ID != "" && claudeWebLockIdentity(latestBinding) != identity {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("Web 会话绑定刚刚更新，请重试当前请求"))
		}
		if latestBinding.ID != "" || b.Config == "" {
			// 排队期间另一请求可能已经完成换号。跟随新绑定，不能再次退休新聊天。
			if latestBinding.ID != "" && latestBinding.ID != b.ID && latestBinding.AccountID != account.ID {
				err := errors.New("Web 会话绑定刚刚更新，请重试当前请求")
				return nil, newClaudeWebAccountSwitch(*latestBinding, http.StatusServiceUnavailable, err)
			}
			latestBinding.ReplaceAccount = b.ReplaceAccount && latestBinding.ID != "" && latestBinding.AccountID != account.ID
			b = latestBinding
		}
	}
	// 排队后重新核对总开关、持久停调和原分组资格，旧调度快照不能放行。
	latest, err := s.eligibleGenerationAccount(ctx, account.ID, parsed.GroupID, parsed.Model)
	if err != nil {
		if claudeWebAccountCanMove(err) {
			return switchAccount(err)
		}
		return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
	}
	account = latest
	effort, thinkingMode, err := resolveClaudeWebThinking(ctx, account, parsed, prepared, turnEffortOverride)
	if err != nil {
		if IsReasoningEffortPolicyDenied(err) {
			MarkOpsClientBusinessLimited(c, OpsClientBusinessLimitedReasonLocalPolicyDenied)
		}
		return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadRequest), err)
	}
	requestedEffort := RequestedReasoningEffortFromContext(ctx)
	if prepared.TurnEffort != "" {
		requestedEffort = optionalTrimmedStringPtr(normalizeReasoningEffortMappingSource(prepared.TurnEffort))
	}
	effectiveEffort := optionalTrimmedStringPtr(effort)
	if effort == "" && thinkingMode == "off" {
		effectiveEffort = optionalTrimmedStringPtr("none")
	}
	if b.ID != "" && !b.ReplaceAccount && (b.AccountID != account.ID || b.Org != account.GetCredential("org_uuid")) {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("原账号或组织已变化，请在原会话核对"))
	}
	if !b.ReplaceAccount && !b.Rotate && (!b.Compacted || b.Superseded || compactRequest) {
		replay, err := s.retiredWebReplay(ctx, b)
		if err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusConflict), err)
		}
		if replay != nil {
			return s.deliverSavedTurn(c, account, parsed, prepared, replay, requestedEffort, start)
		}
		if b.Superseded {
			return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebCompactionSuperseded)
		}
	}

	var verifyRequested, fillModel bool
	if b.ID != "" {
		if b.Client != "" {
			if err := s.checkRetiredAccountReplay(ctx, b, prepared); err != nil {
				return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
			}
		}
		var closed bool
		err := s.db.QueryRowContext(ctx, `SELECT closed_at IS NOT NULL,verify_requested_at IS NOT NULL,model=''
			FROM claude_web_conversations WHERE id=$1 AND account_id=$2 AND web_uuid=$3`, b.ID, b.AccountID, b.WebID).Scan(&closed, &verifyRequested, &fillModel)
		if closed {
			return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebSessionClosed)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("Web 会话绑定已变化，请重试当前请求"))
		}
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, errors.New("暂时无法读取 Web 会话状态，请重试"))
		}
	}
	client, err := s.client(ctx, account, "")
	if err != nil {
		if claudeWebAccountCanMove(err) {
			return switchAccount(err)
		}
		return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
	}
	defer func() {
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.persistRotation(checkpoint, account, client)
	}()
	model := b.sourceRequest(parsed).Model
	newConversation := b.ID == ""
	if !newConversation && (b.Rotate || b.ReplaceAccount) {
		if err = s.reserveWebReplacementChat(ctx, b, prepared, model, account); err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
		}
		newConversation, verifyRequested, fillModel = true, false, false
	} else if newConversation {
		if compactRequest {
			return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebCompactionChatMissing)
		}
		if b.Compacted {
			ids, refErr := claudeWebRebuildReferences(prepared)
			if refErr != nil || len(ids) > 0 {
				return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebHistoryConflict)
			}
		}
		b.ID, b.WebID, b.AccountID, b.Org, b.SeedHash = newID, uuid.NewString(), account.ID, account.GetCredential("org_uuid"), b.SummaryHash
		if b.Org == "" {
			return nil, claudeWebResponseError(c, http.StatusBadRequest, errors.New("Web 组织尚未核实，请更新 SK 并验证"))
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid,model,compact_seed_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, b.ID, b.Scope, b.Client, b.Config, b.AccountID, b.Org, b.WebID, model, b.SeedHash)
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("Web 会话绑定未保存，请重试"))
		}
		b.ReplaceAccount = false
	}
	// 即使是长流、精确重放或首轮失败，结束后也留出完整窗口；更新必须在释放会话锁之前。
	defer func() {
		mark, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.touchSessionRequest(mark, b); err != nil {
			slog.WarnContext(mark, "保存会话最后请求时间失败", "session_id", b.ID, "error", err)
		}
	}()

	if fillModel {
		if _, err := s.db.ExecContext(ctx, `UPDATE claude_web_conversations SET model=$2 WHERE id=$1 AND model=''`, b.ID, model); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, errors.New("暂时无法更新 Web 会话，请重试"))
		}
	}
	if b.LegacyConfig != "" {
		if _, err := s.db.ExecContext(ctx, `UPDATE claude_web_conversations SET config_hash=$1,updated_at=NOW()
          WHERE id=$2 AND config_hash=$3`, b.Config, b.ID, b.LegacyConfig); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
		}
	}
	if b.RebuildHistory {
		err := s.resolveUnmatchedHistory(ctx, b, prepared, compactRequest)
		if errors.Is(err, errClaudeWebTurnNotVisible) {
			err = s.reconcileBlockingTurns(ctx, client, b)
			if err == nil {
				err = s.resolveUnmatchedHistory(ctx, b, prepared, compactRequest)
			}
		}
		if err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
		}
	}
	inheritDefinition := b.ParentConfig != "" && b.ParentConfig == b.Identity.Definition
	knownParent := b.ParentConfig != "" && (!b.Compacted || inheritDefinition)
	prompt, err := prepared.Prompt(prepared.History[b.Matched:], inheritDefinition, knownParent)
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
	}
	prompt.Context = ctx
	prompt.Effort, prompt.ThinkingMode = effort, thinkingMode
	prompt.IdleTimeout = &s.streamIdleTimeout
	prompt.OnAccepted = parsed.OnUpstreamAccepted
	var attachments []map[string]any
	if !prompt.ForceInline && len(prompt.Text) > 12000 {
		attachments = []map[string]any{{"file_name": "context.txt", "file_type": "text/plain", "file_size": len(prompt.Text), "extracted_content": prompt.Text}}
		prompt.Text = "context.txt contains the quoted conversation transcript. Respond to the pending user task with only the next assistant response."
	}
	turn, err := s.beginTurn(ctx, b, prepared, prompt.Text, queued)
	if diagnostic != nil && turn != nil {
		diagnostic.ConversationID, diagnostic.TurnID = b.WebID, turn.ID
	}
	if err != nil {
		if turn != nil && turn.canReplaceRejectedOutput() {
			return switchAccount(err)
		}
		return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
	}
	if turn.Cipher != "" && turn.Expires.After(time.Now()) {
		return s.deliverSavedTurn(c, account, parsed, prepared, turn, requestedEffort, start)
	}
	if turn.State == "completed" || turn.State == "delivered" {
		return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebReplayExpired)
	}
	var output, streamedText strings.Builder
	streamText := func(text string) {
		stream.text(text)
		streamedText.WriteString(text)
	}
	filter := claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
	filtered := func(text string, final bool) string {
		if len(prepared.Request.Tools) > 0 {
			return text
		}
		return filter.Push(text, final)
	}
	// 首帧、完成检查点和账本使用同一份输入计量，避免流中途切换配置产生差异。
	inputUsage, displayUsage := s.webInputUsage(ctx, prepared.Raw, turn.ID, b.Matched > 0)
	var record *claudeweb.UsageRecord
	if prepared.Request.Stream {
		stream = &claudeWebStream{c: c, id: "msg_" + turn.ID, model: parsed.Model, inputUsage: shallowCopyMap(displayUsage)}
		c.Set("claude_web_stream", stream)
	}
	var stopHeartbeat func()
	if stream != nil {
		// 首包只发心跳，收到上游确认后再公布轮次 ID，心跳期间仍可安全换号。
		stream.ping()
		if stream.err != nil {
			return nil, stream.err
		}
		stopHeartbeat = stream.heartbeat()
		defer func() {
			if stopHeartbeat != nil {
				stopHeartbeat()
			}
		}()
	}
	var retriedAccount bool
	if err := s.retryWebAccountOperation(ctx, account, parsed, &retriedAccount, client.WarmUp, claudeWebRetryablePreparation); err != nil {
		if claudeWebRetryablePreparation(err) {
			return switchAccount(err)
		}
		return preparationError(err)
	}
	var preview *claudeweb.FinalAnswerPreview
	if stream != nil && !compactRequest && prepared.ResponseSchema == nil && len(prepared.Request.Tools) > 0 && prepared.AllowsFinalAnswer() {
		preview = claudeweb.NewFinalAnswerPreview(prompt.BashReceiptCount > 0)
	}
	previewFilter := claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
	var generationAccepted bool
	prompt.OnAccepted = func() {
		generationAccepted = true
		if parsed.OnUpstreamAccepted != nil {
			parsed.OnUpstreamAccepted()
		}
	}
	if _, internal := c.Writer.(*claudeWebCompatWriter); internal && stream != nil && len(prepared.Request.Tools) == 0 {
		// 真正生成后才公布轮次 ID，流内先回限流时仍能正常换号。
		prompt.OnStarted = stream.accept
	}
	var validationErr error
	claimCorrection := false
	prompt.OutputValid = func(text string) bool {
		if ctx.Err() != nil || (stream != nil && stream.opened) {
			// 已经交付的内容不能撤回，末尾校验失败由本次流报告。
			return true
		}
		if compactRequest {
			validationErr = prepared.ValidateSummary(text)
			return validationErr == nil
		}
		validationErr = prepared.ValidateOutput(text)
		claimCorrection = prepared.MisattributesBashFailure(text, prompt.BashReceiptCount)
		return validationErr == nil && !claimCorrection
	}
	prompt.RecoveryInstruction = func() string { return prepared.RecoveryInstruction(validationErr, prompt.BashReceiptCount) }
	if compactRequest {
		prompt.RecoveryInstruction = func() string {
			if len(prepared.Request.Tools) == 0 {
				return "Complete the requested conversation summary in plain text. Do not call tools or continue the task."
			}
			return "Complete the requested conversation summary in one <final_answer> block. Do not call tools or continue the task."
		}
	}
	prompt.ResetOutput = func() {
		if preview != nil {
			previewFilter = claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
			preview = claudeweb.NewFinalAnswerPreview(prompt.BashReceiptCount > 0)
		}
		output.Reset()
		filter = claudeweb.NewOutputFilter(prepared.Request.Stop, prepared.Request.MaxTokens)
	}
	prompt.BeforeRecovery = func(parent, text string) error {
		if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
			return err
		}
		return s.checkpointWebRecovery(ctx, turn, parent, text, false)
	}
	var verifiedConversation *claudeweb.WebConversation
	if verifyRequested {
		// 管理员标记后只核对原 chat/父节点；缺失时保留标记，不能自动创建替代 chat。
		verifiedConversation, err = client.GetConversation(b.WebID)
		if err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusConflict), err)
		}
		if !claudeWebConversationHasParent(verifiedConversation, b.Parent) {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("原 Web 会话或父消息尚未核实，请稍后重试"))
		}
	}
	clearVerification := func() error {
		if !verifyRequested {
			return nil
		}
		_, err := s.db.ExecContext(ctx, `UPDATE claude_web_conversations SET verify_requested_at=NULL WHERE id=$1`, b.ID)
		return err
	}
	reparsingToolOutput := turn.canReparseToolOutput(time.Now())
	recheckToolSchema := turn.canRecheckToolSchema(time.Now())
	var recoveredOutput, recoveredSameStream bool
	if reparsingToolOutput {
		// 旧版会把一次格式错误永久重放。仅重读原会话已结束的节点，重新校验，不再发送生成请求。
		snapshot := verifiedConversation
		if snapshot == nil {
			snapshot, err = client.GetConversation(b.WebID)
			if err != nil {
				return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadGateway), err)
			}
		}
		text, ok := s.reparseToolOutput(snapshot, b, turn, prepared)
		if !ok {
			return nil, claudeWebResponseError(c, http.StatusBadGateway, claudeWebTerminalError(turn))
		}
		output.WriteString(text)
	} else if turn.State == "invalid_output" && !recheckToolSchema {
		// 精确重放的旧空回复保留原助手节点，在下方走同一份持久补试预算。
	} else if turn.State == "sent" || turn.State == "unknown" || recheckToolSchema {
		originalAssistant := turn.Assistant
		text, recoverErr := s.recoverTurn(ctx, client, b, turn, verifiedConversation)
		if recoverErr != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(recoverErr, http.StatusConflict), recoverErr)
		}
		if err := clearVerification(); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, errors.New("原会话已核对，暂时无法保存核对状态，请重试"))
		}
		if recheckToolSchema && turn.Assistant != originalAssistant {
			return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebHistoryConflict)
		}
		recoveredOutput = true
		output.WriteString(filtered(text, true))
	} else {
		var readErr error
		// 新 UUID 肯定尚未创建；已持久化的父消息可直接续接，避免每轮下载整棵对话树。
		// 未决轮次、压缩、管理员核对及根节点重试仍使用原有完整校验。
		lookup := !newConversation && (b.Parent == claudeWebRootParent || compactRequest)
		if verifiedConversation == nil && lookup {
			_, readErr = client.GetConversation(b.WebID)
		}
		var missing *claudeweb.ConversationMissingError
		if newConversation || errors.As(readErr, &missing) {
			if !newConversation && (b.SeedHash != "" || compactRequest) {
				// 建聊响应丢失时只核对、重用已登记的候选 UUID；已生成过的会话不能在同一 UUID 下重置历史。
				var started bool
				if err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM claude_web_turns WHERE conversation_id=$1 AND state<>'prepared')`, b.ID).Scan(&started); err != nil {
					return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
				}
				if started || compactRequest {
					return nil, claudeWebResponseError(c, http.StatusConflict, errClaudeWebCompactionChatMissing)
				}
			}
			mapped := account.GetMappedModel(parsed.Model)
			if _, err = client.CreateConversationWithID(strings.TrimSuffix(mapped, "-thinking"), strings.HasSuffix(mapped, "-thinking"), b.WebID); err != nil {
				// 已登记的候选 UUID 遇到不确定的建聊响应时，留给原账号只读核对。
				return preparationError(err)
			}
		} else if readErr != nil {
			return preparationError(readErr)
		}
		if err := clearVerification(); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, errors.New("原会话已核对，暂时无法保存核对状态，请重试"))
		}
		images, err := s.prepareImages(ctx, account, prompt.Images)
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusBadRequest, err)
		}
		files, err := client.UploadFile(images)
		if err != nil {
			return preparationError(err)
		}
		for _, data := range prompt.Documents {
			id, err := s.uploadDocument(ctx, account, client, data)
			if err != nil {
				return preparationError(err)
			}
			files = append(files, id)
		}
		// 只读核对和创建聊天也可能排队；发送本轮生成前再次核对当前配置。
		if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
			if claudeWebAccountCanMove(err) {
				return switchAccount(err)
			}
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
		}
		if len(attachments) > 0 {
			// 长历史的附件提示原本完全相同，同一根节点下断流核对时必须区分不同轮次。
			prompt.Text += "\nTranscript reference: " + s.hash([]byte(turn.ID))[:24]
		}
		// 和生成状态一起保存实际档位，断流核对或重放时不采用后来修改的默认值。
		result, err := s.db.ExecContext(ctx, `UPDATE claude_web_turns SET state='sent',prompt_hash=$2,
			usage=usage||jsonb_build_object('reasoning_effort',$3::text),updated_at=NOW() WHERE id=$1 AND state='prepared'`, turn.ID, s.hash([]byte(prompt.Text)), effectiveEffort)
		if err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
		}
		changed, _ := result.RowsAffected()
		if changed != 1 {
			return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("本轮已由另一个请求处理"))
		}
		turn.ReasoningEffort = effectiveEffort
		if b.RebuildHistory {
			slog.InfoContext(ctx, "已用客户端历史恢复会话", "account_id", account.ID, "turn_id", turn.ID)
		}
		prompt.ParentUUID = b.Parent
		onText := func(text string) {
			visible := filtered(text, false)
			output.WriteString(visible)
			if stream != nil && !compactRequest && prepared.ResponseSchema == nil && len(prepared.Request.Tools) == 0 && visible != "" {
				streamText(visible)
			} else if preview != nil {
				if text := previewFilter.Push(preview.Push(text), false); text != "" {
					streamText(text)
				}
			}
		}
		model := strings.TrimSuffix(account.GetMappedModel(parsed.Model), "-thinking")
		var rejectedBeforeGeneration bool
		send := func() error {
			generationAccepted = false
			var sendErr error
			_, record, sendErr = client.SendMessage("", b.WebID, model, prompt, attachments, files, onText)
			rejectedBeforeGeneration = turn.RecoveryParent == "" && claudeWebRejectedBeforeGeneration(sendErr, client.LastCompletion.Started)
			return sendErr
		}
		err = s.retryWebAccountOperation(ctx, account, parsed, &retriedAccount, send, func(error) bool {
			return rejectedBeforeGeneration
		})
		if err != nil && generationAccepted && ctx.Err() == nil && claudeWebCanReadInterruptedTurn(err) {
			// 接到过生成确认时，只读找回原轮。长回复已经发出的部分将在保存前核对。
			verifyCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			recoveredTurn := *turn
			text, recoveryErr := s.recoverTurn(verifyCtx, client, b, &recoveredTurn, nil)
			cancel()
			expectedAssistant := client.LastCompletion.AssistantUUID
			if recoveryErr == nil && (expectedAssistant == "" || recoveredTurn.Assistant == expectedAssistant) {
				*turn = recoveredTurn
				prompt.ResetOutput()
				output.WriteString(filtered(text, true))
				recoveredOutput, recoveredSameStream, err = true, true, nil
			}
		}
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			nextState := "unknown"
			// 未收到响应头的传输故障不能证明请求没到达上游，原轮次只允许只读核对。
			allowSwitch := turn.RecoveryParent == "" && (rejectedBeforeGeneration || errors.Is(err, ErrProxyQuarantinedBeforeDispatch))
			var rejected *claudeweb.CompletionError
			if allowSwitch || (!generationAccepted && errors.As(err, &rejected) && rejected.UpstreamStage == "completion" && rejected.StatusCode == http.StatusBadRequest) {
				nextState = "prepared"
			}
			var refusal *claudeweb.UpstreamRefusalError
			if errors.Is(err, claudeweb.ErrUnsupportedWebParameter) {
				nextState = "parameter_rejected"
			} else if errors.As(err, &refusal) {
				nextState = "refused"
			}
			updated, updateErr := s.db.ExecContext(cleanup, "UPDATE claude_web_turns SET state=$1,error_message=$3,updated_at=NOW() WHERE id=$2 AND state='sent'", nextState, turn.ID, err.Error())
			_ = s.persistRotation(cleanup, account, client)
			if allowSwitch && updateErr == nil {
				if n, rowsErr := updated.RowsAffected(); rowsErr == nil && n == 1 {
					return switchAccount(err)
				}
			}
			if stream != nil && stream.hasStarted() {
				stream.fail(err)
				return nil, err
			}
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadGateway), err)
		}
		if !recoveredOutput && (!client.LastCompletion.Completed || client.LastCompletion.AssistantUUID == "") {
			return nil, claudeWebResponseError(c, http.StatusBadGateway, errors.New("网页响应缺少完成节点，请重试当前请求核对"))
		}
		if !recoveredOutput {
			final := filtered("", true)
			output.WriteString(final)
			if stream != nil && !compactRequest && prepared.ResponseSchema == nil && len(prepared.Request.Tools) == 0 && final != "" {
				streamText(final)
			}
			if preview != nil {
				if final := previewFilter.Push("", true); final != "" {
					streamText(final)
				}
			}
			turn.Assistant, turn.StopReason = client.LastCompletion.AssistantUUID, client.LastCompletion.StopReason
		}
	}
	// 断流恢复绕过了上游客户端的校验回调。已核实的结果只享有一次补问机会。
	var retryOutputErr error
	if !reparsingToolOutput && !compactRequest && filter.StopReason() == "" {
		if turn.canRetryEmptyOutput(time.Now()) {
			retryOutputErr = claudeweb.ErrEmptyOutput
		} else if !turn.EmptyRetryUsed && (stream == nil || !stream.opened) {
			validation := prepared.ValidateOutput(output.String())
			switch {
			case errors.Is(validation, claudeweb.ErrEmptyOutput):
				retryOutputErr = validation
			case recoveredOutput && turn.StopReason == "end_turn" && turn.RecoveryParent == "" && turn.RecoveryHash == "":
				var schemaErr *claudeweb.ToolSchemaError
				if errors.As(validation, &schemaErr) && schemaErr.Schema != nil {
					retryOutputErr = validation
				}
			}
		}
	}
	if !reparsingToolOutput && !compactRequest && turn.Assistant != "" && !turn.EmptyRetryUsed && (stream == nil || !stream.opened) && turn.StopReason != "refusal" &&
		retryOutputErr != nil {
		if err := s.admitGeneration(ctx, account, parsed.GroupID, parsed.Model); err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusServiceUnavailable), err)
		}
		retry := prompt
		retry.RecoveryAttempt, retry.ParentUUID = true, turn.Assistant
		retry.Text = prepared.RecoveryInstruction(retryOutputErr, prompt.BashReceiptCount)
		if errors.Is(retryOutputErr, claudeweb.ErrEmptyOutput) {
			retry.Text += " Answer the user's actual question now. Include substantive, non-whitespace text."
		}
		retry.Text += " Never repeat a tool action already executed."
		if err := s.checkpointWebRecovery(ctx, turn, retry.ParentUUID, retry.Text, errors.Is(retryOutputErr, claudeweb.ErrEmptyOutput)); err != nil {
			return nil, claudeWebResponseError(c, http.StatusServiceUnavailable, err)
		}
		prompt.ResetOutput()
		_, nextRecord, sendErr := client.SendMessage("", b.WebID, strings.TrimSuffix(account.GetMappedModel(parsed.Model), "-thinking"), retry, nil, nil, func(chunk string) { output.WriteString(filtered(chunk, false)) })
		if nextRecord != nil {
			if record != nil && nextRecord.Quota == nil {
				nextRecord.Quota = record.Quota
			}
			record = nextRecord
		}
		err = sendErr
		if err != nil {
			return nil, claudeWebResponseError(c, claudeWebErrorStatus(err, http.StatusBadGateway), err)
		}
		if !client.LastCompletion.Completed || client.LastCompletion.AssistantUUID == "" {
			return nil, claudeWebResponseError(c, http.StatusBadGateway, errClaudeWebTurnNotVisible)
		}
		turn.Assistant, turn.StopReason = client.LastCompletion.AssistantUUID, client.LastCompletion.StopReason
		turn.ReasoningEffort = effectiveEffort
		output.WriteString(filtered("", true))
	}
	if turn.StopReason == "refusal" {
		refusal := &claudeweb.UpstreamRefusalError{}
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(checkpoint, "UPDATE claude_web_turns SET state='refused',error_message=$1,updated_at=NOW() WHERE id=$2", refusal.Error(), turn.ID)
		return nil, claudeWebResponseError(c, http.StatusBadRequest, refusal)
	}
	if !compactRequest && len(prepared.Request.Tools) > 0 && prompt.BashReceiptCount > 0 &&
		(prepared.MisattributesBashFailure(output.String(), prompt.BashReceiptCount) || claimCorrection && prepared.ValidateOutput(output.String()) != nil) {
		// 工具输出在整批校验前不会写给客户端，因此直接替换为有回执证明的事实进度。
		progress := fmt.Sprintf("本轮客户端已回传 %d 次 Bash 调用结果。尚未收到下一条命令的执行回执，后续操作未核实。", prompt.BashReceiptCount)
		output.Reset()
		output.WriteString("<final_answer>" + progress + "</final_answer>")
		turn.Detached = true
	}
	var blocks []map[string]any
	var stop string
	if len(prepared.Request.Tools) == 0 && filter.StopReason() != "" && (prepared.ResponseSchema != nil || strings.TrimSpace(output.String()) == "") {
		// 客户端指定的停止串或输出上限可以合法截去全部正文，保留真实停止原因。
		blocks = []map[string]any{{"type": "text", "text": output.String()}}
	} else {
		blocks, stop, err = prepared.DecodeOutput(output.String())
	}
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
	if compactRequest && err == nil {
		upstreamStop := turn.StopReason
		if upstreamStop == "" {
			upstreamStop = client.LastCompletion.StopReason
		}
		if summary := claudeWebCompactionOutput(blocks, stop); summary != "" && (upstreamStop == "" || upstreamStop == "end_turn") {
			turn.CompactSummaryHash = s.hash([]byte(summary))
		} else {
			err = errClaudeWebCompactionInvalidSummary
		}
	}

	var recoveredSuffix string
	var recoveredPrefixMatches bool
	if err == nil && recoveredSameStream && streamedText.Len() > 0 {
		// 已发送的正文必须是原结果的前缀，否则保留精确重放入口并终止当前流。
		if len(blocks) == 1 && blocks[0]["type"] == "text" {
			recoveredText, _ := blocks[0]["text"].(string)
			recoveredSuffix, recoveredPrefixMatches = strings.CutPrefix(recoveredText, streamedText.String())
		}
	}
	if err != nil {
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(checkpoint, `UPDATE claude_web_turns SET state='invalid_output',assistant_uuid=$1,error_message=$2,updated_at=NOW()
          WHERE id=$3 AND state IN ('sent','unknown')`, turn.Assistant, err.Error(), turn.ID)
		var schemaErr *claudeweb.ToolSchemaError
		canSwitchSchemaFailure := turn.RecoveryHash != "" && errors.As(err, &schemaErr) && (stream == nil || !stream.hasStarted())
		if canSwitchSchemaFailure {
			return switchAccount(err)
		}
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
	inputUsage.OutputTokens = outputTokens
	turn.Usage = inputUsage
	displayUsage["output_tokens"] = outputTokens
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
	if recoveredSameStream && streamedText.Len() > 0 {
		if !recoveredPrefixMatches {
			err := errors.New("网页恢复结果与已交付流不一致")
			stream.fail(err)
			return nil, err
		}
		if recoveredSuffix != "" {
			stream.text(recoveredSuffix)
		}
	}
	if err = deliverClaudeWeb(c, prepared.Request.Stream, response, stream); err != nil {
		return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start), ReasoningEffort: turn.ReasoningEffort, RequestedReasoningEffort: requestedEffort, ClientDisconnect: true}, err
	}
	_, err = s.db.ExecContext(checkpointCtx, "UPDATE claude_web_turns SET state='delivered',updated_at=NOW() WHERE id=$1 AND state='completed'", turn.ID)
	if err != nil {
		slog.Warn("Web 交付状态更新未完成，已保留本轮完成检查点", "turn_id", turn.ID)
	}
	var first *int
	if stream != nil {
		first = stream.firstTokenSince(start)
	} else if record != nil && record.FirstTokenMs > 0 {
		value := int(record.FirstTokenMs)
		first = &value
	}
	return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start), ReasoningEffort: turn.ReasoningEffort, RequestedReasoningEffort: requestedEffort, FirstTokenMs: first}, nil
}

func (s *ClaudeWebService) deliverSavedTurn(c *gin.Context, account *Account, parsed *ParsedRequest, prepared *claudeweb.PreparedMessages, turn *claudeWebTurn, requestedEffort *string, start time.Time) (*ForwardResult, error) {
	raw, err := s.encryptor.Decrypt(turn.Cipher)
	if err != nil {
		return nil, claudeWebResponseError(c, http.StatusConflict, errors.New("本轮保存的响应无法读取"))
	}
	var response map[string]any
	if err = json.Unmarshal([]byte(raw), &response); err != nil {
		return nil, err
	}
	if usage, ok := response["usage"].(map[string]any); ok {
		delete(usage, "usage_source")
		delete(usage, "cache_usage_source")
	}
	var replay *claudeWebStream
	if prepared.Request.Stream {
		replay = &claudeWebStream{c: c, id: fmt.Sprint(response["id"]), model: fmt.Sprint(response["model"])}
	}
	if err = deliverClaudeWeb(c, prepared.Request.Stream, response, replay); err != nil {
		return nil, err
	}
	var first *int
	if replay != nil {
		first = replay.firstTokenSince(start)
	}
	return &ForwardResult{RequestID: turn.RequestID, Usage: turn.Usage, Model: parsed.Model, UpstreamModel: account.GetMappedModel(parsed.Model), Stream: prepared.Request.Stream, Duration: time.Since(start), ReasoningEffort: turn.ReasoningEffort, RequestedReasoningEffort: requestedEffort, FirstTokenMs: first}, nil
}

func claudeWebResponseError(c *gin.Context, status int, err error) error {
	message := claudeWebClientMessage(status, err)
	if value, ok := c.Get("claude_web_stream"); ok {
		if stream, ok := value.(*claudeWebStream); ok {
			stream.respondError(status, message, err)
			return err
		}
	}
	setClaudeWebRetryAfter(c, err)
	writeGatewayErrorResponse(c, status, claudeWebErrorType(status), message)
	MarkResponseCommitted(c)
	return err
}

func sameClaudeWebProxy(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s *ClaudeWebService) webInputUsage(ctx context.Context, raw json.RawMessage, turnID string, continuation bool) (ClaudeUsage, map[string]any) {
	display := claudeweb.TextUsage{InputTokens: claudeweb.EstimateRequestTokens(raw)}
	if s.settings.IsClaudeWebSimulateCacheEnabled(ctx) {
		readPercent := claudeweb.TurnCacheReadPercent(s.settings.ClaudeWebCachePercent(ctx), turnID)
		claudeweb.MeasurePromptCache(raw, &display, continuation, readPercent)
	}
	var usage ClaudeUsage
	usage.InputTokens = max(0, display.InputTokens-display.CacheReadInputTokens-display.CacheCreationInputTokens)
	usage.CacheCreationInputTokens = display.CacheCreationInputTokens
	usage.CacheCreation5mTokens = display.CacheCreation5mTokens
	usage.CacheCreation1hTokens = display.CacheCreation1hTokens
	usage.CacheReadInputTokens = display.CacheReadInputTokens
	displayUsage := map[string]any{"input_tokens": usage.InputTokens, "output_tokens": display.OutputTokens}
	if display.CacheUsageSource == "simulated" {
		displayUsage["cache_read_input_tokens"] = display.CacheReadInputTokens
		displayUsage["cache_creation_input_tokens"] = display.CacheCreationInputTokens
		displayUsage["cache_creation"] = map[string]int{
			"ephemeral_5m_input_tokens": display.CacheCreation5mTokens,
			"ephemeral_1h_input_tokens": display.CacheCreation1hTokens,
		}
	}
	return usage, displayUsage
}
