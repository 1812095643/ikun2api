package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// 使用网关生成的逻辑请求 ID 去重，所有副本共用 Redis 时钟。
// 仅保留最近 10 次（配置允许的最大阈值），不随流量无限增长。
var claudeOAuth429Script = redis.NewScript(`
    local now = redis.call("TIME")
    local ms = tonumber(now[1]) * 1000 + math.floor(tonumber(now[2]) / 1000)
    local window = tonumber(ARGV[2])
    redis.call("ZREMRANGEBYSCORE", KEYS[1], "-inf", ms - window)
    if redis.call("ZADD", KEYS[1], "NX", ms, ARGV[1]) == 0 then
        return 0
    end
    redis.call("ZREMRANGEBYRANK", KEYS[1], 0, -11)
    redis.call("PEXPIRE", KEYS[1], window)
    return redis.call("ZCARD", KEYS[1])
`)

func (c *tempUnschedCache) RecordClaudeOAuth429(ctx context.Context, accountID int64, requestID string, window time.Duration) (int, error) {
	key := fmt.Sprintf("claude_oauth:429:%d:%d", accountID, window.Milliseconds())
	return claudeOAuth429Script.Run(ctx, c.rdb, []string{key}, requestID, window.Milliseconds()).Int()
}

const claudeFable51PauseKey = "claude_oauth:model_pause:claude-fable-5-1"

func (c *tempUnschedCache) PauseClaudeFable51(ctx context.Context, duration time.Duration) error {
	return c.rdb.Set(ctx, claudeFable51PauseKey, "credits_required", duration).Err()
}

func (c *tempUnschedCache) ClaudeFable51PauseTTL(ctx context.Context) (time.Duration, error) {
	return c.rdb.PTTL(ctx, claudeFable51PauseKey).Result()
}
