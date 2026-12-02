package claudeweb

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math"
	"time"
)

// TurnCacheReadPercent 用服务端随机轮次 ID 选取读取占比，同轮重试、跨进程恢复时保持一致。
func TurnCacheReadPercent(center float64, turnID string) float64 {
	const scale = 100
	const spread = 3 * scale
	centerPoints := int(math.Round(min(100.0, max(0.0, center)) * scale))
	low, high := max(0, centerPoints-spread), min(100*scale, centerPoints+spread)
	digest := sha256.Sum256([]byte(turnID))
	offset := binary.BigEndian.Uint64(digest[:8]) % uint64(high-low+1)
	return float64(low+int(offset)) / scale
}

// MeasurePromptCache 按已确认的会话轮次分摊模拟用量，保留原始输入供对账。
func MeasurePromptCache(raw json.RawMessage, usage *TextUsage, continuation bool, readPercent float64) {
	const regularInputTokens = 2
	cacheTokens := max(0, usage.InputTokens-regularInputTokens)
	if cacheTokens == 0 {
		return
	}
	read := 0
	if continuation {
		read = int(float64(cacheTokens) * min(100.0, max(0.0, readPercent)) / 100)
	}
	created := cacheTokens - read
	longWrite := 0
	if created > 0 {
		longWrite = max(0, min(cacheTokens, longCachePrefixTokens(raw))-read)
	}
	usage.CacheReadInputTokens = read
	usage.CacheCreationInputTokens = created
	usage.CacheCreation1hTokens = longWrite
	usage.CacheCreation5mTokens = created - longWrite
	usage.CacheUsageSource = "simulated"
}

// 读取比例由配置决定。有效的 1h 断点仅决定创建量中的长时档，其余归入 5m。
func longCachePrefixTokens(raw json.RawMessage) int {
	if !bytes.Contains(raw, []byte(`"cache_control"`)) {
		return 0
	}
	var request map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&request) != nil {
		return 0
	}
	const maxBreakpoints = 4
	var total, longTokens, count int
	var previousTTL, lastTTL time.Duration
	var invalid, hasBlock bool
	mark := func(control any) {
		ttl := cacheTTL(control)
		if ttl == 0 || previousTTL != 0 && ttl > previousTTL {
			invalid = true
			return
		}
		count++
		previousTTL, lastTTL = ttl, ttl
		if ttl == time.Hour {
			longTokens = total
		}
	}
	appendBlock := func(value any, tool bool) {
		if text, ok := value.(string); ok {
			value = map[string]any{"type": "text", "text": text}
		}
		block, ok := value.(map[string]any)
		if !ok {
			return
		}
		hasBlock, lastTTL = true, 0
		control := block["cache_control"]
		delete(block, "cache_control")
		if tool {
			total += EstimateToolTokens(block)
		} else {
			total += EstimateContentTokens(block)
		}
		if control != nil {
			mark(control)
		}
	}
	if tools, ok := request["tools"].([]any); ok {
		for _, tool := range tools {
			appendBlock(tool, true)
		}
	}
	appendContent := func(content any) {
		if blocks, ok := content.([]any); ok {
			for _, block := range blocks {
				appendBlock(block, false)
			}
		} else {
			appendBlock(content, false)
		}
	}
	appendContent(request["system"])
	if messages, ok := request["messages"].([]any); ok {
		for _, item := range messages {
			if message, ok := item.(map[string]any); ok {
				appendContent(message["content"])
			}
		}
	}
	if control := request["cache_control"]; control != nil && hasBlock {
		if lastTTL == 0 {
			mark(control)
		} else if lastTTL != cacheTTL(control) {
			return 0
		}
	}
	if invalid || count > maxBreakpoints {
		return 0
	}
	return longTokens
}

func cacheTTL(value any) time.Duration {
	control, ok := value.(map[string]any)
	if !ok || control["type"] != "ephemeral" {
		return 0
	}
	switch control["ttl"] {
	case nil, "5m":
		return 5 * time.Minute
	case "1h":
		return time.Hour
	}
	return 0
}
