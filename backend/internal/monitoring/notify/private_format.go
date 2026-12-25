package notify

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 仅保留标题、强调和列表。链接由服务端添加，不把模型原文当作平台标签、图片或提及。
var privateLiteral = strings.NewReplacer(
	"<", "＜", ">", "＞", "[", "［", "]", "］", "!", "！", "*", "＊", "_", "＿", "@", "＠",
	"`", "｀", "\\", "＼", "#", "＃", "~", "～", "&", "＆",
)
var privateStrong = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
var privateTableRule = regexp.MustCompile(`^\|?[\s|:-]+\|$`)

func privateBody(m IMPost) string {
	if m.Stage == "" || m.Action != "" || m.Stage == "waiting_input" {
		return privateLiteral.Replace(m.Body)
	}
	lines := make([]string, 0)
	for _, line := range strings.Split(m.Body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") {
			if privateTableRule.MatchString(line) {
				continue
			}
			// 手机通知不依赖表格支持；列按原顺序紧凑排列。
			fields := strings.Split(strings.Trim(line, "|"), "|")
			for i := range fields {
				fields[i] = strings.TrimSpace(fields[i])
			}
			line = strings.Join(fields, " · ")
		}
		if title := strings.TrimLeft(line, "#"); title != line && strings.HasPrefix(title, " ") {
			line = "**" + strings.Trim(strings.TrimSpace(title), "*") + "**"
		} else if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			line = "• " + line[2:]
		}
		var out strings.Builder
		last := 0
		for _, match := range privateStrong.FindAllStringSubmatchIndex(line, -1) {
			out.WriteString(privateLiteral.Replace(line[last:match[0]]))
			out.WriteString("**" + privateLiteral.Replace(line[match[2]:match[3]]) + "**")
			last = match[1]
		}
		out.WriteString(privateLiteral.Replace(line[last:]))
		lines = append(lines, out.String())
	}
	return strings.Join(lines, "\n")
}

func privateMarkdown(m IMPost) string {
	title := privateLiteral.Replace(m.Title)
	if m.Stage != "" {
		title = "**" + title + "**"
	}
	content := title + "\n\n" + privateBody(m)
	if len(m.Process) > 0 {
		content += "\n\n**处理过程**"
		for i, step := range m.Process {
			content += fmt.Sprintf("\n%d. %s", i+1, privateLiteral.Replace(step.Title))
			if step.Detail != "" {
				content += " · " + privateLiteral.Replace(step.Detail)
			}
		}
	}
	content = strings.ReplaceAll(content, "\n", "  \n")
	footer := ""
	if m.Hint != "" && len(m.Hint) <= 512 {
		footer = "\n\n" + privateLiteral.Replace(m.Hint)
	}
	if m.URL != "" && len(m.URL) <= 1024 {
		footer += "\n\n[站内查看](" + m.URL + ")"
	}
	// 按 UTF-8 字节保留回复指令和站内入口，不能把一个汉字或链接截成两段。
	if len(content)+len(footer) > 4000 {
		content = content[:3900-len(footer)]
		for !utf8.ValidString(content) {
			content = content[:len(content)-1]
		}
		content += "…\n完整内容请在站内查看。"
	}
	return content + footer
}
