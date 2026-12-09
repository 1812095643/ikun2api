package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const claudeCodeCompactedPrefix = "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation."
const claudeCodeCompactTranscript = "\n\nIf you need specific details from before compaction (like exact code snippets, error messages, or content you generated), read the full transcript at: "
const claudeCodeCompactContinue = "\nContinue the conversation from where it left off without asking the user any further questions."

var errClaudeWebCompactionUnverified = &claudeweb.RequestError{Message: "The compacted summary could not be verified for this conversation. Retry /compact from the original history."}
var errClaudeWebCompactionSuperseded = &claudeWebTurnError{status: 409, message: "压缩后的会话已经切换，不能把迟到的请求续回旧聊天"}
var errClaudeWebCompactionChatMissing = &claudeweb.RequestError{Message: "The original conversation is unavailable. The compacted history was not moved to a different conversation."}
var errClaudeWebCompactionInvalidSummary = errors.New("压缩没有生成完整摘要，保留原会话和历史")

// 只接受已鉴权的原生 Claude Code 请求形态。客户端标记不用于鉴权或调度。
func claudeWebCodeMessages(c *gin.Context) bool {
	if c == nil || c.Request == nil || !claudeCodeUAPattern.MatchString(c.GetHeader("User-Agent")) {
		return false
	}
	path := strings.TrimSuffix(c.Request.URL.Path, "/")
	return path == "/v1/messages" || strings.HasSuffix(path, "/v1/messages")
}

func claudeWebCompactionRequest(c *gin.Context, body []byte) bool {
	return claudeWebCodeMessages(c) && isClaudeCodeCompactionRequest(body)
}

// 摘要须来自客户端第一个用户回合；后续普通消息复述模板不会触发重新接续。
func claudeWebCompactedText(body []byte) (path, text string) {
	for i, message := range gjson.GetBytes(body, "messages").Array() {
		switch message.Get("role").String() {
		case "system":
			continue
		case "user":
			content := message.Get("content")
			if content.Type == gjson.String && strings.HasPrefix(strings.TrimSpace(content.Str), claudeCodeCompactedPrefix) {
				return "messages." + strconv.Itoa(i) + ".content", content.Str
			}
			for j, block := range content.Array() {
				value := block.Get("text").String()
				if block.Get("type").String() == "text" && strings.HasPrefix(strings.TrimSpace(value), claudeCodeCompactedPrefix) {
					return "messages." + strconv.Itoa(i) + ".content." + strconv.Itoa(j) + ".text", value
				}
			}
		}
		break
	}
	return "", ""
}

// 仅删除 Claude Code 自带的本地记录路径；摘要和保留的历史仍按原顺序出站。
func stripClaudeWebCompactTranscript(body []byte) ([]byte, error) {
	path, text := claudeWebCompactedText(body)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	head, tail, found := strings.Cut(text, claudeCodeCompactTranscript)
	if !found {
		return body, nil
	}
	_, tail, _ = strings.Cut(tail, "\n")
	if tail != "" {
		tail = "\n" + tail
	}
	return sjson.SetBytes(body, path, head+tail)
}

func claudeWebNormalizeSummary(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	// CLI 会去掉总结响应中的分析段和 summary 外层标签。
	if strings.HasPrefix(text, "<analysis>") {
		if _, rest, ok := strings.Cut(text, "</analysis>"); ok {
			text = strings.TrimSpace(rest)
		}
	}
	if strings.HasPrefix(text, "<summary>") && strings.HasSuffix(text, "</summary>") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "<summary>"), "</summary>"))
	}
	return text
}

func claudeWebCompactedSummary(body []byte) (string, bool) {
	_, text := claudeWebCompactedText(body)
	if text == "" {
		return "", false
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), claudeCodeCompactedPrefix))
	if strings.HasPrefix(text, "<system-reminder>\n<tools-used-before-summary>") {
		if _, rest, ok := strings.Cut(text, "</tools-used-before-summary>\n</system-reminder>"); ok {
			text = rest
		}
	}
	if before, _, ok := strings.Cut(text, claudeCodeCompactTranscript); ok {
		text = before
	}
	if before, _, ok := strings.Cut(text, claudeCodeCompactContinue); ok {
		text = before
	}
	return claudeWebNormalizeSummary(text), true
}

// 摘要可以由客户端或本站生成，同一代的后续历史会一直带着它，不能每轮都新开聊天。
func (s *ClaudeWebService) resolveCompactTarget(ctx context.Context, b *claudeWebBinding, c *gin.Context, raw []byte) (bool, error) {
	if b.SeedHash == "" {
		b.Rotate = true
		return true, nil
	}
	if b.SeedHash == b.SummaryHash && claudeWebCompactionRequest(c, raw) {
		return false, nil
	}
	var produced, known, retired bool
	err := s.db.QueryRowContext(ctx, `SELECT
        EXISTS(SELECT 1 FROM claude_web_turns WHERE conversation_id=$1 AND compact_summary_hash=$2 AND state IN ('completed','delivered')),
        EXISTS(SELECT 1 FROM claude_web_turns WHERE conversation_id=$1 AND logical_hash=$3),
        EXISTS(SELECT 1 FROM claude_web_conversations WHERE scope_hash=$4 AND client_hash=$5 AND compact_seed_hash=$2 AND compact_retired)`, b.ID, b.SummaryHash, b.Identity.Logical, b.Scope, b.Client).Scan(&produced, &known, &retired)
	if err != nil {
		return false, err
	}
	if b.SummaryHash == b.SeedHash {
		// 新一轮压缩可能恰好生成相同摘要，但先前已记录的请求仍必须沿用其原响应。
		b.Rotate = produced && !known
	} else if retired && !produced {
		b.Superseded = true
	} else {
		b.Rotate = true
	}
	return b.Rotate || b.Superseded, nil
}

