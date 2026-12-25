package adminassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/apicompat"
)

// 仅处理固定协议，不加载脚本、插件或外部程序。只持有单轮内存管道；
// 站内鉴权、预算、白名单工具和审批仍由协调器在管道另一端执行。
func dialBuiltin(ctx context.Context) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_ = server.SetDeadline(time.Now().Add(95 * time.Second))
		input := json.NewDecoder(io.LimitReader(server, 2<<20))
		output := json.NewEncoder(server)
		var req roundRequest
		if input.Decode(&req) != nil {
			return
		}
		body, err := builtinPayload(req)
		if err != nil || output.Encode(roundResult{Kind: "request", Token: req.Token, Body: body}) != nil {
			return
		}
		reply, err := builtinReply(input, output)
		if err == nil {
			_ = output.Encode(reply)
		}
	}()
	return client, nil
}

func builtinPayload(req roundRequest) ([]byte, error) {
	payload := modelPayload{Model: req.Model, Stream: true, Output: req.Output,
		Messages: []modelMessage{{Role: "system", Content: req.Prompt}}}
	payload.StreamOptions.Usage = true
	for _, tool := range req.Tools {
		payload.Tools = append(payload.Tools, modelTool{Type: "function", Function: tool})
	}
	for _, line := range req.Messages {
		msg := modelMessage{Role: line.Role, Content: line.Text}
		if line.Call != nil {
			switch line.Role {
			case "assistant":
				args, err := json.Marshal(line.Call.Arguments)
				if err != nil {
					return nil, err
				}
				call := modelCall{ID: line.Call.ID, Type: "function"}
				call.Function.Name, call.Function.Arguments = line.Call.Name, string(args)
				msg.Calls = []modelCall{call}
			case "tool":
				msg.CallID = line.Call.ID
			default:
				return nil, ErrInput
			}
		}
		payload.Messages = append(payload.Messages, msg)
	}
	return json.Marshal(payload)
}

// 只接受站内网关的一条完整回复或一次函数调用。分片可能在任意 UTF-8 字节处断开。
func builtinReply(input *json.Decoder, output *json.Encoder) (roundResult, error) {
	var pending bytes.Buffer
	var draft, arguments strings.Builder
	var lastFlush time.Time
	var name, finish string
	var done bool
	var size int
	flush := func() error {
		if draft.Len() == 0 {
			return nil
		}
		err := output.Encode(roundResult{Kind: "delta", Text: draft.String()})
		draft.Reset()
		lastFlush = time.Now()
		return err
	}
	for {
		var frame struct {
			Data []byte `json:"data"`
			End  bool   `json:"end"`
		}
		if input.Decode(&frame) != nil {
			return roundResult{}, ErrWorker
		}
		pending.Write(frame.Data)
		for {
			n := bytes.IndexByte(pending.Bytes(), '\n')
			if n < 0 && !frame.End {
				break
			}
			if n < 0 {
				if pending.Len() == 0 {
					break
				}
				n = pending.Len()
			}
			line := bytes.TrimSpace(pending.Next(n + 1))
			if len(line) == 0 || line[0] == ':' || bytes.HasPrefix(line, []byte("event:")) {
				continue
			}
			data, ok := bytes.CutPrefix(line, []byte("data:"))
			if !ok || done {
				return roundResult{}, ErrModel
			}
			data = bytes.TrimSpace(data)
			if bytes.Equal(data, []byte("[DONE]")) {
				done = true
				continue
			}
			var chunk apicompat.ChatCompletionsChunk
			if len(data) > maxRoundBody || json.Unmarshal(data, &chunk) != nil {
				return roundResult{}, ErrModel
			}
			if len(chunk.Choices) == 0 && chunk.Usage != nil {
				continue
			}
			if len(chunk.Choices) != 1 || chunk.Choices[0].Index != 0 || finish != "" {
				return roundResult{}, ErrModel
			}
			choice := chunk.Choices[0]
			if content := choice.Delta.Content; content != nil {
				size += len(*content)
				if size > maxReply {
					return roundResult{}, ErrLarge
				}
				draft.WriteString(*content)
				if (draft.Len() >= 1024 || time.Since(lastFlush) >= 100*time.Millisecond) && flush() != nil {
					return roundResult{}, ErrWorker
				}
			}
			for _, call := range choice.Delta.ToolCalls {
				if len(choice.Delta.ToolCalls) != 1 || (call.Index != nil && *call.Index != 0) ||
					(call.Type != "" && call.Type != "function") || (name != "" && (call.Function.Name != "" || call.ID != "")) {
					return roundResult{}, ErrTool
				}
				name += call.Function.Name
				arguments.WriteString(call.Function.Arguments)
				if len(name) > 128 || arguments.Len() > maxBody {
					return roundResult{}, ErrLarge
				}
			}
			if choice.FinishReason != nil {
				finish = *choice.FinishReason
			}
		}
		if pending.Len() > maxRoundBody {
			return roundResult{}, ErrLarge
		}
		if frame.End {
			break
		}
	}
	if !done {
		return roundResult{}, ErrModel
	}
	if finish == "tool_calls" && name != "" {
		call := &toolCall{Name: name}
		if json.Unmarshal([]byte(arguments.String()), &call.Arguments) != nil || call.Arguments == nil {
			return roundResult{}, ErrTool
		}
		if err := flush(); err != nil {
			return roundResult{}, err
		}
		return roundResult{Kind: "call", Call: call}, nil
	}
	if finish != "stop" || name != "" || arguments.Len() != 0 || flush() != nil {
		return roundResult{}, ErrModel
	}
	return roundResult{Kind: "done"}, nil
}
