// Package claudeid 只替换网关协议标识，不改写用户正文、工具入参和思考签名。工具别名可由原调用方回传并还原。
package claudeid

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

const toolPrefix = "toolu_s4v1_"
const serverToolPrefix = "srvtoolu_s4v1_"

var errorID = regexp.MustCompile(`\b(?:req|msg|toolu|srvtoolu)_[A-Za-z0-9_-]+\b`)

var ErrAlias = errors.New("invalid or foreign gateway tool identifier")

// Codec 使用服务器持久密钥独立派生的密钥；轮换后旧的工具别名失效。
type Codec struct{ aead cipher.AEAD }

func New(secret string) *Codec {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("sub4api/claude-identifiers/v1"))
	block, _ := aes.NewCipher(mac.Sum(nil))
	aead, _ := cipher.NewGCMWithRandomNonce(block)
	return &Codec{aead: aead}
}

type Projection struct {
	codec     *Codec
	scope     []byte
	aliases   map[string]string
	requestID string
}

func (c *Codec) ForOwner(owner int64) *Projection {
	return &Projection{codec: c, scope: []byte(strconv.FormatInt(owner, 10)), aliases: make(map[string]string)}
}

func randomID(prefix string) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func (p *Projection) RequestID() string {
	if p.requestID == "" {
		p.requestID = randomID("req_")
	}
	return p.requestID
}

func (p *Projection) identifier(value, kind string, incoming bool) (string, error) {
	if value == "" {
		return value, nil
	}
	if incoming {
		prefix := toolPrefix
		if strings.HasPrefix(value, serverToolPrefix) {
			prefix = serverToolPrefix
		}
		if kind != "tool" || !strings.HasPrefix(value, prefix) {
			return value, nil
		}
		sealed, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value, prefix))
		if err != nil {
			return "", ErrAlias
		}
		plain, err := p.codec.aead.Open(nil, nil, sealed, p.scope)
		if err != nil {
			return "", ErrAlias
		}
		return string(plain), nil
	}
	if kind == "request" {
		return p.RequestID(), nil
	}
	key := kind + ":" + value
	if v, ok := p.aliases[key]; ok {
		return v, nil
	}
	var alias string
	if kind == "tool" {
		prefix := toolPrefix
		if strings.HasPrefix(value, "srvtoolu_") {
			prefix = serverToolPrefix
		}
		alias = prefix + base64.RawURLEncoding.EncodeToString(p.codec.aead.Seal(nil, nil, []byte(value), p.scope))
	} else {
		alias = randomID("msg_")
	}
	p.aliases[key] = alias
	return alias, nil
}

type edit struct {
	start, end int
	value      []byte
}

// Rewrite 仅替换目标字符串，保留其余字节、数字精度及签名。
func (p *Projection) Rewrite(data []byte, incoming bool) ([]byte, error) {
	if !gjson.ValidBytes(data) {
		return nil, errors.New("invalid identifier projection JSON")
	}
	root := gjson.ParseBytes(data)
	var edits []edit
	var failure error
	field := func(node gjson.Result, name, kind string) {
		if failure != nil {
			return
		}
		v := node.Get(name)
		if v.Type != gjson.String || v.Str == "" {
			return
		}
		next, err := p.identifier(v.Str, kind, incoming)
		if err != nil {
			failure = err
			return
		}
		if next != v.Str {
			encoded, _ := json.Marshal(next)
			edits = append(edits, edit{v.Index, v.Index + len(v.Raw), encoded})
		}
	}
	var node func(gjson.Result)
	var list func(gjson.Result)
	list = func(a gjson.Result) {
		if a.IsArray() {
			a.ForEach(func(_, v gjson.Result) bool { node(v); return failure == nil })
		}
	}
	node = func(n gjson.Result) {
		if !n.IsObject() || failure != nil {
			return
		}
		typ := n.Get("type").String()
		switch typ {
		case "tool_use", "server_tool_use", "mcp_tool_use":
			field(n, "id", "tool")
		case "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output":
			field(n, "call_id", "tool")
		}
		if typ == "tool_result" || strings.HasSuffix(typ, "_tool_result") {
			field(n, "tool_use_id", "tool")
		}
		if n.Get("role").String() == "tool" {
			field(n, "tool_call_id", "tool")
		}
		field(n, "request_id", "request")
		if typ == "message" || (typ != "tool_use" && typ != "server_tool_use" && typ != "mcp_tool_use" && strings.HasPrefix(n.Get("id").String(), "msg_")) {
			field(n, "id", "message")
		}
		for _, k := range []string{"message_id", "item_id"} {
			if strings.HasPrefix(n.Get(k).String(), "msg_") {
				field(n, k, "message")
			}
		}
		if !incoming && (typ == "error" || n.Get("message").Type == gjson.String && n.Get("type").Exists()) {
			v := n.Get("message")
			next := errorID.ReplaceAllStringFunc(v.Str, func(id string) string {
				kind := "message"
				if strings.HasPrefix(id, "req_") {
					kind = "request"
				} else if strings.Contains(id, "toolu_") {
					kind = "tool"
				}
				alias, _ := p.identifier(id, kind, false)
				return alias
			})
			if next != v.Str {
				encoded, _ := json.Marshal(next)
				edits = append(edits, edit{v.Index, v.Index + len(v.Raw), encoded})
			}
		}
		// 仅遍历协议容器，跳过工具入参、签名、正文和元数据。
		list(n.Get("content"))
		n.Get("tool_calls").ForEach(func(_, v gjson.Result) bool { field(v, "id", "tool"); return failure == nil })
		for _, k := range []string{"message", "delta", "content_block", "item", "response", "error"} {
			node(n.Get(k))
		}
		list(n.Get("output"))
	}
	node(root)
	list(root.Get("messages"))
	// 仅根级 input 是 Responses 协议容器。
	list(root.Get("input"))
	root.Get("choices").ForEach(func(_, v gjson.Result) bool { node(v); return failure == nil })
	if failure != nil {
		return nil, failure
	}
	if len(edits) == 0 {
		return data, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	size := len(data)
	for _, e := range edits {
		size += len(e.value) - (e.end - e.start)
	}
	out := make([]byte, 0, size)
	at := 0
	for _, e := range edits {
		if e.start < at || e.end > len(data) {
			return nil, errors.New("overlapping identifier fields")
		}
		out = append(out, data[at:e.start]...)
		out = append(out, e.value...)
		at = e.end
	}
	return append(out, data[at:]...), nil
}
