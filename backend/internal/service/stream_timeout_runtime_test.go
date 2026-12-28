package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type timeoutReadSignalBody struct {
	io.ReadCloser
	once    sync.Once
	started chan struct{}
}

func (b *timeoutReadSignalBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	return b.ReadCloser.Read(p)
}

func timeoutTimerFixture(enabled bool) (*config.Config, *Account) {
	cfg := &config.Config{Gateway: config.GatewayConfig{StreamDataIntervalTimeout: 1, MaxLineSize: defaultMaxLineSize}}
	account := &Account{ID: 1, Extra: map[string]any{accountStreamTimeoutEnabledKey: enabled}}
	return cfg, account
}

func TestStreamTimeoutActualResponsesAndGrokTimers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{PlatformOpenAI, PlatformGrok} {
		for _, enabled := range []bool{false, true} {
			name := platform + "/off"
			if enabled {
				name = platform + "/on"
			}
			t.Run(name, func(t *testing.T) {
				cfg, account := timeoutTimerFixture(enabled)
				account.Platform = platform
				svc := &OpenAIGatewayService{cfg: cfg}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				reader, writer := io.Pipe()
				defer reader.Close()
				defer writer.Close()
				body := &timeoutReadSignalBody{ReadCloser: reader, started: make(chan struct{})}
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}
				done := make(chan error, 1)
				go func() {
					_, err := svc.handleStreamingResponse(context.Background(), resp, c, account, time.Now(), "model", "model")
					done <- err
				}()
				select {
				case <-body.started:
				case <-time.After(3 * time.Second):
					t.Fatal("reader did not start")
				}
				if enabled {
					select {
					case err := <-done:
						var failure *UpstreamFailoverError
						require.ErrorAs(t, err, &failure)
						require.Contains(t, string(failure.ResponseBody), "timeout")
						if platform == PlatformOpenAI {
							require.Equal(t, http.StatusGatewayTimeout, failure.StatusCode)
							require.False(t, c.Writer.Written())
						}
					case <-time.After(3 * time.Second):
						t.Fatal("enabled idle timer did not fire")
					}
					return
				}
				select {
				case err := <-done:
					t.Fatalf("disabled idle timer ended the stream: %v", err)
				case <-time.After(1200 * time.Millisecond):
				}
				_, err := io.WriteString(writer, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_timeout_test\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"finished\"}]}]}}\n\n")
				require.NoError(t, err)
				require.NoError(t, writer.Close())
				select {
				case err := <-done:
					require.NoError(t, err)
				case <-time.After(3 * time.Second):
					t.Fatal("completed stream did not finish")
				}
			})
		}
	}
}

func TestStreamTimeoutConcurrentAccountsDoNotShareOverride(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, offAccount := timeoutTimerFixture(false)
	offAccount.Platform = PlatformOpenAI
	defaultAccount := &Account{ID: 2, Platform: PlatformOpenAI}
	svc := &OpenAIGatewayService{cfg: cfg}
	start := func(account *Account) (*io.PipeWriter, <-chan error) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		reader, writer := io.Pipe()
		t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
		body := &timeoutReadSignalBody{ReadCloser: reader, started: make(chan struct{})}
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}
		done := make(chan error, 1)
		go func() {
			_, err := svc.handleStreamingResponse(context.Background(), resp, c, account, time.Now(), "model", "model")
			done <- err
		}()
		select {
		case <-body.started:
		case <-time.After(3 * time.Second):
			t.Fatal("reader did not start")
		}
		return writer, done
	}
	offWriter, offDone := start(offAccount)
	_, defaultDone := start(defaultAccount)
	select {
	case err := <-defaultDone:
		var failover *UpstreamFailoverError
		require.ErrorAs(t, err, &failover)
		require.Equal(t, http.StatusGatewayTimeout, failover.StatusCode)
		require.Contains(t, string(failover.ResponseBody), "stream_timeout")
	case <-time.After(3 * time.Second):
		t.Fatal("account A OFF leaked into account B's inherited timer")
	}
	select {
	case err := <-offDone:
		t.Fatalf("account B's timer affected account A: %v", err)
	default:
	}
	_, err := io.WriteString(offWriter, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_isolated\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"finished\"}]}]}}\n\n")
	require.NoError(t, err)
	require.NoError(t, offWriter.Close())
	select {
	case err := <-offDone:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("account A completed stream did not finish")
	}
}
