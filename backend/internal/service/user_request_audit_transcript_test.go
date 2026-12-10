package service

import (
	"reflect"
	"strings"
	"testing"
)

func transcriptChat(role, content string) string {
	return "<|im_start|>" + role + "\n" + content + "<|im_end|>\n"
}
func transcriptTexts(messages []UserRequestAuditMessage) []string {
	var out []string
	for _, m := range messages {
		if m.Kind == "text" {
			out = append(out, m.Role+":"+m.Content)
		}
	}
	return out
}

func TestAuditTranscriptHistoryAndRepeatedTurns(t *testing.T) {
	first := transcriptChat("user", "repeat")
	answer := transcriptChat("assistant", "answer")
	rows := []*UserRequestAudit{
		{ID: 1, Status: "completed", RequestChatML: first, ResponseChatML: answer},
		{ID: 2, Status: "completed", RequestChatML: first + answer + first, ResponseChatML: transcriptChat("assistant", "second")},
	}
	want := []string{"user:repeat", "assistant:answer", "user:repeat", "assistant:second"}
	if got := transcriptTexts(BuildUserRequestAuditTranscript(rows)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	rows[1].RequestChatML = first
	if got := transcriptTexts(BuildUserRequestAuditTranscript(rows)); !reflect.DeepEqual(got, want) {
		t.Fatalf("new identical single turn lost: %#v", got)
	}
}

func TestAuditTranscriptFailedRetryKeepsFailure(t *testing.T) {
	rows := []*UserRequestAudit{{ID: 1, Status: "failed", RequestChatML: transcriptChat("user", "q"), LastError: "disconnect"}, {ID: 2, Status: "completed", RequestChatML: transcriptChat("user", "q"), ResponseChatML: transcriptChat("assistant", "a")}}
	got := BuildUserRequestAuditTranscript(rows)
	if texts := transcriptTexts(got); !reflect.DeepEqual(texts, []string{"user:q", "assistant:a"}) {
		t.Fatalf("retry texts %#v", texts)
	}
	found := false
	for _, m := range got {
		found = found || m.Kind == "error" && strings.Contains(m.Content, "disconnect")
	}
	if !found {
		t.Fatal("failed attempt omitted")
	}
}

func TestAuditTranscriptResponsesSplitToolsAndFinal(t *testing.T) {
	raw := `data: {"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"actual thought"}

data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","call_id":"c1","name":"lookup","arguments":""}}

data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"q\":"}

data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"\"x\"}"}

data: {"type":"response.completed","response":{"output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"actual thought"}]},{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{\"q\":\"x\"}"}]}}

`
	got := auditDecodeWire(raw, 7)
	if len(got) != 2 || got[0].Kind != "think" || got[0].Reasoning != "actual thought" || got[1].Kind != "tool_call" || got[1].Content != `{"q":"x"}` || got[1].CallID != "c1" {
		t.Fatalf("blocks %#v", got)
	}
	withoutFinal := raw[:strings.Index(raw, "data: {\"type\":\"response.completed\"")]
	got = auditDecodeWire(withoutFinal, 7)
	if got[1].Content != `{"q":"x"}` || !got[1].Incomplete {
		t.Fatalf("split tools %#v", got)
	}
}

func TestAuditTranscriptProviderThinkingAndTools(t *testing.T) {
	cases := []struct {
		name, raw     string
		kind, content string
	}{
		{"chat", `{"choices":[{"message":{"role":"assistant","reasoning_content":"plan","content":"done"}}]}`, "think", "plan"},
		{"anthropic", `{"role":"assistant","content":[{"type":"thinking","thinking":"consider"},{"type":"tool_use","id":"t1","name":"run","input":{"x":1}}]}`, "think", "consider"},
		{"tool result", `{"type":"function_call_output","call_id":"c1","output":"ok"}`, "tool_result", "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := auditDecodeWire(tc.raw, 1)
			if got[0].Kind != tc.kind || got[0].Content != tc.content {
				t.Fatalf("%#v", got)
			}
		})
	}
	got := auditDecodeChatML(transcriptChat("assistant", "<think>real</think>answer"), "assistant", 1)
	if len(got) != 2 || got[0].Kind != "think" || got[1].Content != "answer" {
		t.Fatalf("think boundaries %#v", got)
	}
}

