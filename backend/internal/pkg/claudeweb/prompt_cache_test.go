package claudeweb

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPromptCacheMixedTTLExpiryAndLimits(t *testing.T) {
	prefixes := buildCachePrefixes([]string{"scope"}, json.RawMessage(`{
		"system": [
			{"type":"text","text":"Stable long term instructions","cache_control":{"type":"ephemeral","ttl":"1h"}},
			{"type":"text","text":"Short lived request instructions","cache_control":{"type":"ephemeral","ttl":"5m"}}
		],
		"messages":[{"role":"user","content":"Reply OK"}]
	}`))
	if len(prefixes) != 3 {
		t.Fatalf("expected three prefixes, got %d", len(prefixes))
	}
	long := prefixes[0].tokens
	both := prefixes[1].tokens
	short := both - long
	now := time.Unix(0, 0)
	cache := newPromptCache(16)
	for _, test := range []struct {
		name           string
		after          time.Duration
		limit          int
		read, w5m, w1h int
	}{
		{"首次写入两档，比例优先裁掉末尾 5m", 0, both - 1, 0, short - 1, long},
		{"两档命中，比例只裁减读取", 2 * time.Minute, both - 1, both - 1, 0, 0},
		{"5m 到期时只重写短段", 7 * time.Minute, both, long, short, 0},
		{"1h 到期后两段重新写入", 67 * time.Minute, both, 0, short, long},
	} {
		t.Run(test.name, func(t *testing.T) {
			read, w5m, w1h := cache.measure(prefixes, test.limit, now.Add(test.after))
			if read != test.read || w5m != test.w5m || w1h != test.w1h {
				t.Fatalf("got read=%d, 5m=%d, 1h=%d; want %d, %d, %d", read, w5m, w1h, test.read, test.w5m, test.w1h)
			}
		})
	}
}

func TestPromptCacheTopLevelTTLChangeDoesNotShortenExistingHit(t *testing.T) {
	seed := []string{"scope"}
	long := buildCachePrefixes(seed, json.RawMessage(`{"cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"Shared request"}]}`))
	short := buildCachePrefixes(seed, json.RawMessage(`{"cache_control":{"type":"ephemeral","ttl":"5m"},"messages":[{"role":"user","content":"Shared request"}]}`))
	if len(long) != 1 || len(short) != 1 {
		t.Fatal("expected a breakpoint from each top-level cache_control")
	}
	count := long[0].tokens
	now := time.Unix(0, 0)
	cache := newPromptCache(16)
	if read, w5m, w1h := cache.measure(long, count, now); read != 0 || w5m != 0 || w1h != count {
		t.Fatalf("initial 1h write: read=%d, 5m=%d, 1h=%d", read, w5m, w1h)
	}
	for _, after := range []time.Duration{2 * time.Minute, 8 * time.Minute} {
		if read, w5m, w1h := cache.measure(short, count, now.Add(after)); read != count || w5m != 0 || w1h != 0 {
			t.Fatalf("existing 1h hit after %v: read=%d, 5m=%d, 1h=%d", after, read, w5m, w1h)
		}
	}
	if read, w5m, w1h := cache.measure(short, count, now.Add(68*time.Minute)); read != 0 || w5m != count || w1h != 0 {
		t.Fatalf("5m write after the old entry expires: read=%d, 5m=%d, 1h=%d", read, w5m, w1h)
	}
}
