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
			got, err := normalizeResponsesWebSearchHistory(c, nil, body)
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
	got, err := normalizeResponsesWebSearchHistory(foreign, nil, body)
	require.NoError(t, err)
	require.Equal(t, body, got)

	got, err = normalizeResponsesWebSearchHistory(c, nil, body)
	require.NoError(t, err)
	require.Contains(t, string(got), "private evidence")
	responsesWebSearchReplay.Lock()
	entry := responsesWebSearchReplay.entries[scope+id]
	entry.expires = time.Now().Add(-time.Second)
	responsesWebSearchReplay.entries[scope+id] = entry
	responsesWebSearchReplay.Unlock()
	got, err = normalizeResponsesWebSearchHistory(c, nil, body)
	require.NoError(t, err)
	require.Equal(t, body, got)

	owned := []byte(`{"input":[{"type":"web_search_call","id":"` + id + `"}]}`)
	_, err = normalizeResponsesWebSearchHistory(c, nil, owned)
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
	got, err := normalizeResponsesWebSearchHistory(c, nil, body)
	require.NoError(t, err)
	require.JSONEq(t, native, gjson.GetBytes(got, "input.0").Raw)
	require.Equal(t, "paid_mixed", gjson.GetBytes(got, "input.1.call_id").String())
	require.Equal(t, "exact retained evidence", gjson.GetBytes(got, "input.2.output").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "metadata.large").Raw)
	require.Equal(t, 1, strings.Count(string(got), "exact retained evidence"))
}

func TestResponsesNativeSearchHistoryAcrossCascadedGateway(t *testing.T) {
	external := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://gateway.example"}}
	historical := `{"type":"web_search_call","status":"completed","action":{"type":"search","query":"release notes","sources":[{"type":"url","url":"https://example.org/notes"}]}}`
	encrypted := `{"type":"web_search_call","encrypted_content":"provider-evidence","status":"completed","action":{"type":"search","query":"private"}}`
	foreignID := `{"type":"web_search_call","id":"ws_provider","status":"completed","action":{"type":"search","query":"has id"}}`
	pair := `{"type":"function_call","name":"lookup","call_id":"call_real","arguments":"{}"},{"type":"function_call_output","call_id":"call_real","output":"original"}`
	answer := `{"role":"assistant","content":[{"type":"output_text","text":"Retained prior answer","annotations":[{"type":"url_citation","url":"https://example.org/notes","start_index":0,"end_index":8,"title":"Notes"}]}]}`
	for _, path := range []string{"/v1/responses", "/v1/responses/compact"} {
		body := []byte(`{"input":[` + historical + "," + encrypted + "," + foreignID + "," + pair + "," + answer + `],"tools":[],"tool_choice":"none"}`)
		c, _ := hostedSearchTestContext(t, string(body), 7005)
		c.Request.URL.Path = path
		for _, official := range []*Account{
			{Platform: PlatformOpenAI, Type: AccountTypeOAuth},
			{Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
		} {
			complete, err := normalizeResponsesWebSearchHistory(c, official, body)
			require.NoError(t, err)
			require.Equal(t, body, complete)
		}
		got, err := normalizeResponsesWebSearchHistory(c, external, body)
		require.NoError(t, err)
		require.Equal(t, "user", gjson.GetBytes(got, "input.0.role").String())
		message := gjson.GetBytes(got, "input.0.content.0.text").String()
		require.Contains(t, message, "no search results were recovered")
		require.Contains(t, message, "release notes")
		require.Contains(t, message, "https://example.org/notes")
		for i, item := range gjson.GetBytes(got, "input").Array()[1:] {
			require.JSONEq(t, gjson.GetBytes(body, "input").Array()[i+1].Raw, item.Raw)
		}
		require.Equal(t, "none", gjson.GetBytes(got, "tool_choice").String())
		again, err := normalizeResponsesWebSearchHistory(c, external, got)
		require.NoError(t, err)
		require.Equal(t, got, again)
	}
}