func TestAuditTranscriptNoInventedThinkingOrTruncatedProof(t *testing.T) {
	row := &UserRequestAudit{ID: 1, Status: "failed", RequestChatML: transcriptChat("reasoning", `{"effort":"high"}`) + "<|im_start|>system\nlarge...[truncated]", ResponseChatML: "<|assistant|>\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"}
	messages := BuildUserRequestAuditTranscript([]*UserRequestAudit{row})
	boundary := false
	for _, m := range messages {
		if m.Kind == "think" {
			t.Fatal("invented THINK")
		}
		boundary = boundary || m.Incomplete
	}
	if !boundary {
		t.Fatal("missing incomplete boundary")
	}
	proof := UserRequestAuditProof(row)
	if proof.Terminal != "" || len(proof.Prefixes) != 0 {
		t.Fatal("truncated evidence became continuity proof")
	}
	got := auditDecodeWire(`{"output":[{"type":"reasoning","encrypted_content":"secret"}]}`, 1)
	if len(got) != 1 || got[0].Kind != "metadata" {
		t.Fatalf("encrypted reasoning %#v", got)
	}
}

func TestAuditTranscriptNativeEnvelopeIsMetadata(t *testing.T) {
	row := &UserRequestAudit{ID: 1, Status: "completed", Protocol: ContentModerationProtocolTypeSafeSystemOne, RequestChatML: `{"state":{"content":"not a chat"}}`, ResponseChatML: `{"answers":[1]}`}
	got := BuildUserRequestAuditTranscript([]*UserRequestAudit{row})
	if len(got) != 2 || got[0].Kind != "metadata" || got[0].Content != row.RequestChatML || got[1].Content != row.ResponseChatML {
		t.Fatalf("native envelope %#v", got)
	}
}

func TestAuditTranscriptReplayOmitsPrivateThinkWithoutRepeatingTools(t *testing.T) {
	question := transcriptChat("user", "lookup")
	call := `{"type":"function_call","name":"search","call_id":"c1","arguments":"{}"}`
	rows := []*UserRequestAudit{
		{ID: 1, SessionID: "s", Status: "completed", RequestChatML: question, ResponseChatML: transcriptChat("assistant", "<think>first thought</think>") + transcriptChat("assistant", call)},
		{ID: 2, SessionID: "s", Status: "completed", RequestChatML: question + transcriptChat("assistant", call) + transcriptChat("tool", `{"type":"function_call_output","call_id":"c1","output":"found"}`), ResponseChatML: transcriptChat("assistant", "<think>second thought</think>answer")},
	}
	got := BuildUserRequestAuditTranscript(rows)
	var kinds, contents []string
	for _, m := range got {
		kinds = append(kinds, m.Kind)
		contents = append(contents, m.Content)
	}
	if !reflect.DeepEqual(kinds, []string{"text", "think", "tool_call", "tool_result", "think", "text"}) || !reflect.DeepEqual(contents, []string{"lookup", "first thought", "{}", "found", "second thought", "answer"}) {
		t.Fatalf("kinds=%#v contents=%#v", kinds, contents)
	}
}

func TestAuditTranscriptAnthropicSplitThinkingAndToolJSON(t *testing.T) {
	raw := `data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"observed"}}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"run","input":{}}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"x\":"}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"1}"}}

data: {"type":"message_stop"}

`
	got := auditDecodeWire(raw, 1)
	if len(got) != 2 || got[0].Kind != "think" || got[0].Content != "observed" || got[1].Kind != "tool_call" || got[1].Content != `{"x":1}` || got[1].CallID != "t1" || got[1].Incomplete {
		t.Fatalf("blocks %#v", got)
	}
}

