package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 只持久化路由和结算所需的事实。上游密钥、用户素材和签名地址不进入任务表。
type VideoTask struct {
	Ark                                             *arkMetadata   `json:",omitempty"`
	Meta                                            map[string]any `json:",omitempty"`
	ID, Remote, Provider, Model, Upstream           string
	Pool, Phase, Funds, Delivery, Reason, Operation string
	AccountName, Platform, AccountType, BaseHash    string
	Key, User, Group, Account, Version, Channel     int64
	Admin, Native, Quota, RateLimit, Daily, Weekly  bool
	FlatResponse                                    bool
	Connection                                      VideoConnection
	Sale, Cost                                      VideoRate
	Facts                                           VideoFacts
	Hold, Charge, Total, Rate, CostRate             float64
	BaseCost                                        *float64
	Created, Checked, Expires                       time.Time
	Rechecked                                       time.Time `json:",omitzero"`
	DeliveryChecks                                  int       `json:",omitempty"`
	Funding, UniversalHold                          string
	Actor                                           int64
	Note                                            string
}
type VideoLedger interface {
	VideoFunds(context.Context, *sql.Tx, *VideoTask, string) error
}
type VideoTasks struct {
	s                                             *OpenAIGatewayService
	db                                            *sql.DB
	cache                                         *redis.Client
	ledger                                        VideoLedger
	stop                                          context.CancelFunc
	wg                                            sync.WaitGroup
	reads                                         singleflight.Group
	poll, settle, create, load, readWait, streams chan struct{}
	transports                                    sync.Map
	trafficMu                                     sync.Mutex
	traffic                                       map[string]videoBytes
}

const videoNS = "video:{tasks}:"

var ErrVideoBusy = errors.New("视频任务额度已满，请稍后再试")
var ErrVideoChanged = errors.New("任务状态已变化，请刷新")
var ErrVideoConflict = errors.New("幂等键对应的请求内容不同")
var ErrVideoFunds = errors.New("余额或订阅剩余额度不足")

