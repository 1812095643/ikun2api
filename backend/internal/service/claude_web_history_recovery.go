package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/tidwall/gjson"
)

var (
	errClaudeWebAmbiguousHistory = errors.New("存在多个匹配的会话，请提供原会话 ID")
	errClaudeWebReplayExpired    = errors.New("原响应已超过重放期限，仍可在当前会话发送新消息")
	errClaudeWebHistoryConflict  = errors.New("无法核实此请求的会话历史，请在当前会话重试原消息")
	errClaudeWebTurnNotVisible   = errors.New("上一轮结果尚未确认，已保留原会话和轮次")
)

type claudeWebEcho struct {
	index int
	id    string
}

// 历史只比较已交付的正文和工具块。只移除标准 Messages 回复信封，保留未知字段及旧指纹读取路径。
func claudeWebCheckpointHistory(history []json.RawMessage) (visible []json.RawMessage, echoes []claudeWebEcho) {
	for i, raw := range history {
		if gjson.GetBytes(raw, "role").Str != "assistant" {
			continue
		}
		if id := gjson.GetBytes(raw, "id"); id.Exists() {
			echoes = append(echoes, claudeWebEcho{i, id.Str})
		}
		var msg map[string]json.RawMessage
		if json.Unmarshal(raw, &msg) != nil || len(msg) <= 2 || len(msg["content"]) == 0 {
			continue
		}
		if t := msg["type"]; t != nil && string(t) != `"message"` {
			continue
		}
		for _, field := range []string{"id", "type", "model", "stop_reason", "stop_sequence", "usage"} {
			delete(msg, field)
		}
		if len(msg) != 2 {
			continue
		}
		clean, err := json.Marshal(msg)
		if err != nil {
			continue
		}
		if visible == nil {
			visible = append([]json.RawMessage(nil), history...)
		}
		visible[i] = clean
	}
	return visible, echoes
}

// 从所选回答反向读取本会话中带 ID 的祖先，要求顺序也相同。普通 role/content 历史无需查询。
func (s *ClaudeWebService) matchesEchoedBranch(ctx context.Context, conversation, turn string, echoes []claudeWebEcho, tipIndex int) (bool, error) {
	var ids []string
	for _, echo := range echoes {
		if echo.index >= tipIndex {
			break
		}
		id, ok := strings.CutPrefix(echo.id, "msg_")
		if !ok {
			return false, nil
		}
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id {
			return false, nil
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return true, nil
	}
	rows, err := s.db.QueryContext(ctx, `WITH RECURSIVE branch(id,parent_uuid,depth) AS (
		SELECT id,parent_uuid,0 FROM claude_web_turns WHERE id=$2 AND conversation_id=$1
		UNION ALL SELECT t.id,t.parent_uuid,b.depth+1 FROM branch b JOIN claude_web_turns t
		ON t.conversation_id=$1 AND t.assistant_uuid=b.parent_uuid AND t.state IN ('completed','delivered') WHERE b.id<>$4
	) CYCLE id SET looped USING visited SELECT id::text FROM branch WHERE NOT looped AND depth>0 AND id=ANY($3::uuid[]) ORDER BY depth DESC`, conversation, turn, pq.Array(ids), ids[0])
	if err != nil {
		return false, err
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return false, err
		}
		if i >= len(ids) || id != ids[i] {
			return false, nil
		}
		i++
	}
	return i == len(ids), rows.Err()
}

