//go:build unit

package service

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClaudeWebCompactedSummaryPreservesContentAndRemovesTranscript(t *testing.T) {
	summary := "已执行 Bash，保留待办与目录，中文 🧪 👩‍💻"
	wrapper := claudeCodeCompactedPrefix + "\n\n<system-reminder>\n<tools-used-before-summary>Bash</tools-used-before-summary>\n</system-reminder>\n" +
		summary + claudeCodeCompactTranscript + "/private/client/transcript.jsonl" +
		claudeCodeCompactContinue + " Resume directly.\n\nThe messages after this summary are kept verbatim."
	for _, crlf := range []bool{false, true} {
		t.Run(map[bool]string{false: "LF", true: "CRLF"}[crlf], func(t *testing.T) {
			text := wrapper
			if crlf {
				text = strings.ReplaceAll(text, "\n", "\r\n")
			}
			raw, err := json.Marshal(map[string]any{"messages": []any{
				map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}},
				map[string]any{"role": "user", "content": "preserve recent user request"},
			}})
			require.NoError(t, err)
			clean, err := stripClaudeWebCompactTranscript(raw)
			require.NoError(t, err)
			got, marked := claudeWebCompactedSummary(clean)
			require.True(t, marked)
			require.Equal(t, summary, got)
			require.NotContains(t, string(clean), "/private/client/transcript.jsonl")
			require.Contains(t, string(clean), "preserve recent user request")
			again, err := stripClaudeWebCompactTranscript(clean)
			require.NoError(t, err)
			require.Equal(t, clean, again)
			require.Equal(t, summary, claudeWebNormalizeSummary("<analysis>discard reasoning</analysis>\n<summary>"+summary+"</summary>"))
		})
	}
	raw, _ := json.Marshal(map[string]any{"messages": []any{
		map[string]any{"role": "user", "content": "ordinary first message"},
		map[string]any{"role": "assistant", "content": "ordinary response"},
		map[string]any{"role": "user", "content": wrapper},
	}})
	_, marked := claudeWebCompactedSummary(raw)
	require.False(t, marked, "普通消息引用摘要模板不能改变原会话")
}

func TestClaudeWebCompactionRequestRequiresClientAndLastUserPrompt(t *testing.T) {
	prompt, _ := json.Marshal(testCompactPrompt)
	body := []byte(`{"messages":[{"role":"user","content":` + string(prompt) + `}]}`)
	for _, agent := range []string{"claude-cli/2.1.333 (external, cli)", "claude-cli/2.1.333 (external, claude-desktop-3p)", "ordinary-client"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/messages?beta=true", nil)
		c.Request.Header.Set("User-Agent", agent)
		c.Request.Header.Set("x-cc-compaction-request", "true")
		require.Equal(t, agent != "ordinary-client", claudeWebCompactionRequest(c, body))
		require.False(t, claudeWebCompactionRequest(c, []byte(`{"messages":[{"role":"user","content":"ordinary request"}]}`)))
	}
	for _, stop := range []string{"max_tokens", "tool_use", "stop_sequence"} {
		require.Empty(t, claudeWebCompactionOutput([]map[string]any{{"type": "text", "text": "incomplete summary"}}, stop))
	}
	require.Empty(t, claudeWebCompactionOutput([]map[string]any{{"type": "tool_use", "name": "Bash"}}, "end_turn"))
}
