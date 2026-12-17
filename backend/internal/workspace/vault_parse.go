package workspace

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/domain"
)

type vaultSecret struct {
	MFASecret         string `json:"mfa_secret,omitempty"`
	Login             string `json:"login,omitempty"`
	AccessToken       string `json:"access_token,omitempty"`
	RefreshToken      string `json:"refresh_token,omitempty"`
	IDToken           string `json:"id_token,omitempty"`
	ClientID          string `json:"client_id,omitempty"`
	ClientSecret      string `json:"client_secret,omitempty"`
	Extra             string `json:"extra,omitempty"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	AuxiliaryEmail    string `json:"auxiliary_email"`
	AuxiliaryPassword string `json:"auxiliary_password"`
	SessionKey        string `json:"session_key"`
	APIKey            string `json:"api_key"`
	MailURL           string `json:"mail_url"`
	AuxiliaryURL      string `json:"auxiliary_url"`
	Notes             string `json:"notes"`
}
type vaultEntry struct {
	vaultSecret
	Platform        string `json:"platform"`
	Title           string `json:"title"`
	Tags            string `json:"tags"`
	Status          string `json:"status"`
	AccountID       *int64 `json:"account_id"`
	ExistingID      string `json:"existing_id,omitempty"`
	ExpectedVersion int64  `json:"expected_version,omitempty"`
	Action          string `json:"action,omitempty"`
}
type vaultParseRow struct {
	Line          int        `json:"line"`
	Entry         vaultEntry `json:"entry"`
	Error         string     `json:"error,omitempty"`
	Unmapped      bool       `json:"unmapped,omitempty"`
	UnknownColumn int        `json:"unknown_column,omitempty"`
}

func vaultEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	a, e := mail.ParseAddress(s)
	if e != nil || a.Address != s || len(s) > 320 {
		return "", fmt.Errorf("邮箱格式不正确")
	}
	at := strings.LastIndex(s, "@")
	return s[:at] + "@" + strings.ToLower(s[at+1:]), nil
}

// 有邮箱时保持旧版索引不变。无邮箱资料使用带类型前缀的标识参与 HMAC，避免空邮箱互相覆盖。
func (s vaultSecret) identity() string {
	if s.Email != "" {
		return s.Email
	}
	for _, field := range []struct{ key, value string }{
		{"login", s.Login}, {"refresh", s.RefreshToken}, {"api", s.APIKey},
		{"access", s.AccessToken}, {"session", s.SessionKey}, {"id", s.IDToken},
	} {
		if strings.TrimSpace(field.value) != "" {
			return field.key + "\x00" + field.value
		}
	}
	return ""
}

func validateVaultEntry(s *vaultEntry) error {
	if err := validateVaultFields(s); err != nil {
		return err
	}
	if s.Platform == "" {
		return fmt.Errorf("请选择资料所属平台")
	}
	return nil
}

func validateVaultFields(s *vaultEntry) error {
	var err error
	s.Login = strings.TrimSpace(s.Login)
	if len(s.Login) > 320 || strings.ContainsAny(s.Login, "\r\n\x00") {
		return fmt.Errorf("请检查登录名长度和换行")
	}
	if s.Email == "" && s.Login != "" {
		if email, e := vaultEmail(s.Login); e == nil {
			s.Email, s.Login = email, ""
		}
	}
	if s.Email != "" {
		s.Email, err = vaultEmail(s.Email)
		if err != nil {
			return err
		}
	}
	if s.identity() == "" {
		return fmt.Errorf("请提供主邮箱、登录名或标明类型的凭据")
	}
	if s.AuxiliaryEmail != "" {
		s.AuxiliaryEmail, err = vaultEmail(s.AuxiliaryEmail)
		if err != nil {
			return fmt.Errorf("辅助邮箱格式不正确")
		}
	}
	s.Platform = vaultPlatform(s.Platform)
	if len(s.Platform) > 32 || strings.ContainsAny(s.Platform, " \r\n/\t\x00") {
		return fmt.Errorf("平台格式不正确")
	}
	if s.Status == "" {
		s.Status = "unused"
	}
	switch s.Status {
	case "unused", "active", "archived":
	default:
		return fmt.Errorf("资料状态无效")
	}
	for _, v := range []string{s.Title, s.Tags} {
		if utf8.RuneCountInString(v) > 200 || strings.ContainsRune(v, '\x00') {
			return fmt.Errorf("名称或标签过长")
		}
	}
	for _, v := range []string{s.Password, s.AuxiliaryPassword, s.SessionKey, s.APIKey, s.MFASecret, s.AccessToken, s.RefreshToken, s.IDToken, s.ClientID, s.ClientSecret} {
		if len(v) > 32768 || strings.ContainsAny(v, "\r\n\x00") {
			return fmt.Errorf("凭据过长或包含意外换行")
		}
	}
	if s.Platform == "claude" && s.SessionKey != "" && !strings.HasPrefix(s.SessionKey, "sk-ant-sid") {
		return fmt.Errorf("SessionKey 类型不明确，请核对字段")
	}
	for _, v := range []string{s.MailURL, s.AuxiliaryURL} {
		if v != "" {
			u, e := url.Parse(v)
			if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || len(v) > 2048 {
				return fmt.Errorf("邮箱网址仅支持不带密码的 http(s) 地址")
			}
		}
	}
	if len(s.Extra) > 32768 {
		return fmt.Errorf("附加资料超过 32 KiB，请精简内容")
	}
	if len(s.Notes) > 16000 {
		return fmt.Errorf("备注过长")
	}
	return nil
}

var vaultCompactKey = strings.NewReplacer("_", "", "-", "", " ", "")

func vaultField(key string) string {
	k := vaultCompactKey.Replace(strings.ToLower(strings.TrimSpace(strings.TrimPrefix(key, "\ufeff"))))
	switch k {
	case "邮箱账号", "主邮箱", "邮箱", "email", "emailaccount", "邮箱地址", "登录邮箱", "emailaddress", "mail":
		return "email"
	case "登录名", "账号", "用户名", "用户id", "账号id", "login", "user", "username", "userid", "account", "accountid":
		return "login"
	case "2fa", "2fa密钥", "2fakey", "双重验证", "二步验证", "mfa", "mfa密钥", "两步验证", "二次验证", "totp", "totpsecret", "mfasecret", "2fasecret":
		return "mfa_secret"
	case "accesstoken", "访问令牌", "访问令牌值", "访问凭证", "访问token":
		return "access_token"
	case "refreshtoken", "刷新令牌", "刷新凭证", "刷新token":
		return "refresh_token"
	case "idtoken", "身份令牌":
		return "id_token"
	case "clientid", "客户端id":
		return "client_id"
	case "clientsecret", "客户端密钥":
		return "client_secret"
	case "附加资料", "extra":
		return "extra"
	case "邮箱密码", "密码", "password", "mailpassword", "pwd", "pass", "登录密码":
		return "password"
	case "辅助邮箱", "辅邮", "备用邮箱", "auxiliaryemail", "recoveryemail":
		return "auxiliary_email"
	case "辅邮密码", "辅助密码", "辅助邮箱密码", "备用邮箱密码", "auxiliarypassword", "recoverypassword":
		return "auxiliary_password"
	case "sessionkey", "sk", "sessiontoken", "会话密钥":
		return "session_key"
	case "apikey", "api密钥", "openaiapikey":
		return "api_key"
	case "邮箱网址", "邮箱登录地址", "邮箱登录网址", "mailurl", "inboxurl", "收件箱", "收件箱地址":
		return "mail_url"
	case "辅邮地址", "辅助邮箱地址", "辅助邮箱网址", "auxiliaryurl":
		return "auxiliary_url"
	case "备注", "notes", "note", "remark":
		return "notes"
	case "平台", "platform", "provider", "厂商":
		return "platform"
	case "名称", "title", "name", "账号名称":
		return "title"
	case "标签", "tags":
		return "tags"
	case "状态", "status":
		return "status"
	}
	return ""
}
func putVaultField(s *vaultEntry, f, v string) {
	switch f {
	case "login":
		s.Login = v
	case "mfa_secret":
		s.MFASecret = v
	case "access_token":
		s.AccessToken = v
	case "refresh_token":
		s.RefreshToken = v
	case "id_token":
		s.IDToken = v
	case "client_id":
		s.ClientID = v
	case "client_secret":
		s.ClientSecret = v
	case "extra":
		s.Extra = v
	case "email":
		s.Email = v
	case "password":
		s.Password = v
	case "auxiliary_email":
		s.AuxiliaryEmail = v
	case "auxiliary_password":
		s.AuxiliaryPassword = v
	case "session_key":
		s.SessionKey = v
	case "api_key":
		s.APIKey = v
	case "mail_url":
		s.MailURL = v
	case "auxiliary_url":
		s.AuxiliaryURL = v
	case "notes":
		s.Notes = v
	case "platform":
		s.Platform = v
	case "title":
		s.Title = v
	case "tags":
		s.Tags = v
	case "status":
		s.Status = v
	}
}

var vaultPlatformNames = func() map[string]string {
	names := map[string]string{
		"claude": "claude", "chatgpt": "openai", "gpt": "openai", "codex": "openai", "claude.ai": "claude",
		"千问": "qwen", "通义千问": "qwen", "智谱": "zhipu", "glm": "zhipu", "xai": "grok",
		"moonshot": "kimi", "ollama": "ollama_cloud",
	}
	for _, spec := range domain.Platforms() {
		id := spec.ID
		if id == "anthropic" {
			id = "claude"
		}
		names[spec.ID] = id
		names[strings.ToLower(spec.DisplayName)] = id
	}
	return names
}()

func vaultPlatform(value string) string {
	key := strings.ToLower(strings.TrimSpace(value))
	if id := vaultPlatformNames[key]; id != "" {
		return id
	}
	return key
}

// 只使用明确的平台名称或厂商专用前缀，不根据邮箱域名、通用 Key 或 2FA 猜测厂商。
func vaultDetectPlatform(e vaultEntry) string {
	if e.Platform != "" {
		return vaultPlatform(e.Platform)
	}
	if strings.HasPrefix(e.SessionKey, "sk-ant-sid") || strings.HasPrefix(e.APIKey, "sk-ant-") {
		return "claude"
	}
	if strings.HasPrefix(e.APIKey, "sk-proj-") {
		return "openai"
	}
	title := strings.ToLower(strings.TrimSpace(e.Title))
	if id := vaultPlatformNames[title]; id != "" {
		return id
	}
	word, _, _ := strings.Cut(title, " ")
	return vaultPlatformNames[word]
}

func vaultPair(line string) (string, string, bool) {
	pos := strings.IndexAny(line, ":：=")
	if pos < 1 {
		return "", "", false
	}
	key := vaultField(line[:pos])
	_, size := utf8.DecodeRuneInString(line[pos:])
	value := strings.TrimPrefix(line[pos+size:], " ")
	if key == "email" && (strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://")) {
		key = "mail_url"
	}
	return key, value, key != ""
}

func vaultIsMFA(s string) bool {
	value := strings.TrimRight(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", "")), "=")
	return len(value) >= 16 && len(value) <= 128 && strings.Trim(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

// 已知字段按标签定位。没有表头时只接受明确的字段类型和相邻的邮箱密码对。
func vaultDelimitedEntry(values []string, assigned string) (vaultEntry, int, string) {
	unknown := 0
	var e vaultEntry
	seen := map[string]bool{}
	for i, value := range values {
		if value == "" {
			continue
		}
		cell := strings.TrimSpace(value)
		key, val, labeled := vaultPair(value)
		// 紧跟无标签邮箱的内容是密码本身，即便它恰好以 name= 或其他标签开头也不外显。
		afterEmail := i > 0 && (strings.TrimSpace(values[i-1]) == e.Email && e.Email != "" || strings.TrimSpace(values[i-1]) == e.AuxiliaryEmail && e.AuxiliaryEmail != "")
		if !labeled || afterEmail {
			val = value
			switch {
			case i == 0 && len(values) > 1 && vaultPlatformNames[strings.ToLower(cell)] != "":
				key = "platform"
			case seen["email"] && !seen["password"] && i > 0 && strings.TrimSpace(values[i-1]) == e.Email:
				key = "password"
			case seen["auxiliary_email"] && !seen["auxiliary_password"] && i > 0 && strings.TrimSpace(values[i-1]) == e.AuxiliaryEmail:
				key = "auxiliary_password"
			case strings.HasPrefix(value, "sk-ant-sid"):
				key = "session_key"
			case strings.HasPrefix(value, "sk-"):
				key = "api_key"
			case strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://"):
				key = "mail_url"
				if seen[key] {
					key = "auxiliary_url"
				}
			case vaultIsMFA(value) && seen["password"]:
				key = "mfa_secret"
			case i == len(values)-1 && seen["password"] && vaultPlatformNames[strings.ToLower(cell)] != "":
				key = "platform"
			default:
				if _, err := vaultEmail(cell); err != nil {
					if unknown != 0 || !seen["email"] {
						return e, 0, "有多列无法判断，请指定列顺序"
					}
					unknown = i + 1
					if assigned == "" {
						continue
					}
					switch assigned {
					case "mfa_secret", "access_token", "refresh_token", "id_token", "api_key", "session_key", "client_id", "client_secret", "extra", "notes":
						key = assigned
					default:
						return e, 0, "请指定有效的加密字段"
					}
					break
				}
				key, val = "email", cell
				if seen[key] {
					key = "auxiliary_email"
				}
			}
		}
		if seen[key] {
			return e, unknown, fmt.Sprintf("第 %d 列与前面的字段重复，请指定列顺序", i+1)
		}
		seen[key] = true
		putVaultField(&e, key, val)
	}
	if unknown != 0 && assigned == "" {
		return e, unknown, fmt.Sprintf("请指定第 %d 列的类型", unknown)
	}
	return e, unknown, ""
}

func vaultSplitRow(line string) ([]string, string) {
	for _, sep := range []string{"\t", "----", "|", ",", ";", "，", "；", ":"} {
		first, rest, ok := strings.Cut(line, sep)
		if !ok {
			continue
		}
		first = strings.Trim(strings.TrimSpace(first), `"`)
		_, emailErr := vaultEmail(first)
		_, _, pair := vaultPair(first)
		if emailErr != nil && !pair && vaultPlatformNames[strings.ToLower(first)] == "" && (sep == ":" || vaultField(first) == "") {
			continue
		}
		if sep == ":" && strings.Contains(rest, "://") {
			continue
		}
		cells, err := vaultReadCells(line, sep)
		if err != nil {
			return nil, "请检查引号和分隔符"
		}
		return cells, ""
	}
	return nil, ""
}

