package adminassistant

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type testSession struct{ revoked atomic.Bool }

func (a *testSession) ValidateManagedAdminSession(_ context.Context, id int64, sid string, version int64, expiry time.Time) error {
	if a.revoked.Load() || id != 1 || sid == "" || version != 1 || time.Now().After(expiry) {
		return ErrSession
	}
	return nil
}

func TestAssistantWebConfiguration(t *testing.T) {
	ctx := t.Context()
	t.Setenv("DATA_DIR", t.TempDir())
	dir, err := builtinDirectory()
	require.NoError(t, err)
	s, err := openStore(ctx, dir)
	require.NoError(t, err)
	defer s.db.Close()
	auth := &testSession{}
	r := &Runtime{ctx: ctx, auth: auth, store: s, builtin: true, slots: 2, requests: make(chan struct{}, 1)}
	r.online.Store(true)
	r.disabled.Store(true)
	user := Session{ID: "test", UserID: 1, Version: 1, ExpiresAt: time.Now().Add(time.Hour)}
	put := func(action, body string) int {
		w := httptest.NewRecorder()
		r.Serve(w, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)), user, action, "", "")
		return w.Code
	}
	require.Equal(t, 400, put("limits", `{"slots":3,"retention_days":30}`))
	require.Equal(t, 400, put("limits", `{"slots":1,"retention_days":0}`))
	require.Equal(t, 400, put("limits", `{"slots":1,"retention_days":30,"path":"/"}`))
	require.Equal(t, 204, put("limits", `{"slots":1,"retention_days":30}`))
	require.False(t, r.CanRun())
	require.Equal(t, 204, put("toggle", `{"enabled":true}`))
	require.True(t, r.CanRun())
	room, err := s.create(ctx, user.UserID, "测试关闭")
	require.NoError(t, err)
	auth.revoked.Store(true)
	require.Equal(t, 401, put("limits", `{"slots":2,"retention_days":90}`))
	require.Equal(t, 401, put("toggle", `{"enabled":false}`))
	auth.revoked.Store(false)
	require.Equal(t, 204, put("toggle", `{"enabled":false}`))
	require.False(t, r.CanRun())
	_, err = s.dispatch(ctx, user, room.ID, dispatchTo(Meijiaoyang))
	require.ErrorIs(t, err, ErrUnavailable)
	require.NoError(t, s.db.Close())
	reopened, err := openStore(ctx, dir)
	require.NoError(t, err)
	defer reopened.db.Close()
	var enabled bool
	var saved RuntimeLimits
	require.NoError(t, reopened.db.QueryRow("SELECT enabled, slots, retention_days FROM assistant_switch JOIN runtime_limits USING(singleton)").Scan(&enabled, &saved.Slots, &saved.RetentionDays))
	require.False(t, enabled)
	require.Equal(t, RuntimeLimits{Slots: 1, RetentionDays: 30}, saved)
}

func TestEventsTwoDevices(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	auth := &testSession{}
	r := &Runtime{store: s, auth: auth, ctx: ctx, streams: make(chan struct{}, 2)}
	r.online.Store(true)
	router := gin.New()
	router.GET("/events", func(c *gin.Context) { r.Serve(c.Writer, c.Request, user, "events", cid, "") })
	srv := httptest.NewServer(router)
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second
	connect := func(last string) *http.Response {
		req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/events", nil)
		require.NoError(t, err)
		req.Header.Set("Last-Event-ID", last)
		res, err := client.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	res1 := connect("")
	defer res1.Body.Close()
	require.Equal(t, 200, res1.StatusCode)
	read := func(reader *bufio.Reader) string {
		var buf strings.Builder
		for {
			line, err := reader.ReadString('\n')
			require.NoError(t, err)
			if line == "\n" {
				return buf.String()
			}
			buf.WriteString(line)
		}
	}
	first := bufio.NewReader(res1.Body)
	require.Contains(t, read(first), "event: snapshot")
	task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	res2 := connect("0")
	defer res2.Body.Close()
	second := bufio.NewReader(res2.Body)
	full := connect("")
	require.Equal(t, 503, full.StatusCode)
	require.Equal(t, read(first), read(second))
	event := read(first)
	require.Contains(t, event, task.ID)
	require.Contains(t, event, "id: 2")
	require.Equal(t, event, read(second))
	auth.revoked.Store(true)
	for _, reader := range []*bufio.Reader{first, second} {
		_, err = reader.ReadString('\n')
		require.ErrorIs(t, err, io.EOF)
	}
	require.Empty(t, r.streams)
	require.Equal(t, 401, connect("2").StatusCode)
}

func TestHistoryNeverRequeriesLostResult(t *testing.T) {
	base := []transcriptLine{{Role: "user", Text: strings.Repeat("x", 700)}, {Role: "user", Text: "本次任务"}}
	extra := []transcriptLine{{Role: "assistant", Call: &toolCall{Name: "team_status"}}, {Role: "tool", Text: "已完成"}}
	lines, err := scaleHistory(base, extra, 450)
	require.NoError(t, err)
	require.Equal(t, append(base[1:], extra...), lines)
	_, err = scaleHistory(base, extra, 100)
	require.ErrorIs(t, err, ErrContext)
}
