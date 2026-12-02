package claudeweb

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"time"
)

type usageReader struct {
	io.ReadCloser
	writer *io.PipeWriter
	done   chan struct{}
}

// CaptureAccountUsage 逐事件记录用量，原始响应字节保持不变。
func CaptureAccountUsage(body io.ReadCloser, record *UsageRecord, inputTokens int) io.ReadCloser {
	reader, writer := io.Pipe()
	stream := &usageReader{ReadCloser: body, writer: writer, done: make(chan struct{})}
	go func() {
		defer close(stream.done)
		defer reader.Close()
		decoder := newEventDecoder(reader)
		var output, thinking strings.Builder
		outputObserved, thinkingObserved := false, false
		flush := func() {
			record.OutputTokens += EstimateTokens(output.String())
			record.ThinkingTokens += EstimateTokens(thinking.String())
			output.Reset()
			thinking.Reset()
		}
		completed, failed := false, false
		for decoder.Next() {
			if len(decoder.Event().data) == 0 {
				continue
			}
			var event struct {
				Type         string        `json:"type"`
				MessageLimit *AccountUsage `json:"message_limit"`
				Message      struct {
					Model string `json:"model"`
				} `json:"message"`
				ContentBlock struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content_block"`
				Delta struct {
					Type        string `json:"type"`
					Text        string `json:"text"`
					Thinking    string `json:"thinking"`
					PartialJSON string `json:"partial_json"`
				} `json:"delta"`
			}
			if err := json.Unmarshal(decoder.Event().data, &event); err != nil {
				slog.Warn("网页用量事件解析未完成")
				failed = true
				continue
			}
			switch event.Type {
			case "message_start":
				record.Model = event.Message.Model
				record.InputTokens = inputTokens
			case "content_block_start":
				if event.ContentBlock.Type == "text" && event.ContentBlock.Text != "" {
					output.WriteString(event.ContentBlock.Text)
					outputObserved = true
					if record.FirstTokenMs == 0 {
						record.FirstTokenMs = time.Since(record.CreatedAt).Milliseconds()
					}
				}
			case "content_block_delta":
				switch event.Delta.Type {
				case "text_delta":
					output.WriteString(event.Delta.Text)
					outputObserved = outputObserved || event.Delta.Text != ""
				case "thinking_delta":
					thinking.WriteString(event.Delta.Thinking)
					thinkingObserved = thinkingObserved || event.Delta.Thinking != ""
				case "input_json_delta":
					output.WriteString(event.Delta.PartialJSON)
					outputObserved = outputObserved || event.Delta.PartialJSON != ""
				}
				if record.FirstTokenMs == 0 && output.Len()+thinking.Len() > 0 {
					record.FirstTokenMs = time.Since(record.CreatedAt).Milliseconds()
				}
			case "content_block_stop":
				flush()
			case "message_stop":
				completed = true
			case "error":
				failed = true
			}
			if event.Type == "message_limit" && event.MessageLimit != nil {
				record.Quota = event.MessageLimit
			}
		}
		if err := decoder.Err(); err != nil {
			failed = true
			slog.Warn("[账号用量] 读取失败", "email", record.Account, "err", err)
		}
		flush()
		// 短语义项向整数截断可能为零；完整非空输出只在汇总后保底一次。
		if record.OutputTokens+record.ThinkingTokens == 0 {
			if outputObserved {
				record.OutputTokens = 1
			} else if thinkingObserved {
				record.ThinkingTokens = 1
			}
		}
		record.Success = completed && !failed
		record.DurationMs = time.Since(record.CreatedAt).Milliseconds()
	}()
	return stream
}

func (stream *usageReader) Read(p []byte) (int, error) {
	n, err := stream.ReadCloser.Read(p)
	if n > 0 {
		// 采集停止时仍继续透传，不能让用量记录中断对话。
		_, _ = stream.writer.Write(p[:n])
	}
	if err != nil {
		stream.writer.CloseWithError(err)
	}
	return n, err
}

// Close 关闭底层响应，并等待采集 goroutine 结束。返回后记录字段不再被并发写入，
// 调用方可以安全读取 record（例如写入调用日志）。
func (stream *usageReader) Close() error {
	err := stream.ReadCloser.Close()
	_ = stream.writer.Close()
	stream.Wait()
	return err
}

// Wait 等待采集 goroutine 结束。必须确保底层 body 已关闭或已读到 EOF，
// 否则采集侧会阻塞在管道读取上。
func (stream *usageReader) Wait() { <-stream.done }

type eventDecoder struct {
	scanner *bufio.Scanner
	data    []byte
	err     error
}

func newEventDecoder(reader io.Reader) *eventDecoder {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	return &eventDecoder{scanner: scanner}
}
func (d *eventDecoder) Next() bool {
	for d.scanner.Scan() {
		line := d.scanner.Text()
		if strings.HasPrefix(line, "data:") {
			d.data = []byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			return true
		}
	}
	d.err = d.scanner.Err()
	return false
}
func (d *eventDecoder) Event() *eventDecoder { return d }
func (d *eventDecoder) Err() error           { return d.err }
