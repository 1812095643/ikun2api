package repository

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// 同一会话的已确认记录与并行尝试只计一次，单次失败不刷新空闲时间。
var openAIReserveScript = redis.NewScript(`
local now = tonumber(redis.call('TIME')[1])
local idle, limit, member = tonumber(ARGV[1]), tonumber(ARGV[2]), ARGV[3]
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now-idle)
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now-idle)
if not redis.call('ZSCORE',KEYS[1],member) then
    local count = redis.call('ZCARD',KEYS[1])
    local pending = {}
    for _,ticket in ipairs(redis.call('ZRANGE',KEYS[2],0,-1)) do
        local hash = string.sub(ticket,string.find(ticket,':',1,true)+1)
        if not pending[hash] and not redis.call('ZSCORE',KEYS[1],hash) then
            pending[hash] = true
            count = count+1
        end
    end
    if not pending[member] and count >= limit then return 0 end
end
if ARGV[4] == 'check' then return 1 end
local seq = redis.call('INCR',KEYS[3])
redis.call('ZADD',KEYS[2],now,seq..':'..member)
redis.call('EXPIRE',KEYS[2],idle+60)
return seq
`)

// 服务成功才迁移归属，序号避免旧请求较晚结束时抢回绑定。
var openAIFinishScript = redis.NewScript(`
local member, seq, idle = ARGV[1], ARGV[2], tonumber(ARGV[3])
if redis.call('ZREM',KEYS[2],seq..':'..member) == 0 or ARGV[4] == 'abort' then return 0 end
local owner = redis.call('HMGET',KEYS[3],'seq','account')
if owner[1] and tonumber(owner[1]) > tonumber(seq) then return 0 end
local now = tonumber(redis.call('TIME')[1])
redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',now-idle)
if not redis.call('ZSCORE',KEYS[1],member) and redis.call('ZCARD',KEYS[1]) >= tonumber(ARGV[5]) then return 0 end
if owner[2] and owner[2] ~= KEYS[1] then redis.call('ZREM',owner[2],member) end
redis.call('ZADD',KEYS[1],now,member)
redis.call('EXPIRE',KEYS[1],idle+60)
redis.call('HSET',KEYS[3],'seq',seq,'account',KEYS[1])
redis.call('EXPIRE',KEYS[3],idle+60)
return 1
`)

func (c *sessionLimitCache) ReserveOpenAISession(ctx context.Context, accountID int64, hash string, limit int, idle time.Duration) (func(context.Context, bool) (bool, error), error) {
	key := sessionLimitKey(accountID)
	pending := key + ":pending"
	seconds := int64(idle / time.Second)
	seq, err := openAIReserveScript.Run(ctx, c.rdb, []string{key, pending, "session_limit:openai:seq"}, seconds, limit, hash, "reserve").Int64()
	if err != nil || seq == 0 {
		return nil, err
	}
	return func(ctx context.Context, served bool) (bool, error) {
		operation := "abort"
		if served {
			operation = "commit"
		}
		return openAIFinishScript.Run(ctx, c.rdb, []string{key, pending, "session_limit:openai:owner:" + hash}, hash, strconv.FormatInt(seq, 10), seconds, operation, limit).Bool()
	}, nil
}
