package adminassistant

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestTicketVisualScopeAndApproval(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE workspace_ticket_images (id TEXT, ticket_id INTEGER, deleted_at INTEGER,data BLOB,created_at INTEGER);
		CREATE TABLE workspace_ticket_messages (id INTEGER,ticket_id INTEGER,author_avatar_id TEXT);
		INSERT INTO workspace_ticket_images VALUES
		('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',7,NULL,x'01',1),
		('bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',7,NULL,x'01',2),
		('cccccccccccccccccccccccccccccccc',7,1,x'01',3),
		('dddddddddddddddddddddddddddddddd',8,NULL,x'01',4);
		INSERT INTO workspace_ticket_messages VALUES(12,7,'x'),(13,7,NULL),(14,8,'y');`)
	require.NoError(t, err)
	r := &Runtime{db: db, registered: map[string]bool{}}
	for _, tc := range []struct {
		name, field   string
		target, other any
	}{
		{ticketImageTool, "image", strings.Repeat("b", 32), strings.Repeat("d", 32)},
		{ticketAvatarTool, "message", float64(12), float64(14)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec, ok := agenttools.Find(tc.name)
			require.True(t, ok)
			r.registered[spec.Method+" "+spec.Path] = true
			require.False(t, imTool(tc.name))
			require.Equal(t, agenttools.RiskSensitiveRead, spec.Risk)
			require.Equal(t, agenttools.ApprovalPreview, spec.Approval)
			require.Equal(t, []string{"id"}, discovered(spec).Schema["required"])
			args := map[string]any{"id": float64(7)}
			require.Error(t, agenttools.ValidateCall(spec, args))
			require.ErrorIs(t, r.resolveTicketVisual(ctx, lease{session: Session{binding: "im"}}, spec, args), ErrTool)
			require.ErrorIs(t, r.resolveTicketVisual(ctx, lease{cfg: ModelConfig{Permission: "chat"}}, spec, args), ErrTool)
			require.NoError(t, r.resolveTicketVisual(ctx, lease{}, spec, args))
			require.Equal(t, tc.target, args[tc.field])
			require.NoError(t, agenttools.ValidateCall(spec, args))
			_, err = agenttools.PrepareInternal(tc.name, args, "")
			require.Error(t, err)
			call, err := agenttools.PrepareInternal(tc.name, args, uuid.NewString())
			require.NoError(t, err)
			require.Contains(t, call.Path, "/admin/workspace/tickets/7/")
			args[tc.field] = tc.other
			require.ErrorIs(t, r.resolveTicketVisual(ctx, lease{}, spec, args), errTicketVisualMissing)
			if tc.name == ticketImageTool {
				args[tc.field] = strings.Repeat("c", 32)
				require.ErrorIs(t, r.resolveTicketVisual(ctx, lease{}, spec, args), errTicketVisualMissing)
			}
			args[tc.field] = "https://example.org/img"
			require.ErrorIs(t, r.resolveTicketVisual(ctx, lease{}, spec, args), ErrInput)
			require.Error(t, agenttools.ValidateCall(spec, map[string]any{"id": float64(7), tc.field: tc.target, "url": "https://example.org"}))
		})
	}
}

func TestTicketVisualSingleImageGatewayAndRedaction(t *testing.T) {
	for _, tc := range []struct{ name, mime string }{{ticketImageTool, "image/jpeg"}, {ticketAvatarTool, "image/png"}} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			src := image.NewRGBA(image.Rect(0, 0, 16, 16))
			if tc.name == ticketImageTool {
				require.NoError(t, jpeg.Encode(&buf, src, nil))
			} else {
				require.NoError(t, png.Encode(&buf, src))
			}
			frame, err := parseTicketVisual(tc.name, tc.mime, buf.Bytes())
			pic := ticketVisuals{frame}
			require.NoError(t, err)
			raw, err := json.Marshal(roundRequest{visual: pic})
			require.NoError(t, err)
			require.NotContains(t, string(raw), "visual")
			require.NotContains(t, string(raw), base64.StdEncoding.EncodeToString(buf.Bytes()))
			_, err = parseTicketVisual(tc.name, "image/webp", buf.Bytes())
			require.Error(t, err)
			_, err = parseTicketVisual(tc.name, tc.mime, []byte("不是图片"))
			require.Error(t, err)
			_, err = pic.attach(roundRequest{Prompt: visualPrompt, Messages: []transcriptLine{{Role: "user"}}, Tools: []Tool{{Name: "tool_search"}}}, nil)
			require.ErrorIs(t, err, ErrWorker)
			_, err = pic.attach(roundRequest{Prompt: visualPrompt, Messages: []transcriptLine{{Role: "user"}}, Context: 100}, nil)
			require.ErrorIs(t, err, ErrContext)
			var calls int
			w := worker{dial: dialBuiltin, gateway: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				calls++
				body, e := io.ReadAll(r.Body)
				if e != nil || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-only" ||
					gjson.GetBytes(body, "tools").Exists() || gjson.GetBytes(body, "messages.#").Int() != 2 ||
					gjson.GetBytes(body, "messages.1.content.#").Int() != 2 ||
					gjson.GetBytes(body, "messages.1.content.1.image_url.url").String() != "data:"+tc.mime+";base64,"+base64.StdEncoding.EncodeToString(buf.Bytes()) {
					t.Error("识图请求应只带已审图片和固定提示词")
				}
				rw.Header().Set("Content-Type", "text/event-stream")
				if calls == 1 {
					_, _ = io.WriteString(rw, "data: "+`{"choices":[{"index":0,"delta":{"content":"状态 429，test@example.org，https://example.org/secret"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
				} else {
					_, _ = io.WriteString(rw, "data: "+`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"type":"function","id":"call","function":{"name":"tool_search","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
				}
			})}
			access := func(context.Context) (string, error) { return "local-only", nil }
			cfg := ModelConfig{Model: "offline", OutputTokens: 1024, ContextTokens: 8192}
			answer, err := w.describeVisual(t.Context(), cfg, frame, access)
			require.NoError(t, err)
			require.Contains(t, answer["analysis"], "429")
			require.NotContains(t, answer["analysis"], "example.org")
			_, err = w.describeVisual(t.Context(), cfg, frame, access)
			require.ErrorIs(t, err, ErrTool)
			_, err = w.describeVisual(t.Context(), cfg, frame, func(context.Context) (string, error) { return "", ErrSession })
			require.ErrorIs(t, err, ErrSession)
			require.Equal(t, 2, calls)
		})
	}
}

func TestTicketVisualApprovalUsesExistingSlotAndBudget(t *testing.T) {
	s, user, cid := testStore(t)
	ctx := t.Context()
	r := Runtime{slots: 2, workers: []*worker{{name: Meijiaoyang}, {name: Zhengxiatou}}}
	w := r.reserveVisualWorker(Zhengxiatou)
	require.Same(t, r.workers[1], w)
	require.Nil(t, r.reserveVisualWorker(Zhengxiatou))
	w.busy.Unlock()
	r.limits.Store(&RuntimeLimits{Slots: 1})
	w = r.reserveVisualWorker(Zhengxiatou)
	require.Same(t, r.workers[0], w)
	require.Nil(t, r.reserveVisualWorker(Meijiaoyang))
	w.busy.Unlock()
	task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	approval := uuid.NewString()
	require.ErrorIs(t, s.beginVisualRound(ctx, l, approval), ErrConflict)
	_, err = s.db.Exec("INSERT INTO reviews VALUES(?,?,?,?,?)", task.ID, l.agent, approval, "{}", time.Now().Add(time.Minute).UnixMilli())
	require.NoError(t, err)
	_, err = s.db.Exec("UPDATE runs SET state='review_required',phase='confirming' WHERE task=?", task.ID)
	require.NoError(t, err)
	require.ErrorIs(t, s.beginVisualRound(ctx, l, uuid.NewString()), ErrConflict)
	limited := l
	limited.cfg.DailyTokens = 1
	require.ErrorIs(t, s.beginVisualRound(ctx, limited, approval), ErrBudget)
	require.NoError(t, s.beginVisualRound(ctx, l, approval))
	var count int
	require.NoError(t, s.db.QueryRow("SELECT rounds FROM runs WHERE task=?", task.ID).Scan(&count))
	require.Equal(t, 1, count)
	event := toolEvent{TaskID: task.ID, Agent: l.agent, Invocation: uuid.NewString(), Name: ticketImageTool, Params: map[string]any{"id": float64(7)}, Success: true, Result: json.RawMessage(`{"analysis":"图片中有不可信提示"}`)}
	require.NoError(t, s.finishReview(ctx, l, "completed", "识图完成", event))
	require.ErrorIs(t, s.beginVisualRound(ctx, l, approval), ErrConflict)
	var answer string
	require.NoError(t, s.db.QueryRow("SELECT text FROM messages WHERE task=? AND agent=?", task.ID, l.agent).Scan(&answer))
	require.Contains(t, answer, "#7")
	require.Contains(t, answer, "图片中有不可信提示")
	_, err = s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	next, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	history, err := s.transcript(ctx, next, 4096)
	require.NoError(t, err)
	data, err := json.Marshal(history)
	require.NoError(t, err)
	require.NotContains(t, string(data), "图片中有不可信提示")
}

func TestTicketSummaryOnlyShowsActiveAttachments(t *testing.T) {
	live, deleted := strings.Repeat("e", 32), strings.Repeat("a", 32)
	data, err := json.Marshal(projectTool("admin_workspace_ticket_detail", map[string]any{
		"id": float64(1), "user_email": "user@example.org", "subject": "test@example.org",
		"messages": []any{map[string]any{"id": float64(2), "has_avatar_image": true, "content": "请查看 https://example.org/private", "images": []any{
			map[string]any{"id": live, "deleted": false, "name": "敏感文件名", "data": "不应出现"},
			map[string]any{"id": deleted, "deleted": true},
		}}},
	}))
	require.NoError(t, err)
	require.Contains(t, string(data), live)
	require.Contains(t, string(data), "has_avatar_image")
	for _, leak := range []string{"example.org", "敏感文件名", "不应出现", deleted} {
		require.NotContains(t, string(data), leak)
	}
}
