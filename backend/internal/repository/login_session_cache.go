package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/redis/go-redis/v9"
)

func loginSessionIndexKey(userID int64) string {
	return fmt.Sprintf("login_sessions:%d", userID)
}

func loginSessionKeys(userID int64, id string) []string {
	return []string{
		loginSessionIndexKey(userID),
		fmt.Sprintf("login_session:%d:%s", userID, id),
		fmt.Sprintf("login_session_revoked:%d:%s", userID, id),
	}
}

// 新登录与刷新共享同一次写入。撤销与刷新并发时，不能留下可用的新令牌。
var storeSessionRefreshScript = redis.NewScript(`
	if redis.call('EXISTS', KEYS[3]) == 1 then return -1 end
	local rotating = ARGV[11] == '1'
	local exists = redis.call('EXISTS', KEYS[2]) == 1
	if ARGV[12] == '1' and not exists then return -1 end
	if rotating and redis.call('EXISTS', KEYS[5]) == 0 then return 0 end

	if rotating then redis.call('DEL', KEYS[5]) end
	redis.call('SET', KEYS[4], ARGV[9], 'EX', ARGV[10])

	local method = ARGV[7]
	if rotating and exists then
		method = redis.call('HGET', KEYS[2], 'method') or method
	end
	redis.call('HSET', KEYS[2], 'version', ARGV[2], 'expires', ARGV[3],
		'last_active', ARGV[4], 'ip', ARGV[5], 'ua', ARGV[6],
		'method', method, 'refresh_hash', ARGV[8])
	redis.call('EXPIREAT', KEYS[2], ARGV[3])
	redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[4])
	redis.call('ZADD', KEYS[1], ARGV[3], ARGV[1])
	local newest = redis.call('ZREVRANGE', KEYS[1], 0, 0, 'WITHSCORES')
	redis.call('EXPIREAT', KEYS[1], newest[2])
	return 1
`)

func (c *refreshTokenCache) StoreSessionRefreshToken(
	ctx context.Context,
	hash, previousHash string,
	data *service.RefreshTokenData,
	session service.LoginSession,
	ttl time.Duration,
	requireSession bool,
) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal refresh token data: %w", err)
	}
	keys := append(loginSessionKeys(data.UserID, session.ID), refreshTokenKey(hash), refreshTokenKey(previousHash))
	result, err := storeSessionRefreshScript.Run(ctx, c.rdb, keys,
		session.ID, session.TokenVersion, session.ExpiresAt, session.LastActiveAt, session.IP, session.UserAgent,
		session.Method, hash, payload, int64(ttl.Seconds()), previousHash != "", requireSession,
	).Int()
	if err != nil {
		return err
	}
	switch result {
	case -1:
		return service.ErrTokenRevoked
	case 0:
		return service.ErrRefreshTokenNotFound
	default:
		return nil
	}
}

// 旧版会话在真实请求到达后补录，新版会话缺记录时直接失效。活动写入按会话限频。
var checkLoginSessionScript = redis.NewScript(`
	if redis.call('EXISTS', KEYS[3]) == 1 then return 0 end
	local last = redis.call('HGET', KEYS[2], 'last_active')
	local touch = ARGV[8] == '1'
	local now = tonumber(ARGV[4])
	if not last then
		if ARGV[7] == '1' then return 0 end
		if touch and tonumber(ARGV[3]) > now then
			redis.call('HSET', KEYS[2], 'version', ARGV[2], 'expires', ARGV[3],
				'last_active', ARGV[4], 'ip', ARGV[5], 'ua', ARGV[6], 'method', '')
			redis.call('EXPIREAT', KEYS[2], ARGV[3])
			redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[4])
			redis.call('ZADD', KEYS[1], ARGV[3], ARGV[1])
			local newest = redis.call('ZREVRANGE', KEYS[1], 0, 0, 'WITHSCORES')
			redis.call('EXPIREAT', KEYS[1], newest[2])
		end
	elseif touch and now - tonumber(last) >= 60 then
		redis.call('HSET', KEYS[2], 'last_active', ARGV[4], 'ip', ARGV[5], 'ua', ARGV[6])
	end
	return 1
`)

func (c *refreshTokenCache) CheckLoginSession(
	ctx context.Context,
	userID int64,
	session service.LoginSession,
	managed, touch bool,
) (bool, error) {
	result, err := checkLoginSessionScript.Run(ctx, c.rdb, loginSessionKeys(userID, session.ID),
		session.ID, session.TokenVersion, session.ExpiresAt, session.LastActiveAt, session.IP, session.UserAgent,
		managed, touch,
	).Int()
	return result == 1, err
}

