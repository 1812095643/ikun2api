package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"sort"
	"strings"
	"time"
)

var ErrVideoIneligible = errors.New("视频账号暂不具备生成权限")
var ErrVideoLegacy = errors.New("历史视频协议")
var videoBudget = redis.NewScript(`for i,key in ipairs(KEYS) do if tonumber(redis.call('get',key) or '0')>=tonumber(ARGV[i]) then return 0 end end for i,key in ipairs(KEYS) do if redis.call('incr',key)==1 then redis.call('expire',key,1) end end return 1`)

func (v *VideoTasks) budget(ctx context.Context, t *VideoTask, submit bool) error {
	blocked := []string{videoNS + "pause:" + t.Pool}
	if submit {
		blocked = append(blocked, videoNS+"backlog")
	}
	if v.cache.Exists(ctx, blocked...).Val() > 0 {
		return ErrVideoBusy
	}
	key := videoNS + "poll:"
	n := max(1, t.Connection.PollRPS*8/10)
	if submit {
		key = videoNS + "submit:"
		n = max(1, t.Connection.PollRPS/5)
	}
	ok, e := videoBudget.Run(ctx, v.cache, []string{key + t.Pool, key + t.Provider, key + fmt.Sprint("account:", t.Account), key + fmt.Sprint("user:", t.User), key + fmt.Sprint("key:", t.Key)}, n, 2000, n, 500, 250).Int()
	if e != nil {
		return e
	}
	if ok == 0 {
		return ErrVideoBusy
	}
	return nil
}
func videoGroupAccount(g *Group, a *Account) bool {
	if g == nil {
		return true
	}
	return !(g.RequireOAuthOnly && a.Type == AccountTypeAPIKey || g.RequirePrivacySet && !a.IsPrivacySet())
}
func videoAccount(a *Account, model, op string) (VideoConnection, bool) {
	cfg := a.VideoConnection()
	if a.IsMiniMax() || cfg.Provider == PlatformMiniMax || op == PlatformMiniMax {
		if !a.IsMiniMax() || a.Type != AccountTypeAPIKey || cfg.Provider != PlatformMiniMax || a.GetCredential("account_mode") == "coding" || miniMaxVideoModel(a.GetMappedModel(model)) == "" {
			return cfg, false
		}
	} else if a.Platform != PlatformGrok && a.Platform != PlatformOpenAI {
		return cfg, false
	}
	if cfg.Provider == "" {
		if a.IsGrok() && (op != "ark" && (strings.Contains(model, "video") || op != "")) {
			cfg.Provider = "grok"
			cfg.Protocol = "xai"
		} else if a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilitySeedance) && (op == "ark" || strings.Contains(model, "seedance")) {
			cfg.Provider = "seedance"
			cfg.Protocol = "ark"
		} else {
			return cfg, false
		}
	}
	if cfg.Protocol == "ark" && (a.Platform != PlatformOpenAI || a.Type != AccountTypeAPIKey || strings.TrimSpace(a.GetCredential("api_key")) == "" || strings.TrimSpace(a.GetCredential("base_url")) == "") {
		return cfg, false
	}
	if (op == "ark" && cfg.Protocol != "ark") || (op == "edits" || op == "extensions") && cfg.Protocol != "xai" {
		return cfg, false
	}
	if !validVideoPaths(cfg) || !a.IsVideoSchedulable() || a.IsQuotaExceeded() || !a.AllowsConfiguredModel(model) {
		return cfg, false
	}
	mapping := a.GetModelMapping()
	if len(mapping) > 0 {
		return cfg, mappingSupportsRequestedModel(mapping, model)
	}
	if cfg.Provider == "seedance" && op != "ark" && !strings.Contains(strings.ToLower(model), "seedance") && !strings.HasPrefix(model, "ep-") {
		return cfg, false
	}
	if cfg.Provider == "grok" && !strings.Contains(model, "video") && op == "" {
		return cfg, false
	}
	if !cfg.Only && cfg.Provider == "custom" {
		return cfg, false
	}
	if cfg.Provider == "muse" && model != "muse-video-2.0" {
		return cfg, false
	}
	return cfg, true
}

