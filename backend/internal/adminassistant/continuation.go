package adminassistant

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
)

// 审批和补问都会归还执行槽。续跑从本站已落库回执恢复调用对，而不是伪造新的用户指令或再次执行。
func (r *Runtime) restoreTools(ctx context.Context, l lease, req *roundRequest, budget int) ([]transcriptLine, error) {
	if l.generation <= 1 || l.cfg.Permission == "chat" {
		return nil, nil
	}
	rows, err := r.store.db.QueryContext(ctx, `SELECT receipt FROM tool_receipts
		WHERE task=? AND json_extract(receipt,'$.agent')=? ORDER BY rowid DESC LIMIT 32`, l.task, l.agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recent []toolEvent
	for rows.Next() {
		var data []byte
		var event toolEvent
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &event) != nil || event.Actor != l.session.UserID || event.TaskID != l.task || event.Agent != l.agent {
			return nil, ErrConflict
		}
		recent = append(recent, event)
		budget -= len(data)
		if budget < 0 {
			break
		}
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// 先关闭单连接 SQLite 的游标再校验 IM；不能沿用上轮的工具令牌或已收回的权限。
	var extra []transcriptLine
	var candidates []string
	slices.Reverse(recent)
	for _, event := range recent {
		switch event.Name {
		case "ask_admin", "handoff":
			// 补问与交接已按原文写入当前任务，不把旧的“等待回复”再当作新指令。
			continue
		case "tool_search":
			var found struct {
				Tools []string `json:"tools"`
			}
			if json.Unmarshal(event.Result, &found) == nil {
				candidates = found.Tools
			}
		case "team_status", "assistant_memory_append":
			if l.session.binding != "" {
				continue
			}
		default:
			spec, ok := agenttools.Find(event.Name)
			if !ok || !r.available(spec, l.cfg.Permission) || !r.imCanUse(ctx, spec, l) {
				continue
			}
		}
		args, _ := event.Params.(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		call := &toolCall{ID: "call_" + strings.TrimPrefix(event.Invocation, "call_"), Name: event.Name, Arguments: args}
		value := string(event.Result)
		if isTicketVisual(event.Name) {
			value = `{"ok":true,"result":"图片已由隔离模型分析，识图正文将单独展示给管理员。不要重复识图或猜测图片内容。"}`
		} else if event.Operation != "" {
			// 只送脱敏后的业务结果；工单原文和图片分析不进入具有工具权限的上下文。
			var data any
			if json.Unmarshal(event.Result, &data) != nil {
				return nil, ErrConflict
			}
			stripPrivateFields(data)
			raw, err := json.Marshal(map[string]any{"ok": event.Success, "result": data})
			if err != nil {
				return nil, err
			}
			value = string(raw)
		}
		extra = append(extra, transcriptLine{Role: "assistant", Call: call}, transcriptLine{Role: "tool", Call: call, Text: value})
	}
	for _, name := range candidates {
		if name == executableTools[0] || name == executableTools[1] {
			continue
		}
		if spec, ok := agenttools.Find(name); ok && r.available(spec, l.cfg.Permission) && r.imCanUse(ctx, spec, l) {
			req.Tools = append(req.Tools, l.discovery(spec))
		}
	}
	return extra, nil
}

func stripPrivateFields(v any) {
	switch x := v.(type) {
	case []any:
		for _, row := range x {
			stripPrivateFields(row)
		}
	case map[string]any:
		for key, value := range x {
			switch key {
			case "email", "user_email", "excerpt", "subject", "analysis":
				delete(x, key)
			default:
				stripPrivateFields(value)
			}
		}
	}
}