func (c *refreshTokenCache) ListLoginSessions(ctx context.Context, userID int64) ([]service.LoginSession, error) {
	now := time.Now().Unix()
	indexKey := loginSessionIndexKey(userID)
	index := c.rdb.Pipeline()
	index.ZRemRangeByScore(ctx, indexKey, "-inf", strconv.FormatInt(now, 10))
	ids := index.ZRange(ctx, indexKey, 0, -1)
	if _, err := index.Exec(ctx); err != nil {
		return nil, err
	}
	sessions := make([]service.LoginSession, 0, len(ids.Val()))
	pipe := c.rdb.Pipeline()
	rows := make([]*redis.MapStringStringCmd, 0, len(ids.Val()))
	for _, id := range ids.Val() {
		rows = append(rows, pipe.HGetAll(ctx, loginSessionKeys(userID, id)[1]))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	for i, row := range rows {
		fields := row.Val()
		expires, err := strconv.ParseInt(fields["expires"], 10, 64)
		if err != nil || expires <= now {
			continue
		}
		version, versionErr := strconv.ParseInt(fields["version"], 10, 64)
		lastActive, activityErr := strconv.ParseInt(fields["last_active"], 10, 64)
		if versionErr != nil || activityErr != nil {
			continue
		}
		sessions = append(sessions, service.LoginSession{
			ID: ids.Val()[i], IP: fields["ip"], UserAgent: fields["ua"], Method: fields["method"],
			TokenVersion: version, LastActiveAt: lastActive, ExpiresAt: expires,
		})
	}
	return c.appendLegacyLoginSessions(ctx, userID, sessions, now)
}

// 兼容升级前签发的刷新令牌：只读取当前用户已有索引，补齐仍有效的旧会话。
// 旧系统没有保存设备和登录方式，缺失字段保持为空；用户访问后由会话记录补齐。
func (c *refreshTokenCache) appendLegacyLoginSessions(ctx context.Context, userID int64, sessions []service.LoginSession, now int64) ([]service.LoginSession, error) {
	hashes, err := c.GetUserTokenHashes(ctx, userID)
	if err != nil || len(hashes) == 0 {
		return sessions, err
	}
	pipe := c.rdb.Pipeline()
	tokens := make([]*redis.StringCmd, 0, len(hashes))
	for _, hash := range hashes {
		tokens = append(tokens, pipe.Get(ctx, refreshTokenKey(hash)))
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return nil, err
	}
	positions := make(map[string]int, len(sessions))
	for index, session := range sessions {
		positions[session.ID] = index
	}
	for _, item := range tokens {
		var data service.RefreshTokenData
		if item.Err() != nil || json.Unmarshal([]byte(item.Val()), &data) != nil ||
			data.UserID != userID || data.FamilyID == "" || data.ExpiresAt.Unix() <= now {
			continue
		}
		if index, found := positions[data.FamilyID]; found {
			if data.ExpiresAt.Unix() > sessions[index].ExpiresAt {
				sessions[index].ExpiresAt = data.ExpiresAt.Unix()
			}
			continue
		}
		positions[data.FamilyID] = len(sessions)
		sessions = append(sessions, service.LoginSession{
			ID: data.FamilyID, TokenVersion: data.TokenVersion,
			LastActiveAt: data.CreatedAt.Unix(), ExpiresAt: data.ExpiresAt.Unix(),
		})
	}
	return sessions, nil
}

var revokeLoginSessionScript = redis.NewScript(`
	local ttl = tonumber(ARGV[2])
	local expires = tonumber(redis.call('HGET', KEYS[2], 'expires') or '0')
	ttl = math.max(ttl, expires - tonumber(ARGV[4]))
	redis.call('SET', KEYS[3], '1', 'EX', ttl)
	local hash = redis.call('HGET', KEYS[2], 'refresh_hash')
	if hash then redis.call('DEL', ARGV[3] .. hash) end
	local legacy = redis.call('SMEMBERS', KEYS[4])
	for _, legacyHash in ipairs(legacy) do
		redis.call('DEL', ARGV[3] .. legacyHash)
	end
	redis.call('DEL', KEYS[4])
	redis.call('DEL', KEYS[2])
	redis.call('ZREM', KEYS[1], ARGV[1])
	return 1
`)

func (c *refreshTokenCache) RevokeLoginSession(ctx context.Context, userID int64, id string, ttl time.Duration) error {
	keys := append(loginSessionKeys(userID, id), tokenFamilyKey(id))
	return revokeLoginSessionScript.Run(ctx, c.rdb, keys,
		id, max(1, int64(ttl.Seconds())), refreshTokenKeyPrefix, time.Now().Unix(),
	).Err()
}
