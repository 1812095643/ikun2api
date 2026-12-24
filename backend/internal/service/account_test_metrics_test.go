//go:build unit

package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountTestStreamProcessorsCaptureUsage(t *testing.T) {
	tests := []struct {
		name   string
		stream string
		parse  func(*AccountTestService, *gin.Context, string) error
		want   AccountTestMetrics
	}{
		{
			name: "responses",
			stream: "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output_text\":\"ok\",\"usage\":{\"input_tokens\":11,\"output_tokens\":4,\"input_tokens_details\":{\"cached_tokens\":3}}}}\n\n",
			parse: func(s *AccountTestService, c *gin.Context, stream string) error {
				return s.processOpenAIStream(c, strings.NewReader(stream))
			},
			want: AccountTestMetrics{UsageAvailable: true, InputTokens: 8, OutputTokens: 4, CacheReadTokens: 3},
		},
		{
			name: "chat completions",
			stream: "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":null}]}\n\n" +
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":2,\"prompt_tokens_details\":{\"cached_tokens\":1}}}\n\n" +
				"data: [DONE]\n\n",
			parse: func(s *AccountTestService, c *gin.Context, stream string) error {
				return s.processOpenAIChatCompletionsStream(c, strings.NewReader(stream))
			},
			want: AccountTestMetrics{UsageAvailable: true, InputTokens: 6, OutputTokens: 2, CacheReadTokens: 1},
		},
		{
			name: "anthropic",
			stream: "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":13,\"cache_read_input_tokens\":5,\"cache_creation_input_tokens\":2}}}\n\n" +
				"data: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"ok\"}}\n\n" +
				"data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":4}}\n\n" +
				"data: {\"type\":\"message_stop\"}\n\n",
			parse: func(s *AccountTestService, c *gin.Context, stream string) error {
				return s.processClaudeStream(c, strings.NewReader(stream))
			},
			want: AccountTestMetrics{UsageAvailable: true, InputTokens: 13, OutputTokens: 4, CacheReadTokens: 5, CacheCreationTokens: 2},
		},
		{
			name:   "gemini",
			stream: "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":9,\"candidatesTokenCount\":3,\"cachedContentTokenCount\":2}}\n\n",
			parse: func(s *AccountTestService, c *gin.Context, stream string) error {
				return s.processGeminiStream(c, strings.NewReader(stream))
			},
			want: AccountTestMetrics{UsageAvailable: true, InputTokens: 7, OutputTokens: 3, CacheReadTokens: 2},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &AccountTestService{}
			context, recorder := newTestContext()
			service.sendEvent(context, TestEvent{Type: "test_start"})
			require.NoError(t, test.parse(service, context, test.stream))
			var completed TestEvent
			for _, line := range strings.Split(recorder.Body.String(), "\n") {
				if !strings.HasPrefix(line, "data: ") {
					continue
				}
				var event TestEvent
				require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event))
				if event.Type == "test_complete" {
					completed = event
				}
			}
			require.NotNil(t, completed.Metrics)
			require.Equal(t, test.want.UsageAvailable, completed.Metrics.UsageAvailable)
			require.Equal(t, test.want.InputTokens, completed.Metrics.InputTokens)
			require.Equal(t, test.want.OutputTokens, completed.Metrics.OutputTokens)
			require.Equal(t, test.want.CacheReadTokens, completed.Metrics.CacheReadTokens)
			require.Equal(t, test.want.CacheCreationTokens, completed.Metrics.CacheCreationTokens)
			require.Greater(t, completed.Metrics.DurationMS, int64(0))
		})
	}
}