func (s *OpenAIGatewayService) StartVideos(db *sql.DB, c *redis.Client, l VideoLedger) {
	if s == nil || db == nil || c == nil || l == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v := &VideoTasks{traffic: make(map[string]videoBytes), s: s, db: db, cache: c, ledger: l, stop: cancel, poll: make(chan struct{}, 64), settle: make(chan struct{}, 12), create: make(chan struct{}, 32), load: make(chan struct{}, 16), readWait: make(chan struct{}, 128), streams: make(chan struct{}, 32)}
	s.Videos = v
	v.wg.Go(func() { v.run(ctx) })
}
func (s *OpenAIGatewayService) StopVideos() {
	if s != nil && s.Videos != nil {
		v := s.Videos
		v.stop()
		v.wg.Wait()
		v.transports.Range(func(_, c any) bool { c.(*http.Client).CloseIdleConnections(); return true })
	}
}
func (t *VideoTask) PublicID() string {
	if t.Native && t.Remote != "" {
		return t.Remote
	}
	return t.ID
}
func (t *VideoTask) key(id string) string {
	return fmt.Sprintf("%sstate:%d:%d:%d:%s", videoNS, t.User, t.Key, t.Group, id)
}
func (t *VideoTask) timing() (recoverAt, settleAt any) {
	switch t.Phase {
	case "sending", "prepared", "queued", "running", "refresh", "verifying":
		recoverAt = time.Now().Add(time.Minute)
	case "settling", "releasing", "logging":
		settleAt = time.Now()
	}
	return
}
func (v *VideoTasks) save(ctx context.Context, tx *sql.Tx, t *VideoTask) error {
	r, q := t.timing()
	t.Version++
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE video_tasks SET snapshot=$1,upstream_id=NULLIF($2,''),phase=$3,funds=$4,recover_at=$5,settle_after=$6,version=$7,updated_at=now() WHERE id=$8 AND version=$7-1`, string(b), t.Remote, t.Phase, t.Funds, r, q, t.Version, t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrVideoChanged
	}
	return nil
}
func (v *VideoTasks) change(ctx context.Context, t *VideoTask, action string) error {
	tx, e := v.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var version int64
	if e = tx.QueryRowContext(ctx, "SELECT version FROM video_tasks WHERE id=$1 FOR UPDATE", t.ID).Scan(&version); e != nil {
		return e
	}
	if version != t.Version {
		return ErrVideoChanged
	}
	if action != "" && !t.Admin {
		if e = v.ledger.VideoFunds(ctx, tx, t, action); e != nil {
			return e
		}
	}
	if e = v.save(ctx, tx, t); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	v.publish(ctx, t)
	if action != "" {
		v.invalidate(ctx, t)
	}
	return nil
}
func (v *VideoTasks) invalidate(ctx context.Context, t *VideoTask) {
	if !t.Admin && v.s.billingCacheService != nil {
		b := v.s.billingCacheService
		_ = b.InvalidateUserBalance(ctx, t.User)
		_ = b.InvalidateAPIKeyRateLimit(ctx, t.Key)
	}
}

var videoPublish = redis.NewScript(`local old=redis.call('get',KEYS[1]); if not old or tonumber(old)<=tonumber(ARGV[1]) then redis.call('setex',KEYS[1],ARGV[3],ARGV[1]); for i=2,#KEYS do redis.call('setex',KEYS[i],ARGV[3],ARGV[2]) end end return 1`)

func (v *VideoTasks) publish(ctx context.Context, t *VideoTask) {
	b, _ := json.Marshal(t)
	ttl := 20
	if t.Funds != "reserved" && t.Phase != "refresh" {
		ttl = 300
	}
	keys := []string{videoNS + "version:" + t.ID, t.key(t.ID), videoNS + "job:" + t.ID}
	if t.Native && t.Remote != "" {
		keys = append(keys, t.key(t.Remote))
	}
	videoPublish.Run(ctx, v.cache, keys, t.Version, b, ttl)
	if t.Pool != "" && (t.Phase == "queued" || t.Phase == "running" || t.Phase == "refresh" || t.Phase == "verifying") {
		v.cache.SetNX(ctx, videoNS+"route:"+t.ID, fmt.Sprintf("%d:%d:%s", t.User, t.Account, t.Pool), 5*time.Minute)
	}
}
func taskFromRow(row *sql.Row) (*VideoTask, error) {
	var b []byte
	if e := row.Scan(&b); e != nil {
		return nil, e
	}
	var t VideoTask
	if e := json.Unmarshal(b, &t); e != nil {
		return nil, e
	}
	return &t, nil
}
func isLocalVideoID(id string) bool {
	if len(id) != 36 || !strings.HasPrefix(id, "vid_") {
		return false
	}
	for _, c := range id[4:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func (v *VideoTasks) Lookup(ctx context.Context, u, k, g int64, id string) (*VideoTask, error) {
	if id == "" || len(id) > 256 {
		return nil, sql.ErrNoRows
	}
	key := (&VideoTask{User: u, Key: k, Group: g}).key(id)
	if b, e := v.cache.Get(ctx, key).Bytes(); e == nil {
		var t VideoTask
		if json.Unmarshal(b, &t) == nil && t.User == u && t.Key == k && t.Group == g && (id == t.ID || id == t.PublicID()) {
			return &t, nil
		}
	}
	val, e, _ := v.reads.Do(key, func() (any, error) {
		// 缓存同时失效时只允许有限请求等待数据库，避免短促的并发尖峰直接变成 429。
		select {
		case v.readWait <- struct{}{}:
			defer func() { <-v.readWait }()
		default:
			return nil, ErrVideoBusy
		}
		timer := time.NewTimer(60 * time.Millisecond)
		defer timer.Stop()
		select {
		case v.load <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, ErrVideoBusy
		}
		var t *VideoTask
		var e error
		if isLocalVideoID(id) {
			t, e = taskFromRow(v.db.QueryRowContext(ctx, "SELECT snapshot FROM video_tasks WHERE id=$1 AND user_id=$2 AND api_key_id=$3 AND group_id=$4", id, u, k, g))
		} else {
			t, e = taskFromRow(v.db.QueryRowContext(ctx, `SELECT snapshot FROM video_tasks WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND upstream_id=$4 AND snapshot->>'Native'='true' ORDER BY created_at DESC LIMIT 1`, u, k, g, id))
		}
		<-v.load
		if e == nil {
			v.publish(ctx, t)
		}
		return t, e
	})
	if e != nil {
		return nil, e
	}
	copy := *(val.(*VideoTask))
	return &copy, nil
}
func (v *VideoTasks) duplicate(ctx context.Context, t *VideoTask, idem, digest string) (*VideoTask, error) {
	if idem == "" {
		return nil, nil
	}
	var b []byte
	var hash string
	e := v.db.QueryRowContext(ctx, `SELECT snapshot,digest FROM video_tasks WHERE user_id=$1 AND api_key_id=$2 AND idem=$3`, t.User, t.Key, idem).Scan(&b, &hash)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if digest != hash {
		return nil, ErrVideoConflict
	}
	var old VideoTask
	if e = json.Unmarshal(b, &old); e != nil {
		return nil, e
	}
	if old.Group != t.Group {
		return nil, ErrVideoConflict
	}
	return &old, nil
}
func (v *VideoTasks) reserve(ctx context.Context, t *VideoTask, idem, digest string) error {
	tx, err := v.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 按固定顺序锁定配额范围。丢失 Redis 时仍保留真实在途数，锁只持有到预留提交。
	for _, key := range []string{"pool:" + t.Pool, fmt.Sprint("account:", t.Account), fmt.Sprint("user:", t.User)} {
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 37))", key); err != nil {
			return err
		}
	}
	var full bool
	err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE account_id=$1)>=$2 OR count(*) FILTER(WHERE pool=$3)>=$4 OR count(*) FILTER(WHERE user_id=$5)>=500 OR count(*) FILTER(WHERE api_key_id=$6)>=250 FROM video_tasks WHERE funds='reserved' AND (account_id=$1 OR pool=$3 OR user_id=$5 OR api_key_id=$6)`, t.Account, t.Connection.MaxPending, t.Pool, t.Connection.PollRPS*8, t.User, t.Key).Scan(&full)
	if err != nil {
		return err
	}
	if full {
		return ErrVideoBusy
	}
	t.ID = "vid_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Phase = "prepared"
	t.Funds = "reserved"
	t.Version = 1
	t.Created = time.Now().UTC()
	t.Checked = t.Created
	res, err := tx.ExecContext(ctx, `INSERT INTO video_tasks(id,user_id,api_key_id,group_id,account_id,provider,model,idem,digest,pool,phase,funds,snapshot,recover_at) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,'prepared','reserved','{}',now()+interval '1 minute') ON CONFLICT DO NOTHING`, t.ID, t.User, t.Key, t.Group, t.Account, t.Provider, t.Model, idem, digest, t.Pool)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVideoConflict
	}
	if !t.Admin {
		if err = v.ledger.VideoFunds(ctx, tx, t, "reserve"); err != nil {
			return err
		}
	}
	if err = v.save(ctx, tx, t); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	v.invalidate(ctx, t)
	t.Phase = "sending"
	return v.change(ctx, t, "")
}
