//go:build unit

package claudeweb

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWebArtifactToolAndTerminalBlock(t *testing.T) {
	const segment = `[A-Za-z0-9_\-.~:@+]{1,200}`
	const guard = `(?!\.\.?(?:\/|$))`
	rule := "^" + guard + segment + "(?:\\/" + guard + segment + "){0,14}$"
	schema := map[string]any{"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object", "properties": map[string]any{"collection": map[string]any{"$ref": "#/$defs/path"}}, "$defs": map[string]any{"path": map[string]any{"type": "string", "pattern": rule}}, "required": []string{"collection"}, "additionalProperties": false}
	req := map[string]any{"model": "m", "max_tokens": 128, "messages": []any{map[string]any{"role": "user", "content": "read"}}, "tools": []any{map[string]any{"name": "ArtifactData", "input_schema": schema}}}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	p, err := PrepareMessages(raw)
	require.NoError(t, err)
	block := `<tool_calls>[{"name":"ArtifactData","arguments":{"collection":"today/notes"}}]</tool_calls>`
	pre := "I will read the requested collection.\n\n"
	for _, text := range []string{block, pre + block} {
		out, stop, err := p.DecodeOutput(text)
		require.NoError(t, err)
		require.Equal(t, "tool_use", stop)
		require.Len(t, out, 1)
		require.Equal(t, "ArtifactData", out[0]["name"])
		require.Equal(t, "today/notes", out[0]["input"].(map[string]any)["collection"])
	}
	for i, invalid := range []string{pre + strings.Replace(block, "today/notes", "today/../notes", 1), pre + strings.Replace(block, "today/notes", ".", 1), pre + strings.Replace(block, "ArtifactData", "unknown", 1), pre + strings.Replace(block, "collection", "other", 1), pre + block + block, "`example`\n" + block, "A quotation: " + block, "Here is an example:\n" + block, "I will not execute it.\n" + block, "我举个例子。\n" + block, pre + strings.TrimSuffix(block, "</tool_calls>"), "loose text</final_answer>"} {
		require.Error(t, p.ValidateOutput(invalid), "反例 %d", i)
	}
	p.Request.ToolChoice = json.RawMessage(`{"type":"none"}`)
	require.Error(t, p.ValidateOutput(pre+block))
	for _, ref := range []string{"file:///not-a-schema", "https://example.invalid/schema", "other.json"} {
		_, err := compileLocalSchema("test.json", []byte(`{"$ref":`+strconv.Quote(ref)+`}`))
		require.Error(t, err)
	}
}

func TestWebToolChoiceAppliesToAllReplyForms(t *testing.T) {
	p, err := PrepareMessages([]byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":"check"}],"tools":[{"name":"Read","input_schema":{"type":"object"}},{"name":"List","input_schema":{"type":"object"}}]}`))
	require.NoError(t, err)
	const read = `{"name":"Read","arguments":{}}`
	const list = `{"name":"List","arguments":{}}`
	const final = `<final_answer>done</final_answer>`
	for _, tc := range []struct {
		choice, items    string
		callsOK, finalOK bool
	}{
		{`{"type":"none"}`, read, false, true}, {`"auto"`, read, true, true}, {`"required"`, read, true, false}, {`{"type":"tool","name":"List"}`, read, false, false}, {`{"type":"tool","name":"Read"}`, read, true, false}, {`{"type":"function","function":{"name":"List"}}`, list, true, false}, {`{"type":"any","disable_parallel_tool_use":true}`, read + "," + list, false, false},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			p.Request.ToolChoice = json.RawMessage(tc.choice)
			require.Equal(t, tc.finalOK, p.AllowsFinalAnswer())
			require.Equal(t, tc.finalOK, p.ValidateOutput(final) == nil)
			for _, pre := range []string{"", "I will read the note.\n"} {
				_, _, err := p.DecodeOutput(pre + "<tool_calls>[" + tc.items + "]</tool_calls>")
				require.Equal(t, tc.callsOK, err == nil)
			}
		})
	}
}

func TestWebPatternTimeoutDoesNotInvertNegativeSchema(t *testing.T) {
	schema, err := compileLocalSchema("test.json", []byte(`{"not":{"pattern":"^(?=a)(a+)+$"}}`))
	require.NoError(t, err)
	require.ErrorIs(t, schema.Validate(strings.Repeat("a", 3000)+"!"), errWebPatternBudget)
}