func parseVaultImport(raw string) []vaultParseRow { return parseVaultWithFields(raw, nil) }

func parseVaultWithFields(raw string, assigned map[int]string) []vaultParseRow {
	rows := []vaultParseRow{}
	if len(raw) > 2<<20 {
		return []vaultParseRow{{Line: 1, Error: "资料超过 2 MiB，请分批导入"}}
	}
	raw = strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	text := strings.TrimSpace(raw)
	if text == "" {
		return rows
	}
	add := func(line int, e vaultEntry, problem string) {
		if len(rows) > 500 {
			return
		}
		e.Platform = vaultDetectPlatform(e)
		if problem == "" {
			if err := validateVaultFields(&e); err != nil {
				problem = err.Error()
			}
		}
		rows = append(rows, vaultParseRow{Line: line, Entry: e, Error: problem})
	}
	if strings.HasPrefix(text, "[") || (strings.HasPrefix(text, "{") && json.Valid([]byte(text))) {
		parseVaultJSON(text, add)
	} else {
		parseVaultLines(raw, add, func(line int, cells []string, prefix vaultEntry) {
			e, column, problem := vaultDelimitedEntry(cells, assigned[line])
			if e.Platform == "" {
				e.Platform = prefix.Platform
			}
			if e.Title == "" {
				e.Title = prefix.Title
			}
			add(line, e, problem)
			if len(rows) > 0 {
				rows[len(rows)-1].UnknownColumn = column
			}
		})
	}
	if len(rows) > 500 {
		return []vaultParseRow{{Line: 1, Error: "每批最多 500 条资料"}}
	}
	return rows
}

