package claudeweb

import (
	"bytes"
	"errors"
	"regexp"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type localSchema struct{ schema *jsonschema.Schema }
type webECMARegexp struct{ *regexp2.Regexp }

var errWebPatternBudget = errors.New("tool schema pattern exceeded its match budget")

func (re webECMARegexp) MatchString(s string) bool {
	ok, err := re.Regexp.MatchString(s)
	if err != nil {
		// 引擎接口只返回布尔值。超时必须终止整次验证，在 not 或条件分支中返回 false 会反向放行。
		panic(errWebPatternBudget)
	}
	return ok
}

func (s *localSchema) Validate(value any) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if failure != errWebPatternBudget {
				panic(failure)
			}
			err = errWebPatternBudget
		}
	}()
	return s.schema.Validate(value)
}

func compileWebPattern(pattern string) (jsonschema.Regexp, error) {
	if re, err := regexp.Compile(pattern); err == nil {
		return re, nil
	}
	// 普通规则保持线性匹配；仅需要前瞻等语法的规则才使用有时限的 ECMAScript 引擎。
	re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = 50 * time.Millisecond
	return webECMARegexp{re}, nil
}

func compileLocalSchema(name string, raw []byte) (*localSchema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	// 仅允许当前文档及库内置的草案，不从文件系统或网络加载引用。
	c.UseLoader(nil)
	c.UseRegexpEngine(compileWebPattern)
	base := "https://schema.invalid/" + name
	if err := c.AddResource(base, doc); err != nil {
		return nil, err
	}
	schema, err := c.Compile(base)
	if err != nil {
		return nil, err
	}
	return &localSchema{schema}, nil
}
