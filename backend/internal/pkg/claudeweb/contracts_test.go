package claudeweb

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestQuotaRequiresBothAvailableWindows(t *testing.T) {
	zero, used, full := 0.0, 40.0, 100.0
	future := time.Now().Add(time.Hour)
	expired := time.Now().Add(-time.Hour)
	for _, test := range []struct {
		name  string
		quota *Quota
		ok    bool
	}{
		{"missing", nil, false},
		{"one window", &Quota{FiveHour: &QuotaWindow{Utilization: &zero}}, false},
		{"zero used is available", &Quota{FiveHour: &QuotaWindow{Utilization: &zero, ResetsAt: &future}, SevenDay: &QuotaWindow{Utilization: &used}}, true},
		{"weekly exhausted", &Quota{FiveHour: &QuotaWindow{Utilization: &used}, SevenDay: &QuotaWindow{Utilization: &full}}, false},
		{"unknown is not zero", &Quota{FiveHour: &QuotaWindow{Utilization: nil}, SevenDay: &QuotaWindow{Utilization: &zero}}, false},
		{"expired snapshot", &Quota{FiveHour: &QuotaWindow{Utilization: &zero, ResetsAt: &expired}, SevenDay: &QuotaWindow{Utilization: &zero}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if ok := test.quota.Validate(time.Now()) == nil; ok != test.ok {
				t.Fatalf("availability=%v, want %v", ok, test.ok)
			}
		})
	}
}

func TestNativeResponseBlocksKeepOutputTokenMetering(t *testing.T) {
	for _, blocks := range [][]map[string]any{
		{{"type": "text", "text": "KUN-7251"}},
		{{"type": "tool_use", "name": "lookup", "input": map[string]any{"code": "KUN-7251"}}},
	} {
		raw, err := json.Marshal(blocks)
		if err != nil {
			t.Fatal(err)
		}
		var decoded []any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		got, want := EstimateContentTokens(blocks), EstimateContentTokens(decoded)
		if got <= 0 || got != want {
			t.Fatalf("native output tokens=%d, decoded output tokens=%d", got, want)
		}
	}
}

