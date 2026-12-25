package adminassistant

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAssistantToolPermissionsAndDiscovery(t *testing.T) {
	r := Runtime{registered: map[string]bool{}}
	all := agenttools.Catalog()
	full := lease{cfg: ModelConfig{Permission: "full"}}
	private := full
	private.session.binding = "external"
	for _, spec := range all {
		r.registered[spec.Method+" "+spec.Path] = true
	}
	counts := map[agenttools.ApprovalMode]int{}
	for _, spec := range all {
		name := spec.Name
		require.False(t, r.available(spec, "chat"), name)
		require.False(t, r.available(spec, "unknown"), name)
		require.False(t, private.automatic(spec), name)
		require.False(t, (lease{cfg: ModelConfig{Permission: "confirm"}}).automatic(spec), name)
		if !r.available(spec, "full") {
			t.Fatalf("已登记工具没有可用的站内执行路径：%s", name)
		}
		counts[spec.Approval]++
		require.True(t, r.available(spec, "confirm"), name)
		require.Equal(t, spec.Approval == agenttools.ApprovalPreview, full.automatic(spec), name)
		require.Equal(t, spec.Risk == agenttools.RiskReadOnly || spec.Risk == agenttools.RiskSensitiveRead, r.available(spec, "read"), name)
		tool := full.discovery(spec)
		require.NotContains(t, tool.Schema["properties"], "idempotency_key", name)
		// 每个工具的调用体都要能通过参数校验、固定路由生成和模型的下一轮调用对检查。
		args := exampleArguments(spec.InputSchema).(map[string]any)
		if name == "admin_model_catalog_price_save" {
			args["body"].(map[string]any)["reset"] = true
		}
		prepared, err := agenttools.PrepareInternal(name, args, uuid.NewString())
		require.NoError(t, err, name)
		require.Equal(t, spec.Method, prepared.Method, name)
		require.NotContains(t, prepared.Path, "/:", name)
		delete(args, "idempotency_key")
		call := &toolCall{ID: "call_" + uuid.NewString(), Name: name, Arguments: args}
		req := roundRequest{Model: "offline", Token: "round", Context: 65536, Output: 1024, Prompt: profile(full),
			Tools: []Tool{tool}, Messages: []transcriptLine{{Role: "user", Text: spec.Description}, {Role: "assistant", Call: call}, {Role: "tool", Call: call, Text: "[]"}}}
		body, err := builtinPayload(req)
		require.NoError(t, err, name)
		_, err = verifiedPayload(req, roundResult{Kind: "request", Token: req.Token, Body: body})
		require.NoError(t, err, name)
	}
	t.Logf("目录 %d 个，实际通过工具协议检查：%v", len(all), counts)
}

func exampleArguments(schema map[string]any) any {
	if choices, ok := schema["enum"].([]string); ok {
		return choices[0]
	}
	switch schema["type"] {
	case "object":
		fields := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]string)
		if schema["minProperties"] == 1 && len(required) == 0 {
			var keys []string
			for k := range fields {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			required = keys[:1]
		}
		obj := map[string]any{}
		for _, k := range required {
			obj[k] = exampleArguments(fields[k].(map[string]any))
		}
		return obj
	case "integer", "number":
		return float64(1)
	case "boolean":
		return true
	case "array":
		return []any{exampleArguments(schema["items"].(map[string]any))}
	default:
		if schema["format"] == "date" {
			return "2026-12-25"
		}
		if schema["maxLength"] == 32 {
			return strings.Repeat("a", 32)
		}
		return "account.update"
	}
}

