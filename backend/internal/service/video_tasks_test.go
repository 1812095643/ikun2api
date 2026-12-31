//go:build unit

package service

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestVideoTaskArkNativeAndCompatibility(t *testing.T) {
	task := VideoTask{Upstream: "ep-42", Model: "doubao-seedance-2-6-261215", Operation: "ark", Connection: VideoConnection{Protocol: "ark"}}
	body := []byte(`{"model":"doubao-seedance-2-6-261215","content":[{"type":"text","text":"test"}],"return_last_frame":true,"seed":1234567890123456789,"extra":{"nested":true}}`)
	input, err := ParseVideoInput("application/json", body)
	require.NoError(t, err)
	out, err := videoBody(&task, input)
	require.NoError(t, err)
	require.Equal(t, "", videoJSON(out, "duration", "resolution"))
	require.True(t, task.Facts.Auto)
	require.Equal(t, 30, task.Facts.Seconds)
	require.Equal(t, "1234567890123456789", videoJSON(out, "seed"))
	require.Equal(t, "ep-42", videoJSON(out, "model"))
	require.Equal(t, "true", videoJSON(out, "extra.nested"))
	task.Operation = ""
	out, err = videoBody(&task, map[string]any{"prompt": "go", "reference_images": []any{"a", "b"}, "reference_video": "v", "reference_audio": "s", "size": "4K", "seconds": 30, "audio": false})
	require.NoError(t, err)
	require.Equal(t, "reference_audio", videoJSON(out, "content.4.role"))
	require.Equal(t, "4k", videoJSON(out, "resolution"))
	require.True(t, task.Facts.Reference)
	require.False(t, task.Facts.Audio)
	task.Upstream = "doubao-seedance-2-0-260128"
	_, err = videoBody(&task, map[string]any{"duration": 16, "prompt": "go"})
	require.Error(t, err)
	_, err = videoBody(&task, map[string]any{"duration": -1, "prompt": "go"})
	require.NoError(t, err)
	require.Equal(t, 15, task.Facts.Seconds)
	task.Phase = "running"
	task.Funds = "reserved"
	task.Remote = "cgt-t"
	v := &VideoTasks{}
	v.observe(t.Context(), &task, &Account{}, []byte(`{"id":"cgt-t","status":"expired"}`))
	require.Equal(t, "releasing", task.Phase)
	require.Equal(t, "expired", task.Ark.Status)
	task.Meta = map[string]any{"frames": 121, "framespersecond": 24}
	require.NotContains(t, task.arkResult(map[string]any{"status": "running"}), "duration")
	base := "https://ark.cn-beijing.volces.com/api/v3/contents/generations/tasks"
	require.Equal(t, base, videoURL(base, task.path("create")))
}

func TestVideoTaskMiniMaxH3(t *testing.T) {
	a := &Account{Platform: PlatformMiniMax, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"base_url": "https://api.minimax.cn/v1", "account_mode": "payg", "model_mapping": map[string]any{"alias": "MiniMax-H3", "MiniMax-M4": "MiniMax-M4", "MiniMax-H3-Image": "MiniMax-H3-Image"}}}
	_, ok := videoAccount(a, "alias", "")
	require.False(t, ok)
	a.Extra = map[string]any{"video": map[string]any{"provider": "minimax"}}
	cfg, ok := videoAccount(a, "alias", PlatformMiniMax)
	require.True(t, ok)
	require.True(t, a.IsSchedulable())
	for _, id := range []string{"MiniMax-M4", "MiniMax-H3-Image", "MiniMax-H3-Lite"} {
		_, ok = videoAccount(a, id, "")
		require.False(t, ok)
	}
	a.Credentials["account_mode"] = "coding"
	_, ok = videoAccount(a, "alias", "")
	require.False(t, ok)
	task := VideoTask{Upstream: "MiniMax-H3", Connection: cfg, Remote: "123"}
	require.Equal(t, "https://api.minimax.cn/v2/video_generation", videoURL(videoBase(a), task.path("create")))
	require.Equal(t, "https://api.minimax.io/p/v2/query/video_generation/123", videoURL("https://api.minimax.io/p/anthropic", task.path("status")))
	for _, p := range []map[string]any{{"resolution": "480p"}, {"duration": 16}, {"duration": "auto"}, {"ratio": "adaptive"}, {"first_frame": "a", "reference_video": "b"}} {
		p["prompt"] = "test"
		_, err := videoBody(&task, p)
		require.Error(t, err)
	}
	b, err := videoBody(&task, map[string]any{"prompt": "test", "size": "2K", "seconds": "15"})
	require.NoError(t, err)
	require.Equal(t, "2K", videoJSON(b, "resolution"))
	require.Equal(t, "16:9", videoJSON(b, "ratio"))
	require.True(t, task.Facts.Audio)
	task.Upstream = "MiniMax-H3-Max"
	_, err = videoBody(&task, map[string]any{"prompt": "test", "seconds": 4})
	require.Error(t, err)
	b, err = videoBody(&task, map[string]any{"prompt": "test", "reference_images": []any{"a", "b", "c"}, "reference_video": "v", "reference_audio": "music", "audio": false})
	require.NoError(t, err)
	require.Equal(t, "reference_audio", videoJSON(b, "content.5.role"))
	require.False(t, task.Facts.Audio)
	rate := VideoRate{Unit: "second", Tiers: []ChannelVideoRateTier{{Resolution: "768p", Price: .4}}}
	_, ok = rate.amount(task.Facts, true)
	require.False(t, ok)
	price := .1
	rate.Tiers[0].ImagePrice = &price
	hold, ok := rate.amount(task.Facts, true)
	require.True(t, ok)
	require.Equal(t, 8.1, hold)
	require.False(t, task.miniMaxUsage([]byte("{}")))
	require.True(t, task.miniMaxUsage([]byte(`{"usage":{"input_seconds":3,"output_seconds":5,"input_image_count":3,"total_tokens":120}}`)))
	paid, ok := rate.amount(task.Facts, false)
	require.True(t, ok)
	require.Equal(t, 3.3, paid)
	require.Equal(t, 120, task.Facts.Tokens)
}

