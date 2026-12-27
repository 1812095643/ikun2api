//go:build unit

package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGeminiNativeSSEKeepaliveDoesNotCountAsFirstToken(t *testing.T) {
	for _, tc := range []struct {
		name, wire, want string
		hasOutput        bool
	}{
		{"only heartbeat", ": ping\r\n\r\ndata: { }\n\n", "data: {}\n\ndata: {}\n\n", false},
		{"terminal", ": ping\r\n\r\ndata: {\"candidates\":[{\"finishReason\":\"STOP\"}]}\r\n\r\n: late\r\n\r\n", "data: {}\n\ndata: {\"candidates\":[{\"finishReason\":\"STOP\"}]}\n\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.wire))}
			svc := &GeminiMessagesCompatService{}
			out, err := svc.handleNativeStreamingResponse(c, resp, time.Now(), false, &Account{}, "", nil)
			require.NoError(t, err)
			require.Equal(t, tc.want, rec.Body.String())
			require.Equal(t, tc.hasOutput, out.firstTokenMs != nil)
		})
	}
}
