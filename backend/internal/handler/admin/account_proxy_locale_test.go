package admin

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type accountLocaleAdminStub struct {
	service.AdminService
	proxy *service.Proxy
}

func (s *accountLocaleAdminStub) GetProxy(_ context.Context, id int64) (*service.Proxy, error) {
	if id != s.proxy.ID {
		return nil, errors.New("missing proxy")
	}
	return s.proxy, nil
}

type accountLocaleProbeStub struct {
	url  string
	fail bool
}

func (p *accountLocaleProbeStub) ProbeProxy(_ context.Context, url string) (*service.ProxyExitInfo, int64, error) {
	p.url = url
	if p.fail {
		return nil, 0, errors.New("proxy credential private")
	}
	return &service.ProxyExitInfo{IP: "203.0.113.8", CountryCode: "US", Timezone: "America/New_York"}, 1, nil
}
func TestAccountRequestLocalePreview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, fail := range []bool{false, true} {
		probe := &accountLocaleProbeStub{fail: fail}
		resolver := service.NewProxyLocaleResolver(probe)
		proxy := &service.Proxy{ID: 3, Protocol: "http", Host: "proxy.example", Port: 8080, Username: "private-user", Password: "private-password"}
		handler := &AccountHandler{adminService: &accountLocaleAdminStub{proxy: proxy}}
		r := gin.New()
		r.POST("/resolve", func(c *gin.Context) {
			c.Request = c.Request.WithContext(service.ContextWithProxyLocaleResolver(c.Request.Context(), resolver))
			handler.ResolveRequestLocale(c)
		})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/resolve", strings.NewReader(`{"proxy_id":3}`)))
		require.Equal(t, proxy.URL(), probe.url)
		if fail {
			require.Equal(t, 400, w.Code)
			require.NotContains(t, w.Body.String(), "credential")
		} else {
			require.Equal(t, 200, w.Code)
			require.Equal(t, "US", gjson.Get(w.Body.String(), "data.country").Str)
			require.Equal(t, "America/New_York", gjson.Get(w.Body.String(), "data.timezone").Str)
		}
		require.NotContains(t, w.Body.String(), "private-")
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/resolve", strings.NewReader(`{"proxy_id":-3}`)))
		require.Equal(t, 400, w.Code)
	}
}
