package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tidwall/gjson"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const videoDue = videoNS + "due"

// 只检查有界到期窗口，按用户、账号轮转，逾期任务不受单轮上限影响。
// 同一个配额池收到 429 时整体后移，不占用健康供应商的执行槽。
var leaseVideo = redis.NewScript(`
local now, limit = tonumber(ARGV[1]), tonumber(ARGV[2])
local due = redis.call('zrangebyscore',KEYS[1],'-inf',now,'WITHSCORES','LIMIT',0,limit*4)
local ids, users, accounts, deferred = {}, {}, {}, {}
local function claim(id)
  redis.call('zadd',KEYS[1],ARGV[3],id)
  redis.call('setex',KEYS[2]..id,45,ARGV[4])
  table.insert(ids,id)
end
for i=1,#due,2 do
  if #ids >= limit then break end
  local id = due[i]
  local route = redis.call('get',KEYS[3]..id)
  if not route then
    claim(id)
  else
    local user, account, pool = string.match(route,'^(%d+):(%d+):(.+)$')
    local pause = redis.call('pttl',KEYS[4]..pool)
    if pause > 0 then
      redis.call('zadd',KEYS[1],now+pause+(i*19)%500,id)
    elseif now-tonumber(due[i+1]) >= 3000 or not users[user] and not accounts[account] then
      claim(id)
      users[user] = (users[user] or 0)+1
      accounts[account] = (accounts[account] or 0)+1
    else
      table.insert(deferred,{id,user,account})
    end
  end
end
for _,row in ipairs(deferred) do
  if #ids >= limit then break end
  local user,account = row[2],row[3]
  if (users[user] or 0) < 25 and (accounts[account] or 0) < 48 then
    claim(row[1])
    users[user] = (users[user] or 0)+1
    accounts[account] = (accounts[account] or 0)+1
  end
end
return ids`)
var finishVideo = redis.NewScript(`if redis.call('get',KEYS[2])~=ARGV[1] then return 0 end redis.call('del',KEYS[2]);if ARGV[3]=='0' then redis.call('zrem',KEYS[1],ARGV[2]) else redis.call('zadd',KEYS[1],ARGV[3],ARGV[2]) end;return 1`)

func (v *VideoTasks) enqueue(ctx context.Context, id string, d time.Duration) {
	v.cache.ZAddNX(ctx, videoDue, redis.Z{Member: id, Score: float64(time.Now().Add(d).UnixMilli())})
}

var videoTiming = redis.NewScript(`
local last = tonumber(redis.call('get',KEYS[1]))
local sample = tonumber(ARGV[1])
if last then sample = math.floor((last*7+sample)/8) end
return redis.call('setex',KEYS[1],86400,sample)`)

func (t *VideoTask) timingKey() string {
	return videoNS + "duration:" + t.Provider + ":" + t.Upstream
}

func (v *VideoTasks) pollDelay(ctx context.Context, t *VideoTask, first bool) time.Duration {
	seconds, _ := v.cache.Get(ctx, t.timingKey()).Int64()
	if seconds > 0 {
		left := time.Duration(seconds)*time.Second - time.Since(t.Created)
		if left > 0 {
			return time.Duration(max(2, min(25, int(left.Seconds()/3)))) * time.Second
		}
	}
	if first {
		return 2 * time.Second
	}
	if t.Phase == "queued" {
		return 10 * time.Second
	}
	return 4 * time.Second
}
func (v *VideoTasks) refresh(ctx context.Context, t *VideoTask) {
	// 缺失的明细必须先补齐，避免链接刷新覆盖待补写状态。
	if t.Phase != "completed" {
		return
	}
	if !v.cache.SetNX(ctx, videoNS+"refresh:"+t.ID, "1", 10*time.Second).Val() {
		return
	}
	copy := *t
	copy.Phase = "refresh"
	copy.Rechecked = time.Now().UTC()
	copy.DeliveryChecks = 0
	if v.change(ctx, &copy, "") == nil {
		v.enqueue(ctx, t.ID, 0)
	}
}
func (v *VideoTasks) pause(ctx context.Context, t *VideoTask, h http.Header) {
	s := h.Get("Retry-After")
	n, _ := strconv.Atoi(s)
	if ts, e := http.ParseTime(s); e == nil {
		n = int(time.Until(ts).Seconds())
	}
	v.cache.Set(ctx, videoNS+"pause:"+t.Pool, 1, time.Duration(max(n, 3))*time.Second)
}
func (v *VideoTasks) run(ctx context.Context) {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	slow := time.NewTicker(5 * time.Second)
	defer slow.Stop()
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		v.flush(end)
	}()
	v.wg.Go(func() { v.settlementLoop(ctx) })
	v.recoverJobs(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-slow.C:
			v.recoverJobs(ctx)
			v.flush(ctx)
			v.maintain(ctx)
		case <-tick.C:
			if n := cap(v.poll) - len(v.poll); n > 0 {
				now := time.Now()
				lease := uuid.NewString()
				ids, e := leaseVideo.Run(ctx, v.cache, []string{videoDue, videoNS + "lease:", videoNS + "route:", videoNS + "pause:"}, now.UnixMilli(), n, now.Add(45*time.Second).UnixMilli(), lease).StringSlice()
				if e == nil {
					for _, id := range ids {
						v.poll <- struct{}{}
						v.wg.Go(func() { defer func() { <-v.poll }(); v.pollOne(ctx, id, lease) })
					}
				}
			}

		}
	}
}

