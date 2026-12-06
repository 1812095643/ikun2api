package apicompat

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// 转换后的上游模型名优先；只有无法识别供应商的部署 ID 才回退到客户端模型名。
func defaultAnthropicOutputLimit(target, original string) (int, bool) {
	normalize := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		for strings.HasPrefix(s, "[") {
			i := strings.IndexByte(s, ']')
			if i < 0 {
				break
			}
			s = strings.TrimSpace(s[i+1:])
		}
		if i := strings.LastIndexByte(s, '/'); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
		return s
	}
	model := normalize(target)
	if model == "" || strings.HasPrefix(model, "ep-") || strings.HasPrefix(model, "bot-") ||
		strings.Trim(model, "0123456789") == "" || (len(model) == 36 && uuid.Validate(model) == nil) {
		model = normalize(original)
	}
	if version, ok := strings.CutPrefix(model, "minimax-m"); ok {
		if i := strings.IndexAny(version, ".-_"); i >= 0 {
			version = version[:i]
		}
		if version != "" && len(version) <= 3 && strings.Trim(version, "0123456789") == "" {
			major, _ := strconv.Atoi(version)
			switch {
			case major == 2:
				return 65536, true
			case major >= 3:
				return 131072, true
			}
		}
	}
	switch {
	case strings.HasPrefix(model, "kimi-k2.8"), strings.HasPrefix(model, "kimi-k2.9"):
		return 131072, true
	case strings.HasPrefix(model, "kimi-k2"), strings.HasPrefix(model, "kimi-for-coding"),
		strings.HasPrefix(model, "kimi-thinking"), model == "kimi-latest":
		return 32768, true
	case model == "k3-256k", model == "kimi-k3-256k":
		return 32768, true
	case model == "k3", strings.HasPrefix(model, "k3.1-"), model == "k3.1":
		return 131072, true
	}
	// 只给已识别的 Kimi 旗舰型号调高默认值；未知短窗口别名仍用 8192。
	if version, ok := strings.CutPrefix(model, "kimi-k"); ok {
		if i := strings.IndexAny(version, ".-_"); i >= 0 {
			version = version[:i]
		}
		if major, err := strconv.Atoi(version); err == nil && major >= 3 && major < 100 {
			return 131072, true
		}
	}
	return 8192, false
}
