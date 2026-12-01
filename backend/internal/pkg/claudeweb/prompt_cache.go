package claudeweb

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

const (
	cacheMaxBreakpoints = 4
	cacheLookback       = 20
	cacheCapacity       = 16384
)

var simulatedPromptCache = newPromptCache(cacheCapacity)

type cachePrefix struct {
	digest [sha256.Size]byte
	tokens int
	ttl    time.Duration
}

type cachedPrefix struct {
	cachePrefix
	expires time.Time
}

type promptCache struct {
	mu       sync.Mutex
	entries  map[[sha256.Size]byte]*list.Element
	lru      list.List
	capacity int
}

func newPromptCache(capacity int) *promptCache {
	return &promptCache{entries: make(map[[sha256.Size]byte]*list.Element), capacity: capacity}
}

func MeasurePromptCache(scope, sessionID, model string, raw json.RawMessage, usage *TextUsage, percent ...float64) {
	if scope == "" || sessionID == "" || usage.InputTokens <= 0 {
		return
	}
	const minNormalInput = 2
	limit := max(0, usage.InputTokens-minNormalInput)
	if len(percent) > 0 {
		pct := min(100.0, max(0.0, percent[0]))
		limit = min(limit, int(float64(usage.InputTokens)*pct/100))
	}
	if limit <= 0 {
		return
	}
	prefixes := buildCachePrefixes([]string{scope, sessionID, model}, raw)
	read, write5m, write1h := simulatedPromptCache.measure(prefixes, limit, time.Now())
	usage.CacheReadInputTokens = read
	usage.CacheCreation5mTokens = write5m
	usage.CacheCreation1hTokens = write1h
	usage.CacheCreationInputTokens = write5m + write1h
	if read+usage.CacheCreationInputTokens > 0 {
		usage.CacheUsageSource = "simulated"
	}
}

// buildCachePrefixes 依据 Kiro 的断点思路，只为有 cache_control 的提示维护本地摘要。
// 计量从客户端原请求读取标记，和发送给网页的增量文本互不影响。
func buildCachePrefixes(seed []string, raw json.RawMessage) []cachePrefix {
	if !bytes.Contains(raw, []byte(`"cache_control"`)) {
		return nil
	}
	var request map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&request) != nil {
		return nil
	}
	initial, _ := json.Marshal([]any{seed, request["tool_choice"], request["thinking"], request["output_config"]})
	digest := sha256.Sum256(initial)
	var prefixes []cachePrefix
	total, invalid := 0, false
	appendBlock := func(section, role string, value any) {
		if text, ok := value.(string); ok {
			value = map[string]any{"type": "text", "text": text}
		}
		block, ok := value.(map[string]any)
		if !ok {
			return
		}
		var ttl time.Duration
		if value, exists := block["cache_control"]; exists && value != nil {
			ttl = cacheTTL(value)
			invalid = invalid || ttl == 0
		}
		delete(block, "cache_control")
		if section == "tools" {
			total += EstimateToolTokens(block)
		} else {
			total += EstimateContentTokens(block)
		}
		encoded, _ := json.Marshal([]any{section, role, block})
		digest = sha256.Sum256(append(digest[:], encoded...))
		prefixes = append(prefixes, cachePrefix{digest: digest, tokens: total, ttl: ttl})
	}
	if tools, ok := request["tools"].([]any); ok {
		for _, tool := range tools {
			appendBlock("tools", "", tool)
		}
	}
	appendContent := func(section, role string, content any) {
		if blocks, ok := content.([]any); ok {
			for _, block := range blocks {
				appendBlock(section, role, block)
			}
		} else {
			appendBlock(section, role, content)
		}
	}
	appendContent("system", "", request["system"])
	if messages, ok := request["messages"].([]any); ok {
		for _, item := range messages {
			if message, ok := item.(map[string]any); ok {
				role, _ := message["role"].(string)
				appendContent("messages", role, message["content"])
			}
		}
	}
	if control := request["cache_control"]; control != nil && len(prefixes) > 0 {
		ttl := cacheTTL(control)
		last := &prefixes[len(prefixes)-1]
		if ttl == 0 || last.ttl != 0 && last.ttl != ttl {
			return nil
		}
		last.ttl = ttl
	}
	var previous time.Duration
	count := 0
	for _, prefix := range prefixes {
		if prefix.ttl > 0 {
			if previous != 0 && prefix.ttl > previous {
				return nil
			}
			count++
			previous = prefix.ttl
		}
	}
	if invalid || count == 0 || count > cacheMaxBreakpoints {
		return nil
	}
	return prefixes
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

func (cache *promptCache) measure(prefixes []cachePrefix, limit int, now time.Time) (read, write5m, write1h int) {
	if len(prefixes) == 0 || limit <= 0 {
		return 0, 0, 0
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	covered, longCovered := 0, 0
	for i, prefix := range prefixes {
		if prefix.ttl == 0 {
			continue
		}
		covered = prefix.tokens
		if prefix.ttl == time.Hour {
			longCovered = covered
		}
		for candidate := i; candidate >= max(0, i-cacheLookback+1); candidate-- {
			if hit := cache.entries[prefixes[candidate].digest]; hit != nil {
				entry := hit.Value.(cachedPrefix)
				if !entry.expires.After(now) {
					delete(cache.entries, entry.digest)
					cache.lru.Remove(hit)
					continue
				}
				entry.expires = now.Add(entry.ttl)
				hit.Value = entry
				cache.lru.MoveToFront(hit)
				read = max(read, entry.tokens)
				break
			}
		}
	}
	// 先查所有断点再写，避免把同一个请求刚写入的记录算作命中。
	for _, prefix := range prefixes {
		if prefix.ttl == 0 || prefix.tokens == 0 {
			continue
		}
		entry := cachedPrefix{cachePrefix: prefix, expires: now.Add(prefix.ttl)}
		if hit := cache.entries[prefix.digest]; hit != nil {
			// 读取时按原 TTL 续期；相同前缀的新标记不能在命中时改写 TTL。
			if previous := hit.Value.(cachedPrefix); previous.expires.After(now) {
				entry.ttl = previous.ttl
				entry.expires = now.Add(previous.ttl)
			}
			hit.Value = entry
			cache.lru.MoveToFront(hit)
		} else {
			if cache.lru.Len() >= cache.capacity {
				last := cache.lru.Back()
				delete(cache.entries, last.Value.(cachedPrefix).digest)
				cache.lru.Remove(last)
			}
			cache.entries[prefix.digest] = cache.lru.PushFront(entry)
		}
	}
	// 最长命中之前只计读取；之后按 1h、5m 划分写入，比例封顶从末尾裁减。
	covered = min(covered, limit)
	read = min(read, covered)
	longCovered = min(covered, max(read, longCovered))
	return read, covered - longCovered, longCovered - read
}