func vaultLabeledCells(line string) []string {
	for _, sep := range []string{"\t", "----", "|", ";", "；", ",", "，"} {
		if !strings.Contains(line, sep) {
			continue
		}
		values := strings.Split(line, sep)
		valid := true
		for _, value := range values {
			key, _, ok := vaultPair(value)
			if !ok || (key == "title" || key == "tags" || key == "status") {
				valid = false
				break
			}
		}
		if valid {
			return values
		}
	}
	return nil
}

type vaultAddRow func(int, vaultEntry, string)

func parseVaultLines(raw string, add vaultAddRow, addCells func(int, []string, vaultEntry)) {
	current, seen := vaultEntry{}, map[string]bool{}
	start, problem := 0, ""
	flush := func() {
		if start > 0 {
			add(start, current, problem)
		}
		current, seen, start, problem = vaultEntry{}, map[string]bool{}, 0, ""
	}
	var header []string
	var delimiter string
	for n, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if current.identity() != "" {
				flush()
			}
			continue
		}
		if strings.HasPrefix(trimmed, "{") && header == nil {
			flush()
			if !json.Valid([]byte(trimmed)) {
				add(n+1, vaultEntry{}, "请检查 JSON 格式")
				return
			}
			parseVaultJSONRecord([]byte(trimmed), n+1, add)
			continue
		}
		if strings.Trim(trimmed, "-—_= ") == "" {
			if current.identity() != "" {
				flush()
			}
			continue
		}
		key, value, labeled := vaultPair(line)
		if labeled && header == nil {
			// 同行多字段必须每一段都有明确的名称，否则分隔符仍属于原值。
			if fields := vaultLabeledCells(line); len(fields) > 1 {
				flush()
				addCells(n+1, fields, vaultEntry{})
				continue
			}
			if seen[key] && (key == "email" || key == "login" || (key == "platform" && current.identity() != "")) {
				flush()
			}
			if start == 0 {
				start = n + 1
			}
			if seen[key] {
				problem = fmt.Sprintf("第 %d 行存在重复字段", n+1)
			}
			seen[key] = true
			putVaultField(&current, key, value)
			continue
		}
		if header != nil {
			cells, err := vaultReadCells(line, delimiter)
			if err != nil || len(cells) != len(header) {
				add(n+1, vaultEntry{}, "列数与表头不一致，请检查分隔符和引号")
				continue
			}
			var entry vaultEntry
			for i, cell := range cells {
				putVaultField(&entry, header[i], cell)
			}
			add(n+1, entry, "")
			continue
		}
		cells, issue := vaultSplitRow(line)
		if issue != "" {
			flush()
			add(n+1, vaultEntry{}, issue)
			continue
		}
		if len(cells) > 1 {
			// 独立的平台行或标题也可以直接跟随一条分隔资料。
			prefix := current
			if start != 0 && problem == "" && current.identity() == "" && (len(seen) == 0 || (len(seen) == 1 && seen["platform"])) {
				start = 0
			} else {
				prefix = vaultEntry{}
			}
			flush()
			if vaultField(cells[0]) != "" {
				sep := ""
				for _, d := range []string{"\t", "----", "|", ",", ";", "，", "；"} {
					if strings.Contains(line, d) {
						sep = d
						break
					}
				}
				delimiter = sep
				used := map[string]bool{}
				for _, cell := range cells {
					k := vaultField(cell)
					if k == "" || used[k] {
						add(n+1, vaultEntry{}, "表头存在未知或重复字段，请调整或使用自定义列")
						return
					}
					used[k] = true
					header = append(header, k)
				}
				continue
			}
			addCells(n+1, cells, prefix)
			continue
		}
		if strings.HasPrefix(trimmed, "sk-") {
			if current.identity() != "" && (current.APIKey != "" || current.SessionKey != "") {
				flush()
			}
			if start == 0 {
				start = n + 1
			}
			if strings.HasPrefix(trimmed, "sk-ant-sid") {
				current.SessionKey = trimmed
				seen["session_key"] = true
			} else {
				current.APIKey = trimmed
				seen["api_key"] = true
			}
			continue
		}
		if _, err := vaultEmail(trimmed); err == nil {
			if seen["email"] {
				flush()
			}
			if start == 0 {
				start = n + 1
			}
			current.Email = trimmed
			seen["email"] = true
			continue
		}
		if id := vaultPlatformNames[strings.ToLower(trimmed)]; id != "" {
			if current.identity() != "" {
				flush()
			}
			if start == 0 {
				start = n + 1
			}
			current.Platform = id
			seen["platform"] = true
			continue
		}
		if strings.ContainsAny(trimmed, ":：=") {
			if start == 0 {
				start = n + 1
			}
			problem = fmt.Sprintf("第 %d 行字段无法识别，请添加字段名或改为附加资料", n+1)
			continue
		}
		if len(seen) > 0 {
			flush()
		}
		if start != 0 {
			problem = fmt.Sprintf("第 %d 行内容无法识别，请补充字段名", n+1)
			continue
		}
		start = n + 1
		// 名称会在列表明文显示，无法判断的独立文本不可当作标题保存。
		if vaultDetectPlatform(vaultEntry{Title: trimmed}) == "" || strings.ContainsAny(trimmed, "@|\t") || strings.Contains(trimmed, "----") || len(trimmed) > 120 {
			problem = "请标明字段名称或使用自定义列"
		} else {
			current.Title = trimmed
		}
	}
	flush()
}

