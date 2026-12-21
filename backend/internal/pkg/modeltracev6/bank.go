package modeltracev6

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const Schema = "absolute-dominance-v6-bank"
const maxModels = 128
const maxMatrixElements = 4 << 20

//go:embed fingerprint-core.js.txt
var engineSource string

// 固定使用上游 09a0ae5009d943aa6cb5dd3c914b83b7e70826ac 的浏览器模块（MIT）。
// 解释器没有网络、文件、进程等宿主能力；远程更新只提供 JSON 数据。
var engine = sync.OnceValues(func() (*goja.Program, error) {
	source := regexp.MustCompile("(?m)^export ").ReplaceAllString(engineSource, "")
	return goja.Compile("modeltrace-v6.js", source, true)
})

type Model struct {
	ID     string `json:"id"`
	Family string `json:"family"`
	Counts []int  `json:"counts"`
}

type Result struct {
	Model       string  `json:"model"`
	Probability float64 `json:"probability"`
}

type Bank struct {
	models []Model
	vm     *goja.Runtime
	score  goja.Callable
	gate   chan struct{}
}

func New(ctx context.Context, raw []byte) (*Bank, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var file struct {
		Schema   string `json:"schema"`
		Models   []Model
		Portable struct {
			Count   int      `json:"M"`
			Sources []string `json:"present_sources"`
		} `json:"v6_portable"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if file.Schema != Schema || len(file.Models) == 0 || len(file.Models) > maxModels ||
		file.Portable.Count != len(file.Models) || len(file.Portable.Sources) != len(file.Models) {
		return nil, errors.New("invalid ModelTrace v6 model catalog")
	}
	known := make(map[string]bool, len(file.Models))
	for _, model := range file.Models {
		if model.ID == "" || model.Family == "" || known[model.ID] || len(model.Counts) != 355 {
			return nil, errors.New("invalid ModelTrace v6 model")
		}
		known[model.ID] = true
	}
	for _, source := range file.Portable.Sources {
		if !known[source] {
			return nil, errors.New("invalid ModelTrace v6 source")
		}
		delete(known, source)
	}
	var bankData any
	if err := json.Unmarshal(raw, &bankData); err != nil {
		return nil, err
	}
	if err := validateTensorSizes(bankData); err != nil {
		return nil, err
	}

	program, err := engine()
	if err != nil {
		return nil, err
	}
	vm := goja.New()
	err = interruptible(ctx, vm, func() error {
		if err := vm.Set("atob", func(encoded string) string {
			decoded, err := decodeBase64(encoded)
			if err != nil {
				panic(vm.NewTypeError("invalid ModelTrace base64"))
			}
			return decoded
		}); err != nil {
			return err
		}
		if _, err := vm.RunProgram(program); err != nil {
			return err
		}
		if err := vm.Set("bankJSON", string(raw)); err != nil {
			return err
		}
		_, err := vm.RunString(bridge)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("load ModelTrace v6: %w", err)
	}
	score, ok := goja.AssertFunction(vm.Get("scoreModelTrace"))
	if !ok {
		return nil, errors.New("ModelTrace v6 scorer unavailable")
	}
	bank := &Bank{models: file.Models, vm: vm, score: score, gate: make(chan struct{}, 1)}
	// 在启用前走完一次本地评分，发现截断、损坏或不兼容的数据结构。
	if _, err := bank.Score(ctx, strings.Repeat("17 45 73 113 221 355 ", 45), 270); err != nil {
		return nil, fmt.Errorf("validate ModelTrace v6 scorer: %w", err)
	}
	return bank, nil
}

func (b *Bank) Models(family string) []string {
	models := make([]string, 0, len(b.models))
	for _, model := range b.models {
		if model.Family == family {
			models = append(models, model.ID)
		}
	}
	return models
}

// Score 保留上游拒绝归因的结果；Model 为空时不能将最高概率的候选当成已确认模型。
func (b *Bank) Score(ctx context.Context, text string, expected int) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case b.gate <- struct{}{}:
		defer func() { <-b.gate }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	var result Result
	err := interruptible(ctx, b.vm, func() error {
		value, err := b.score(goja.Undefined(), b.vm.ToValue(text), b.vm.ToValue(expected))
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(value.String()), &result)
	})
	return result, err
}

func interruptible(ctx context.Context, vm *goja.Runtime, call func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		vm.Interrupt(ctx.Err())
		close(done)
	})
	defer func() {
		if !stop() {
			<-done
			vm.ClearInterrupt()
		}
	}()
	return call()
}

func decodeBase64(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	chars := make([]rune, len(data))
	for i, value := range data {
		chars[i] = rune(value)
	}
	return string(chars), nil
}

func validateTensorSizes(value any) error {
	switch node := value.(type) {
	case map[string]any:
		if data, hasScales := node["scales"]; hasScales {
			shape, ok := node["shape"].([]any)
			if !ok || len(shape) != 2 {
				return errors.New("invalid ModelTrace tensor shape")
			}
			rows, rok := shape[0].(float64)
			columns, cok := shape[1].(float64)
			if !rok || !cok || rows < 0 || columns < 0 || rows > maxMatrixElements || columns > maxMatrixElements ||
				rows != math.Trunc(rows) || columns != math.Trunc(columns) || rows*columns > maxMatrixElements {
				return errors.New("invalid ModelTrace tensor size")
			}
			encoded, ok := node["data"].(string)
			scales, sok := data.(string)
			stride := 2
			if node["bits"] == float64(8) {
				stride = 1
			}
			if !ok || !sok || encodedBytes(encoded) != int(rows*columns)*stride ||
				(rows*columns > 0 && encodedBytes(scales) != int(rows)*4) {
				return errors.New("invalid ModelTrace tensor contents")
			}
		}
		for _, child := range node {
			if err := validateTensorSizes(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range node {
			if err := validateTensorSizes(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func encodedBytes(value string) int {
	return base64.StdEncoding.DecodedLen(len(value)) - (len(value) - len(strings.TrimRight(value, "=")))
}

const bridge = `
const activeBank = JSON.parse(bankJSON);
bankJSON = undefined;
function scoreModelTrace(text, expected) {
  const result = analyzeGlobalOutputs([{text, expected_count: expected}], activeBank);
  if (!result.results.length || result.results.some(row => !Number.isFinite(row.probability)) ||
      !Number.isFinite(result.unknown_probability)) throw new Error("Invalid ModelTrace probabilities");
  const accepted = result.results.find(row => row.model === result.accepted_model);
  return JSON.stringify({model: accepted ? accepted.model : "", probability: accepted ? accepted.probability : result.unknown_probability});
}
`
