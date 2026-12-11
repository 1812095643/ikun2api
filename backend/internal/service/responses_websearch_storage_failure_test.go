//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/pkg/websearch"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type failingHostedSearchEvidence struct {
	ResponsesWebSearchReplayRepository
	failPrefix string
	writes     []string
}

func (r *failingHostedSearchEvidence) Put(_ context.Context, _ string, id string, _ ResponsesWebSearchReplayRecord) error {
	r.writes = append(r.writes, id)
	if strings.HasPrefix(id, r.failPrefix) {
		return errors.New("internal database detail")
	}
	return nil
}

func (r *failingHostedSearchEvidence) Get(context.Context, string, string) (*ResponsesWebSearchReplayRecord, error) {
	return nil, errors.New("internal database detail")
}

func TestHostedSearchEvidenceUnavailableAfterPaidSearch(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, prefix := range []string{responsesWebSearchIDPrefix, "pending:"} {
			t.Run(fmt.Sprintf("%t/%s", stream, prefix), func(t *testing.T) {
				ctx := context.Background()
				body := fmt.Sprintf(`{"model":"test-model","input":"query","stream":%t}`, stream)
				c, rec := hostedSearchTestContext(t, body, 913)
				store := &failingHostedSearchEvidence{failPrefix: prefix}
				var rounds, searches int
				result, err := forwardHostedResponsesWebSearchWithStore(ctx, hostedSearchEvidence{ctx: ctx, repo: store}, c, &Account{}, []byte(body), func(next []byte) (*OpenAIForwardResult, error) {
					rounds++
					return hostedSearchTestResponse(c, "resp_paid", []json.RawMessage{hostedSearchTestCall(next, "paid")}, 9, 3), nil
				}, mergeOpenAIWebSearchResult, func(context.Context, *Account, string, *responsesWebSearchPlan) (*websearch.SearchResponse, error) {
					searches++
					return &websearch.SearchResponse{}, nil
				}, hostedSearchOptions(c, nil))
				var storage *responsesWebSearchStorageError
				var retry *UpstreamFailoverError
				require.ErrorAs(t, err, &storage)
				require.False(t, errors.As(err, &retry))
				require.Equal(t, 1, rounds)
				require.Equal(t, 1, searches)
				require.NotNil(t, result)
				require.Equal(t, 9, result.Usage.InputTokens)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.Contains(t, rec.Body.String(), "server_error")
				require.NotContains(t, rec.Body.String(), "internal database detail")
				require.NotContains(t, rec.Body.String(), responsesWebSearchIDPrefix)
			})
		}
	}
}

func TestHostedSearchEvidenceReadFailureIsUnavailable(t *testing.T) {
	ctx := context.Background()
	const body = `{"model":"test-model","input":[{"type":"web_search_call","id":"ws_sub4api_other"}]}`
	c, rec := hostedSearchTestContext(t, body, 916)
	s := &GatewayService{responsesWebSearchReplayRepository: &failingHostedSearchEvidence{}}
	_, err := s.ForwardResponsesWithWebSearch(ctx, c, &Account{}, []byte(body), func([]byte) (*ForwardResult, error) {
		t.Fatal("证据读取失败不得调用模型")
		return nil, nil
	})
	require.Error(t, err)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "server_error", gjson.Get(rec.Body.String(), "error.type").Str)
	require.NotContains(t, rec.Body.String(), "expired")
	require.NotContains(t, rec.Body.String(), "internal database detail")
}