func vaultReadCells(line, sep string) ([]string, error) {
	if sep == "----" {
		return strings.Split(line, sep), nil
	}
	reader := csv.NewReader(strings.NewReader(line))
	reader.Comma, _ = utf8.DecodeRuneInString(sep)
	return reader.Read()
}

// 只从明示的字段名读取凭据。保留常见授权文件的附加属性，未知类型要求人工确认，避免静默丢字段。
func parseVaultJSON(text string, add vaultAddRow) {
	var records []json.RawMessage
	if text[0] == '[' {
		if json.Unmarshal([]byte(text), &records) != nil {
			add(1, vaultEntry{}, "请检查 JSON 数组和结尾")
			return
		}
	} else {
		var wrapper map[string]json.RawMessage
		if json.Unmarshal([]byte(text), &wrapper) != nil {
			add(1, vaultEntry{}, "请检查 JSON 格式")
			return
		}
		group, ok := wrapper["items"]
		if !ok {
			group, ok = wrapper["accounts"]
		}
		if ok {
			if _, hasAccounts := wrapper["accounts"]; hasAccounts {
				delete(wrapper, "exported_at")
				if string(wrapper["proxies"]) == "[]" {
					delete(wrapper, "proxies")
				}
			}
			if len(wrapper) != 1 || json.Unmarshal(group, &records) != nil {
				add(1, vaultEntry{}, "请只粘贴账号数组，或使用 items / accounts 包装")
				return
			}
		} else {
			records = []json.RawMessage{json.RawMessage(text)}
		}
	}
	if len(records) > 500 {
		add(1, vaultEntry{}, "每批最多 500 条资料")
		return
	}
	for i, record := range records {
		parseVaultJSONRecord(record, i+1, add)
	}
}
func parseVaultJSONRecord(record json.RawMessage, line int, add vaultAddRow) {
	var entry vaultEntry
	seen := map[string]bool{}
	extra := map[string]json.RawMessage{}
	problem := readVaultObject(record, &entry, seen, extra, 0)
	if len(extra) > 0 && problem == "" {
		if entry.Extra != "" {
			if json.Valid([]byte(entry.Extra)) {
				extra["extra"] = json.RawMessage(entry.Extra)
			} else {
				extra["extra"], _ = json.Marshal(entry.Extra)
			}
		}
		encoded, _ := json.Marshal(extra)
		entry.Extra = string(encoded)
	}
	add(line, entry, problem)
}

