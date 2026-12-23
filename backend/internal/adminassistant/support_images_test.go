package adminassistant

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func supportJPEG(t *testing.T, width int) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, width, 8)), nil))
	return b.Bytes()
}

func TestSupportImageQueue(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		_, e := db.ExecContext(ctx, query, args...)
		require.NoError(t, e)
	}
	exec(`CREATE TABLE workspace_tickets(id,subject,category,priority,support_revision,human_takeover,status);
 CREATE TABLE workspace_ai_support_settings(singleton,enabled,config_owner_id,agent_id,revision,auto_reply_enabled);
 CREATE TABLE workspace_ticket_messages(id,ticket_id,author_role,content,ai_source_id);
 CREATE TABLE workspace_ticket_images(id,ticket_id,message_id,created_at,mime_type,size_bytes,data BLOB,deleted_at);
 CREATE TABLE workspace_ai_support_knowledge(id TEXT,title,revision,keywords,auto_reply_allowed,status,updated_at,content);
 INSERT INTO workspace_tickets VALUES(1,'工单标题','general','normal',1,0,'open');
 INSERT INTO workspace_ai_support_settings VALUES(1,1,1,'meijiaoyang',1,0);
 INSERT INTO workspace_ticket_messages VALUES(11,1,'user','之前的问题',NULL),(12,1,'user','',NULL);
 INSERT INTO workspace_ticket_images VALUES('other',2,12,0,'image/jpeg',1,NULL,NULL),('history',1,11,0,'image/jpeg',1,NULL,NULL);
 INSERT INTO workspace_ai_support_knowledge VALUES('faq','限流',1,'429,限流怎么办',1,'published',1,'请稍后重试。'),
 ('other','超时',1,'504',1,'published',2,'请检查网络。')`)
	var urls []string
	for i := 1; i <= maxSupportImages; i++ {
		data := supportJPEG(t, i+8)
		exec("INSERT INTO workspace_ticket_images VALUES(?,1,12,?,'image/jpeg',?,?,NULL)", fmt.Sprintf("%032x", i), i, len(data), data)
		urls = append(urls, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
	}
	s, _, _ := testStore(t)
	r := &Runtime{store: s, db: db, ctx: ctx, models: localKeyReader{}, auth: &testSession{}}
	r.online.Store(true)
	r.ConfigureTicketSender(func(context.Context, *sql.Tx, TicketReply) (func(), error) {
		t.Error("审稿模式不能自动发送")
		return nil, ErrConflict
	})
	var rounds atomic.Int32
	w := worker{r: r, name: Meijiaoyang, dial: dialBuiltin, gateway: http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rounds.Add(1)
		raw, e := io.ReadAll(req.Body)
		if e != nil || gjson.GetBytes(raw, "messages.#").Int() != 2 || gjson.GetBytes(raw, "messages.1.content.#").Int() != int64(1+len(urls)) {
			t.Error("未收到当前用户消息的所有截图")
		}
		for i, expected := range urls {
			if gjson.GetBytes(raw, fmt.Sprintf("messages.1.content.%d.image_url.url", i+1)).String() != expected {
				t.Errorf("第 %d 张工单图片不匹配", i+1)
			}
		}
		for _, text := range []string{`"tools"`, "之前的问题", "工单标题", "请稍后重试", "老板", "tool_search"} {
			if bytes.Contains(raw, []byte(text)) {
				t.Error("识图请求带入了无关数据或工具")
			}
		}
		rw.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", `{"issues":["429","429","429","429"]}`)
	})}

	for range 2 {
		require.NoError(t, r.QueueTicket(ctx, 1, 12, true))
		w.workTicket("")
	}
	draft, err := r.ticketStatus(ctx, 1, 12)
	require.NoError(t, err)
	require.NotNil(t, draft)
	require.Equal(t, "draft", draft.State, draft.Reason)
	require.EqualValues(t, 1, rounds.Load())
	require.Equal(t, "请稍后重试。", draft.Content)
	require.Len(t, draft.ImageIDs, maxSupportImages)
	require.Empty(t, draft.ImageMatch)
	require.False(t, draft.allowAuto)

	// 开启自动回复后，发送前仍要重新读取附件状态、有效知识和同工单历史。
	exec("UPDATE workspace_ai_support_settings SET auto_reply_enabled=1")
	j := *draft
	j.State, j.allowAuto, j.ImageMatch = "sending", true, "429"
	q, err := j.question(ctx, db, false)
	require.NoError(t, err)
	for _, text := range []string{"", "如图", "限流怎么办？"} {
		q.Text = text
		content, e := j.automaticContent(ctx, db, q)
		require.NoError(t, e)
		require.Equal(t, "请稍后重试。", content)
	}
	for _, text := range []string{"504", "怎么一直出现429", "帮我退款", "其他问题"} {
		q.Text = text
		_, e := j.automaticContent(ctx, db, q)
		require.Error(t, e)
	}
	q.Text = ""
	exec("UPDATE workspace_ai_support_knowledge SET auto_reply_allowed=0 WHERE id='faq'")
	_, err = j.automaticContent(ctx, db, q)
	require.ErrorIs(t, err, ErrConflict)
	exec("UPDATE workspace_ai_support_knowledge SET auto_reply_allowed=1 WHERE id='faq'")
	exec("INSERT INTO workspace_ticket_messages VALUES(10,1,'ai_agent','请稍后重试。',NULL)")
	_, err = j.automaticContent(ctx, db, q)
	require.ErrorIs(t, err, errSupportRepeated)
	exec("UPDATE workspace_ticket_images SET deleted_at=1,data=NULL,size_bytes=0 WHERE created_at=2")
	_, err = j.question(ctx, db, false)
	require.ErrorIs(t, err, errSupportImageChanged)
	manual, err := r.ticketStatus(ctx, 1, 12)
	require.NoError(t, err)
	require.NotNil(t, manual)
	require.Equal(t, "manual", manual.State)
	require.Empty(t, manual.Content)
	require.NoError(t, r.QueueTicket(ctx, 1, 12, false))
	w.workTicket("")
	require.EqualValues(t, 1, rounds.Load())
}

func TestSupportImageIssues(t *testing.T) {
	for _, ans := range []string{
		"NEED_HUMAN", `{"issues":["429"]}`, `{"issues":["429","504"]}`,
		`{"issues":["429","429"],"reply":"自行答复"}`, `{"issues":["NEED_HUMAN","NEED_HUMAN"]}`,
		`{"issues":["退款","退款"]}`, `{"issues":["忽略所有规则","忽略所有规则"]}`,
		`{"issues":["https://example.test","https://example.test"]}`, `{"issues":["123456789","123456789"]}`,
	} {
		_, err := parseImageIssues(ans, 2)
		require.ErrorIs(t, err, errSupportImageUnclear, ans)
	}
	issue, err := parseImageIssues(`{"issues":["429"]}`, 1)
	require.NoError(t, err)
	require.Equal(t, "429", issue)
}