func TestAuditTranscriptReplayContextChanges(t *testing.T) {
	system := transcriptChat("system", "stable instructions")
	tools := transcriptChat("tools", `[{"name":"lookup","input_schema":{"type":"object"}}]`)
	reasoning := transcriptChat("reasoning", `{"effort":"medium"}`)
	question := transcriptChat("user", "repeat")
	answer := transcriptChat("assistant", "answer")
	firstResponse := transcriptChat("assistant", "<think>private thought</think>answer")
	for _, tc := range []struct {
		name, system, tools, reasoning, changed string
	}{
		{"unchanged", system, tools, reasoning, ""},
		{"system", transcriptChat("system", "updated instructions"), tools, reasoning, transcriptChat("system", "updated instructions")},
		{"tools", system, transcriptChat("tools", `[{"name":"run","input_schema":{"type":"object"}}]`), reasoning, transcriptChat("tools", `[{"name":"run","input_schema":{"type":"object"}}]`)},
		{"reasoning configuration", system, tools, transcriptChat("reasoning", `{"effort":"high"}`), transcriptChat("reasoning", `{"effort":"high"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			context := tc.system + tc.reasoning + tc.tools
			rows := []*UserRequestAudit{
				{ID: 1, SessionID: "s", Status: "completed", RequestChatML: system + reasoning + tools + question, ResponseChatML: firstResponse},
				{ID: 2, SessionID: "s", Status: "completed", RequestChatML: context + question + answer + question, ResponseChatML: transcriptChat("assistant", "second")},
				{ID: 3, SessionID: "s", Status: "completed", RequestChatML: context + question + answer + question + transcriptChat("assistant", "second") + transcriptChat("user", "third"), ResponseChatML: transcriptChat("assistant", "third answer")},
			}
			want := auditDecodeChatML(rows[0].RequestChatML+firstResponse, "user", 1)
			second := auditDecodeChatML(tc.changed+question+rows[1].ResponseChatML, "user", 2)
			third := auditDecodeChatML(transcriptChat("user", "third")+rows[2].ResponseChatML, "user", 3)
			want = append(want, second...)
			want = append(want, third...)
			if got := BuildUserRequestAuditTranscript(rows); !reflect.DeepEqual(got, want) {
				t.Fatalf("replayed context/history lost or duplicated:\ngot %#v\nwant %#v", got, want)
			}
			windowWant := append(second, third...)
			if got := BuildUserRequestAuditTranscriptFrom(rows[1:], rows[0]); !reflect.DeepEqual(got, windowWant) {
				t.Fatalf("seeded replay differs:\ngot %#v\nwant %#v", got, windowWant)
			}
		})
	}
}

func TestAuditTranscriptChangedContextDoesNotHideNonmatchingHistory(t *testing.T) {
	system := transcriptChat("system", "original")
	changed := transcriptChat("system", "changed")
	question := transcriptChat("user", "repeat")
	answer := transcriptChat("assistant", "answer")
	for _, tc := range []struct {
		name, replay, status string
	}{
		{"repeated single turn", question, "completed"},
		{"changed failed retry", question, "failed"},
		{"different assistant", question + transcriptChat("assistant", "other answer") + question, "completed"},
		{"branch suffix", question + answer + transcriptChat("user", "different branch"), "completed"},
		{"new private reasoning", question + transcriptChat("assistant", "<think>new evidence</think>answer") + question, "completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := &UserRequestAudit{ID: 1, SessionID: "s", Status: tc.status, RequestChatML: system + question, ResponseChatML: answer}
			if tc.name == "branch suffix" {
				first.RequestChatML += answer + transcriptChat("user", "original branch")
				first.ResponseChatML = transcriptChat("assistant", "branch answer")
			}
			second := &UserRequestAudit{ID: 2, SessionID: "s", Status: "completed", RequestChatML: changed + tc.replay, ResponseChatML: transcriptChat("assistant", "next")}
			want := auditDecodeChatML(second.RequestChatML+second.ResponseChatML, "user", 2)
			if got := BuildUserRequestAuditTranscriptFrom([]*UserRequestAudit{second}, first); !reflect.DeepEqual(got, want) {
				t.Fatalf("nonmatching history was removed:\ngot %#v\nwant %#v", got, want)
			}
		})
	}
}

func TestAuditTranscriptReplayStreamedArgumentsAfterSideRequest(t *testing.T) {
	system := transcriptChat("system", "instructions")
	tools := transcriptChat("tools", `[{"name":"lookup"}]`)
	question := transcriptChat("user", "question")
	context := transcriptChat("system", `{"role":"system","content":[{"type":"text","text":"turn context","cache_control":{"type":"ephemeral"}}],"output_config":{"effort":"high"}}`)
	replayedContext := transcriptChat("system", `{"role":"system","content":"turn context","output_config":{"effort":"high"}}`)
	call := transcriptChat("assistant", `[{"type":"thinking","thinking":""},{"type":"tool_use","id":"c1","name":"lookup","input":{"query":"two  spaces","value":1}}]`)
	result := transcriptChat("user", `{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"found"}]}`)
	nextContext := transcriptChat("system", "next turn context")
	stream := "<|assistant|>\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"private"}}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"c1","name":"lookup","input":{}}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\": \"two  spaces\", \"value\": 1}"}}

data: {"type":"message_stop"}

`
	for _, withSideRequest := range []bool{false, true} {
		name := "direct replay"
		if withSideRequest {
			name = "after nonmatching side request"
		}
		t.Run(name, func(t *testing.T) {
			var rows []*UserRequestAudit
			var want []UserRequestAuditMessage
			if withSideRequest {
				side := &UserRequestAudit{ID: 1, SessionID: "s", Status: "completed", RequestChatML: transcriptChat("user", "unrelated side request"), ResponseChatML: transcriptChat("assistant", "side answer")}
				rows = append(rows, side)
				want = auditDecodeChatML(side.RequestChatML+side.ResponseChatML, "user", 1)
			}
			first := &UserRequestAudit{ID: 2, SessionID: "s", Status: "completed", RequestChatML: system + tools + question + context, ResponseChatML: stream}
			second := &UserRequestAudit{ID: 3, SessionID: "s", Status: "completed", RequestChatML: system + tools + question + replayedContext + call + result + nextContext, ResponseChatML: transcriptChat("assistant", "done")}
			rows = append(rows, first, second)
			want = append(want, auditDecodeChatML(first.RequestChatML, "user", 2)...)
			want = append(want, auditDecodeChatML(stream, "assistant", 2)...)
			delta := auditDecodeChatML(result+nextContext+second.ResponseChatML, "user", 3)
			want = append(want, delta...)
			if got := BuildUserRequestAuditTranscript(rows); !reflect.DeepEqual(got, want) {
				t.Fatalf("replayed wire arguments or context repeated:\ngot %#v\nwant %#v", got, want)
			}
			if got := BuildUserRequestAuditTranscriptFrom([]*UserRequestAudit{second}, first); !reflect.DeepEqual(got, delta) {
				t.Fatalf("seeded replay differs:\ngot %#v\nwant %#v", got, delta)
			}
			second.RequestChatML = system + tools + question + transcriptChat("system", "changed causal instructions") + call + result + nextContext
			changedWant := auditDecodeChatML(second.RequestChatML+second.ResponseChatML, "user", 3)
			if got := BuildUserRequestAuditTranscriptFrom([]*UserRequestAudit{second}, first); !reflect.DeepEqual(got, changedWant) {
				t.Fatalf("changed mid-history system was hidden:\ngot %#v\nwant %#v", got, changedWant)
			}
		})
	}
}

func TestAuditTranscriptToolReplayNormalizesJSONRepresentation(t *testing.T) {
	base := UserRequestAuditMessage{Role: "assistant", Kind: "tool_call", ToolName: "lookup", CallID: "c1", Content: `{"query": "two  spaces", "value": 9007199254740993}`}
	for _, tc := range []struct {
		name, content string
		match         bool
	}{
		{"formatting", `{"query":"two  spaces","value":9007199254740993}`, true},
		{"key ordering", `{"value":9007199254740993,"query":"two  spaces"}`, true},
		{"string escapes", `{"query":"two\u0020\u0020spaces","value":9007199254740993}`, true},
		{"string whitespace", `{"query":"two spaces","value":9007199254740993}`, false},
		{"integer precision", `{"query":"two  spaces","value":9007199254740992}`, false},
		{"duplicate key", `{"query":"other","query":"two  spaces","value":9007199254740993}`, false},
		{"number lexeme", `{"query":"two  spaces","value":9007199254740993.0}`, false},
		{"extra JSON value", `{"query":"two  spaces","value":9007199254740993} {}`, false},
		{"invalid JSON", `{"query":"two  spaces","value":9007199254740993`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replay := base
			replay.Content = tc.content
			if got := auditReplayMessageEqual(replay, base); got != tc.match {
				t.Fatalf("replay equality=%v, want %v", got, tc.match)
			}
			if auditMessageEqual(replay, base) {
				t.Fatal("exact retry equality was relaxed")
			}
		})
	}
}

