package claudeweb

// anthropicReceipt 保留客户端原始回执状态，省略状态不等于成功。
type anthropicReceipt struct {
	CallID       string `json:"call_id"`
	Name         string `json:"name,omitempty"`
	IsError      *bool  `json:"is_error,omitempty"`
	messageIndex int
}

type receiptPosition struct {
	messageIndex int
	callID       string
}

// 同一调用 ID 在不同位置重复出现时，不猜测后续回执归属。
func linkAnthropicReceipts(messages []Message) map[receiptPosition]string {
	names := make(map[string]string)
	matched := make(map[receiptPosition]string)
	for _, message := range messages {
		for _, call := range message.ToolCalls {
			if call.ID == "" {
				continue
			}
			name := call.Name
			if _, exists := names[call.ID]; exists {
				name = ""
			}
			names[call.ID] = name
		}
		if receipt := message.receipt; receipt != nil && names[receipt.CallID] != "" {
			receipt.Name = names[receipt.CallID]
			matched[receiptPosition{receipt.messageIndex, receipt.CallID}] = receipt.Name
		}
	}
	return matched
}

func messageReceipt(block map[string]any, index int) *anthropicReceipt {
	id, _ := block["tool_use_id"].(string)
	receipt := &anthropicReceipt{CallID: id, messageIndex: index}
	if reported, ok := block["is_error"].(bool); ok {
		receipt.IsError = &reported
	}
	return receipt
}
