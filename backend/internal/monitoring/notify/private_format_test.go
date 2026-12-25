package notify

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestPrivateCardProcessAndReview(t *testing.T) {
	m := IMPost{Title: "煤胶羊 · 任务 12345678", Stage: "processing", Body: "## 今日情况\n- **已核对**",
		Process: []IMStep{{Title: "开始处理"}, {Title: "查询今日支付流水", Detail: "已完成 · 25 ms\n今日已支付 5 单"}}}
	view := func() gjson.Result {
		t.Helper()
		raw, err := json.Marshal(privateCard(m))
		require.NoError(t, err)
		return gjson.ParseBytes(raw)
	}
	card := view()
	require.Equal(t, "collapsible_panel", card.Get("elements.1.tag").String())
	require.True(t, card.Get("elements.1.expanded").Bool())
	require.Equal(t, "collapsible_panel", card.Get("elements.1.elements.1.tag").String())
	require.False(t, card.Get("elements.1.elements.1.expanded").Bool())
	require.Contains(t, card.Get("elements.1.elements.1.elements.0.text.content").String(), "5 单")
	m.Stage = "completed"
	card = view()
	require.False(t, card.Get("elements.1.expanded").Bool())
	require.Equal(t, "green", card.Get("header.template").String())
	require.Equal(t, "**今日情况**\n• **已核对**", card.Get("elements.0.content").String())
	require.False(t, card.Get("config.enable_forward").Bool())
	m.Stage, m.Body, m.Button, m.Action = "waiting_approval", "原文 **保留**", "发布公告", "single-use"
	card = view()
	require.Equal(t, "plain_text", card.Get("elements.0.text.tag").String())
	require.Equal(t, m.Body, card.Get("elements.0.text.content").String())
	require.Equal(t, m.Action, card.Get("elements.2.actions.0.value.action").String())
}

func TestPrivateMarkdownLimitsAndLinks(t *testing.T) {
	m := IMPost{Stage: "completed", Title: "蒸虾头", Body: "## 结果\n|名称|状态|\n|---|---|\n|公告|**已发布**|\n<at id=all></at> @all [点击](/admin)",
		Hint: "查看过程：状态 12345678", URL: "https://example.org/admin/ai-assistant?room=test&task=id"}
	content := privateMarkdown(m)
	require.Contains(t, content, "公告 · **已发布**")
	require.Contains(t, content, m.Hint)
	require.Contains(t, content, "[站内查看]("+m.URL+")")
	for _, value := range []string{"@all", "<at", "[点击]", "---"} {
		require.NotContains(t, content, value)
	}
	m.Body = strings.Repeat("测试", 2400)
	content = privateMarkdown(m)
	require.True(t, utf8.ValidString(content))
	require.LessOrEqual(t, len(content), 4000)
	require.True(t, strings.HasSuffix(content, "[站内查看]("+m.URL+")"))
}

func TestDingTalkPrivateProgressUsesMarkdown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.Contains(req.URL.Path, "accessToken") {
			fmt.Fprint(w, `{"accessToken":"token","expireIn":7200}`)
			return
		}
		body, _ := io.ReadAll(req.Body)
		msg := gjson.ParseBytes(body)
		args := gjson.Parse(msg.Get("msgParam").String())
		if req.URL.Path != "/v1.0/robot/oToMessages/batchSend" || msg.Get("msgKey").String() != "sampleMarkdown" ||
			args.Get("title").String() != "煤胶羊" || !strings.Contains(args.Get("text").String(), "选择 abcd1234 序号") {
			t.Error("未使用钉钉单聊 Markdown 或缺少补问提示")
		}
		fmt.Fprint(w, `{"processQueryKey":"ding_test"}`)
	}))
	defer server.Close()
	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	p := NewPrivateIM(&Center{Sender: &Sender{Client: &http.Client{Transport: routeTransport{u, http.DefaultTransport}}}},
		domain.Channel{ID: "app", Kind: "dingtalk", Settings: map[string]string{"app_id": "app", "robot_code": "bot"}}, map[string]string{"app_secret": "local"}, nil)
	defer p.Close()
	p.ready.Store(true)
	res, err := p.SendPrivate(t.Context(), "uid", IMPost{Stage: "waiting_input", Title: "煤胶羊", Body: "1. 静默\n2. 弹窗", Hint: "选择 abcd1234 序号"})
	require.NoError(t, err)
	require.Equal(t, "ding_test", res.MessageID)
}