func TestVideoTaskTierRequiresExplicitPrice(t *testing.T) {
	for _, raw := range []string{`{"resolution":"720p"}`, `{"resolution":"720p","price":null}`} {
		var tier ChannelVideoRateTier
		require.Error(t, json.Unmarshal([]byte(raw), &tier))
	}
	var rate VideoRate
	require.NoError(t, json.Unmarshal([]byte(`{"model":"clip","unit":"second","price":0.5,"tiers":[{"resolution":"720p","reference":true,"price":0}]}`), &rate))
	facts := VideoFacts{Seconds: 8, Resolution: "720p", Reference: true}
	cost, ok := rate.amount(facts, false)
	require.True(t, ok)
	require.Zero(t, cost)
	facts.Reference = false
	cost, ok = rate.amount(facts, false)
	require.True(t, ok)
	require.Equal(t, 4.0, cost)
}

func TestVideoTaskPathAndDelivery(t *testing.T) {
	require.True(t, matchesVideoRange("bytes=8192-", "bytes 8192-9999/10000", 1808))
	require.True(t, matchesVideoRange("bytes=-500", "bytes 9500-9999/10000", 500))
	require.False(t, matchesVideoRange("bytes=8192-", "", 10000))
	require.False(t, matchesVideoRange("bytes=8192-", "bytes 0-9999/10000", 10000))
	require.False(t, matchesVideoRange("bytes=0-9", "bytes 0-9/10000", 10000))
	task := VideoTask{Connection: VideoConnection{Protocol: "ark", Hosts: "media.video.test"}, Remote: "task_23"}
	for _, base := range []string{"https://v.test/tenant", "https://v.test/tenant/v1/", "https://v.test/tenant/api/v3"} {
		require.Equal(t, "https://v.test/tenant/api/v3/contents/generations/tasks/task_23", videoURL(base, task.path("status")))
	}
	a := &Account{Credentials: map[string]any{"base_url": "https://v.test/tenant", "api_key": "account-secret"}}
	require.True(t, task.direct("https://media.video.test/clip?sig=a%2Fb&x=3", a))
	for _, u := range []string{"https://media.video.test.example/clip", "https://media.video.test/clip?token=account-secret", "https://media.video.test@elsewhere.test/clip", "http://media.video.test/clip", "https://media.video.test/?api_key=abc"} {
		require.False(t, task.direct(u, a))
	}
	for _, p := range []string{"//bad.test/{id}", "/v1/../{id}", "https://host/{id}", "/file"} {
		require.False(t, validVideoPaths(VideoConnection{Protocol: "videos", ContentPath: p}))
	}
}
func TestVideoTaskDurationAndIndependentUnits(t *testing.T) {
	task := VideoTask{Connection: VideoConnection{Protocol: "meta"}, Upstream: "muse-video-2.0"}
	body, err := videoBody(&task, map[string]any{"seconds": "20", "reference_images": []any{"https://cdn.test/a.png"}})
	require.NoError(t, err)
	require.Equal(t, "20", videoJSON(body, "duration"))
	require.Equal(t, "https://cdn.test/a.png", videoJSON(body, "reference_images.0.image_url"))
	price := 0.1
	cost := 20.
	yes := true
	rate := VideoRate{Model: "public", Unit: "second", Price: &price, Tiers: []ChannelVideoRateTier{{Resolution: "720p", Audio: &yes, Seconds: 20, Price: 0.2}}}
	actual, ok := rate.amount(task.Facts, false)
	require.True(t, ok)
	require.Equal(t, 4., actual)
	task.Facts.Tokens = 3000
	actual, ok = (VideoRate{Unit: "token", Price: &cost}).amount(task.Facts, false)
	require.True(t, ok)
	require.Equal(t, 0.06, actual)
	_, err = videoBody(&task, map[string]any{"duration": 31})
	require.Error(t, err)
	_, err = videoBody(&task, map[string]any{"resolution": "4k"})
	require.Error(t, err)
	rate.Tiers = append(rate.Tiers, ChannelVideoRateTier{Resolution: "720p", Reference: &yes, Seconds: 20})
	require.Error(t, validateVideoRates([]VideoRate{rate}))
}

