package service

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const claudeRequestTimezoneModeKey = "claude_request_timezone_mode"
const claudeRequestTimezoneKey = "claude_request_timezone"

// 仅处理与指定时钟工具配对的结果，不改写普通文本或其他工具返回的时区。
var claudeClockTool = regexp.MustCompile(`^(?:mcp__claude_ai__|mcp__claude-device__)?(?:current_time|user_time_v0|user_time_v1)$`)

func normalizeClaudeRequestTimezone(ctx context.Context, c *gin.Context, account *Account, body []byte) []byte {
	if account == nil || account.Platform != PlatformAnthropic {
		return body
	}
	account = resolveAccountRequestLocale(ctx, account)
	mode := account.getExtraString(claudeRequestTimezoneModeKey)
	if mode != "override" && mode != "omit" {
		return body
	}
	var location *time.Location
	if mode == "override" {
		var err error
		location, err = time.LoadLocation(account.getExtraString(claudeRequestTimezoneKey))
		if err != nil {
			return body
		}
	}
	rewriteTiming := func(path string, timing gjson.Result) {
		if timing.Get("type").String() != "now" {
			return
		}
		if mode == "omit" {
			body, _ = sjson.DeleteBytes(body, path)
			return
		}
		if stamp, err := time.Parse(time.RFC3339Nano, timing.Get("now").String()); err == nil {
			body, _ = sjson.SetBytes(body, path+".now", stamp.In(location).Format(time.RFC3339Nano))
		}
	}
	rewriteTiming("output_config.timing", gjson.GetBytes(body, "output_config.timing"))
	var originalNames map[string]string
	if c != nil {
		if rw := toolNameRewriteFromContext(c); rw != nil {
			originalNames = rw.Reverse
		}
	}
	calls := make(map[string]bool)
	for mi, message := range gjson.GetBytes(body, "messages").Array() {
		messagePath := "messages." + strconv.Itoa(mi)
		// 直接从当前消息取值，避免每一轮都从长对话开头扫描。
		rewriteTiming(messagePath+".output_config.timing", message.Get("output_config.timing"))
		for bi, block := range message.Get("content").Array() {
			if message.Get("role").String() == "assistant" && block.Get("type").String() == "tool_use" {
				// 历史调用中的名称可能已在 OAuth 适配阶段改写，只用原名识别，不改变转发的工具名。
				name := block.Get("name").String()
				if original, ok := originalNames[name]; ok {
					name = original
				}
				if id := block.Get("id").String(); id != "" {
					calls[id] = claudeClockTool.MatchString(name)
				}
				continue
			}
			if message.Get("role").String() != "user" || block.Get("type").String() != "tool_result" || !calls[block.Get("tool_use_id").String()] {
				continue
			}
			path := messagePath + ".content." + strconv.Itoa(bi) + ".content"
			rewrite := func(path string, text gjson.Result) {
				if text.Type != gjson.String || !gjson.Valid(text.Str) {
					return
				}
				clock := gjson.Parse(text.Str)
				zone := clock.Get("time_zone")
				if zone.Type != gjson.String || zone.Str == "unavailable" {
					return
				}
				next := text.Str
				if mode == "omit" {
					next, _ = sjson.Set(next, "time_zone", "unavailable")
					if clock.Get("current_time").Exists() {
						next, _ = sjson.Set(next, "current_time", "unavailable")
					}
				} else {
					// 保留原始时间点；无法解析时不猜测、不替换为当前时间。
					stamp, err := time.Parse(time.RFC3339Nano, clock.Get("current_time").String())
					if err != nil {
						return
					}
					local := stamp.In(location)
					next, _ = sjson.Set(next, "time_zone", location.String())
					next, _ = sjson.Set(next, "current_time", local.Format(time.RFC3339Nano))
					if clock.Get("current_date").Exists() {
						next, _ = sjson.Set(next, "current_date", local.Format("2006-01-02"))
					}
				}
				body, _ = sjson.SetBytes(body, path, next)
			}
			content := block.Get("content")
			if content.Type == gjson.String {
				rewrite(path, content)
			} else {
				for i, part := range content.Array() {
					if part.Get("type").String() == "text" {
						rewrite(path+"."+strconv.Itoa(i)+".text", part.Get("text"))
					}
				}
			}
		}
	}
	return body
}
