package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const claudeCodeCompactedPrefix = "This session is being continued from a previous conversation that ran out of context. The summary below covers the earlier portion of the conversation."
const claudeCodeCompactTranscript = "\n\nIf you need specific details from before compaction (like exact code snippets, error messages, or content you generated), read the full transcript at: "
const claudeCodeCompactContinue = "\nContinue the conversation from where it left off without asking the user any further questions."

var errClaudeWebCompactionUnverified = &claudeweb.RequestError{Message: "The compacted summary could not be verified for this conversation. Retry /compact from the original history."}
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

func (s *ClaudeWebService) verifyCompactContinuation(ctx context.Context, b *claudeWebBinding, summary string) (bool, error) {
	var verified bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM claude_web_turns
		WHERE conversation_id=$1 AND compact_summary_hash=$2 AND compact_summary_hash<>'' AND state IN ('completed','delivered'))`,
		b.ID, s.hash([]byte(summary))).Scan(&verified)
	return verified, err
}

func claudeWebCompactionOutput(blocks []map[string]any, stop string) string {
	if stop != "end_turn" || len(blocks) != 1 || blocks[0]["type"] != "text" {
		return ""
	}
	text, _ := blocks[0]["text"].(string)
	return claudeWebNormalizeSummary(text)
}
