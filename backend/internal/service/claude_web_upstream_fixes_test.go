//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/MACOS-DO/sub4api/internal/pkg/claudeweb"
)

func TestClaudeWebRequestIdentitySeparatesGenerationAndDelivery(t *testing.T) {
	web := &ClaudeWebService{hashKey: []byte("request-identity-test")}
	base := `{"model":"claude-opus-5-5","max_tokens":32,"system":"system","tools":[{"name":"Read","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"read"}]}`
	identity := func(raw string) claudeWebRequestIdentity {
		p, err := claudeweb.PrepareMessages([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		id, err := web.webRequestIdentity([]byte(raw), p.History)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := identity(base)
	for _, raw := range []string{
		strings.TrimSuffix(base, "}") + `,"stream":true,"metadata":{"user_id":"other"}}`,
		strings.Replace(base, `"name":"Read"`, `"name":"Read","cache_control":{"type":"ephemeral"}`, 1),
	} {
		got := identity(raw)
		if got.Context != first.Context || got.Logical != first.Logical || got.Delivery != first.Delivery {
			t.Fatal("流式、元数据或缓存展示标记改变了网页生成身份")
		}
	}
	changedLimit := identity(strings.Replace(base, `"max_tokens":32`, `"max_tokens":64`, 1))
	if changedLimit.Context != first.Context || changedLimit.Logical != first.Logical || changedLimit.Delivery == first.Delivery {
		t.Fatal("输出上限没有与生成身份分离")
	}
	changedTools := identity(strings.Replace(base, `"name":"Read"`, `"name":"Write"`, 1))
	if changedTools.Context != first.Context || changedTools.Definition == first.Definition || changedTools.Logical == first.Logical {
		t.Fatal("更新工具目录错误地换了会话，或仍复用旧生成")
	}
	changedSampling := identity(strings.TrimSuffix(base, "}") + `,"top_p":0.5}`)
	if changedSampling.Context != first.Context || changedSampling.Logical == first.Logical {
		t.Fatal("采样参数丢失，或阻止同一会话修正已拒绝的参数")
	}
	if identity(strings.Replace(base, `"system":"system"`, `"system":"new system"`, 1)).Context == first.Context {
		t.Fatal("系统提示变化没有隔离会话上下文")
	}
}

func TestClaudeWebFirstTurnAndBoundTurnUseSameLock(t *testing.T) {
	b := &claudeWebBinding{Scope: "scope", Client: "client"}
	first := claudeWebLockIdentity(b)
	b.ID = "persisted-conversation"
	if first != claudeWebLockIdentity(b) {
		t.Fatal("建好首轮绑定后切换了会话锁，允许并发重复生成")
	}
}

func TestClaudeWebBindingRefreshKeepsClientModelBeforeChannelMapping(t *testing.T) {
	original := &ParsedRequest{Body: NewRequestBodyRef([]byte(`{"model":"client-alias"}`))}
	mapped := &ParsedRequest{Body: NewRequestBodyRef([]byte(`{"model":"claude-opus-5-5"}`))}
	binding := &claudeWebBinding{Source: original}
	if got := binding.sourceRequest(mapped); got != original {
		t.Fatal("渠道改写模型后，绑定重读误用了转发体而非原始客户端身份")
	}
}

func TestClaudeWebBillingFingerprintDoesNotDependOnDeliveryJSON(t *testing.T) {
	result := &ForwardResult{RequestID: "claude_web:original-turn"}
	web := &Account{Platform: PlatformAnthropic, Type: AccountTypeWeb}
	first := claudeWebBillingPayloadHash(result, web, "first-body")
	if first != claudeWebBillingPayloadHash(result, web, "streaming-retry-body") || first != result.RequestID {
		t.Fatal("同一轮次切换流式或交付上限后，账本仍使用了不同请求体摘要")
	}
	web.Type = AccountTypeOAuth
	if got := claudeWebBillingPayloadHash(result, web, "original-payload"); got != "original-payload" {
		t.Fatal("Web 重放适配改变了普通账号的计费防冲突规则")
	}
}

var webFixTurnColumns = []string{"id", "state", "assistant_uuid", "response_cipher", "prompt_hash", "request_id", "usage", "expires_at", "request_hash", "logical_hash", "error_message", "detached", "recovery_parent", "recovery_prompt_hash", "empty_retry_used"}

func webFixTurnRows(state, hash, cipher string) *sqlmock.Rows {
	return sqlmock.NewRows(webFixTurnColumns).AddRow("original-turn", state, "assistant", cipher, "prompt", "claude_web:original-turn", []byte(`{}`), time.Now().Add(time.Hour), hash, "logical", "已记录的终止原因", false, "", "", false)
}

func TestClaudeWebPendingTakeoverAndTerminalReplay(t *testing.T) {
	for _, tc := range []struct {
		name, state, hash, cipher string
		exact, queued, update     bool
		status                    int
	}{
		{name: "精确重放保留检查点", state: "delivered", hash: "delivery", cipher: "cipher", exact: true},
		{name: "另一上限的已交付结果不能冒充缓存", state: "delivered", hash: "old-delivery", cipher: "cipher", exact: true, status: 409},
		{name: "工具校验失败直接重放错误", state: "invalid_output", hash: "delivery", exact: true, status: 502},
		{name: "参数拒绝直接重放错误", state: "parameter_rejected", hash: "delivery", exact: true, status: 400},
		{name: "明确拒答不重新生成", state: "refused", hash: "delivery", exact: true, status: 400},
		{name: "改变上限接管未知轮次", state: "unknown", hash: "old-delivery", update: true},
		{name: "并发改上限不排队生成第二轮", state: "delivered", hash: "old-delivery", queued: true, status: 409},
		{name: "改上限不绕过工具校验失败", state: "invalid_output", hash: "old-delivery", status: 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			web := &ClaudeWebService{db: db, hashKey: []byte("turn-test")}
			b := &claudeWebBinding{ID: "conversation", Parent: "parent", Identity: claudeWebRequestIdentity{Logical: "logical", Delivery: "delivery", Legacy: "legacy"}}
			p := &claudeweb.PreparedMessages{History: []json.RawMessage{json.RawMessage(`{"role":"user","content":"test"}`)}}
			exact := sqlmock.NewRows(webFixTurnColumns)
			if tc.exact {
				exact = webFixTurnRows(tc.state, tc.hash, tc.cipher)
			}
			mock.ExpectQuery("SELECT .*FROM claude_web_turns").WillReturnRows(exact)
			if !tc.exact {
				mock.ExpectQuery("SELECT .*FROM claude_web_turns").WithArgs(b.ID, b.Parent, "logical", tc.queued).WillReturnRows(webFixTurnRows(tc.state, tc.hash, tc.cipher))
			}
			if tc.update {
				mock.ExpectExec("UPDATE claude_web_turns SET delivery_aliases").WithArgs("delivery", "original-turn").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			turn, err := web.beginTurn(context.Background(), b, p, "prompt", tc.queued)
			if tc.status != 0 {
				var state *claudeWebTurnError
				if !errors.As(err, &state) || state.status != tc.status {
					t.Fatalf("终止分类不正确：%v", err)
				}
			} else if err != nil || turn.ID != "original-turn" || turn.RequestID != "claude_web:original-turn" {
				t.Fatalf("接管或重放创建了新的轮次／账本事件：%+v %v", turn, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
