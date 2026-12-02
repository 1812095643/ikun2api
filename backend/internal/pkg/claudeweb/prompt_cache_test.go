package claudeweb

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestTurnCacheReadPercentRangeAndRepeatability(t *testing.T) {
	for _, center := range []float64{0, 1.5, 70, 95, 99.9, 100} {
		shares := map[float64]bool{}
		for i := 0; i < 1000; i++ {
			turnID := fmt.Sprintf("turn-%d", i)
			share := TurnCacheReadPercent(center, turnID)
			if share < max(0, center-3) || share > min(100, center+3) || share != TurnCacheReadPercent(center, turnID) {
				t.Fatalf("中心 %g，轮次 %s，实际 %g", center, turnID, share)
			}
			shares[share] = true
		}
		if len(shares) < 30 {
			t.Fatalf("中心 %g 的 1000 轮只有 %d 个取值", center, len(shares))
		}
	}
}

func TestCacheShareWithoutMarkersUsesVerifiedTurn(t *testing.T) {
	raw := json.RawMessage(`{"messages":[{"role":"user","content":"continue"}]}`)
	for _, tt := range []struct {
		continued     bool
		total         int
		pct           float64
		read, written int
	}{
		{false, 1002, 95, 0, 1000}, {true, 1002, 95, 950, 50}, {true, 1002, 0, 0, 1000}, {true, 1002, 100, 1000, 0},
		{true, 1003, 95, 950, 51}, {true, 1, 95, 0, 0}, {true, 2, 95, 0, 0}, {true, 1002, 87.5, 875, 125},
	} {
		usage := TextUsage{InputTokens: tt.total}
		MeasurePromptCache(raw, &usage, tt.continued, tt.pct)
		if usage.InputTokens != tt.total || usage.CacheReadInputTokens != tt.read || usage.CacheCreationInputTokens != tt.written || usage.CacheCreation5mTokens != tt.written || usage.CacheCreation1hTokens != 0 {
			t.Errorf("输入 %d，读取比例 %g，续聊 %v，实际用量 %+v", tt.total, tt.pct, tt.continued, usage)
		}
	}
}

func TestLongCachePrefixTokens(t *testing.T) {
	a := map[string]any{"type": "text", "text": "stable instructions"}
	b := map[string]any{"type": "text", "text": "shorter lived section"}
	long := map[string]any{"type": "ephemeral", "ttl": "1h"}
	short := map[string]any{"type": "ephemeral"}
	block := func(v map[string]any, control any) map[string]any {
		return map[string]any{"type": "text", "text": v["text"], "cache_control": control}
	}
	for _, tc := range []struct {
		name   string
		blocks []any
		top    any
		want   int
	}{
		{"混合分档", []any{block(a, long), block(b, short)}, nil, EstimateContentTokens(a)},
		{"顶层一小时", []any{a, b}, long, EstimateContentTokens(a) + EstimateContentTokens(b)},
		{"末尾标记重复", []any{a, block(b, long)}, long, EstimateContentTokens(a) + EstimateContentTokens(b)},
		{"顶层标记冲突", []any{block(a, long)}, short, 0},
		{"短时段之后出现长时段", []any{block(a, short), block(b, long)}, nil, 0},
		{"断点超限", []any{block(a, long), block(b, short), block(b, short), block(b, short), block(b, short)}, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"system": tc.blocks, "cache_control": tc.top})
			if err != nil {
				t.Fatal(err)
			}
			if got := longCachePrefixTokens(raw); got != tc.want {
				t.Fatalf("长时段用量 %d，期望 %d", got, tc.want)
			}
		})
	}
}
