package workspace

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// 在已有本地预览库的临时 schema 运行真实工单迁移和收发，不读写站点业务数据。
func ticketFixture(t *testing.T) *sql.DB {
	path := os.Getenv("ASSISTANT_TEST_LOCAL_CONFIG")
	if path == "" {
		t.Skip("未指定本机测试库")
	}
	raw, e := os.ReadFile(path)
	require.NoError(t, e)
	var cfg struct {
		Database struct {
			Host, User, Password, Dbname string
			Port                         int
		}
	}
	require.NoError(t, yaml.Unmarshal(raw, &cfg))
	d := cfg.Database
	require.Equal(t, "127.0.0.1", d.Host)
	require.True(t, strings.Contains(d.Dbname, "preview") || strings.HasSuffix(d.Dbname, "_test"))
	schema := "ticket_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	addr := url.URL{Scheme: "postgres", Host: fmt.Sprintf("%s:%d", d.Host, d.Port), User: url.UserPassword(d.User, d.Password), Path: "/" + d.Dbname, RawQuery: "sslmode=disable&connect_timeout=3&search_path=" + schema}
	db, e := sql.Open("postgres", addr.String())
	require.NoError(t, e)
	t.Cleanup(func() { db.Close() })
	_, e = db.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, e)
	t.Cleanup(func() { _, e := db.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, e) })
	_, e = db.Exec(`CREATE TABLE users(id bigint PRIMARY KEY,role text,username text,status text DEFAULT 'active',deleted_at timestamptz);
 CREATE TABLE user_avatars(user_id bigint,url text); CREATE TABLE settings(key text,value text);
 INSERT INTO users(id,role,username) VALUES(1,'admin','客服甲'),(8,'user','顾客');`)
	require.NoError(t, e)
	for _, name := range []string{"251_native_workspace.sql", "258_workspace_ticket_notifications.sql", "317_admin_ai_ticket_seat.sql"} {
		raw, e := os.ReadFile("../../migrations/" + name)
		require.NoError(t, e)
		part, _, _ := strings.Cut(string(raw), "CREATE TABLE IF NOT EXISTS workspace_relogin_accounts")
		_, e = db.Exec(part)
		require.NoError(t, e)
	}
	return db
}