func TestAuditTranscriptReplayToolInputDriftKeepsProvenPrefix(t *testing.T) {
	// 首次回放只改 JSON 排版，第二次修改命令参数；空思考块不应影响判定。
	context := transcriptChat("system", "instructions") + transcriptChat("system", "environment") +
		transcriptChat("tools", `[{"name":"Bash"}]`)
	initial := context + transcriptChat("user", "repository") + transcriptChat("user", "environment details") +
		transcriptChat("user", "inspect remotes") + transcriptChat("user", "return the URLs") +
		transcriptChat("system", "turn context")
	emptyThink := transcriptChat("assistant", `[{"type":"thinking","thinking":""}]`)
	firstCall := transcriptChat("assistant", `[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"pwd","description":"locate repository"}}]`)
	firstResult := transcriptChat("user", `{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"/workspace/repository"}]}`)
	oldCall := transcriptChat("assistant", `[{"type":"tool_use","id":"c2","name":"Bash","input":{"command":"cd /workspace/repository && git remote -v","description":"inspect remotes"}}]`)
	changedCall := transcriptChat("assistant", `[{"type":"tool_use","id":"c2","name":"Bash","input":{"command":"git remote -v","description":"inspect remotes"}}]`)
	newResult := transcriptChat("user", `{"role":"user","content":[{"type":"tool_result","tool_use_id":"c2","content":"origin https://example.test/repository"}]}`)
	stream := "<|assistant|>\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"c1","name":"Bash","input":{}}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"description\": \"locate repository\", \"command\": \"pwd\"}"}}

