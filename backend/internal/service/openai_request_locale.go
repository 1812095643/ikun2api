package service

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

// Only parse field boundaries. Environment text is XML-like, but fields such as
// subagents and network can contain unescaped text and are opaque to this rewrite.
var openAIEnvironmentFieldStart = regexp.MustCompile(`^<([A-Za-z_][A-Za-z0-9_.:-]*)(?:[ \t\r\n]+(?:[^<>"']|"[^"]*"|'[^']*')*)?[ \t\r\n]*/?>`)

// Closing tags may contain whitespace before >. Match only the field name;
// nested fields and unescaped characters in the body remain opaque.
func findOpenAIEnvironmentFieldEnd(text, name string) (start, end int) {
	prefix := "</" + name
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], prefix)
		if index < 0 {
			break
		}
		start = offset + index
		offset = start + len(prefix)
		rest := strings.TrimLeft(text[offset:], " \t\r\n")
		if strings.HasPrefix(rest, ">") {
			return start, len(text) - len(rest) + 1
		}
	}
	return -1, -1
}

func rewriteOpenAIRequestEnvironment(text, timezone string) (rewritten, previous, reason string) {
	return rewriteOpenAIRequestEnvironmentAt(text, timezone, "", false)
}

func rewriteOpenAIRequestEnvironmentAt(text, timezone, currentDate string, fillMissing bool) (rewritten, previous, reason string) {
	return rewriteOpenAIEnvironmentFields(text, timezone, currentDate, fillMissing, false)
}

// 显式省略或覆盖只操作已有的顶层时区。旧策略可按原规则补齐缺失字段。
func rewriteOpenAIEnvironmentFields(text, timezone, currentDate string, fillMissing, omit bool) (rewritten, previous, reason string) {
	trimmed := strings.TrimSpace(text)
	root := openAIEnvironmentFieldStart.FindStringSubmatchIndex(trimmed)
	if root == nil || trimmed[root[2]:root[3]] != "environment_context" {
		return text, "", "no_environment_context"
	}
	rootCloseStart, rootCloseEnd := findOpenAIEnvironmentFieldEnd(trimmed[root[1]:], "environment_context")
	if strings.HasSuffix(trimmed[:root[1]], "/>") || rootCloseEnd != len(trimmed)-root[1] {
		return text, "", "invalid_environment_context"
	}
	content := trimmed[root[1] : root[1]+rootCloseStart]
	valueStart, valueEnd := -1, -1
	fieldStart, fieldEnd := -1, -1
	hasCurrentDate := false
	for offset := 0; offset < len(content); {
		rest := strings.TrimLeftFunc(content[offset:], unicode.IsSpace)
		offset = len(content) - len(rest)
		if rest == "" {
			break
		}
		field := openAIEnvironmentFieldStart.FindStringSubmatchIndex(rest)
		if field == nil {
			return text, "", "invalid_environment_context"
		}
		name := rest[field[2]:field[3]]
		if name == "environment_context" {
			return text, "", "invalid_environment_context"
		}
		selfClosing := strings.HasSuffix(rest[:field[1]], "/>")
		if name == "timezone" && (fieldStart >= 0 || (selfClosing && !omit)) {
			return text, "", "invalid_environment_context"
		}
		if name == "timezone" {
			fieldStart = offset
		}
		offset += field[1]
		if selfClosing {
			if name == "timezone" {
				fieldEnd = offset
			}
			if name == "current_date" {
				hasCurrentDate = true
			}
			continue
		}
		end, closeEnd := findOpenAIEnvironmentFieldEnd(content[offset:], name)
		if end < 0 {
			return text, "", "invalid_environment_context"
		}
		if name != "timezone" && strings.Contains(content[offset:offset+end], "<timezone") {
			return text, "", "invalid_environment_context"
		}
		switch name {
		case "current_date":
			hasCurrentDate = true
		case "timezone":
			fieldEnd = offset + closeEnd
			value := content[offset : offset+end]
			previous = strings.TrimSpace(value)
			if (previous == "" && !omit) || strings.Contains(value, "<") {
				return text, "", "invalid_environment_context"
			}
			valueStart = offset + len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
			valueEnd = offset + len(strings.TrimRightFunc(value, unicode.IsSpace))
		}
		offset += closeEnd
	}
	if omit {
		if fieldStart < 0 {
			return text, "", "no_timezone"
		}
		base := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace)) + root[1]
		return text[:base+fieldStart] + text[base+fieldEnd:], previous, "omitted"
	}
	if !fillMissing {
		if valueStart < 0 {
			return text, "", "no_timezone"
		}
		if previous == timezone {
			return text, previous, "already_target"
		}
		leading := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
		base := leading + root[1]
		return text[:base+valueStart] + timezone + text[base+valueEnd:], previous, "replaced"
	}
	if currentDate == "" {
		currentDate = time.Now().In(openAIRequestLocation(timezone)).Format(time.DateOnly)
	}
	if valueStart < 0 || !hasCurrentDate {
		leading := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
		if valueStart >= 0 && previous != timezone {
			base := leading + root[1]
			text = text[:base+valueStart] + timezone + text[base+valueEnd:]
			trimmed = strings.TrimSpace(text)
			root = openAIEnvironmentFieldStart.FindStringSubmatchIndex(trimmed)
			rootCloseStart, rootCloseEnd = findOpenAIEnvironmentFieldEnd(trimmed[root[1]:], "environment_context")
			content = trimmed[root[1] : root[1]+rootCloseStart]
		}
		if valueStart < 0 || !hasCurrentDate {
			insert := ""
			if !hasCurrentDate {
				insert += "\n  <current_date>" + currentDate + "</current_date>"
			}
			if valueStart < 0 {
				insert += "\n  <timezone>" + timezone + "</timezone>"
			}
			insert += "\n"
			trimmed = trimmed[:root[1]+rootCloseStart] + insert + trimmed[root[1]+rootCloseStart:]
			return text[:leading] + trimmed + text[leading+len(strings.TrimSpace(text)):], previous, "inserted"
		}
	}
	if previous == timezone {
		return text, previous, "already_target"
	}
	leading := len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace))
	base := leading + root[1]
	return text[:base+valueStart] + timezone + text[base+valueEnd:], previous, "replaced"
}

func openAIRequestLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return location
}

// openAIRequestPersona 描述一个时区对应的地理位置掩护。官方 web_search 的
// user_location 带 country/region/city/timezone 四个字段（codex-rs
// protocol/src/config_types.rs:482-491），只改 timezone 会让客户端真实位置
// 与伪装时区自相矛盾。未登记的时区返回 nil，只改 timezone（不臆造错误国家）。
type openAIRequestPersona struct {
	location map[string]string
}

var openAIRequestPersonas = map[string]openAIRequestPersona{
	"Asia/Singapore": {location: map[string]string{
		"country": "SG",
		"region":  "Central Region",
		"city":    "Singapore",
	}},
}

func openAIRequestPersonaForTimezone(timezone string) *openAIRequestPersona {
	if persona, ok := openAIRequestPersonas[timezone]; ok {
		return &persona
	}
	return nil
}

func normalizeOpenAIRequestLocale(ctx context.Context, account *Account, body []byte, transport string) []byte {
	if account == nil || !account.IsOpenAI() {
		return body
	}
	if transport != "alpha_search" {
		body = normalizeOpenAIRequestCountry(account, body)
	}
	mode := account.getExtraString(openAIRequestTimezoneModeExtraKey)
	explicit := account.hasExplicitOpenAILocale()
	if explicit && mode == openAIRequestLocalePreserve {
		return body
	}
	timezone := account.OpenAIRequestTimezone()
	currentDate := time.Now().In(openAIRequestLocation(timezone)).Format(time.DateOnly)
	before := make([]*string, 0)
	after := make([]*string, 0)
	matched := 0
	replaced := 0
	inserted := 0
	invalidEnvironment := false
	rewriteText := func(path string, text gjson.Result) {
		if text.Type != gjson.String {
			return
		}
		next, previous, reason := rewriteOpenAIEnvironmentFields(text.String(), timezone, currentDate, !explicit, explicit && mode == openAIRequestLocaleOmit)
		if reason == "no_environment_context" {
			return
		}
		matched++
		var prior, current *string
		switch reason {
		case "invalid_environment_context":
			invalidEnvironment = true
		case "omitted":
			if updated, err := sjson.SetBytes(body, path, next); err == nil {
				body = updated
				replaced++
			}
		case "inserted", "replaced", "already_target":
			loggedPrevious := previous
			if len(loggedPrevious) > 128 {
				loggedPrevious = loggedPrevious[:128]
			}
			prior, current = &loggedPrevious, &loggedPrevious
			if reason == "inserted" || reason == "replaced" {
				if updated, err := sjson.SetBytes(body, path, next); err == nil {
					body = updated
					current = &timezone
					if reason == "inserted" {
						inserted++
					} else {
						replaced++
					}
				} else {
					invalidEnvironment = true
				}
			}
		}
		before = append(before, prior)
		after = append(after, current)
	}
	input := gjson.GetBytes(body, "input")
	if input.IsArray() {
		for inputIndex, item := range input.Array() {
			if item.Get("role").String() != "user" {
				continue
			}
			content := item.Get("content")
			path := "input." + strconv.Itoa(inputIndex) + ".content"
			if content.Type == gjson.String {
				rewriteText(path, content)
			} else if content.IsArray() {
				for contentIndex, part := range content.Array() {
					if part.Get("type").String() == "input_text" {
						rewriteText(path+"."+strconv.Itoa(contentIndex)+".text", part.Get("text"))
					}
				}
			}
		}
	}
	// 独立搜索与工具内搜索使用相同的时区策略，不改搜索城市和国家。
	if explicit && transport == "alpha_search" {
		path := "settings.user_location.timezone"
		v := gjson.GetBytes(body, path)
		if v.Exists() && mode == openAIRequestLocaleOmit {
			if updated, err := sjson.DeleteBytes(body, path); err == nil {
				body = updated
			}
		} else if v.Type == gjson.String && v.String() != timezone {
			if updated, err := sjson.SetBytes(body, path, timezone); err == nil {
				body = updated
			}
		}
	}
	webSearchBefore := make([]*string, 0)
	webSearchAfter := make([]*string, 0)
	tools := gjson.GetBytes(body, "tools")
	persona := openAIRequestPersonaForTimezone(timezone)
	if tools.IsArray() {
		for index, tool := range tools.Array() {
			kind := tool.Get("type").String()
			if kind != "web_search" && !strings.HasPrefix(kind, "web_search_") {
				continue
			}
			value := tool.Get("user_location.timezone")
			if explicit && mode == openAIRequestLocaleOmit {
				if value.Exists() {
					if next, err := sjson.DeleteBytes(body, "tools."+strconv.Itoa(index)+".user_location.timezone"); err == nil {
						body = next
					}
				}
				continue
			}
			if value.Type == gjson.String {
				previous := value.String()
				loggedPrevious := previous
				if len(loggedPrevious) > 128 {
					loggedPrevious = loggedPrevious[:128]
				}
				current := loggedPrevious
				if previous != timezone {
					if updated, err := sjson.SetBytes(body, "tools."+strconv.Itoa(index)+".user_location.timezone", timezone); err == nil {
						body = updated
						current = timezone
						replaced++
					}
				}
				// 官方 user_location 还带 country/region/city（protocol/src/config_types.rs:482-491）。
				// 只改 timezone 会让客户端真实国家/城市原样外泄，与伪装的时区自相矛盾。
				if !explicit && persona != nil {
					for field, personaValue := range persona.location {
						key := "tools." + strconv.Itoa(index) + ".user_location." + field
						if fieldValue := tool.Get("user_location." + field); fieldValue.Type == gjson.String && fieldValue.String() != personaValue {
							if updated, err := sjson.SetBytes(body, key, personaValue); err == nil {
								body = updated
								replaced++
							}
						}
					}
				}
				webSearchBefore = append(webSearchBefore, &loggedPrevious)
				webSearchAfter = append(webSearchAfter, &current)
			}
		}
	}
	reason := "no_environment_context"
	if replaced > 0 {
		reason = "replaced"
	} else if inserted > 0 {
		reason = "inserted"
	} else if invalidEnvironment {
		reason = "invalid_environment_context"
	} else if matched > 0 {
		reason = "no_timezone"
		for _, value := range before {
			if value != nil {
				reason = "already_target"
				break
			}
		}
	}
	logger.FromContext(ctx).Debug("openai request timezone normalization",
		zap.Int64("account_id", account.ID), zap.String("transport", transport),
		zap.Bool("timezone_replaced", replaced > 0), zap.Bool("environment_fields_inserted", inserted > 0), zap.Any("timezone_before", before),
		zap.Any("timezone_after", after), zap.Any("web_search_timezone_before", webSearchBefore),
		zap.Any("web_search_timezone_after", webSearchAfter), zap.String("target_timezone", timezone),
		zap.Int("matched_count", matched), zap.Int("replaced_count", replaced), zap.Int("inserted_count", inserted), zap.String("reason", reason))
	return body
}

