package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/MACOS-DO/sub4api/internal/testutil/subscriptiontest"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageUnrestrictedIncludesWeeklyWindowStart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/usage", nil)

	weeklyWindowStart := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Second)
	client, m := subscriptiontest.Client(t)
	m.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	m.ExpectQuery("FROM universal_subscriptions").WithArgs(7, 0, "", sqlmock.AnyArg(), 200, 0).WillReturnRows(subscriptiontest.ActiveRows(7, weeklyWindowStart, 1))
	subscriptiontest.ExpectHolds(m, 0)
	m.ExpectQuery("FROM users").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"email", "username"}).AddRow("test@example.test", "test"))
	billing := service.ProvideBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{}, nil, client)
	t.Cleanup(billing.Stop)
	c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 42, UserID: 7, FundingSource: service.FundingSourceUniversal})
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	handler := &GatewayHandler{billingCacheService: billing}
	handler.Usage(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Subscription struct {
			WeeklyWindowStart *time.Time `json:"weekly_window_start"`
		} `json:"subscription"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.NotNil(t, response.Subscription.WeeklyWindowStart)
	require.True(t, weeklyWindowStart.Equal(*response.Subscription.WeeklyWindowStart))
}
