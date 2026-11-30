package claudeweb

import (
	"encoding/json"
	"testing"
)

// TestBashReceiptEvidence 用通用部署请求逐项验证触发纠正所需的证据。
func TestBashReceiptEvidence(t *testing.T) {
	const request = "需要我配合的地方请告诉我，我肯定要部署到测试环境。"
	reported := false
	history := Message{Role: "assistant", Content: "之前命令未执行，原样报错：Tool 'Bash' not found. Did you mean: bash_tool?"}
	tools := []map[string]any{{"name": "Bash"}}
	invoke := func(id string) Message {
		return Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id, Name: "Bash", Arguments: `{"command":"ls"}`}}}
	}
	receipt := func(id string) Message {
		return Message{Role: "tool", Content: "find: /private/locked: Permission denied\n/tmp/test", ToolCallID: id, receipt: &anthropicReceipt{CallID: id, Name: "Bash", IsError: &reported}}
	}
	for _, tc := range []struct {
		name   string
		user   string
		choice json.RawMessage
		adjust func([]Message) []Message
		want   int
	}{
		{name: "已回传两次并包含目录权限提示", user: request, want: 2},
		{name: "允许特定工具", user: "继续", choice: json.RawMessage(`{"type":"tool","name":"Bash"}`), want: 2},
		{name: "本轮禁止工具", user: request, choice: json.RawMessage(`{"type":"none"}`)},
		{name: "限定其他工具", user: request, choice: json.RawMessage(`{"type":"tool","name":"Read"}`)},
		{name: "问过去的工具问题", user: "继续解释上次工具报错"},
		{name: "普通问答", user: "这个程序大概做什么"},
		{name: "用户暂停", user: "继续前先停一下"},
		{name: "等待批准", user: "继续，等我批准后再部署"},
		{name: "跨完整历史复用当前调用 ID", user: request, adjust: func(m []Message) []Message { return append([]Message{invoke("one")}, m...) }},
		{name: "历史并非助手报告", user: request, adjust: func(m []Message) []Message { m[0].Role = "tool"; return m }},
		{name: "没有旧报错", user: request, adjust: func(m []Message) []Message { m[0].Content = "上次命令已完成"; return m }},
		{name: "重复回执", user: request, adjust: func(m []Message) []Message { return append(m, receipt("one")) }},
		{name: "缺少一次回执", user: request, adjust: func(m []Message) []Message { return append(m[:3], m[4:]...) }},
		{name: "后续回执缺状态", user: request, adjust: func(m []Message) []Message { m[5].receipt.IsError = nil; return m }},
		{name: "显式报告错误", user: request, adjust: func(m []Message) []Message { failed := true; m[5].receipt.IsError = &failed; return m }},
		{name: "正文报告命令退出异常", user: request, adjust: func(m []Message) []Message { m[5].Content = "Exit code 2\nnot found"; return m }},
		{name: "真实客户端拒绝", user: request, adjust: func(m []Message) []Message { m[5].Content = "Permission denied"; return m }},
		{name: "本轮确实报告工具缺失", user: request, adjust: func(m []Message) []Message { m[5].Content = missingBashMessage; return m }},
		{name: "其他工具的回执", user: request, adjust: func(m []Message) []Message { m[2].ToolCalls[0].Name = "Read"; m[3].receipt.Name = "Read"; return m }},
		{name: "最新消息混合文字和回执", user: request, adjust: func(m []Message) []Message { return append(m[:5], Message{Role: "user", Content: "继续"}, m[5]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msgs := []Message{history, {Role: "user", Content: tc.user}, invoke("one"), receipt("one"), invoke("two"), receipt("two")}
			if tc.adjust != nil {
				msgs = tc.adjust(msgs)
			}
			if got := bashReceiptEvidence(msgs, tools, tc.choice); got != tc.want {
				t.Fatalf("得到 %d 份回执，预期 %d", got, tc.want)
			}
			if got := bashReceiptEvidence(msgs, nil, tc.choice); got != 0 {
				t.Fatal("工具撤下后仍然启用了纠正")
			}
		})
	}
}

func TestMisattributesBashFailure(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"这次本机工具确实断了。我刚才发出的命令没有执行，原样报错：\n\n```\nTool 'Bash' not found. Did you mean: bash_tool?", true},
		{"这次本机工具确实断了。我刚才发出的命令没有执行。", false},
		{"本机命令行又断开了，这一步没执行成。", false},
		{"这次本机工具确实断了。是之前的情况。原样报错：Tool 'Bash' not found.", false},
		{"刚才调用 Bash 时返回：Tool 'Bash' not found.", true},
		{"Tool 'Bash' not found. Did you mean: bash_tool?", false},
		{"上次报错是：Tool 'Bash' not found. 这次已经完成。", false},
		{"如果本机命令行又断开了，请检查设置。", false},
		{"这次本机工具确实断了吗？回执表明它已运行。", false},
		{"命令已执行，部署被目标目录的 Permission denied 阻止。", false},
		{"该部署命令没有执行，仍然需要确认。", false},
		{"Bash 返回了 Tool 'Bash' not found 的日志片段。", false},
	} {
		if got := misattributesBashFailure(tc.text); got != tc.want {
			t.Errorf("输入 %q 匹配结果 %v，预期 %v", tc.text, got, tc.want)
		}
	}
}