func (v *VideoTasks) maintain(ctx context.Context) {
	work, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// 工作线程领取任务时会推迟 settle_after，积压时长按最近一次实际进度计算。
	var delayed bool
	if err := v.db.QueryRowContext(work, `SELECT EXISTS (SELECT 1 FROM video_tasks WHERE settle_after IS NOT NULL AND updated_at < now()-interval '1 minute')`).Scan(&delayed); err != nil {
		return
	}
	if delayed {
		if v.cache.SetNX(work, videoNS+"backlog", 1, 15*time.Second).Val() {
			slog.Warn("视频结算积压，暂停受理新任务")
		}
		return
	}
	if v.s.cfg == nil || v.s.cfg.Gateway.VideoTaskRetentionDays <= 0 {
		return
	}
	// 清理只跟随明确配置的保留期运行。保留本月账单、尚可下载或仍有争议的记录。
	if !v.cache.SetNX(work, videoNS+"cleanup", 1, 5*time.Second).Val() {
		return
	}
	_, err := v.db.ExecContext(work, `WITH batch AS (
 SELECT id FROM video_tasks
 WHERE created_at < now() - $1 * interval '1 day' AND updated_at < least(date_trunc('month',now()),now()-$1 * interval '1 day')
 AND (last_transfer_at IS NULL OR last_transfer_at < least(date_trunc('month',now()),now()-$1 * interval '1 day'))
 AND phase IN ('completed','failed','expired','refunded') AND funds IN ('charged','released','test','refunded')
 AND recover_at IS NULL AND settle_after IS NULL
 AND (snapshot->>'Expires' IS NULL OR (snapshot->>'Expires')::timestamptz < now())
 ORDER BY created_at,id LIMIT 500 FOR UPDATE SKIP LOCKED
) DELETE FROM video_tasks t USING batch WHERE t.id=batch.id`, v.s.cfg.Gateway.VideoTaskRetentionDays)
	if err != nil && ctx.Err() == nil {
		slog.Warn("视频历史清理暂缓", "error", err)
	}
}

