//go:build unit

package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResponsesNativeSearchHistoryWithoutIDPassesColdReplay(t *testing.T) {
	for _, path := range []string{"/responses", "/v1/responses", "/responses/compact"} {
		for _, suffix := range []string{"", `,{"type":"compaction_trigger"}`} {
			body := []byte(`{ "model":"gpt-5.5", "tools":[], "metadata":{"large":9007199254740993}, "input":[{"role":"user","content":"search"},{"type":"web_search_call","status":"completed","action":{"type":"search","query":"native cold replay"}},{"role":"assistant","content":"retained answer and sources"}` + suffix + `] }`)
			c, _ := hostedSearchTestContext(t, string(body), 7001)
			c.Request.URL.Path = path
			got, err := normalizeResponsesWebSearchHistory(c, body)
			require.NoError(t, err)
			require.Equal(t, body, got, "path=%s", path)
			require.NotContains(t, string(got), "function_call_output")
			if path != "/responses/compact" {
				next, changed, err := ensureOpenAIOAuthWebSearchToolForHistoryBody(got, false)
				require.NoError(t, err)
				require.True(t, changed)
				require.False(t, gjson.GetBytes(next, "tools.0.external_web_access").Bool())
				require.Equal(t, "none", gjson.GetBytes(next, "tool_choice").String())
				require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(next, "input").Raw)
			}
		}
	}
}

func TestResponsesNativeSearchHistoryDoesNotBorrowExpiredOrForeignEvidence(t *testing.T) {
	item := json.RawMessage(`{"type":"web_search_call","status":"completed","action":{"type":"search","query":"isolated native history"}}`)
	fingerprint, err := responsesWebSearchFingerprint(item)
	require.NoError(t, err)
	body := []byte(`{"input":[` + string(item) + `]}`)
	c, _ := hostedSearchTestContext(t, string(body), 7002)
	scope := responsesWebSearchScope(c)
	id := responsesWebSearchIDPrefix + "native_regression"
	putResponsesWebSearchReplay(scope, id, responsesWebSearchReplayEntry{
		call:        json.RawMessage(`{"type":"function_call","call_id":"paid_search","name":"search","arguments":"{}"}`),
		result:      json.RawMessage(`{"type":"function_call_output","call_id":"paid_search","output":"private evidence"}`),
		fingerprint: fingerprint,
	})
	t.Cleanup(func() {
		responsesWebSearchReplay.Lock()
		defer responsesWebSearchReplay.Unlock()
		entry := responsesWebSearchReplay.entries[scope+id]
		responsesWebSearchReplay.bytes -= entry.bytes
		delete(responsesWebSearchReplay.entries, scope+id)
	})
	foreign, _ := hostedSearchTestContext(t, string(body), 7003)
	got, err := normalizeResponsesWebSearchHistory(foreign, body)
	require.NoError(t, err)
	require.Equal(t, body, got)

	got, err = normalizeResponsesWebSearchHistory(c, body)
	require.NoError(t, err)
	require.Contains(t, string(got), "private evidence")
	responsesWebSearchReplay.Lock()
	entry := responsesWebSearchReplay.entries[scope+id]
	entry.expires = time.Now().Add(-time.Second)
	responsesWebSearchReplay.entries[scope+id] = entry
	responsesWebSearchReplay.Unlock()
	got, err = normalizeResponsesWebSearchHistory(c, body)
	require.NoError(t, err)
	require.Equal(t, body, got)

	owned := []byte(`{"input":[{"type":"web_search_call","id":"` + id + `"}]}`)
	_, err = normalizeResponsesWebSearchHistory(c, owned)
	require.ErrorContains(t, err, "expired or belongs to another API key")
}

func TestResponsesNativeSearchReplayPreservesMixedGatewayEvidence(t *testing.T) {
	c, _ := hostedSearchTestContext(t, "", 7004)
	scope := responsesWebSearchScope(c)
	id := responsesWebSearchIDPrefix + "mixed_native"
	putResponsesWebSearchReplay(scope, id, responsesWebSearchReplayEntry{
		call:   json.RawMessage(`{"type":"function_call","call_id":"paid_mixed","name":"search","arguments":"{}"}`),
		result: json.RawMessage(`{"type":"function_call_output","call_id":"paid_mixed","output":"exact retained evidence"}`),
	})
	t.Cleanup(func() {
		responsesWebSearchReplay.Lock()
		defer responsesWebSearchReplay.Unlock()
		entry := responsesWebSearchReplay.entries[scope+id]
		responsesWebSearchReplay.bytes -= entry.bytes
		delete(responsesWebSearchReplay.entries, scope+id)
	})
	native := `{"type":"web_search_call","status":"completed","action":{"type":"open_page","url":"https://example.org"}}`
	body := []byte(`{"input":[` + native + `,{"type":"web_search_call","id":"` + id + `"}],"metadata":{"large":9007199254740993}}`)
	got, err := normalizeResponsesWebSearchHistory(c, body)
	require.NoError(t, err)
	require.JSONEq(t, native, gjson.GetBytes(got, "input.0").Raw)
	require.Equal(t, "paid_mixed", gjson.GetBytes(got, "input.1.call_id").String())
	require.Equal(t, "exact retained evidence", gjson.GetBytes(got, "input.2.output").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "metadata.large").Raw)
	require.Equal(t, 1, strings.Count(string(got), "exact retained evidence"))
}
