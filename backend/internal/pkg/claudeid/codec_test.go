package claudeid

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestProjectionNestedGateways(t *testing.T) {
	inner := New(strings.Repeat("i", 32))
	outer := New(strings.Repeat("o", 32))
	for _, id := range []string{"toolu_example", "srvtoolu_example", "msg_custom"} {
		original := []byte(`{"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"` + id + `","input":{"id":"toolu_keep"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]}]}`)
		first, err := inner.ForOwner(7).Rewrite(original, false)
		require.NoError(t, err)
		client, err := outer.ForOwner(9).Rewrite(first, false)
		require.NoError(t, err)
		require.NotEqual(t, first, client)
		require.Equal(t, gjson.GetBytes(client, "messages.0.content.0.id").Str, gjson.GetBytes(client, "messages.1.content.0.tool_use_id").Str)
		back, err := outer.ForOwner(9).Rewrite(client, true)
		require.NoError(t, err)
		require.Equal(t, first, back)
		back, err = inner.ForOwner(7).Rewrite(back, true)
		require.NoError(t, err)
		require.Equal(t, original, back)
	}
}

func TestProjectionRoundTrip(t *testing.T) {
	raw := []byte(`{ "type":"message", "id":"msg_provider", "request_id":"req_provider", "content":[{"type":"thinking","thinking":"msg_provider","signature":"toolu_original"},{"type":"tool_use","id":"toolu_original","input":{"id":"toolu_original","request_id":"req_provider","number":9007199254740993}},{"type":"server_tool_use","id":"srvtoolu_original","input":{}},{"type":"web_search_tool_result","tool_use_id":"srvtoolu_original","content":[]}] }`)
	codec := New(strings.Repeat("x", 32))
	p := codec.ForOwner(1)
	masked, err := p.Rewrite(raw, false)
	require.NoError(t, err)
	require.NotEqual(t, "msg_provider", gjson.GetBytes(masked, "id").Str)
	require.Equal(t, p.RequestID(), gjson.GetBytes(masked, "request_id").Str)
	require.Equal(t, gjson.GetBytes(raw, "content.0").Raw, gjson.GetBytes(masked, "content.0").Raw)
	require.Equal(t, gjson.GetBytes(raw, "content.1.input").Raw, gjson.GetBytes(masked, "content.1.input").Raw)
	tool := gjson.GetBytes(masked, "content.1.id").Str
	server := gjson.GetBytes(masked, "content.2.id").Str
	require.True(t, strings.HasPrefix(server, serverToolPrefix))
	require.Equal(t, server, gjson.GetBytes(masked, "content.3.tool_use_id").Str)
	incoming := []byte(`{"messages":[{"role":"assistant","content":` + gjson.GetBytes(masked, "content").Raw + `},{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + tool + `","content":"literal toolu_s4v1_not_an_id"}]}]}`)
	restored, err := New(strings.Repeat("x", 32)).ForOwner(1).Rewrite(incoming, true)
	require.NoError(t, err)
	require.Equal(t, "toolu_original", gjson.GetBytes(restored, "messages.1.content.0.tool_use_id").Str)
	require.Equal(t, gjson.GetBytes(raw, "content").Raw, gjson.GetBytes(restored, "messages.0.content").Raw)
	_, err = codec.ForOwner(2).Rewrite(incoming, true)
	require.ErrorIs(t, err, ErrAlias)
	tampered, _ := sjson.SetBytes(incoming, "messages.1.content.0.tool_use_id", tool[:len(tool)-4]+"AAAA")
	_, err = p.Rewrite(tampered, true)
	require.ErrorIs(t, err, ErrAlias)
	require.NotEqual(t, tool, func() string { v, _ := codec.ForOwner(1).identifier("toolu_original", "tool", false); return v }())
	again, _ := p.Rewrite(raw, false)
	require.Equal(t, masked, again)
}
func TestProjectionProtocolBridgesAndErrors(t *testing.T) {
	p := New("persistent-test-key").ForOwner(4)
	for _, body := range []string{
		`{"choices":[{"delta":{"tool_calls":[{"id":"toolu_original","function":{"arguments":"{\"id\":\"toolu_original\"}"}}]}}]}`,
		`{"type":"response.output_item.added","item":{"type":"function_call","call_id":"toolu_original"}}`,
		`{"type":"message_start","message":{"id":"msg_original"}}`,
		`{"type":"error","request_id":"req_original","error":{"type":"api_error","message":"req_original msg_original toolu_original"}}`,
	} {
		out, err := p.Rewrite([]byte(body), false)
		require.NoError(t, err)
		require.NotEqual(t, body, string(out))
		if strings.Contains(body, `"type":"error"`) {
			require.NotContains(t, string(out), "original")
		}
		back, err := p.Rewrite(out, true)
		require.NoError(t, err)
		if strings.Contains(body, "tool_calls") || strings.Contains(body, "function_call") {
			require.JSONEq(t, body, string(back))
		}
	}
	raw := []byte(`{"type":"content_block_delta","delta":{"type":"input_json_delta","partial_json":"toolu_s4v1_not_a_token"}}`)
	out, err := p.Rewrite(raw, false)
	require.NoError(t, err)
	require.True(t, bytes.Equal(raw, out))
}
