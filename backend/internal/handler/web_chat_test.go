package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestWebChatRequest(t *testing.T) {
	raw := `{"attempt_id":"` + uuid.NewString() + `","offer_id":"` + strings.Repeat("a", 32) + `","pricing_version":"` + strings.Repeat("b", 32) + `","messages":[{"role":"user","text":"你好"}]}`
	input, err := readChatInput(strings.NewReader(raw))
	require.NoError(t, err)
	offer := webChatOffer{Model: modelPlazaModel{Name: "gpt-5", Metadata: &service.PlazaModelMetadata{ContextWindow: 50000}}, Group: modelPlazaGroup{Platform: service.PlatformOpenAI}}
	data, err := input.gatewayBody(offer)
	require.NoError(t, err)
	require.Equal(t, "gpt-5", gjson.GetBytes(data, "model").String())
	require.False(t, gjson.GetBytes(data, "store").Bool())
	require.Zero(t, requestMaxOutputTokens(data))
	max := int64(14000)
	input.Options.MaxOutput = &max
	data, err = input.gatewayBody(offer)
	require.NoError(t, err)
	require.Equal(t, 14000, requestMaxOutputTokens(data))
	input.Messages[0].Images = []string{"file"}
	_, err = input.gatewayBody(offer)
	require.Error(t, err)
	input.Messages[0].Images = nil
	input.Messages[0].Role = "assistant"
	_, err = input.gatewayBody(offer)
	require.Error(t, err)
	_, err = readChatInput(strings.NewReader(strings.Replace(raw, "{", `{"unexpected":true,`, 1)))
	require.Error(t, err)
}

func TestWebChatFrames(t *testing.T) {
	for _, tc := range []struct {
		data string
		ok   bool
	}{{"data: [DONE]\r\n\r\n", true}, {"", false}, {"data: {\"error\":{\"message\":\"private-details\"}}\n\ndata: [DONE]\n\n", false}} {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		writer := &chatWriter{ResponseWriter: c.Writer, code: 200, header: make(map[string][]string), model: "test", id: "client:" + uuid.NewString()}
		frame := `data: {"choices":[{"delta":{"content":"你好","reasoning_content":"private-details"}}]}` + "\r\n\r\n" + tc.data
		for _, v := range []byte(frame) {
			_, err := writer.Write([]byte{v})
			require.NoError(t, err)
		}
		writer.end()
		text := out.Body.String()
		require.Contains(t, text, "你好")
		require.NotContains(t, text, "private-details")
		require.Equal(t, tc.ok, strings.Contains(text, "event: done"))
		require.Equal(t, 1, strings.Count(text, "event: done")+strings.Count(text, "event: error"))
	}
}

func TestWebChatPublicThinkingFrames(t *testing.T) {
	out := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(out)
	writer := &chatWriter{ResponseWriter: c.Writer, code: 200, platform: service.PlatformDeepseek}
	stream := `data: {"choices":[{"delta":{"reasoning_content":"摘要一","reasoning":"重复","signature":"不可展示"}}]}

data: {"choices":[{"delta":{"reasoning_summary":"摘要二","reasoning_content":"重复","content":"答案"}}]}

data: {"choices":[{"delta":{"thinking":{"data":"不可展示"},"encrypted_content":"不可展示","tool_calls":[{"text":"不可展示"}]},"finish_reason":"stop"}]}

data: [DONE]

`
	for _, b := range []byte(stream) {
		_, err := writer.Write([]byte{b})
		require.NoError(t, err)
	}
	writer.end()
	body := out.Body.String()
	require.Equal(t, 2, strings.Count(body, "event: thinking"))
	require.Contains(t, body, `event: thinking`+"\n"+`data: {"text":"摘要一"}`)
	require.Contains(t, body, `event: thinking`+"\n"+`data: {"text":"摘要二"}`)
	require.Contains(t, body, `event: delta`+"\n"+`data: {"text":"答案"}`)
	require.NotContains(t, body, "重复")
	require.NotContains(t, body, "不可展示")
	require.Contains(t, body, "event: done")
}

func TestWebChatLease(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer client.Close()
	w := WebChatHandler{redis: client}
	ctx := context.Background()
	_, end, state := w.lease(ctx, 5, "one", "client:A")
	require.Equal(t, "OK", state)
	_, _, state = w.lease(ctx, 5, "one", "client:B")
	require.Equal(t, "client:A", state)
	_, _, state = w.lease(ctx, 5, "two", "client:C")
	require.Equal(t, "BUSY", state)
	_, other, state := w.lease(ctx, 6, "one", "client:D")
	require.Equal(t, "OK", state)
	other()
	end()
	mr.FastForward(time.Minute)
	_, _, state = w.lease(ctx, 5, "one", "client:B")
	require.Equal(t, "client:A", state)
	_, end, state = w.lease(ctx, 5, "two", "client:C")
	require.Equal(t, "OK", state)
	end()
}

func TestWebChatReservationFailure(t *testing.T) {
	b := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{}, nil)
	defer b.Stop()
	key := &service.APIKey{Status: service.WebChatStatus, User: &service.User{ID: 1}}
	for _, est := range []*countingEstimator{{priced: true, cost: 1}, {priced: false}} {
		_, _, err := reserveInflightBalanceCtx(context.Background(), b, est, key, nil, service.InflightEstimateRequest{})
		require.ErrorIs(t, err, service.ErrBillingServiceUnavailable)
	}
}

func TestWebChatEntitlementPolicyExcludesRestrictedRoutes(t *testing.T) {
	group := &service.Group{ID: 1, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true}
	require.True(t, service.WebChatGroupAllowed(group))
	group.ClaudeCodeOnly = true
	require.False(t, service.WebChatGroupAllowed(group))
	group.ClaudeCodeOnly = false
	group.FallbackGroupID = new(int64)
	require.False(t, service.WebChatGroupAllowed(group))
	group.FallbackGroupID = nil
	group.BridgeRequired = true
	require.False(t, service.WebChatGroupAllowed(group))
	group.BridgeRequired = false
	group.Platform = service.PlatformGrok
	require.False(t, service.WebChatGroupAllowed(group))
}