func TestApprovedEmptyAndDeclinedReadsContinue(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	spec, ok := agenttools.Find("admin_usage_search_users")
	require.True(t, ok)
	r := &Runtime{store: s, registered: map[string]bool{spec.Method + " " + spec.Path: true}}
	for _, state := range []string{"completed", "query_declined", "review_required", "stopped"} {
		task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
		require.NoError(t, err)
		l, err := s.claim(ctx, Meijiaoyang, 2)
		require.NoError(t, err)
		_, err = s.db.Exec("UPDATE runs SET state='review_required',phase='confirming' WHERE task=?", task.ID)
		require.NoError(t, err)
		event := toolEvent{TaskID: task.ID, Agent: l.agent, Actor: user.UserID, Name: spec.Name, Invocation: uuid.NewString(), Operation: uuid.NewString(), Success: state == "completed", Result: json.RawMessage("[]")}
		require.NoError(t, s.finishReview(ctx, l, state, "", event))
		next, err := s.claim(ctx, Meijiaoyang, 2)
		if state == "stopped" || state == "review_required" {
			require.ErrorIs(t, err, ErrNotFound)
			continue
		}
		require.NoError(t, err)
		extra, err := r.restoreTools(ctx, next, &roundRequest{}, 4096)
		require.NoError(t, err)
		require.Len(t, extra, 2)
		require.Contains(t, extra[1].Text, fmt.Sprintf(`"ok":%t`, event.Success))
		require.Contains(t, extra[1].Text, `"result":[]`)
		require.NoError(t, s.finish(ctx, next, "completed", "", "没有查到匹配用户，请核对编号。"))
	}
}

func TestTaskStepsSurviveReplay(t *testing.T) {
	ctx := t.Context()
	s, user, cid := testStore(t)
	task, err := s.dispatch(ctx, user, cid, dispatchTo(Meijiaoyang))
	require.NoError(t, err)
	l, err := s.claim(ctx, Meijiaoyang, 2)
	require.NoError(t, err)
	for i := range 45 {
		require.NoError(t, s.delta(ctx, l, fmt.Sprintf("核对第 %d 项", i)))
		require.NoError(t, s.phase(ctx, l, "checking"))
		require.NoError(t, s.recordTool(ctx, l, &toolCall{ID: uuid.NewString(), Name: "team_status"}, time.Now(), json.RawMessage(`{"state":"空闲"}`), true))
	}
	require.NoError(t, s.finish(ctx, l, "completed", "", "**核对完毕**"))
	snap, events, err := s.read(ctx, user.UserID, cid, 1)
	require.NoError(t, err)
	require.Empty(t, events)
	require.Len(t, snap.Messages, 2)
	require.Equal(t, "**核对完毕**", snap.Messages[1].Text)
	_, err = s.steps(ctx, user.UserID+1, task.ID, 100)
	require.ErrorIs(t, err, ErrNotFound)
	before := snap.Tasks[0].HistorySeq + 1
	var steps []taskStep
	for {
		page, e := s.steps(ctx, user.UserID, task.ID, before)
		require.NoError(t, e)
		require.NotEmpty(t, page.Items)
		require.Less(t, page.Items[0].Seq, before)
		before = page.Items[0].Seq
		steps = append(page.Items, steps...)
		if !page.More {
			break
		}
	}
	require.Len(t, steps, 91)
	for i := range 45 {
		require.Equal(t, fmt.Sprintf("核对第 %d 项", i), steps[i*2+1].Text)
		require.Equal(t, "team_status", steps[i*2+2].Receipt.Name)
	}
	items, err := s.receipts(ctx, user.UserID, task.ID, 40)
	require.NoError(t, err)
	require.Len(t, items, 5)
	require.NoError(t, s.deleteConversation(ctx, user.UserID, cid))
	var count int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM task_steps").Scan(&count))
	require.Zero(t, count)
}