func readVaultObject(raw json.RawMessage, e *vaultEntry, seen map[string]bool, extra map[string]json.RawMessage, depth int) string {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	if first, err := decoder.Token(); err != nil || first != json.Delim('{') {
		return "每条资料应为 JSON 对象"
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		var v json.RawMessage
		if err != nil || !ok || decoder.Decode(&v) != nil {
			return "请检查 JSON 字段格式"
		}
		if string(v) == "null" {
			continue
		}
		k := vaultField(name)
		switch strings.ToLower(name) {
		case "credentials", "tokens", "oauth":
			if depth >= 2 {
				return "凭据嵌套过深，请展开后导入"
			}
			if problem := readVaultObject(v, e, seen, extra, depth+1); problem != "" {
				return problem
			}
			continue
		case "expires_at", "expires_in", "token_type", "scope", "scopes", "auth_mode", "type", "last_refresh", "expiry", "token_uri", "project_id", "account_id",
			"format", "plan_type", "chatgpt_account_id", "chatgpt_user_id", "organization_id", "expiresat", "client_email", "meta", "auth_type", "mfa_code":
			if _, exists := extra[name]; exists {
				return "附加资料中存在重复字段"
			}
			if name == "auth_mode" || name == "type" {
				var hint string
				if json.Unmarshal(v, &hint) == nil && (hint == "chatgpt" || hint == "codex") && e.Platform == "" {
					e.Platform = "openai"
				}
			}
			extra[name] = v
			continue
		}
		if k == "" {
			return "JSON 包含未识别字段，请将其放入附加资料"
		}
		if seen[k] {
			var repeated string
			if k == "email" && json.Unmarshal(v, &repeated) == nil && repeated == e.Email {
				continue
			}
			return "JSON 存在重复字段，请保留一项"
		}
		seen[k] = true
		var value string
		if json.Unmarshal(v, &value) != nil {
			if k != "extra" {
				return "请使用文本形式的字段值"
			}
			value = string(v)
		}
		putVaultField(e, k, value)
	}
	return ""
}