// 结算由数据库驱动，Redis 故障或上游查询超时都不占用领取线程。
func (v *VideoTasks) settlementLoop(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		delay := 650 * time.Millisecond
		if len(v.settle) == cap(v.settle) || v.settleBatch(ctx) {
			delay = 8 * time.Millisecond
		}
		timer.Reset(delay)
	}
}
func (v *VideoTasks) recoverJobs(ctx context.Context) {
	rows, e := v.db.QueryContext(ctx, `WITH due AS (SELECT id FROM video_tasks WHERE recover_at<=now() ORDER BY recover_at,id LIMIT 512 FOR UPDATE SKIP LOCKED) UPDATE video_tasks t SET recover_at=now()+interval '2 minutes' FROM due WHERE due.id=t.id RETURNING t.id,t.phase`)
	if e != nil {
		return
	}
	ids := []string{}
	for rows.Next() {
		var id, p string
		if rows.Scan(&id, &p) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) > 0 {
		jobs := make([]redis.Z, 0, len(ids))
		for _, id := range ids {
			jobs = append(jobs, redis.Z{Member: id, Score: float64(time.Now().UnixMilli() + rand.Int64N(1000))})
		}
		v.cache.ZAddNX(ctx, videoDue, jobs...)
	}
}
func (v *VideoTasks) pollOne(parent context.Context, id, lease string) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	delay := time.Second * 4
	defer func() {
		var at int64
		if delay > 0 {
			at = time.Now().Add(delay + time.Duration(rand.IntN(750))*time.Millisecond).UnixMilli()
		}
		finishVideo.Run(parent, v.cache, []string{videoDue, videoNS + "lease:" + id}, lease, id, at)
	}()
	var t VideoTask
	if data, e := v.cache.Get(ctx, videoNS+"job:"+id).Bytes(); e != nil || json.Unmarshal(data, &t) != nil {
		stored, e := taskFromRow(v.db.QueryRowContext(ctx, "SELECT snapshot FROM video_tasks WHERE id=$1", id))
		if e != nil {
			return
		}
		t = *stored
		v.publish(ctx, &t)
	}
	switch t.Phase {
	case "prepared":
		t.Phase = "releasing"
		t.Reason = "提交前中断"
	case "sending":
		t.Phase = "review"
		t.Reason = "上游是否受理待确认"
	case "running", "queued", "refresh", "verifying":
		age := time.Since(t.Created)
		if !t.Rechecked.IsZero() {
			age = time.Since(t.Rechecked)
		}
		if age > t.pollLimit() {
			t.Phase = "review"
			t.Reason = "生成超过核对时限"
			if v.change(ctx, &t, "") == nil {
				delay = 0
			}
			return
		}
		if v.budget(ctx, &t, false) != nil {
			delay = time.Second
			return
		}
		a, e := v.s.accountRepo.GetByID(ctx, t.Account)
		if e != nil {
			if age > time.Hour {
				t.Phase = "review"
				t.Reason = "原账号不可用"
				if v.change(ctx, &t, "") == nil {
					delay = 0
				}
				return
			}
			delay = 30 * time.Second
			return
		}
		before := t.Phase
		resp, e := v.request(ctx, &t, a, "status", nil, nil)
		var data []byte
		if e == nil {
			data, e = videoRead(resp)
			if resp.StatusCode == 429 {
				v.pause(ctx, &t, resp.Header)
			}
			if resp.StatusCode != 200 {
				e = errors.New("视频查询暂不可用")
			}
		}
		if e != nil {
			n := v.cache.Incr(ctx, videoNS+"retry:"+id).Val()
			v.cache.Expire(ctx, videoNS+"retry:"+id, time.Hour)
			delay = time.Second << min(n, 7)
			if n < 20 && age < t.pollLimit() {
				return
			}
			t.Phase = "review"
			t.Reason = "上游状态持续不可用"
		} else {
			v.cache.Del(ctx, videoNS+"retry:"+id)
			v.observe(ctx, &t, a, data)
		}
		if t.Phase == before && (before == "running" || before == "queued") {
			if age < t.pollLimit() {
				delay = v.pollDelay(ctx, &t, false)
				t.Checked = time.Now()
				v.publish(ctx, &t)
				return
			}
			t.Phase = "review"
			t.Reason = "生成超过核对时限"
		}
	default:
		delay = 0
		return
	}
	if v.cache.Get(ctx, videoNS+"lease:"+id).Val() != lease {
		return
	}
	if e := v.change(ctx, &t, ""); e == nil || errors.Is(e, ErrVideoChanged) {
		if e == nil && t.Phase == "settling" && t.Rechecked.IsZero() && t.DeliveryChecks == 0 {
			videoTiming.Run(ctx, v.cache, []string{t.timingKey()}, max(1, min(3600, int(t.Checked.Sub(t.Created).Seconds()))))
		}
		if t.Phase == "verifying" || t.Phase == "refresh" {
			delay = time.Second << min(t.DeliveryChecks, 6)
		} else if t.Phase != "running" && t.Phase != "queued" {
			delay = 0
		}
	}
}
func (v *VideoTasks) observe(ctx context.Context, t *VideoTask, a *Account, b []byte) {
	t.Checked = time.Now().UTC()
	if t.Connection.Protocol == PlatformMiniMax {
		if wrapped := gjson.GetBytes(b, "task"); wrapped.IsObject() {
			b = []byte(wrapped.Raw)
		}
	}
	if remote := videoJSON(b, "id", "request_id", "task_id", "data.task_id", "data.id"); remote != "" && remote != t.Remote {
		t.Phase = "review"
		t.Reason = "上游任务号不一致"
		return
	}
	// 原生任务仅保留有限的标量元数据，不落盘提示词、媒体或完整响应。
	for _, field := range []string{"seed", "ratio", "fps", "frames", "framespersecond", "priority", "progress", "updated_at", "completed_at", "service_tier", "execution_expires_after"} {
		value := gjson.GetBytes(b, field)
		if value.Type == gjson.Number || value.Type == gjson.String && len(value.Str) <= 32 && !strings.ContainsAny(value.Str, "/?#") {
			if t.Meta == nil {
				t.Meta = map[string]any{}
			}
			t.Meta[field] = value.Value()
		}
	}
	status := strings.ToLower(videoJSON(b, "status", "state", "data.status", "data.state"))
	if t.Connection.Protocol == "ark" {
		t.arkObserve(b, status, a)
	}
	refresh := t.Phase == "refresh"
	verifying := t.Phase == "verifying"
	switch status {
	case "pending", "processing", "running", "in_progress", "submitted", "queued", "waiting":
		if refresh || verifying {
			t.Phase = "review"
			t.Reason = "上游终态冲突"
		} else if status != "queued" && status != "waiting" {
			t.Phase = "running"
		}
		return
	case "failed", "failure", "error", "cancelled", "canceled", "expired":
		if refresh && status == "expired" && t.Funds != "reserved" {
			t.Phase = "expired"
			t.Reason = "上游已清理文件"
		} else if refresh || verifying || status == "expired" && t.Connection.Protocol != "ark" {
			t.Phase = "review"
			t.Reason = "文件过期或结果待核对"
		} else {
			t.Phase = "releasing"
			t.Reason = "上游已确认失败或取消"
			if t.Ark != nil {
				switch t.Ark.Status {
				case "cancelled":
					t.Reason = "上游确认取消"
				case "expired":
					t.Reason = "方舟任务已超时"
				}
				if t.Ark.ErrorCode != "" {
					t.Reason += "（" + t.Ark.ErrorCode + "）"
				}
			}
		}
		return
	case "completed", "succeeded", "done", "success", "finished":
	default:
		return
	}
	if refresh || verifying {
		t.Delivery = v.delivery(ctx, t, a, b)
		if t.Delivery == "" {
			t.waitForDelivery()
			return
		}
		t.Reason = ""
		if refresh {
			t.Phase = "completed"
			return
		}
		t.prepareSettlement()
		return
	}
	if s := videoJSON(b, "video.duration", "duration", "seconds", "data.duration", "usage.duration"); s != "" {
		n, e := strconv.ParseFloat(s, 64)
		if e != nil || math.IsNaN(n) || n <= 0 || n > 86400 {
			t.Phase = "review"
			t.Reason = "时长待核对"
			return
		}
		t.Facts.Seconds = int(math.Ceil(n))
		t.Facts.Auto = false
	} else if frames := gjson.GetBytes(b, "frames").Int(); t.Connection.Protocol == "ark" && frames > 0 {
		fps := gjson.GetBytes(b, "framespersecond").Int()
		if fps <= 0 {
			fps = 24
		}
		t.Facts.Seconds = max(1, int(frames/fps))
		t.Facts.Auto = false
	} else if t.Facts.Auto {
		t.Phase = "review"
		t.Reason = "缺少实际时长"
		return
	}
	if s := videoJSON(b, "video.resolution", "resolution", "data.resolution"); s != "" {
		r, ok := videoTaskResolution(s)
		if !ok {
			t.Phase = "review"
			t.Reason = "清晰度待核对"
			return
		}
		t.Facts.Resolution = r
	}
	if audio := readVideoAudioFlag(gjson.ParseBytes(b), "generate_audio", "with_audio", "audio", "sound"); audio != nil {
		t.Facts.Audio = *audio
	}
	t.Facts.Tokens, _ = strconv.Atoi(videoJSON(b, "usage.completion_tokens", "usage.output_tokens", "usage.total_tokens", "data.usage.total_tokens", "usage.tokens"))
	if t.Connection.Protocol == PlatformMiniMax && !t.miniMaxUsage(b) {
		t.Phase, t.Reason = "review", "H3 参考素材或时长用量待核对"
		return
	}
	t.BaseCost = nil
	if cost, ok := t.Cost.amount(t.Facts, false); ok {
		t.BaseCost = &cost
	}
	if t.Delivery = v.delivery(ctx, t, a, b); t.Delivery == "" {
		t.waitForDelivery()
		return
	}
	t.prepareSettlement()
}

