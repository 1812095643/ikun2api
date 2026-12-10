package repository

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	pkghttputil "github.com/MACOS-DO/sub4api/internal/pkg/httputil"
	"github.com/MACOS-DO/sub4api/internal/pkg/tlsfingerprint"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

type proxyGuardFixtureStream string

func (s proxyGuardFixtureStream) Do(req *http.Request, proxy string, id int64, c int) (*http.Response, error) {
	return s.DoWithTLS(req, proxy, id, c, nil)
}

type webProxyGuardFixture struct {
	service.HTTPUpstream
	err  error
	body io.ReadCloser
}

func (s webProxyGuardFixture) DoWithTLS(*http.Request, string, int64, int, *tlsfingerprint.Profile) (*http.Response, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: s.body}, nil
}

type webProxyReadError struct{ io.ReadCloser }

func (webProxyReadError) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestProxyFailureGuardClaudeWebStreamDoesNotQuarantineSiblings(t *testing.T) {
	const proxy = "http://127.0.0.1:8081"
	store := &guardTransportStore{proxy: &service.Proxy{ID: 8, Protocol: "http", Host: "127.0.0.1", Port: 8081, Status: service.StatusActive}}
	guard := service.NewProxyFailureGuard(store, nil)
	ctx := service.WithHTTPUpstreamProfile(context.Background(), service.HTTPUpstreamProfileClaudeWeb)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.com/chat_conversations/test/completion", nil)
	require.NoError(t, err)

	sibling, err := guard.Begin(ctx, 1, proxy, "https://example.com")
	require.NoError(t, err)
	defer sibling.Close()
	upstream := &guardedHTTPUpstream{
		base: webProxyGuardFixture{err: pkghttputil.ErrStreamResponseHeaderTimeout}, guard: guard,
		idle: time.Second,
	}
	_, err = upstream.Do(req, proxy, 1, 1)
	require.ErrorIs(t, err, pkghttputil.ErrStreamResponseHeaderTimeout)
	require.Nil(t, store.state)
	require.NoError(t, sibling.Context().Err())

	upstream.base = webProxyGuardFixture{body: webProxyReadError{io.NopCloser(strings.NewReader(""))}}
	resp, err := upstream.Do(req, proxy, 1, 1)
	require.NoError(t, err)
	require.Nil(t, resp.Body.(*proxyGuardResponseBody).timer, "生成流由协议层处理空闲超时")
	_, err = io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.Nil(t, store.state)
	require.NoError(t, sibling.Context().Err())

	upstream.base = webProxyGuardFixture{err: io.ErrUnexpectedEOF}
	_, err = upstream.Do(req, proxy, 1, 1)
	require.ErrorIs(t, err, service.ErrProxyQuarantined)
	require.ErrorIs(t, context.Cause(sibling.Context()), service.ErrProxyQuarantined)
	require.NotNil(t, store.state)
	_, err = upstream.Do(req, proxy, 1, 1)
	require.ErrorIs(t, err, service.ErrProxyQuarantinedBeforeDispatch)
}
func (s proxyGuardFixtureStream) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(string(s)))}, nil
}

func TestProxyFailureGuardStreamEOFRequiresClaudeTerminalEvent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		data   string
		broken bool
	}{
		{"truncated", "event: content_block_delta\ndata: {\"type\":\"content_block_delta\"}\n\n", true},
		{"completed", "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", false},
		{"error_is_provider_response", "event: error\ndata: {\"type\":\"error\"}\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &guardTransportStore{proxy: &service.Proxy{ID: 8, Protocol: "http", Host: "127.0.0.1", Port: 8081, Status: service.StatusActive}}
			guard := service.NewProxyFailureGuard(store, nil)
			upstream := &guardedHTTPUpstream{base: proxyGuardFixtureStream(tc.data), guard: guard}
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.anthropic.com/v1/messages", strings.NewReader(`{}`))
			resp, err := upstream.Do(req, "http://127.0.0.1:8081", 1, 1)
			require.NoError(t, err)
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			require.Equal(t, tc.data, string(body))
			if tc.broken {
				require.ErrorIs(t, err, service.ErrProxyQuarantined)
				require.NotNil(t, store.state)
			} else {
				require.NoError(t, err)
				require.Nil(t, store.state)
			}
		})
	}
}