// 持有会话锁时原子地退休旧聊天并登记新的上游 UUID，适用于压缩续聊和换号。
func (s *ClaudeWebService) reserveWebReplacementChat(ctx context.Context, b *claudeWebBinding, p *claudeweb.PreparedMessages, model string, account *Account) error {
	ids, err := claudeWebRebuildReferences(p)
	if err != nil {
		return err
	}
	if ids == nil {
		ids = []string{}
	}
	if b.ReplaceAccount {
		if err := s.checkWebReplacement(ctx, b, p); err != nil {
			return err
		}
	}
	org := account.GetCredential("org_uuid")
	if org == "" {
		return errClaudeWebAccountUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var known bool
	err = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM unnest($2::uuid[]) AS ref(id)
        WHERE NOT (ref.id=ANY($3::uuid[])) AND NOT EXISTS(SELECT 1 FROM claude_web_turns t WHERE t.conversation_id=$1 AND t.id=ref.id AND t.state IN ('completed','delivered')))`, b.ID, pq.Array(ids), pq.Array(b.CarryIDs)).Scan(&known)
	if err != nil {
		return err
	}
	if !known {
		return errClaudeWebHistoryConflict
	}
	r, err := tx.ExecContext(ctx, `UPDATE claude_web_conversations SET compact_retired=TRUE,closed_at=NOW(),account_replaced=$7
        WHERE id=$1 AND scope_hash=$2 AND client_hash=$3 AND account_id=$4 AND org_uuid=$5 AND web_uuid=$6 AND closed_at IS NULL AND NOT compact_retired`, b.ID, b.Scope, b.Client, b.AccountID, b.Org, b.WebID, b.ReplaceAccount)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errClaudeWebSessionClosed
	}
	id, webID := uuid.NewString(), uuid.NewString()
	_, err = tx.ExecContext(ctx, `INSERT INTO claude_web_conversations(id,scope_hash,client_hash,config_hash,account_id,org_uuid,web_uuid,model,compact_seed_hash,compact_carry_ids)
        VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, b.Scope, b.Client, b.Config, account.ID, org, webID, model, b.SummaryHash, pq.Array(ids))
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	b.ID, b.WebID, b.SeedHash, b.CarryIDs = id, webID, b.SummaryHash, ids
	b.AccountID, b.Org = account.ID, org
	b.Parent, b.Matched, b.ParentConfig, b.LegacyConfig = claudeWebRootParent, 0, "", ""
	b.ReplaceAccount, b.Rotate, b.RebuildHistory = false, false, false
	return nil
}

// 已成功交付的压缩前请求只能重放原响应，不能再次生成，也不能把当前会话指针切回旧代。
func (s *ClaudeWebService) retiredWebReplay(ctx context.Context, b *claudeWebBinding) (*claudeWebTurn, error) {
	if b.SeedHash == "" || b.Matched != 0 || b.Client == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT t.id::text FROM claude_web_conversations c JOIN claude_web_turns t ON t.conversation_id=c.id
        WHERE c.scope_hash=$1 AND c.client_hash=$2 AND c.account_id=$3 AND c.org_uuid=$4 AND c.compact_retired AND NOT c.account_replaced
        AND (t.request_hash=$5 OR t.delivery_aliases ? $5 OR t.logical_hash=$6)
        AND NOT EXISTS(SELECT 1 FROM claude_web_turns active WHERE active.conversation_id=$7 AND (active.request_hash=$5 OR active.delivery_aliases ? $5 OR active.logical_hash=$6)) LIMIT 2`, b.Scope, b.Client, b.AccountID, b.Org, b.Identity.Delivery, b.Identity.Logical, b.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var id string
	if rows.Next() {
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		if rows.Next() {
			return nil, errClaudeWebHistoryConflict
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if id == "" {
		return nil, nil
	}
	t, err := scanClaudeWebTurn(s.db.QueryRowContext(ctx, `SELECT `+claudeWebTurnColumns+` FROM claude_web_turns WHERE id=$1`, id))
	if err != nil {
		return nil, err
	}
	// 旧代独立清理，定位之后被删应按过期处理。
	if t == nil {
		return nil, errClaudeWebReplayExpired
	}
	if t.Hash != b.Identity.Delivery || (t.State != "completed" && t.State != "delivered") || t.Cipher == "" || !t.Expires.After(time.Now()) {
		return nil, errClaudeWebHistoryConflict
	}
	return t, nil
}

func claudeWebCompactionOutput(blocks []map[string]any, stop string) string {
	if stop != "end_turn" || len(blocks) != 1 || blocks[0]["type"] != "text" {
		return ""
	}
	text, _ := blocks[0]["text"].(string)
	return claudeWebNormalizeSummary(text)
}
