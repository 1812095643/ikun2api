package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type localeProbeStub struct {
	calls atomic.Int64
	urls  chan string
	info  ProxyExitInfo
	err   error
}

func (p *localeProbeStub) ProbeProxy(ctx context.Context, url string) (*ProxyExitInfo, int64, error) {
	p.calls.Add(1)
	if p.urls != nil {
		p.urls <- url
	}
	return &p.info, 1, p.err
}
func localeProbeContext(p *localeProbeStub) (context.Context, *ProxyLocaleResolver) {
	r := NewProxyLocaleResolver(p)
	return ContextWithProxyLocaleResolver(context.Background(), r), r
}
func newAutoLocaleAccount() *Account {
	return &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{openAIRequestCountryModeExtraKey: requestLocaleProxy, openAIRequestTimezoneModeExtraKey: requestLocaleProxy}}
}
func TestProxyLocalePoliciesAndCache(t *testing.T) {
	p := &localeProbeStub{info: ProxyExitInfo{IP: "203.0.113.1", CountryCode: "US", Timezone: "America/New_York"}, urls: make(chan string, 8)}
	ctx, r := localeProbeContext(p)
	a := newAutoLocaleAccount()
	id := int64(2)
	a.ProxyID = &id
	a.Proxy = &Proxy{ID: id, Protocol: "http", Host: "proxy.example", Port: 8080}
	body := localeTestBody([]string{`<environment_context><current_date>2026-01-01</current_date><timezone>Asia/Tokyo</timezone></environment_context>`}, nil)
	out := (&OpenAIGatewayService{}).normalizeOpenAIRequestLocale(ctx, a, body, "http")
	require.Equal(t, "US", gjson.GetBytes(out, "request_country").Str)
	require.Contains(t, string(out), "America/New_York")
	require.Contains(t, string(out), "2026-01-01")
	require.Equal(t, a.Proxy.URL(), <-p.urls)
	var frame map[string]any
	require.NoError(t, json.Unmarshal(body, &frame))
	wire, err := (&OpenAIGatewayService{}).codexWSWirePayload(ctx, frame, a)
	require.NoError(t, err)
	encoded, err := json.Marshal(wire)
	require.NoError(t, err)
	require.Equal(t, "US", gjson.GetBytes(encoded, "request_country").Str)
	require.Contains(t, string(encoded), "America/New_York")
	require.EqualValues(t, 1, p.calls.Load())
	require.Equal(t, requestLocaleProxy, a.Extra[openAIRequestCountryModeExtraKey])
	require.NotContains(t, a.Extra, openAIRequestCountryExtraKey)
	p.info.CountryCode = "JP"
	p.info.Timezone = "Asia/Tokyo"
	a.Proxy = &Proxy{ID: id, Protocol: "http", Host: "other.example", Port: 8080}
	out = (&OpenAIGatewayService{}).normalizeOpenAIRequestLocale(ctx, a, body, "http")
	require.Equal(t, "JP", gjson.GetBytes(out, "request_country").Str)
	require.EqualValues(t, 2, p.calls.Load())
	r.mu.Lock()
	for k, v := range r.cache {
		v.expires = time.Now().Add(-time.Second)
		r.cache[k] = v
	}
	r.mu.Unlock()
	p.info.CountryCode = "GB"
	p.info.Timezone = "Europe/London"
	out = (&OpenAIGatewayService{}).normalizeOpenAIRequestLocale(ctx, a, body, "http")
	require.Equal(t, "GB", gjson.GetBytes(out, "request_country").Str)
	require.EqualValues(t, 3, p.calls.Load())
}
func TestProxyLocaleFailuresOmitOnlyAutomaticFields(t *testing.T) {
	for _, info := range []ProxyExitInfo{{}, {IP: "203.0.113.1", CountryCode: "US", Timezone: "Invalid/Zone"}, {IP: "not-an-ip", CountryCode: "US", Timezone: "America/New_York"}} {
		p := &localeProbeStub{info: info}
		ctx, _ := localeProbeContext(p)
		a := newAutoLocaleAccount()
		body := []byte(`{"request_country":"CN","input":[{"role":"user","content":"<environment_context><current_date_utc>2026-01-01</current_date_utc><timezone>Asia/Shanghai</timezone></environment_context>"}],"tools":[]}`)
		out := (&OpenAIGatewayService{}).normalizeOpenAIRequestLocale(ctx, a, body, "http")
		require.False(t, gjson.GetBytes(out, "request_country").Exists())
		require.NotContains(t, string(out), "Asia/Shanghai")
		require.Contains(t, string(out), "2026-01-01")
		_, err := ResolveRequestProxyLocale(ctx, "")
		require.Error(t, err)
		require.EqualValues(t, 1, p.calls.Load())
	}
	p := &localeProbeStub{err: errors.New("credentials must not reach client")}
	ctx, _ := localeProbeContext(p)
	_, err := ResolveRequestProxyLocale(ctx, "")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "credentials")
	a := newAutoLocaleAccount()
	id := int64(1)
	a.ProxyID = &id
	a = resolveAccountRequestLocale(ctx, a)
	require.Equal(t, "omit", a.Extra[openAIRequestTimezoneModeExtraKey])
	require.EqualValues(t, 1, p.calls.Load(), "missing proxy must not become direct egress")
	require.NoError(t, ValidateOpenAIRequestTimezoneExtra(PlatformOpenAI, map[string]any{openAIRequestTimezoneModeExtraKey: requestLocaleProxy, openAIRequestCountryModeExtraKey: requestLocaleProxy}))
	require.Error(t, ValidateOpenAIRequestTimezoneExtra(PlatformAnthropic, map[string]any{openAIRequestCountryModeExtraKey: requestLocaleProxy}))
}