// 此处持有原会话锁。精确重试先交给原轮次处理，只有新的用户输入才可能从根节点恢复。
func (s *ClaudeWebService) resolveUnmatchedHistory(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages, compactRequest bool) error {
	rows, err := s.db.QueryContext(ctx, `WITH candidates AS (
		SELECT parent_uuid, state, (request_hash IN ($2,$3) OR delivery_aliases ? $2) AS exact
		FROM claude_web_turns WHERE conversation_id=$1 AND (request_hash IN ($2,$3) OR delivery_aliases ? $2
			OR (logical_hash=$4 AND state IN ('prepared','sent','unknown') AND response_cipher=''))
	) SELECT parent_uuid,state FROM candidates WHERE exact=(SELECT bool_or(exact) FROM candidates) LIMIT 2`,
		b.ID, b.Identity.Delivery, s.legacyWebTurnHash(b.Identity.Legacy, p.History), b.Identity.Logical)
	if err != nil {
		return err
	}
	defer rows.Close()
	var parent, state string
	if rows.Next() {
		if err := rows.Scan(&parent, &state); err != nil {
			return err
		}
		if rows.Next() {
			return errClaudeWebHistoryConflict
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if parent != "" {
		// 未发送的增量请求仍需要原始父上下文，不能把完整历史再追加到那个父节点。
		if state == "prepared" && parent != claudeWebRootParent {
			if err := s.restoreEchoedParent(ctx, b, p); err != nil {
				return err
			}
			if b.Parent != parent {
				return errClaudeWebHistoryConflict
			}
		}
		b.Parent, b.RebuildHistory = parent, false
		return nil
	}
	if compactRequest {
		return errClaudeWebCompactionUnverified
	}
	if _, summary := claudeWebCompactedText(p.Raw); summary != "" && !b.Compacted {
		return errClaudeWebCompactionUnverified
	}
	ids, err := claudeWebRebuildReferences(p)
	if err != nil {
		return err
	}
	var known int
	var pending bool
	err = s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM claude_web_turns WHERE conversation_id=$1 AND id=ANY($2::uuid[])),
		EXISTS(SELECT 1 FROM claude_web_turns WHERE conversation_id=$1 AND state IN ('sent','unknown'))`, b.ID, pq.Array(ids)).Scan(&known, &pending)
	if err != nil {
		return err
	}
	if known != len(ids) {
		return errClaudeWebHistoryConflict
	}
	if pending {
		return errClaudeWebTurnNotVisible
	}
	// 没有可验证的精简窗口时保留根节点，只传客户端可见的历史及当前配置。
	return s.restoreEchoedParent(ctx, b, p)
}

func claudeWebRebuildReferences(p *claudeweb.PreparedMessages) ([]string, error) {
	if p.HasPendingToolCalls {
		return nil, errClaudeWebHistoryConflict
	}
	var ids []string
	seen := make(map[string]bool)
	lastRequest := false
	for _, raw := range p.History {
		switch gjson.GetBytes(raw, "role").Str {
		case "assistant":
			lastRequest = false
			id := gjson.GetBytes(raw, "id")
			if !id.Exists() {
				continue
			}
			value, prefixed := strings.CutPrefix(id.Str, "msg_")
			parsed, err := uuid.Parse(value)
			if !prefixed || err != nil || parsed.String() != value {
				return nil, errClaudeWebHistoryConflict
			}
			if !seen[value] {
				seen[value] = true
				ids = append(ids, value)
			}
		case "user":
			lastRequest = false
			gjson.GetBytes(raw, "content").ForEach(func(_, block gjson.Result) bool {
				switch block.Get("type").Str {
				case "text":
					lastRequest = strings.TrimSpace(block.Get("text").Str) != ""
				case "tool_result", "image":
					lastRequest = true
				}
				return !lastRequest
			})
		}
	}
	if !lastRequest {
		return nil, errClaudeWebHistoryConflict
	}
	return ids, nil
}

// 窗口裁剪到只剩上一条回复和新问题时，核对本会话交付过的 ID、正文和系统配置，再继承完整上文。
func (s *ClaudeWebService) restoreEchoedParent(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages) error {
	if len(p.History) != 2 || gjson.GetBytes(p.History[0], "role").Str != "assistant" || gjson.GetBytes(p.History[1], "role").Str != "user" {
		return nil
	}
	raw := p.History[0]
	turnID, ok := strings.CutPrefix(gjson.GetBytes(raw, "id").Str, "msg_")
	if !ok {
		return nil
	}
	id, err := uuid.Parse(turnID)
	if err != nil || id.String() != turnID {
		return errClaudeWebHistoryConflict
	}
	var parent, definition, cipher string
	err = s.db.QueryRowContext(ctx, `SELECT t.assistant_uuid,t.config_hash,t.response_cipher FROM claude_web_turns t
		JOIN claude_web_conversations c ON c.id=t.conversation_id
		WHERE t.conversation_id=$1 AND t.id=$2 AND t.state IN ('completed','delivered') AND NOT t.detached
		 AND t.expires_at>NOW() AND t.response_cipher<>'' AND t.assistant_uuid<>''
		 AND COALESCE(NULLIF(t.context_hash,''),c.config_hash) IN ($3,$4)`, b.ID, turnID, b.Config, b.Identity.Legacy).Scan(&parent, &definition, &cipher)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := s.encryptor.Decrypt(cipher)
	if err != nil {
		return nil
	}
	var given, saved struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &given) == nil && json.Unmarshal([]byte(plain), &saved) == nil && len(given.Content) > 0 && bytes.Equal(given.Content, saved.Content) {
		b.Parent, b.ParentConfig, b.Matched, b.RebuildHistory = parent, definition, 1, false
	}
	return nil
}