// 生成和文件就绪可能存在时间差。只重查原任务，保留第一次完成时拿到的用量。
func (t *VideoTask) waitForDelivery() {
	t.DeliveryChecks++
	t.Reason = "正在确认文件是否就绪"
	if t.Funds == "reserved" {
		t.Phase = "verifying"
	}
	if t.DeliveryChecks >= 5 {
		t.Phase = "review"
		t.Reason = "无法确认文件可用，交付待核对"
	}
}

func (t *VideoTask) prepareSettlement() {
	if !t.Admin {
		total, ok := t.Sale.amount(t.Facts, false)
		charge := QuantizeUsageBillingAmount(total * t.Rate)
		if !ok || charge > t.Hold {
			t.Phase = "review"
			t.Reason = "用量缺失或实际费用超出预留"
			return
		}
		t.Total = total
		t.Charge = charge
	}
	t.Phase = "settling"
	t.Reason = ""
}
func (v *VideoTasks) settleBatch(ctx context.Context) bool {
	n := cap(v.settle) - len(v.settle)
	if n <= 0 {
		return false
	}
	rows, e := v.db.QueryContext(ctx, `WITH due AS (SELECT id FROM video_tasks WHERE settle_after<=now() ORDER BY settle_after,id LIMIT $1 FOR UPDATE SKIP LOCKED) UPDATE video_tasks t SET settle_after=now()+interval '30 seconds' FROM due WHERE due.id=t.id RETURNING snapshot`, n)
	if e != nil {
		return false
	}
	var batch []*VideoTask
	for rows.Next() {
		var b []byte
		t := new(VideoTask)
		if rows.Scan(&b) == nil && json.Unmarshal(b, t) == nil {
			batch = append(batch, t)
		}
	}
	rows.Close()
	for _, t := range batch {
		v.settle <- struct{}{}
		v.wg.Go(func() {
			defer func() { <-v.settle }()
			work, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			if e := v.finish(work, t); e != nil && !errors.Is(e, ErrVideoChanged) {
				slog.Warn("视频结算待恢复", "task", t.ID, "error", e)
			}
		})
	}
	return len(batch) > 0
}
func (v *VideoTasks) finish(ctx context.Context, t *VideoTask) error {
	if t.Phase == "releasing" && t.Funds == "reserved" {
		t.Phase = "failed"
		t.Funds = "released"
		t.Charge = 0
		return v.change(ctx, t, "release")
	}
	if t.Phase == "settling" && t.Funds == "reserved" {
		if t.Admin {
			t.Phase = "completed"
			t.Funds = "test"
			return v.change(ctx, t, "")
		}
		t.Funds = "charged"
		t.Phase = "logging"
		if e := v.change(ctx, t, "capture"); e != nil {
			return e
		}
	}
	if t.Phase != "logging" || t.Funds != "charged" {
		return ErrVideoChanged
	}
	ms := int(t.Checked.Sub(t.Created).Milliseconds())
	mode := "video"
	endpoint := "/v1/videos"
	if t.Operation == "ark" || t.Operation == PlatformMiniMax {
		endpoint = t.path("create")
	}
	up := t.path("create")
	log := &UsageLog{RequestID: t.ID, UserID: t.User, APIKeyID: t.Key, AccountID: t.Account, AccountNameSnapshot: &t.AccountName, AccountPlatformSnapshot: &t.Platform, GroupID: &t.Group, Model: t.Model, RequestedModel: t.Model, UpstreamModel: &t.Upstream, TotalCost: t.Total, ActualCost: t.Charge, AccountStatsCost: t.BaseCost, AccountRateMultiplier: &t.CostRate, RateMultiplier: t.Rate, OutputTokens: t.Facts.Tokens, OutputCost: t.Total, BillingMode: &mode, VideoCount: 1, VideoResolution: &t.Facts.Resolution, VideoDurationSeconds: &t.Facts.Seconds, DurationMs: &ms, CreatedAt: t.Checked, InboundEndpoint: &endpoint, UpstreamEndpoint: &up, RequestType: RequestTypeSync}
	if t.Funding != "balance" {
		log.BillingType = BillingTypeSubscription
	}
	if t.Channel > 0 {
		log.ChannelID = &t.Channel
	}
	if _, err := v.s.usageLogRepo.Create(ctx, log); err != nil {
		return err
	}
	var match bool
	if e := v.db.QueryRowContext(ctx, `SELECT actual_cost=$1 AND total_cost=$2 AND user_id=$3 AND account_id=$4 AND video_count=1 FROM usage_logs WHERE api_key_id=$5 AND request_id=$6`, t.Charge, t.Total, t.User, t.Account, t.Key, t.ID).Scan(&match); e != nil {
		return e
	}
	t.Phase = "completed"
	if !match {
		t.Phase = "review"
		t.Reason = "使用明细金额不一致"
	}
	return v.change(ctx, t, "")
}