func TestQuotaCheckIsReadOnlyAndKeepsCredential(t *testing.T) {
	paths := []string{}
	client := NewClient(context.Background(), "test-session", "", func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet {
			t.Fatalf("quota verification generated a write request: %s", req.Method)
		}
		cookie, err := req.Cookie("sessionKey")
		if err != nil || cookie.Value != "test-session" {
			t.Fatal("credential was not bound to the request")
		}
		paths = append(paths, req.URL.Path)
		body := `{"five_hour":{"utilization":0},"seven_day":{"utilization":20}}`
		if req.URL.Path == "/api/account" {
			body = `{"email_address":"test@example.invalid","memberships":[{"organization":{"uuid":"org-test","analytics_subscription_plan":"claude_pro","capabilities":["chat"],"claude_ai_bootstrap_models_config":[{"model":"claude-sonnet-4-6","name":"Sonnet","inactive":false}]}}]}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if _, err := client.GetUserInfo(); err != nil {
		t.Fatal(err)
	}
	quota, err := client.GetQuota()
	if err != nil || quota.Validate(time.Now()) != nil {
		t.Fatalf("quota verification: %v", err)
	}
	if len(paths) != 2 || paths[1] != "/api/organizations/org-test/usage" {
		t.Fatalf("unexpected verification path: %v", paths)
	}
}

func TestToolResultsRenderOnlyIncrementalMessages(t *testing.T) {
	raw := []byte(`{"model":"claude-sonnet-4-6","max_tokens":100,"system":"Keep the system instruction.","tools":[{"name":"Read","input_schema":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}}],"messages":[{"role":"user","content":"Read a file"},{"role":"assistant","content":[{"type":"tool_use","id":"toolu_previous","name":"Read","input":{"path":"a"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_previous","content":"file contents"}]}]}`)
	prepared, err := PrepareMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := prepared.Prompt(prepared.History[2:])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prompt.Text, "Keep the system instruction.") || !strings.Contains(prompt.Text, "file contents") || !strings.Contains(prompt.Text, "toolu_previous") {
		t.Fatal("incremental tool result or system instruction missing")
	}
	if strings.Contains(prompt.Text, "Read a file") {
		t.Fatal("old user turn was resent")
	}
	if _, _, err := prepared.DecodeOutput(`<tool_calls>[{"name":"Read","arguments":{"path":"a","extra":true}}]</tool_calls>`); err == nil {
		t.Fatal("full schema validation did not reject additionalProperties")
	}
	blocks, stop, err := prepared.DecodeOutput(`<tool_calls>[{"name":"Read","arguments":{"path":"a"}}]</tool_calls>`)
	if err != nil || stop != "tool_use" || len(blocks) != 1 || blocks[0]["id"] == "" {
		t.Fatalf("tool output: %v %s %v", blocks, stop, err)
	}
}

func TestWebInlineSystemMessageKeepsPositionAndToolReceipt(t *testing.T) {
	raw := []byte(`{"model":"claude-opus-5-5","max_tokens":64,"system":"base system","tools":[{"name":"Bash","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"first user"},{"role":"system","content":[{"type":"text","text":"inline 🧪","cache_control":{"type":"ephemeral"}}],"output_config":{"effort":"medium"}},{"role":"assistant","content":[{"type":"tool_use","id":"call-one","name":"Bash","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call-one","is_error":false,"content":"done"}]},{"role":"system","content":"second inline"}]}`)
	prepared, err := PrepareMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.History) != 5 || !strings.Contains(string(prepared.History[1]), `"role":"system"`) || strings.Contains(string(prepared.History[1]), "cache_control") {
		t.Fatalf("inline system was not preserved in canonical history: %s", prepared.History)
	}
	prompt, err := prepared.Prompt(prepared.History[1:], true)
	if err != nil {
		t.Fatal(err)
	}
	start, receipt, end := strings.Index(prompt.Text, "System：inline 🧪"), strings.Index(prompt.Text, `<tool_result_json>"done"</tool_result_json>`), strings.Index(prompt.Text, "System：second inline")
	if start < 0 || receipt <= start || end <= receipt || strings.Contains(prompt.Text, "base system") || !strings.Contains(prompt.Text, "call-one") {
		t.Fatalf("inline system or tool receipt changed order on continuation: %s", prompt.Text)
	}
	invalid := bytes.Replace(raw, []byte(`"type":"text","text":"inline 🧪"`), []byte(`"type":"tool_use","id":"invalid"`), 1)
	if _, err := PrepareMessages(invalid); err == nil {
		t.Fatal("inline system must not accept tool calls")
	}
}

func TestUnsupportedWebContentIsRejected(t *testing.T) {
	for _, content := range []string{`[{"type":"unknown"}]`, `[{"type":"image","source":{"type":"base64"}}]`} {
		raw := []byte(`{"model":"claude-sonnet-4-6","max_tokens":100,"messages":[{"role":"user","content":` + content + `}]}`)
		if _, err := PrepareMessages(raw); err == nil {
			t.Fatal("unsupported content was silently discarded")
		}
	}
}

func TestCanonicalHistoryPreservesToolIdentity(t *testing.T) {
	a, _ := CanonicalMessage(json.RawMessage(`{"role":"assistant","content":"OK"}`))
	b, _ := CanonicalMessage(json.RawMessage(`{"content":[{"text":"OK","type":"text","cache_control":{"type":"ephemeral"}}],"role":"assistant"}`))
	if string(a) != string(b) {
		t.Fatalf("equivalent text history diverged: %s != %s", a, b)
	}
	a, _ = CanonicalMessage(json.RawMessage(`{"role":"assistant","content":[{"type":"tool_use","id":"one","name":"Read","input":{}}]}`))
	b, _ = CanonicalMessage(json.RawMessage(`{"role":"assistant","content":[{"type":"tool_use","id":"two","name":"Read","input":{}}]}`))
	if string(a) == string(b) {
		t.Fatal("different tool IDs collided")
	}
}

func TestCanonicalHistoryPreservesToolInputCacheControl(t *testing.T) {
	raw := json.RawMessage(`{"role":"assistant","content":[{"type":"tool_use","id":"call1","name":"Configure","input":{"cache_control":"business-value"}}]}`)
	canonical, err := CanonicalMessage(raw)
	if err != nil || !strings.Contains(string(canonical), "business-value") {
		t.Fatal("tool input semantics changed during history matching")
	}
}

func TestSimulatedCacheKeepsTwoNormalTokensAndRawUsage(t *testing.T) {
	raw := json.RawMessage(`{"system":[{"type":"text","text":"A sufficiently long shared system instruction for cache accounting.","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":"Hello"}]}`)
	first := TextUsage{InputTokens: 1000}
	MeasurePromptCache("scope-cache-test", "conversation-cache-test", "test-model", raw, &first)
	second := TextUsage{InputTokens: 1000}
	MeasurePromptCache("scope-cache-test", "conversation-cache-test", "test-model", raw, &second)
	if first.CacheCreationInputTokens <= 0 || second.CacheReadInputTokens <= 0 {
		t.Fatal("simulated cache did not follow the prefix")
	}
	if first.CacheCreation5mTokens != first.CacheCreationInputTokens || first.CacheCreation1hTokens != 0 {
		t.Fatalf("default cache writes must use the 5m tier: %+v", first)
	}
	if second.InputTokens != 1000 || second.InputTokens-second.CacheReadInputTokens-second.CacheCreationInputTokens < 2 {
		t.Fatal("compatibility cache changed raw usage or violated the normal-input floor")
	}
}

func TestOutputFilterHandlesSplitStopSequence(t *testing.T) {
	filter := NewOutputFilter([]string{"<END>"}, 1024)
	text := filter.Push("Hello<EN", false) + filter.Push("D>hidden", false) + filter.Push("", true)
	if text != "Hello" || filter.StopReason() != "stop_sequence" {
		t.Fatalf("unexpected visible output: %q, reason %q", text, filter.StopReason())
	}
}

func TestOutputFilterChecksBudgetBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		input string
		limit int
	}{
		{strings.Repeat("abcdef", 100), 16},
		{strings.Repeat("中文", 100), 16},
		{strings.Repeat("é中🙂", 300), 149},
	} {
		whole := NewOutputFilter(nil, tc.limit)
		want := whole.Push(tc.input, true)
		split := NewOutputFilter(nil, tc.limit)
		var got strings.Builder
		for i := range len(tc.input) {
			got.WriteString(split.Push(tc.input[i:i+1], false))
		}
		got.WriteString(split.Push("", true))
		if want == "" || got.String() != want || EstimateTokens(want) > tc.limit {
			t.Fatalf("超出预算或分片改变输出：%q，计量=%d，上限=%d", got.String(), EstimateTokens(want), tc.limit)
		}
		if whole.StopReason() != "max_tokens" || split.StopReason() != "max_tokens" {
			t.Fatalf("预算停止原因未保留：%q / %q", whole.StopReason(), split.StopReason())
		}
	}
}

func TestOutputFilterChoosesFirstStopBeforeBudget(t *testing.T) {
	stop := NewOutputFilter([]string{"<STOP>", "STOP"}, 2)
	got := stop.Push("Hi<STOP", false) + stop.Push(">more", true)
	if got != "Hi" || stop.StopReason() != "stop_sequence" || stop.MatchedStop() != "<STOP>" {
		t.Fatalf("跨分片停止串未匹配：%q %q %q", got, stop.StopReason(), stop.MatchedStop())
	}
	limit := NewOutputFilter([]string{"<STOP>"}, 2)
	if got := limit.Push("too much before<STOP>", true); EstimateTokens(got) > 2 || limit.StopReason() != "max_tokens" || limit.MatchedStop() != "" {
		t.Fatalf("输出预算先于停止串：%q %q %q", got, limit.StopReason(), limit.MatchedStop())
	}
}

func TestWebCookieJarIsPrivateAndIdentitySurvivesRotation(t *testing.T) {
	send := func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": []string{"web_cookie=private; Path=/; Secure", "sessionKey=rotated-session; Path=/; Secure"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}
	first := NewClient(context.Background(), "first-session", "org", send, "same-account@example.invalid")
	request, _ := first.request(http.MethodGet, claudeAIBaseURL+"/api/account", nil)
	response, err := first.do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	next, _ := first.request(http.MethodGet, claudeAIBaseURL+"/api/account", nil)
	if cookie, err := next.Cookie("web_cookie"); err != nil || cookie.Value != "private" {
		t.Fatal("web cookies were discarded between protocol calls")
	}
	if key, changed := first.LatestSessionKey(); !changed || key != "rotated-session" {
		t.Fatal("rotated session key was not captured")
	}
	second := NewClient(context.Background(), "rotated-session", "org", send, "same-account@example.invalid")
	secondRequest, _ := second.request(http.MethodGet, claudeAIBaseURL+"/api/account", nil)
	if _, err := secondRequest.Cookie("web_cookie"); err == nil {
		t.Fatal("cookies leaked across request clients")
	}
	if first.headers["anthropic-device-id"] != second.headers["anthropic-device-id"] {
		t.Fatal("credential rotation changed the account identity")
	}
}

func TestFinalAnswerPreviewStreamsOnlyCommittedText(t *testing.T) {
	p := NewFinalAnswerPreview(false)
	chunks := [][2]string{{"<thi", ""}, {"nk>hidden</think><final_an", ""}, {"swer>  首行  ", "首行"}, {"🙂 <to", "  🙂"}, {"ol_call>　", " <tool_call>"}, {"</final_", ""}, {"answer>ignore", ""}}
	for _, c := range chunks {
		if got := p.Push(c[0]); got != c[1] {
			t.Fatalf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
	for _, raw := range []string{`<tool_call>{"arguments":{"text":"<final_answer>"}}</tool_call>`, `unclassified <final_answer>leak</final_answer>`, `<think>internal only</think>`} {
		if got := NewFinalAnswerPreview(false).Push(raw); got != "" {
			t.Fatalf("unexpected preview %q", got)
		}
	}
	guard := NewFinalAnswerPreview(true)
	if got := guard.Push("<final_answer>刚才调用 Bash 时返回：Tool 'Bash' not found.</final_answer>"); got != "" {
		t.Fatalf("uncorrected receipt %q", got)
	}
	guard = NewFinalAnswerPreview(true)
	if got := guard.Push("<final_answer>short"); got != "" {
		t.Fatal(got)
	}
	if got := guard.Push(" answer</final_answer>"); got != "short answer" {
		t.Fatal(got)
	}
}