// 使用真实工作槽、站内管理守卫、隔离的 PostgreSQL 授权账本和本地 SSE 样本。
// 只在测试路由核对参数和业务结果，不请求外部模型，也不在主站执行变更。
func TestAssistantToolLoopPostgres(t *testing.T) {
	for _, mode := range []string{"confirm", "full"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			db := localLedger(t)
			_, err := db.Exec("CREATE TABLE users(id BIGINT PRIMARY KEY, deleted_at TIMESTAMPTZ); INSERT INTO users(id) VALUES(1)")
			require.NoError(t, err)
			s, user, cid := testStore(t)
			cfg := ModelConfig{LimitsVersion: 1, Permission: mode, KeyID: 1, GroupID: 1, Model: "offline", ContextTokens: 65536, OutputTokens: 1024}
			require.NoError(t, s.setConfig(ctx, user.UserID, Meijiaoyang, cfg))
			ledger, err := agenttools.NewExecutionLedger(db)
			require.NoError(t, err)
			r := &Runtime{store: s, db: db, auth: &testSession{}, ledger: ledger, models: localKeyReader{}, ctx: ctx, slots: 2}
			r.online.Store(true)
			router := gin.New()
			var executions []string
			register := func(name string, fn func(*gin.Context) any) {
				spec, ok := agenttools.Find(name)
				require.True(t, ok)
				router.Handle(spec.Method, spec.Path, r.BusinessGuard, func(c *gin.Context) {
					executions = append(executions, name)
					c.JSON(200, gin.H{"code": 0, "data": fn(c)})
				})
			}
			register("admin_usage_search_users", func(c *gin.Context) any {
				require.Equal(t, "示例用户", c.Query("q"))
				return []gin.H{{"id": 27, "email": "unrelated@example.org", "deleted": false}}
			})
			register("admin_usage_search_api_keys", func(c *gin.Context) any {
				require.Equal(t, "27", c.Query("user_id"))
				require.Equal(t, "开发", c.Query("q"))
				return []gin.H{{"id": 52, "user_id": 27, "name": "开发", "key": "never-forward"}}
			})
			register("admin_usage_stats", func(c *gin.Context) any {
				require.Equal(t, "27", c.Query("user_id"))
				require.Equal(t, "52", c.Query("api_key_id"))
				return gin.H{"total_requests": 9, "total_tokens": 8123, "total_actual_cost": 1.25, "secret": "never-forward"}
			})
			register("admin_announcement_draft", func(c *gin.Context) any {
				var body map[string]any
				require.NoError(t, c.ShouldBindJSON(&body))
				require.Equal(t, "draft", body["status"])
				return gin.H{"id": 12, "status": "draft"}
			})
			r.BindBusiness(router)
			ask := dispatchTo(Meijiaoyang)
			ask.Text = "查询示例用户开发密钥今天用了多少，并保存一份维护公告草稿。"
			task, err := s.dispatch(ctx, user, cid, ask)
			require.NoError(t, err)
			const final = "今天，示例用户的 `开发` 密钥实际扣费 **$1.25**。\n\n| 请求次数 | Token 总量 | 实际扣费 |\n| --- | --- | --- |\n| 9 次 | 8,123 | $1.25 |\n\n- **维护公告**已保存为草稿，尚未发布。"
			chain := []struct{ tool, args, expected string }{
				{"tool_search", `{"query":"用量"}`, ask.Text},
				{"admin_usage_search_users", `{"query":{"search":"示例用户"}}`, "admin_usage_search_users"},
				{"admin_usage_search_api_keys", `{"query":{"user_id":27,"search":"开发"}}`, `"id":27`},
				{"admin_usage_stats", `{"query":{"user_id":27,"api_key_id":52}}`, `"id":52`},
				{"tool_search", `{"query":"公告草稿"}`, `"total_tokens":8123`},
				{"admin_announcement_draft", `{"body":{"title":"维护安排","content":"维护时间待定"}}`, "admin_announcement_draft"},
				{"", "", `"status":"draft"`},
			}
			round := 0
			w := worker{r: r, name: Meijiaoyang, dial: dialBuiltin}
			if mode == "confirm" {
				w.dial = launchPi(t)
			}
			w.gateway = http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
				var payload modelPayload
				if e := json.NewDecoder(req.Body).Decode(&payload); e != nil || round >= len(chain) {
					t.Errorf("非预期模型轮次 %d: %v", round, e)
					return
				}
				want := chain[round]
				round++
				var contextText strings.Builder
				for _, m := range payload.Messages {
					contextText.WriteString(m.Content)
				}
				if !strings.Contains(contextText.String(), want.expected) || strings.Contains(contextText.String(), "never-forward") || strings.Contains(contextText.String(), "unrelated@example.org") {
					t.Errorf("第 %d 轮：工具结果缺失或未脱敏", round)
				}
				rw.Header().Set("Content-Type", "text/event-stream")
				if want.tool == "" {
					fmt.Fprintf(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", final)
					return
				}
				if !slices.ContainsFunc(payload.Tools, func(tool modelTool) bool { return tool.Function.Name == want.tool }) {
					t.Errorf("第 %d 轮缺少 %s", round, want.tool)
				}
				if payload.Parallel == nil || *payload.Parallel {
					t.Error("必须串行执行工具")
				}
				notes := []string{"先查一下用量统计需要哪些条件", "我会先定位到对应的用户", "已找到用户，接着核对名下的密钥", "已定位到 `开发`，现在统计今天的请求和实际扣费", "用量已核对，接下来准备维护公告", "我会把公告保存为草稿，不通知用户"}
				fmt.Fprintf(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q}}]}\n\ndata: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"。\"}}]}\n\n", notes[round-1])
				fmt.Fprintf(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"type\":\"function\",\"id\":\"call_1\",\"function\":{\"name\":%q,\"arguments\":%q}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n", want.tool, want.args)
			})
			var snap *Snapshot
			for range 4 {
				l, e := s.claim(ctx, Meijiaoyang, 2)
				require.NoError(t, e)
				w.execute(l)
				snap, _, e = s.read(ctx, user.UserID, cid, -1)
				require.NoError(t, e)
				run := snap.Tasks[0].Runs[0]
				if run.State == "completed" {
					break
				}
				if mode == "confirm" {
					require.Equal(t, "waiting_approval", run.State, run.Detail)
					yes := true
					d := decision{ID: run.Approval.ID, Approve: &yes}
					require.NoError(t, r.decide(ctx, user, task.ID, Meijiaoyang, d))
					require.Error(t, r.decide(ctx, user, task.ID, Meijiaoyang, d))
				} else {
					require.Equal(t, "queued", run.State, run.Detail)
					require.Nil(t, run.Approval)
				}
			}
			require.Equal(t, len(chain), round)
			require.Equal(t, []string{"admin_usage_search_users", "admin_usage_search_api_keys", "admin_usage_stats", "admin_announcement_draft"}, executions)
			require.Equal(t, "completed", snap.Tasks[0].Runs[0].State)
			require.Len(t, snap.Messages, 2)
			require.Equal(t, final, snap.Messages[1].Text)
			receipts, err := s.receipts(ctx, user.UserID, task.ID, 0)
			require.NoError(t, err)
			require.Len(t, receipts, 6)
			require.Equal(t, mode == "full", receipts[1].Automatic)
			var notes int
			require.NoError(t, s.db.QueryRow("SELECT count(*) FROM task_steps WHERE kind='note' AND text LIKE '%。'").Scan(&notes))
			require.Equal(t, 6, notes)
			var replay []Event
			for cursor := int64(0); cursor < snap.Conversation.Seq; {
				_, batch, e := s.read(ctx, user.UserID, cid, cursor)
				require.NoError(t, e)
				require.NotEmpty(t, batch)
				replay = append(replay, batch...)
				cursor = batch[len(batch)-1].Seq
			}
			raw, _ := json.Marshal(replay)
			require.NotContains(t, string(raw), "never-forward")
			require.NotContains(t, string(raw), "unrelated@example.org")
			require.Contains(t, string(raw), "实际扣费 **$1.25**")
			require.Equal(t, "task", replay[len(replay)-1].Kind)
		})
	}
}