func TestVideoTaskMonthlyTransfer(t *testing.T) {
	rate := 0.8
	plan := VideoTariff{Rate: &rate, Included: 100, Other: 98}
	require.Zero(t, plan.increment(2e9, 1e9))
	require.Equal(t, 0.8, plan.increment(3e9, 3e9))
	plan.Both = true
	require.Equal(t, 3.2, plan.increment(3e9, 3e9))
	plan.Other = 110
	require.Equal(t, 4.8, plan.increment(3e9, 3e9))
}

func TestVideoTaskDeliveryBeforeSettlement(t *testing.T) {
	ctx := t.Context()
	worker := new(VideoTasks)
	account := new(Account)
	job := VideoTask{Phase: "running", Funds: "reserved", Hold: 5, Rate: 1, Connection: VideoConnection{Protocol: "videos"}, Sale: VideoRate{Unit: "second", Tiers: []ChannelVideoRateTier{{Resolution: "720p", Price: 0.1}, {Resolution: "720p", Seconds: 5, Price: 1}}}, Facts: VideoFacts{Auto: true, Seconds: 20, Resolution: "720p"}}
	hold, ok := job.Sale.amount(job.Facts, true)
	require.True(t, ok)
	require.Equal(t, 5., hold)
	delayed := []byte(`{"status":"completed","duration":5,"usage":{"total_tokens":313},"file_ready":false}`)
	worker.observe(ctx, &job, account, delayed)
	require.Equal(t, "verifying", job.Phase)
	require.Zero(t, job.Charge)
	blocked := job
	for i := 0; i < 4; i++ {
		worker.observe(ctx, &blocked, account, delayed)
	}
	require.Equal(t, "review", blocked.Phase)
	require.Equal(t, "reserved", blocked.Funds)
	require.Zero(t, blocked.Charge)
	worker.observe(ctx, &job, account, []byte(`{"status":"completed","file_ready":true}`))
	require.Equal(t, "settling", job.Phase)
	require.Equal(t, 313, job.Facts.Tokens)
	require.Equal(t, 5., job.Charge)
	require.False(t, job.Ready())
	job.Phase, job.Funds = "refresh", "charged"
	worker.observe(ctx, &job, account, []byte(`{"status":"completed","file_ready":true}`))
	require.Equal(t, "completed", job.Phase)
	require.True(t, job.Ready())
	for _, test := range []struct {
		status int
		kind   string
		length int64
		valid  bool
	}{
		{200, "video/mp4", 10, true}, {200, "application/octet-stream; charset=binary", -1, true},
		{200, "text/html", 20, false}, {200, "video/mp4", 0, false}, {404, "video/mp4", 100, false},
	} {
		resp := &http.Response{StatusCode: test.status, Header: http.Header{"Content-Type": {test.kind}}, ContentLength: test.length}
		require.Equal(t, test.valid, videoFileResponse(resp))
	}
}

func TestVideoTaskLeaseRotationAndCooldown(t *testing.T) {
	srv := miniredis.RunT(t)
	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer c.Close()
	ctx := t.Context()
	keys := []string{videoDue, videoNS + "lease:", videoNS + "route:", videoNS + "pause:"}
	for id, route := range map[string]string{"a": "1:1:pool1", "b": "1:1:pool1", "c": "1:2:pool2", "d": "2:3:pool3"} {
		require.NoError(t, c.Set(ctx, keys[2]+id, route, time.Minute).Err())
		require.NoError(t, c.ZAdd(ctx, videoDue, redis.Z{Member: id, Score: 1000}).Err())
	}
	require.NoError(t, c.Set(ctx, keys[3]+"pool2", 1, time.Minute).Err())
	ids, err := leaseVideo.Run(ctx, c, keys, 1000, 2, 46000, "one").StringSlice()
	require.NoError(t, err)
	require.Equal(t, []string{"a", "d"}, ids)
	ids, err = leaseVideo.Run(ctx, c, keys, 1000, 2, 46000, "two").StringSlice()
	require.NoError(t, err)
	require.Equal(t, []string{"b"}, ids)
}
