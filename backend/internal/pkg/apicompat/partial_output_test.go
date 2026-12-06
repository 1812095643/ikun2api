package apicompat

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPartialOutputMeter_PreservesRealUsageAndDeduplicates(t *testing.T) {
	var m PartialOutputMeter
	m.ObserveOpenAI(`{"output_index":0,"content_index":0,"delta":"abcdefgh"}`, "response.output_text.delta")
	m.ObserveOpenAI(`{"output_index":0,"content_index":0,"text":"abcdefgh"}`, "response.output_text.done")
	m.ObserveOpenAI(`{"output_index":0,"item":{"content":[{"type":"output_text","text":"abcdefgh"}]}}`, "response.output_item.done")
	require.Equal(t, 2, m.Finish(0, true))
	require.Equal(t, 2, m.Finish(1, true))
	require.Equal(t, 51, m.Finish(51, true))
	require.Zero(t, m.Finish(0, false))
	m.ObserveOpenAI(`{"response":{"usage":{"input_tokens":8,"output_tokens":0}}}`, "response.completed")
	require.Zero(t, m.Finish(0, true))

	var empty PartialOutputMeter
	empty.ObserveOpenAI(`{"item":{"type":"image_generation_call","result":"aaaaaaaaaa"}}`, "response.output_item.done")
	require.Zero(t, empty.Finish(0, true))
}

func TestKimiMiniMaxDefaultAnthropicOutputLimit(t *testing.T) {
	for _, tc := range []struct {
		model, original string
		explicit, want  int
	}{
		{"MiniMaxAI/MiniMax-M3.1-Flash", "alias", 0, 131072},
		{"MiniMax-M2.5", "", 0, 65536},
		{"ep-1234567", "[计量]Moonshot/Kimi-K2", 0, 32768},
		{"kimi-k3.1-pro", "", 2048, 2048},
		{"claude-opus-5", "kimi-k3.1", 0, 8192},
		{"minimax-h3", "", 0, 8192},
		{"moonshot-v1-8k", "", 0, 8192},
		{"kimi-k3-256k", "", 0, 32768},
		{"kimi-unknown-small", "", 0, 8192},
	} {
		t.Run(tc.model, func(t *testing.T) {
			req := &ResponsesRequest{Model: tc.model, Input: []byte(`"ping"`)}
			if tc.explicit > 0 {
				req.MaxOutputTokens = &tc.explicit
			}
			out, err := ResponsesToAnthropicRequest(req, ResponsesToAnthropicOptions{OriginalModel: tc.original})
			require.NoError(t, err)
			require.Equal(t, tc.want, out.MaxTokens)
		})
	}
}
