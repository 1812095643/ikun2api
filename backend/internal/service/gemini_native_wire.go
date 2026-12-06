package service

import (
	"context"
	"io"
	"strings"
	"time"
)

const geminiKeepalive = "data: {}\n\n"

// Gemini 的部分官方 SDK 要求每个帧直接以 data 开始，不能收到 SSE 注释和空白帧。
type geminiNativeWire struct {
	writer    io.Writer
	flush     func()
	writeErr  error
	terminal  bool
	plainJSON bool
	eventName string
}

func (w *geminiNativeWire) write(value string) {
	if w.writeErr == nil {
		_, w.writeErr = io.WriteString(w.writer, value)
		if w.writeErr == nil {
			w.flush()
		}
	}
}

func (w *geminiNativeWire) ping() {
	if !w.terminal && !w.plainJSON && w.eventName == "" {
		w.write(geminiKeepalive)
	}
}

func (w *geminiNativeWire) data(raw []byte) {
	event := ""
	if w.eventName == "error" {
		event = "event: error\n"
	}
	w.write(event + "data: " + string(raw) + "\n\n")
}

func (w *geminiNativeWire) line(line string, sawData bool, fallback *geminiSSEFallbackBody) (string, bool) {
	rawLine := line
	line = strings.TrimRight(line, "\r\n")
	if w.plainJSON || (!sawData && (strings.HasPrefix(strings.TrimSpace(line), "{") || strings.HasPrefix(strings.TrimSpace(line), "["))) {
		w.plainJSON = true
		fallback.AddLine(line)
		w.write(rawLine)
		return "", false
	}
	switch {
	case line == "":
		w.eventName = ""
	case strings.HasPrefix(line, ":"):
		w.ping()
	case strings.HasPrefix(line, "event:"):
		w.eventName = strings.TrimSpace(line[len("event:"):])
	case strings.HasPrefix(line, "data:"):
		payload := strings.TrimSpace(line[len("data:"):])
		if payload == "[DONE]" {
			w.terminal = true
			w.write("data: [DONE]\n\n")
		} else if payload != "" {
			return payload, true
		}
	case strings.HasPrefix(line, "id:"), strings.HasPrefix(line, "retry:"):
	default:
		if !sawData {
			fallback.AddLine(line)
		}
	}
	return "", false
}

func isGeminiObjectKeepalive(raw []byte) bool {
	s := strings.TrimSpace(string(raw))
	return len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' && strings.TrimSpace(s[1:len(s)-1]) == ""
}

func mergeGeminiStreamUsage(current, next *ClaudeUsage, outputPresent bool) *ClaudeUsage {
	if !outputPresent && current.OutputTokens > 0 && next.OutputTokens == 0 {
		next.OutputTokens = current.OutputTokens
	}
	return next
}

func geminiNativeReadWithKeepalive(ctx context.Context, body io.ReadCloser, read func() (string, error), interval time.Duration, ping func()) (func() (string, error), func()) {
	type item struct {
		line string
		err  error
	}
	items := make(chan item)
	done := make(chan struct{})
	timer := time.NewTimer(interval)
	go func() {
		for {
			line, err := read()
			select {
			case items <- item{line, err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	next := func() (string, error) {
		for {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case result := <-items:
				timer.Reset(interval)
				return result.line, result.err
			case <-timer.C:
				ping()
				timer.Reset(interval)
			}
		}
	}
	return next, func() {
		timer.Stop()
		close(done)
		_ = body.Close()
	}
}
