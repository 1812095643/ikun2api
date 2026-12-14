//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type receivableSummaryRepoStub struct {
	service.UserRepository
	queriedUserID int64
}

func (r *receivableSummaryRepoStub) GetOutstandingReceivable(_ context.Context, userID int64) (string, error) {
	r.queriedUserID = userID
	return "12.75000000", nil
}

func TestGetMyReceivableSummaryUsesAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &receivableSummaryRepoStub{}
	handler := NewUserHandler(service.NewUserService(repo, nil, nil, nil), nil, nil, nil, nil, nil)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user/receivable-summary", nil)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42})

	handler.GetMyReceivableSummary(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, int64(42), repo.queriedUserID)
	var response struct {
		Data struct {
			Outstanding string `json:"outstanding"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "12.75000000", response.Data.Outstanding)
}

func TestGetMyReceivableSummaryRequiresAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &receivableSummaryRepoStub{}
	handler := NewUserHandler(service.NewUserService(repo, nil, nil, nil), nil, nil, nil, nil, nil)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/user/receivable-summary", nil)

	handler.GetMyReceivableSummary(c)

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
	require.Zero(t, repo.queriedUserID)
}