func TestClaudeRequestClockPreservesInstantAndOnlyPairedTools(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stamp := range []struct{ input, expected, date string }{
		{"2026-07-15T02:30:00Z", "2026-07-14T22:30:00-04:00", "2026-07-14"},
		{"2026-11-01T06:30:00Z", "2026-11-01T01:30:00-05:00", "2026-11-01"},
	} {
		clock := `{"current_date":"2026-01-01","current_time":"` + stamp.input + `","time_zone":"Asia/Tokyo"}`
		clockJSON, _ := json.Marshal(clock)
		body := []byte(`{"model":"claude-sonnet-4-5","max_tokens":10,"messages":[{"role":"assistant","content":[{"type":"tool_use","id":"time1","name":"mcp__claude_ai__current_time","input":{}},{"type":"tool_use","id":"data1","name":"ordinary_data","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"time1","content":` + string(clockJSON) + `},{"type":"tool_result","tool_use_id":"data1","content":` + string(clockJSON) + `},{"type":"text","text":"Asia/Tokyo"}]}],"output_config":{"timing":{"type":"now","now":"` + stamp.input + `"}}}`)
		a := &Account{Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Extra: map[string]any{claudeRequestTimezoneModeKey: "override", claudeRequestTimezoneKey: "America/New_York"}}
		check := func(out []byte) {
			value := gjson.GetBytes(out, "messages.1.content.0.content").Str
			require.Equal(t, stamp.expected, gjson.Get(value, "current_time").Str)
			require.Equal(t, stamp.date, gjson.Get(value, "current_date").Str)
			require.Equal(t, clock, gjson.GetBytes(out, "messages.1.content.1.content").Str)
			require.Equal(t, "Asia/Tokyo", gjson.GetBytes(out, "messages.1.content.2.text").Str)
		}
		ctx := context.Background()
		out := normalizeClaudeRequestTimezone(ctx, nil, a, body)
		check(out)
		require.Equal(t, stamp.expected, gjson.GetBytes(out, "output_config.timing.now").Str)
		svc := &GatewayService{cfg: &config.Config{}}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		req, _, err := svc.buildUpstreamRequestAnthropicAPIKeyPassthrough(ctx, c, a, body, "test")
		require.NoError(t, err)
		wire, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		check(wire)
		req, err = svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(ctx, c, a, body, "test")
		require.NoError(t, err)
		wire, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
		check(wire)
		rw := &ToolNameRewrite{
			Forward: map[string]string{"mcp__claude_ai__current_time": "mapped_clock"},
			Reverse: map[string]string{"mapped_clock": "mcp__claude_ai__current_time"},
		}
		c.Set(toolNameRewriteKey, rw)
		mapped := applyToolNameRewriteToBody(body, rw)
		out = normalizeClaudeRequestTimezone(ctx, c, a, mapped)
		check(out)
		require.Equal(t, "mapped_clock", gjson.GetBytes(out, "messages.0.content.0.name").Str)
		req, err = svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(ctx, c, a, mapped, "test")
		require.NoError(t, err)
		wire, err = io.ReadAll(req.Body)
		require.NoError(t, err)
		_ = req.Body.Close()
		check(wire)
		a.Extra[claudeRequestTimezoneModeKey] = "omit"
		out = normalizeClaudeRequestTimezone(ctx, nil, a, body)
		require.False(t, gjson.GetBytes(out, "output_config.timing").Exists())
		require.Equal(t, "unavailable", gjson.Get(gjson.GetBytes(out, "messages.1.content.0.content").Str, "time_zone").Str)
		a.Extra[claudeRequestTimezoneModeKey] = "preserve"
		require.Equal(t, body, normalizeClaudeRequestTimezone(ctx, nil, a, body))
		p := &localeProbeStub{info: ProxyExitInfo{IP: "203.0.113.1", CountryCode: "US", Timezone: "America/New_York"}}
		ctx, _ = localeProbeContext(p)
		a.Extra[claudeRequestTimezoneModeKey] = "proxy"
		check(normalizeClaudeRequestTimezone(ctx, nil, a, body))
		require.NoError(t, ValidateOpenAIRequestTimezoneExtra(PlatformAnthropic, a.Extra))
		bad := strings.ReplaceAll(string(body), stamp.input, "unavailable")
		require.Equal(t, []byte(bad), normalizeClaudeRequestTimezone(context.Background(), nil, &Account{Platform: PlatformAnthropic, Extra: map[string]any{claudeRequestTimezoneModeKey: "override", claudeRequestTimezoneKey: "Asia/Tokyo"}}, []byte(bad)))
	}
}