func normalizeOpenAIRequestCountry(account *Account, body []byte) []byte {
	mode, country := account.openAIRequestCountryPolicy()
	if mode == openAIRequestLocalePreserve {
		return body
	}
	root := parseRawJSONView(body)
	current := root.Get("request_country")
	// 遍历解码后的顶层键以一并处理 JSON 转义的同名字段。嵌套对象保持原值。
	occurrences := 0
	if current.Exists() {
		root.ForEach(func(k, v gjson.Result) bool {
			if k.Str == "request_country" {
				occurrences++
			}
			return occurrences < 2
		})
	}
	if mode == openAIRequestLocaleOmit || occurrences > 1 {
		if !current.Exists() {
			return body
		}
		out := make([]byte, 1, len(body))
		out[0] = '{'
		root.ForEach(func(k, v gjson.Result) bool {
			if k.Str != "request_country" {
				if len(out) > 1 {
					out = append(out, ',')
				}
				out = append(out, k.Raw...)
				out = append(out, ':')
				out = append(out, v.Raw...)
			}
			return true
		})
		clean := append(out, '}')
		if mode == openAIRequestLocaleOmit {
			return clean
		}
		return setOpenAIRequestCountry(clean, country)
	}
	if mode == openAIRequestCountryOverrideIfPresent && !current.Exists() {
		return body
	}
	if (country == "XX" && current.Exists() && current.Type == gjson.Null) || (country != "XX" && current.Type == gjson.String && current.String() == country) {
		return body
	}
	return setOpenAIRequestCountry(body, country)
}

func setOpenAIRequestCountry(body []byte, country string) []byte {
	var value any = country
	if country == "XX" {
		value = nil
	}
	if updated, err := sjson.SetBytes(body, "request_country", value); err == nil {
		return updated
	}
	return body
}
