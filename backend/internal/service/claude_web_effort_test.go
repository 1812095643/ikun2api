//go:build unit

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
	"github.com/MACOS-DO/sub4api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestClaudeWebEffortForwardPostgres(t *testing.T) {
	_, gateway, account, upstream, _ := newClaudeWebProtocolFixture(t)
	var sent []map[string]any
	upstream.completionInput = func(body map[string]any) { sent = append(sent, body) }
	group := &Group{ID: 7, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true}
	account.GroupIDs = []int64{group.ID}

	for _, protocol := range []string{"messages", "chat_completions", "responses"} {
		t.Run(protocol, func(t *testing.T) {
			sent = nil
			created := len(upstream.createAttempts)
			session := uuid.NewString()
			var history []any
			var lastRequest *gin.Context
			request := func(fields map[string]any) (*ForwardResult, *httptest.ResponseRecorder, error) {
				fields["model"] = "claude-opus-5-5"
				raw, err := json.Marshal(fields)
				require.NoError(t, err)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				lastRequest = c
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+protocol, strings.NewReader(string(raw)))
				c.Request.Header.Set("X-Claude-Code-Session-Id", session)
				parsed, err := ParseGatewayRequest(NewRequestBodyRef(raw), PlatformAnthropic)
				require.NoError(t, err)
				parsed.GroupID, parsed.SessionContext = &group.ID, &SessionContext{APIKeyID: 11}
				ctx := context.WithValue(c.Request.Context(), ctxkey.Group, group)
				if protocol == "messages" {
					ctx, err = gateway.PrepareClaudeWebSession(ctx, c, parsed, 42)
				} else {
					ctx, err = gateway.PrepareClaudeWebCompatibleSession(ctx, c, parsed, 42, protocol)
				}
				require.NoError(t, err)
				c.Request = c.Request.WithContext(ctx)
				if protocol == "messages" {
					result, err := gateway.Forward(ctx, c, account, parsed)
					return result, recorder, err
				}
				result, err := gateway.forwardClaudeWebCompatible(ctx, c, account, raw, parsed, protocol)
				return result, recorder, err
			}

			for i, want := range []string{"xhigh", "low", "xhigh", "max", "medium"} {
				history = append(history, map[string]string{"role": "user", "content": "Reply OK for turn " + want})
				fields := map[string]any{"max_tokens": 128, "messages": history}
				if protocol == "responses" {
					fields = map[string]any{"max_output_tokens": 128, "input": history}
				}
				if i > 0 {
					switch protocol {
					case "messages":
						fields["output_config"] = map[string]string{"effort": want}
					case "chat_completions":
						fields["reasoning_effort"] = want
					case "responses":
						fields["reasoning"] = map[string]string{"effort": want}
					}
				}
				if i == 4 && protocol == "messages" {
					fields["output_config"] = map[string]string{"effort": "low"}
					history = append(history, map[string]any{"role": "system", "content": []any{}, "output_config": map[string]string{"effort": want}})
					fields["messages"] = history
				}
				if i == 4 && protocol == "responses" {
					fields["reasoning"] = map[string]string{"effort": "low"}
					fields["input"] = append(append([]any(nil), history...), map[string]any{"type": "configuration_update", "reasoning": map[string]string{"effort": want}})
				}
				result, recorder, err := request(fields)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
				require.Contains(t, recorder.Body.String(), "OK confirmed")
				require.Len(t, sent, i+1)
				require.Equal(t, want, sent[i]["effort"])
				require.Equal(t, "auto", sent[i]["thinking_mode"])
				require.NotContains(t, sent[i], "output_config")
				require.Equal(t, want, optionalStringValue(result.ReasoningEffort))
				if i == 0 {
					group.MaxReasoningEffort = "medium"
					replayed, _, err := request(fields)
					group.MaxReasoningEffort = ""
					require.NoError(t, err)
					require.Equal(t, result.RequestID, replayed.RequestID)
					require.Equal(t, "xhigh", optionalStringValue(replayed.ReasoningEffort))
					require.Len(t, sent, 1)
				}
				history = append(history, map[string]string{"role": "assistant", "content": "OK confirmed"})
			}
			require.Len(t, upstream.createAttempts, created+1)
			require.Equal(t, claudeWebRootParent, sent[0]["parent_message_uuid"])
			for _, completed := range sent[1:] {
				require.NotEqual(t, claudeWebRootParent, completed["parent_message_uuid"])
			}
			if protocol == "responses" {
				group.MaxReasoningEffort, group.MaxReasoningEffortOverLimit = "medium", ReasoningEffortOverLimitDeny
				input := append(history, map[string]string{"role": "user", "content": "This turn exceeds the group limit"},
					map[string]any{"type": "configuration_update", "reasoning": map[string]string{"effort": "max"}})
				_, recorder, err := request(map[string]any{"max_output_tokens": 128, "input": input, "reasoning": map[string]string{"effort": "low"}})
				require.True(t, IsReasoningEffortPolicyDenied(err))
				require.Equal(t, http.StatusForbidden, recorder.Code)
				require.True(t, HasOpsClientBusinessLimited(lastRequest))
				require.Equal(t, OpsClientBusinessLimitedReasonLocalPolicyDenied, OpsClientBusinessLimitedReason(lastRequest))
				require.Len(t, sent, 5)
			}
		})
	}
}

func TestClaudeWebEffortRespectsGroupAndModel(t *testing.T) {
	group := &Group{ID: 7, Platform: PlatformAnthropic, Status: StatusActive, Hydrated: true, MaxReasoningEffort: "medium", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDeny}
	ctx := context.WithValue(context.Background(), ctxkey.Group, group)
	parsed := &ParsedRequest{Model: "claude-sonnet-5-5", GroupID: &group.ID}
	account := &Account{Type: AccountTypeWeb, Platform: PlatformAnthropic}
	prepared := &claudeweb.PreparedMessages{}
	effort, mode, err := resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.NoError(t, err)
	require.Equal(t, "medium", effort)
	require.Equal(t, "auto", mode)
	prepared.TurnEffort = "max"
	_, _, err = resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.True(t, IsReasoningEffortPolicyDenied(err))
	require.Equal(t, http.StatusForbidden, claudeWebErrorStatus(err, http.StatusBadRequest))
	group.ReasoningEffortMappings = []ReasoningEffortMapping{{From: "max", To: "medium"}, {From: "medium", To: "low"}}
	effort, _, err = resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.NoError(t, err)
	require.Equal(t, "medium", effort)
	group.Platform, group.MaxReasoningEffort = PlatformComposite, "minimal"
	prepared.TurnEffort = "low"
	effort, _, err = resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.NoError(t, err)
	require.Equal(t, "low", effort)
	prepared.TurnEffort = ""
	prepared.Request.Thinking.Type = "disabled"
	effort, mode, err = resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.NoError(t, err)
	require.Empty(t, effort)
	require.Equal(t, "off", mode)
	prepared.Request.Thinking.Type = ""
	parsed.Model, parsed.GroupID = "claude-sonnet-4-6", nil
	effort, _, err = resolveClaudeWebThinking(ctx, account, parsed, prepared, false)
	require.NoError(t, err)
	require.Equal(t, "high", effort)
}
