package claudeweb

import (
	"encoding/json"
	"regexp"
	"strings"
)

const missingBashMessage = "Tool 'Bash' not found"

// 修正只用于明确要求继续执行的对话。疑问、暂停或等待审批都留给正常回答。
var bashActionRequest = regexp.MustCompile(`(?i)^(?:(?:请|麻烦你)?(?:继续|接着|执行|运行|部署)|(?:please\s+)?(?:continue|proceed|run|deploy)\b)|我(?:肯定|确定|确实)(?:需要|要)(?:部署|运行|执行)`)
var bashActionDeferred = regexp.MustCompile(`(?i)[?？]|暂停|稍等|暂缓|停止|先停|先别|先不|先问|不要|不能|不许|无需|不用|别再|别继续|别动|等我|审批|批准|授权后|确认后|同意后|等.{0,12}(?:同意|授权|确认)|为什么|怎么回事|什么意思|回顾|复述|解释|上次|之前|历史|\b(?:pause|stop|wait|hold|approval|confirm|don't|do not|why|explain|previous|history)\b`)

// 两种明确的当前归因：直接声称刚才的调用报错，或先说本机断开再给出本轮原样报错。
var currentBashReport = regexp.MustCompile(`^(?:(?:这次|本轮|刚才)\s*(?:调用|执行)?\s*(?:Bash)?\s*(?:时)?(?:工具)?(?:提示|返回|报错)(?:如下)?|(?:这次|本轮|刚才|现在)[，, ]*(?:本机工具|本机命令行|本地命令行|本地 Bash 工具|Bash 工具)(?:确实|又|已经)?(?:断开了|断了|不可用了)[。！!，,]\s*(?:我刚才[^。！？\n]{0,80}[，,]\s*)?(?:原样报错|返回的错误))[：:]\s*$`)

// misattributesBashFailure 判断候选正文开头是否明确宣称本地工具在当前调用中断开或缺失。
func misattributesBashFailure(prefix string) bool {
	claim, _, found := strings.Cut(prefix, missingBashMessage+".")
	if !found {
		return false
	}
	// 独立英文引用、代码围栏及历史说明本身都不构成本轮误报。
	claim = strings.TrimSpace(claim)
	claim = strings.TrimSpace(strings.TrimSuffix(claim, "```"))
	return currentBashReport.MatchString(strings.TrimPrefix(claim, "**"))
}

// bashAllowedByChoice 检查本轮工具选择是否允许 Bash。未知形态无法确认，保持原有交付。
func bashAllowedByChoice(choice json.RawMessage) bool {
	if len(choice) == 0 {
		return true
	}
	var selection struct {
		Type string
		Name string
	}
	if json.Unmarshal(choice, &selection) != nil {
		if json.Unmarshal(choice, &selection.Type) != nil {
			return false
		}
	}
	switch selection.Type {
	case "auto", "any", "required":
		return selection.Name == ""
	case "tool":
		return selection.Name == "Bash"
	}
	return false
}

// 命令扫描目录时可能夹带 Permission denied。只排除明确的命令终止、工具或权限错误。
var bashResultFailure = regexp.MustCompile(`(?im)^\s*(?:exit (?:code|status)[: ]+[1-9][0-9]*\b|permission denied(?:[.!]|$)|(?:error:\s*)?(?:user (?:denied|rejected)|permission (?:to use|request (?:was )?denied)|approval required)\b|(?:bash|sh):[^\n]*: (?:permission denied|command not found)\s*$)`)

// bashReceiptEvidence 从最近一次真实用户请求核对成功的 Bash 回执条数。缺少证据时返回零。
func bashReceiptEvidence(messages []Message, tools []map[string]any, choice json.RawMessage) int {
	if len(messages) == 0 || messages[len(messages)-1].Role != "tool" || !bashAllowedByChoice(choice) {
		return 0
	}
	declared := false
	for _, tool := range tools {
		if tool["name"] == "Bash" {
			declared = true
			break
		}
	}
	if !declared {
		return 0
	}
	start := len(messages) - 1
	for start >= 0 && messages[start].Role != "user" {
		start--
	}
	if start < 0 || !bashActionRequest.MatchString(strings.TrimSpace(messages[start].Content)) || bashActionDeferred.MatchString(messages[start].Content) {
		return 0
	}
	// 仅允许本轮的 Bash 调用与回执。若用户文字和回执混合，归一化后回执先于本轮调用，自然退出。
	pending := make(map[string]bool)
	confirmed := 0
	for _, message := range messages[start+1:] {
		switch message.Role {
		case "assistant":
			if len(message.ToolCalls) == 0 {
				return 0
			}
			for _, call := range message.ToolCalls {
				if _, used := pending[call.ID]; used || call.ID == "" || call.Name != "Bash" {
					return 0
				}
				pending[call.ID] = true
			}
		case "tool":
			receipt := message.receipt
			if receipt == nil || !pending[message.ToolCallID] || receipt.CallID != message.ToolCallID || receipt.Name != "Bash" || receipt.IsError == nil || *receipt.IsError {
				return 0
			}
			if strings.Contains(message.Content, missingBashMessage) || bashResultFailure.MatchString(message.Content) {
				return 0
			}
			pending[message.ToolCallID] = false
			confirmed++
		default:
			return 0
		}
	}
	if confirmed == 0 || confirmed != len(pending) {
		return 0
	}
	// 历史中同名 ID 的旧调用或回执会破坏当前匹配的唯一性，即使旧回执本身是成功的。
	hadOldError := false
	for _, message := range messages[:start] {
		if _, reused := pending[message.ToolCallID]; reused {
			return 0
		}
		for _, call := range message.ToolCalls {
			if _, reused := pending[call.ID]; reused {
				return 0
			}
		}
		if message.Role == "assistant" && strings.Contains(message.Content, missingBashMessage) {
			hadOldError = true
		}
	}
	if !hadOldError {
		return 0
	}
	return confirmed
}