data: {"type":"message_stop"}

`
	rows := []*UserRequestAudit{
		{ID: 45527, SessionID: "s", Status: "completed", RequestChatML: initial, ResponseChatML: stream},
		{ID: 45528, SessionID: "s", Status: "completed", RequestChatML: initial + emptyThink + firstCall + firstResult, ResponseChatML: oldCall},
		{ID: 45529, SessionID: "s", Status: "completed", RequestChatML: initial + emptyThink + firstCall + firstResult + emptyThink + changedCall + newResult, ResponseChatML: transcriptChat("assistant", "remote URLs")},
	}
	// 下一轮完整历史以修改后的原始请求为准。
	rows = append(rows, &UserRequestAudit{ID: 45530, SessionID: "s", Status: "completed", RequestChatML: rows[2].RequestChatML + rows[2].ResponseChatML + transcriptChat("user", "next question"), ResponseChatML: transcriptChat("assistant", "next answer")})
	want := auditDecodeChatML(initial, "user", 45527)
	want = append(want, auditDecodeChatML(stream, "assistant", 45527)...)
	want = append(want, auditDecodeChatML(firstResult+oldCall, "user", 45528)...)
	want = append(want, auditDecodeChatML(changedCall+newResult+rows[2].ResponseChatML, "user", 45529)...)
	want = append(want, auditDecodeChatML(transcriptChat("user", "next question")+rows[3].ResponseChatML, "user", 45530)...)
	if got := BuildUserRequestAuditTranscript(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("changed call must retain both variants without repeating proven history:\ngot %#v\nwant %#v", got, want)
	}
	// 每种分页窗口的消息与请求编号都应和完整对话一致。
	for start := range rows {
		for end := start + 1; end <= len(rows); end++ {
			var seed *UserRequestAudit
			if start > 0 {
				seed = rows[start-1]
			}
			var windowWant []UserRequestAuditMessage
			for _, message := range want {
				if message.RequestID >= rows[start].ID && message.RequestID <= rows[end-1].ID {
					windowWant = append(windowWant, message)
				}
			}
			if got := BuildUserRequestAuditTranscriptFrom(rows[start:end], seed); !reflect.DeepEqual(got, windowWant) {
				t.Fatalf("window [%d:%d] differs:\ngot %#v\nwant %#v", start, end, got, windowWant)
			}
		}
	}
}

func TestAuditTranscriptToolInputDriftRequiresReplayProof(t *testing.T) {
	context := transcriptChat("system", "stable") + transcriptChat("tools", `[{"name":"Bash"}]`)
	question := transcriptChat("user", "inspect remotes")
	firstCall := transcriptChat("assistant", `{"type":"function_call","name":"Bash","call_id":"c1","arguments":"{}"}`)
	firstResult := transcriptChat("tool", `{"type":"function_call_output","call_id":"c1","output":"repository"}`)
	oldCall := transcriptChat("assistant", `{"type":"function_call","name":"Bash","call_id":"c2","arguments":"{\"command\":\"cd repo && git remote -v\"}"}`)
	changedCall := transcriptChat("assistant", `{"type":"function_call","name":"Bash","call_id":"c2","arguments":"{\"command\":\"git remote -v\"}"}`)
	shared := question + firstCall + firstResult
	for _, tc := range []struct {
		name, previous, current string
	}{
		{"first question and reused ID alone", question, question + changedCall},
		{"unrelated question reuses ID", shared, transcriptChat("user", "other question") + firstCall + firstResult + changedCall},
		{"divergent new question", shared + transcriptChat("user", "original branch"), shared + transcriptChat("user", "new branch") + changedCall},
		{"different call ID", shared, shared + strings.ReplaceAll(changedCall, "c2", "unrelated")},
		{"different tool name", shared, shared + strings.ReplaceAll(changedCall, "Bash", "Other")},
		{"missing call ID", shared, shared + strings.ReplaceAll(changedCall, "c2", "")},
		{"new private reasoning", shared, shared + transcriptChat("assistant", "<think>new private evidence</think>") + changedCall},
		{"changed mid-history instructions", shared + transcriptChat("system", "original"), shared + transcriptChat("system", "changed") + changedCall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := &UserRequestAudit{ID: 1, SessionID: "s", Status: "completed", RequestChatML: context + tc.previous, ResponseChatML: oldCall}
			second := &UserRequestAudit{ID: 2, SessionID: "s", Status: "completed", RequestChatML: context + tc.current, ResponseChatML: transcriptChat("assistant", "next")}
			delta := auditDecodeChatML(second.RequestChatML+second.ResponseChatML, "user", second.ID)
			if got := BuildUserRequestAuditTranscriptFrom([]*UserRequestAudit{second}, first); !reflect.DeepEqual(got, delta) {
				t.Fatalf("unproven replay lost evidence:\ngot %#v\nwant %#v", got, delta)
			}
			want := append(auditDecodeChatML(first.RequestChatML+first.ResponseChatML, "user", first.ID), delta...)
			if got := BuildUserRequestAuditTranscript([]*UserRequestAudit{first, second}); !reflect.DeepEqual(got, want) {
				t.Fatalf("whole conversation lost divergent history:\ngot %#v\nwant %#v", got, want)
			}
		})
	}
}

func TestAuditReplayChangedToolInputBoundaries(t *testing.T) {
	question := UserRequestAuditMessage{Role: "user", Kind: "text", Content: "question"}
	proof := UserRequestAuditMessage{Role: "assistant", Kind: "text", Content: "prior answer"}
	oldCall := UserRequestAuditMessage{Role: "assistant", Kind: "tool_call", ToolName: "Bash", CallID: "c2", Content: `{"command":"old"}`}
	changed := oldCall
	changed.Content = `{"command":"new"}`
	for _, tc := range []struct {
		name   string
		mutate func(*UserRequestAuditMessage)
	}{
		{"incomplete", func(m *UserRequestAuditMessage) { m.Incomplete = true }},
		{"invalid JSON", func(m *UserRequestAuditMessage) { m.Content = `{"command":` }},
		{"different reasoning", func(m *UserRequestAuditMessage) { m.Reasoning = "private evidence" }},
		{"missing tool name", func(m *UserRequestAuditMessage) { m.ToolName = "" }},
		{"different role", func(m *UserRequestAuditMessage) { m.Role = "tool" }},
		{"different kind", func(m *UserRequestAuditMessage) { m.Kind = "text" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mutateHistory := range []bool{false, true} {
				requestCall, historyCall := changed, oldCall
				if mutateHistory {
					tc.mutate(&historyCall)
				} else {
					tc.mutate(&requestCall)
				}
				request := []UserRequestAuditMessage{question, proof, requestCall}
				history := []UserRequestAuditMessage{question, proof, historyCall}
				if got := auditReplayPrefix(request, history); got.matched != 0 {
					t.Fatalf("unsafe changed-call anchor (mutateHistory=%v): %#v", mutateHistory, got)
				}
			}
		})
	}
	if auditReplayMessageEqual(changed, oldCall) {
		t.Fatal("argument drift became equal replay")
	}
}