func TestSeatSettingsKnowledgeAndDeliveryPostgres(t *testing.T) {
	db := ticketFixture(t)
	h := &Handler{db: db, admin: &toolsFixtureAdmin{}}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("workspace_admin", true)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
	})
	router.GET("/settings", h.GetAISupportSettings)
	router.PUT("/settings", h.SaveAISupportSettings)
	router.POST("/knowledge", h.SaveAISupportKnowledge)
	router.POST("/knowledge/:knowledge/publish", h.PublishAISupportKnowledge)
	router.POST("/knowledge/:knowledge/retract", h.RetractAISupportKnowledge)
	router.PUT("/knowledge/:knowledge", h.SaveAISupportKnowledge)
	router.DELETE("/knowledge/:knowledge", h.DeleteAISupportKnowledge)
	router.GET("/knowledge", h.ListAISupportKnowledge)
	router.PUT("/tickets/:id/takeover", h.SetTicketTakeover)
	router.GET("/tickets/:id", h.getTicket)
	router.POST("/tickets/:id/messages", h.replyTicket)
	call := func(method, path, body string, status int) map[string]any {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, status, res.Code, res.Body.String())
		var out struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &out))
		return out.Data
	}
	require.Equal(t, false, call("GET", "/settings", "", 200)["enabled"])
	call("PUT", "/settings", `{"agent_id":"meijiaoyang","enabled":true,"admin_identity_mode":"team","team_name":"支持团队","revision":1}`, 409)
	call("PUT", "/settings", `{"agent_id":"zhengxiatou","enabled":false,"admin_identity_mode":"team","team_name":"客服乙","revision":1}`, 200)
	data := call("POST", "/knowledge", `{"title":"公开使用方法","keywords":"使用方法，使用方法","content":"打开模型广场。","status":"published"}`, 200)
	require.Equal(t, "draft", data["status"])
	id := "/knowledge/" + data["id"].(string)
	call("POST", id+"/publish", `{"revision":1,"auto_reply_allowed":true}`, 200)
	call("PUT", id, `{"title":"旧版本","content":"已过期","revision":1}`, 409)
	call("PUT", id, `{"title":"退款","content":"请人工核对","keywords":"退款","revision":2}`, 200)
	rows := call("GET", "/knowledge", "", 200)["items"].([]any)
	item := rows[0].(map[string]any)
	require.Equal(t, "draft", item["status"])
	require.Equal(t, false, item["auto_reply_allowed"])
	call("POST", id+"/publish", `{"revision":3,"auto_reply_allowed":true}`, 400)
	call("POST", id+"/publish", `{"revision":3}`, 200)
	call("POST", id+"/retract", `{"revision":4}`, 200)
	call("DELETE", id, `{"revision":5}`, 200)
	_, err := db.Exec(`INSERT INTO workspace_tickets(user_id,subject) VALUES(8,'测试');
 INSERT INTO workspace_ticket_messages(ticket_id,author_id,author_role,content) VALUES(1,8,'user','使用方法')`)
	require.NoError(t, err)
	ctx := context.Background()
	avatar := func(c color.RGBA) string {
		pic := image.NewRGBA(image.Rect(0, 0, 1, 1))
		pic.SetRGBA(0, 0, c)
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, pic))
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	logo, userAvatar := avatar(color.RGBA{R: 250, A: 255}), avatar(color.RGBA{G: 250, A: 255})
	_, err = db.Exec("INSERT INTO settings VALUES('site_logo',$1)", logo)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO user_avatars VALUES(1,$1)", userAvatar)
	require.NoError(t, err)
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = h.sendAssistantTicket(ctx, tx, adminassistant.TicketReply{
		TicketID: 1, SourceID: 1, Agent: "zhengxiatou", Name: "值班坐席", Content: "打开模型广场。", Owner: 1, Reviewer: 1,
		Avatar: inlineAvatar(userAvatar), Sources: []adminassistant.TicketSource{{Title: "使用方法", Version: 1}},
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	var count int
	for _, a := range []actor{{ID: 1, Admin: true}, {ID: 8}} {
		require.NoError(t, db.QueryRow(navigationTicketsSQL, a.Admin, a.ID, actorRole(a)).Scan(&count))
		require.Equal(t, 1, count)
		v, e := h.loadTicket(ctx, a, 1)
		require.NoError(t, e)
		require.Equal(t, 1, v.Unread)
		require.Equal(t, "waiting_user", v.Status)
	}
	call("PUT", "/tickets/1/takeover", `{"human_takeover":true,"support_revision":2}`, 200)
	call("PUT", "/tickets/1/takeover", `{"human_takeover":false,"support_revision":2}`, 409)
	call("POST", "/tickets/1/messages", `{"content":"你好","author_role":"ai_agent","author_name":"冒名"}`, 200)
	call("PUT", "/settings", `{"agent_id":"meijiaoyang","enabled":false,"admin_identity_mode":"account","team_name":"支持团队","revision":2}`, 200)
	call("POST", "/tickets/1/messages", `{"content":"已收到"}`, 200)
	record := call("GET", "/tickets/1", "", 200)
	require.Equal(t, true, record["human_takeover"])
	messages := record["messages"].([]any)
	require.Equal(t, "reviewed", messages[1].(map[string]any)["reply_mode"])
	require.Equal(t, "值班坐席", messages[1].(map[string]any)["author_display_name"])
	require.Equal(t, "admin", messages[2].(map[string]any)["author_role"])
	require.Equal(t, "客服乙", messages[2].(map[string]any)["author_display_name"])
	require.Equal(t, "客服甲", messages[3].(map[string]any)["author_display_name"])
	require.NoError(t, db.QueryRow("SELECT count(*) FROM workspace_ticket_avatars").Scan(&count))
	require.Equal(t, 2, count)
	for _, tc := range []struct {
		user int64
		want int
	}{{8, 200}, {9, 404}} {
		h.admin = &workspaceIdentityAdmin{user: &service.User{ID: tc.user}}
		for _, path := range []string{"/tickets/1", "/tickets/1/messages/2/avatar"} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", path, nil)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: tc.user})
			c.Params = gin.Params{{Key: "id", Value: "1"}, {Key: "message", Value: "2"}}
			if strings.HasSuffix(path, "avatar") {
				h.ticketMessageAvatar(c)
				if tc.want == 200 {
					require.Equal(t, inlineAvatar(userAvatar), w.Body.Bytes())
				}
			} else {
				h.getTicket(c)
				require.NotContains(t, w.Body.String(), "reviewed_by")
				require.NotContains(t, w.Body.String(), "support_revision")
				require.NotContains(t, w.Body.String(), "reply_mode")
			}
			require.Equal(t, tc.want, w.Code)
		}
	}
	require.Nil(t, inlineAvatar("https://external.invalid/image.png"))
}