// 智能路由只使用本地账号配置。实际创建仍重新校验分组、模型、价格及额度。
func (v *VideoTasks) Matches(ctx context.Context, key *APIKey, model, op string) (bool, error) {
	if !GroupAllowsVideo(key.Group) || !key.Group.ModelAllowlist.Allows(model) {
		return false, nil
	}
	mapping, blocked := v.s.ResolveChannelMappingAndRestrict(ctx, key.GroupID, model)
	if blocked || v.s.channelService != nil && v.s.channelService.IsModelRestricted(ctx, key.Group.ID, model) {
		return false, nil
	}
	accounts, e := v.s.accountRepo.ListSchedulableByGroupID(ctx, key.Group.ID)
	if e != nil {
		return false, e
	}
	if mapping.MappedModel != "" {
		model = mapping.MappedModel
	}
	for i := range accounts {
		if _, ok := videoAccount(&accounts[i], model, op); ok && videoGroupAccount(key.Group, &accounts[i]) {
			return true, nil
		}
	}
	return false, nil
}
func (v *VideoTasks) Create(ctx context.Context, k *APIKey, adminAccount int64, op, idem string, m map[string]any, quote bool, check func(*Account) error) (*VideoTask, error) {
	if idem == "" || quote {
		return v.submit(ctx, k, adminAccount, op, idem, m, quote, check)
	}
	if len(idem) > 256 {
		return nil, ErrVideoConflict
	}
	// 只合并同一作用域内内容相同的创建。不同请求仍由数据库唯一约束裁决。
	payload, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	scope := fmt.Sprintf("create:%d:%d:%d:%d:%s:%s:%s", k.UserID, k.ID, derefGroupID(k.GroupID), adminAccount, op, videoHash(idem), videoHash(string(payload)))
	result, err, _ := v.reads.Do(scope, func() (any, error) { return v.submit(ctx, k, adminAccount, op, idem, m, quote, check) })
	if err != nil {
		return nil, err
	}
	t := result.(*VideoTask)
	if t == nil {
		return nil, ErrVideoChanged
	}
	copy := *t
	return &copy, nil
}
func (v *VideoTasks) submit(ctx context.Context, k *APIKey, adminAccount int64, op, idem string, m map[string]any, quote bool, check func(*Account) error) (*VideoTask, error) {
	model, _ := m["model"].(string)
	if len(idem) > 256 || model == "" {
		return nil, fmt.Errorf("请检查 model 和 Idempotency-Key")
	}
	t := &VideoTask{User: k.UserID, Key: k.ID, Admin: adminAccount > 0, Operation: op, Model: model, Funding: "balance", Quota: k.Quota > 0, RateLimit: k.RateLimit1d+k.RateLimit5h+k.RateLimit7d > 0}
	var accounts []Account
	var err error
	mapped := model
	if !t.Admin {
		if k.Group == nil || !GroupAllowsVideo(k.Group) || !k.Group.ModelAllowlist.Allows(model) {
			return nil, fmt.Errorf("当前分组未开放此视频模型")
		}
		t.Group = k.Group.ID
		if k.TeamID > 0 {
			return nil, ErrTeamBillingPath
		}
		if IsUniversalFunding(k) {
			t.Funding = "universal"
		}
	}
	b, _ := json.Marshal(m)
	digest := videoHash(fmt.Sprintf("%d:%s:%s", adminAccount, op, b))
	if old, e := v.duplicate(ctx, t, idem, digest); old != nil || e != nil {
		return old, e
	}
	select {
	case v.create <- struct{}{}:
		defer func() { <-v.create }()
	default:
		return nil, ErrVideoBusy
	}
	if t.Admin {
		a, e := v.s.accountRepo.GetByID(ctx, adminAccount)
		if e != nil {
			return nil, e
		}
		accounts = []Account{*a}
	} else {
		mapping, blocked := v.s.ResolveChannelMappingAndRestrict(ctx, &t.Group, model)
		if blocked || v.s.channelService != nil && v.s.channelService.IsModelRestricted(ctx, t.Group, model) {
			return nil, fmt.Errorf("该渠道未开放此模型")
		}
		if mapping.MappedModel != "" {
			mapped = mapping.MappedModel
		}
		t.Channel = mapping.ChannelID
		accounts, err = v.s.accountRepo.ListSchedulableByGroupID(ctx, t.Group)
		if err != nil {
			return nil, err
		}
		t.Rate = resolveVideoRateMultiplier(k, v.s.ResolveUserGroupRateMultiplier(ctx, t.User, t.Group, k.Group.RateMultiplier))
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		a, b := &accounts[i], &accounts[j]
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		return a.VideoConnection().Delivery != "proxy" && b.VideoConnection().Delivery == "proxy"
	})
	draft, e := v.arkDraft(ctx, t, m)
	if e != nil {
		return nil, e
	}
	if draft != nil {
		// 样片归属已校验，传给上游的只能是原账号签发的任务号。
		payload := make(map[string]any, len(m))
		for k, val := range m {
			payload[k] = val
		}
		payload["content"] = []any{map[string]any{"type": "draft_task", "draft_task": map[string]any{"id": draft.Remote}}}
		m = payload
	} else if !quote {
		v.rotateArk(ctx, t, accounts, mapped, op, k.Group)
	}
	var last error
	for i := range accounts {
		a := &accounts[i]
		cfg, ok := videoAccount(a, mapped, op)
		if draft != nil && (a.ID != draft.Account || cfg.Protocol != "ark") {
			continue
		}
		if !ok || !videoGroupAccount(k.Group, a) {
			continue
		}
		if check != nil {
			if e := check(a); e != nil {
				if errors.Is(e, ErrVideoIneligible) {
					last = e
					continue
				}
				return nil, e
			}
		}
		t.Account = a.ID
		t.AccountName = a.Name
		t.Platform = a.Platform
		t.AccountType = a.Type
		t.Daily = a.GetQuotaDailyLimit() > 0
		t.Weekly = a.GetQuotaWeeklyLimit() > 0
		t.Connection = cfg
		t.Provider = cfg.Provider
		t.Upstream = a.GetMappedModel(mapped)
		if t.Upstream == "" {
			t.Upstream = mapped
		}
		t.Native = !t.Admin && (op != "" || cfg.Provider == "grok" && !a.VideoOnly())
		t.CostRate = a.BillingRateMultiplier()
		t.BaseHash = videoHash(videoBase(a))
		if _, e := v.s.validateUpstreamBaseURL(videoBase(a)); e != nil {
			last = errors.New("请检查视频账号 Base URL")
			continue
		}
		credential := a.GetCredential("api_key")
		if credential == "" {
			credential = fmt.Sprint(a.ID)
		}
		t.Pool = videoHash(t.BaseHash + credential)[:24]
		if draft != nil && t.Pool != draft.Pool {
			continue
		}
		t.Ark = nil
		payload, e := videoBody(t, m)
		if e != nil {
			last = e
			continue
		}
		if draft != nil {
			t.arkMeta().DraftID = draft.PublicID()
			t.Facts.Seconds = draft.Facts.Seconds
			t.Facts.Auto = false
			t.Facts.Reference = draft.Facts.Reference
			t.Facts.Audio = draft.Facts.Audio
		}
		if !t.Admin {
			t.Sale, e = v.s.videoSale(ctx, k.Group, model, t.Facts)
			if e != nil {
				if a.Extra["video"] == nil && k.Group.VideoPolicy["enabled"] == nil && op == "ark" {
					return nil, ErrVideoLegacy
				}
				last = e
				continue
			}
			reserve, ok := t.Sale.amount(t.Facts, true)
			if !ok {
				last = errors.New("请设置视频预留上限")
				continue
			}
			t.Hold = QuantizeUsageBillingAmount(reserve * t.Rate)
		}
		t.Cost, _ = findVideoRate(videoDecode[[]VideoRate](a.Extra["video_costs"]), t.Upstream, "account")
		t.BaseCost = nil
		if amount, ok := t.Cost.amount(t.Facts, true); ok {
			t.BaseCost = &amount
		} else if t.Cost.Unit == "" {
			if estimate := resolveAccountStatsCost(ctx, v.s.channelService, v.s.billingService, a.ID, t.Group, t.Upstream, UsageTokens{}, 1, t.Hold, "", time.Now(), false, 1); estimate != nil {
				t.Cost = VideoRate{Price: estimate, Unit: "request", Source: "estimate"}
				t.BaseCost = estimate
			}
		}
		if quote {
			return t, nil
		}
		if e = v.budget(ctx, t, true); e != nil {
			last = e
			continue
		}
		if e = v.reserve(ctx, t, idem, digest); e != nil {
			if errors.Is(e, ErrVideoBusy) {
				last = e
				continue
			}
			if errors.Is(e, ErrVideoConflict) {
				return v.duplicate(ctx, t, idem, digest)
			}
			return nil, e
		}
		// 创建请求一旦发出，客户端断开也要完成绑定。上游受理状态未知时禁止换号重试。
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 35*time.Second)
		defer cancel()
		resp, e := v.request(work, t, a, "create", payload, nil)
		t.Phase = "review"
		t.Reason = "提交待确认，请勿重复创建"
		if e == nil {
			data, _ := videoRead(resp)
			switch {
			case resp.StatusCode >= 200 && resp.StatusCode < 300:
				remote := videoJSON(data, "id", "request_id", "task_id", "data.task_id", "data.id", "data.request_id")
				if videoIDPattern.MatchString(remote) {
					t.Remote = remote
					t.Phase = "queued"
					t.Reason = ""
					if videoJSON(data, "status", "data.status") != "" {
						v.observe(work, t, a, data)
					}
				}
			case resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 408 && resp.StatusCode != 409:
				t.Phase = "releasing"
				t.Reason = fmt.Sprintf("上游 %s 返回 %d，请检查模型和参数", t.path("create"), resp.StatusCode)
				if t.Connection.Protocol == "ark" {
					t.arkMeta().HTTPStatus = resp.StatusCode
					t.Ark.ErrorCode = arkErrorCode(data, a)
					if t.Ark.ErrorCode != "" {
						t.Reason += "（" + t.Ark.ErrorCode + "）"
					}
				}
				if resp.StatusCode == 429 {
					v.pause(work, t, resp.Header)
				}
			}
		}
		persist, done := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
		defer done()
		if e = v.change(persist, t, ""); e != nil {
			return nil, e
		}
		if t.Phase == "queued" || t.Phase == "running" || t.Phase == "verifying" {
			v.enqueue(persist, t.ID, v.pollDelay(persist, t, true))
		}
		return t, nil
	}
	if idem != "" {
		if old, e := v.duplicate(ctx, t, idem, digest); old != nil || e != nil {
			return old, e
		}
	}
	if last != nil {
		return nil, last
	}
	return nil, errors.New("没有匹配该模型和协议的可用视频账号")
}
