package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/tidwall/gjson"
)

// 原生请求保留字段是否缺省的语义。这里只计算预留依据，不替客户端填入生成参数。
func arkVideoBody(t *VideoTask, m map[string]any) ([]byte, error) {
	model := strings.ToLower(t.Upstream)
	if strings.HasPrefix(model, "ep-") && strings.Contains(strings.ToLower(t.Model), "seedance") {
		model = strings.ToLower(t.Model)
	}
	old := strings.Contains(model, "seedance-2-0") || strings.Contains(model, "seedance-2.0") || strings.Contains(model, "seedance-1-")
	capSeconds := 30
	if old {
		capSeconds = 15
	}
	if limit := t.Connection.MaxSeconds; limit > 0 && limit < capSeconds {
		capSeconds = limit
	}
	if m["duration"] != nil && m["seconds"] != nil || m["duration"] != nil && m["frames"] != nil || m["seconds"] != nil && m["frames"] != nil {
		return nil, errors.New("duration、seconds 和 frames 只能选一个")
	}
	if m["size"] != nil && m["resolution"] != nil {
		return nil, errors.New("size 和 resolution 只能选一个")
	}
	if n := videoField(m, "n", "count"); n != "" && n != "1" {
		return nil, errors.New("一次只能创建一个视频")
	}
	draft, _ := m["draft"].(bool)
	res := strings.ToLower(videoField(m, "resolution", "size"))
	if res == "" {
		res = "720p"
		if draft {
			res = "480p"
		}
	}
	if xy := strings.Split(res, "x"); len(xy) == 2 {
		w, _ := strconv.Atoi(xy[0])
		h, _ := strconv.Atoi(xy[1])
		res = strconv.Itoa(min(w, h))
	}
	if res == "2160" || res == "2160p" {
		res = "4k"
	}
	if res != "4k" {
		var ok bool
		res, ok = LookupVideoBillingResolution(res)
		if !ok {
			return nil, errors.New("请检查方舟视频清晰度")
		}
	}
	if draft && res != "480p" {
		return nil, errors.New("方舟样片仅支持 480p")
	}
	duration := videoField(m, "duration", "seconds")
	auto := duration == "-1" || duration == "auto" || duration == "" && !old
	seconds := capSeconds
	if m["frames"] != nil {
		frames, err := strconv.Atoi(videoField(m, "frames"))
		if err != nil || frames <= 0 || frames > capSeconds*24+1 {
			return nil, errors.New("请检查方舟视频帧数")
		}
		seconds = max(1, frames/24)
		auto = false
	} else if !auto {
		seconds = 5
		if duration != "" {
			seconds, _ = strconv.Atoi(duration)
		}
		if seconds < 1 || seconds > capSeconds {
			return nil, fmt.Errorf("当前方舟模型最长 %d 秒", capSeconds)
		}
	}
	audio := videoField(m, "generate_audio", "audio", "with_audio")
	if audio != "" && audio != "true" && audio != "false" {
		return nil, errors.New("generate_audio 需要布尔值")
	}
	t.Facts = VideoFacts{Seconds: seconds, Auto: auto, Resolution: res, Audio: audio == "true" || audio == "" && !strings.Contains(model, "seedance-1-0")}
	if t.Operation != "ark" {
		if err := arkUnifiedContent(m); err != nil {
			return nil, err
		}
		if m["frames"] == nil && duration != "" {
			m["duration"] = seconds
			if auto {
				m["duration"] = -1
			}
		}
		if m["resolution"] != nil || m["size"] != nil {
			m["resolution"] = res
		}
		if m["aspect_ratio"] != nil {
			m["ratio"] = m["aspect_ratio"]
		}
		if audio != "" {
			m["generate_audio"] = t.Facts.Audio
		}
		for _, k := range []string{"seconds", "size", "audio", "with_audio", "aspect_ratio", "count", "n"} {
			delete(m, k)
		}
	}
	blocks, _ := m["content"].([]any)
	if len(blocks) == 0 {
		return nil, errors.New("请提供方舟视频提示词或素材")
	}
	for _, b := range blocks {
		item, _ := b.(map[string]any)
		if item["type"] == "video_url" {
			t.Facts.Reference = true
		}
	}
	t.Ark = &arkMetadata{Draft: draft, Tier: videoField(m, "service_tier"), Output: videoField(m, "output_format")}
	if value := videoField(m, "execution_expires_after"); value != "" {
		t.Ark.Timeout, _ = strconv.Atoi(value)
	}
	return json.Marshal(m)
}

func arkUnifiedContent(m map[string]any) error {
	blocks := []any{}
	if m["prompt"] != nil {
		blocks = append(blocks, map[string]any{"type": "text", "text": m["prompt"]})
		delete(m, "prompt")
	}
	for _, f := range []struct{ key, kind, role string }{
		{"input_reference", "image_url", "first_frame"}, {"image_url", "image_url", "first_frame"}, {"image_id", "image_url", "first_frame"}, {"first_frame", "image_url", "first_frame"}, {"last_frame", "image_url", "last_frame"},
		{"reference_image", "image_url", "reference_image"}, {"reference_images", "image_url", "reference_image"},
		{"reference_video", "video_url", "reference_video"}, {"reference_videos", "video_url", "reference_video"}, {"video_url", "video_url", "reference_video"}, {"video", "video_url", "reference_video"},
		{"reference_audio", "audio_url", "reference_audio"}, {"reference_audios", "audio_url", "reference_audio"}, {"audio_url", "audio_url", "reference_audio"},
	} {
		val := m[f.key]
		if val == nil {
			continue
		}
		delete(m, f.key)
		list, ok := val.([]any)
		if !ok {
			list = []any{val}
		}
		for _, it := range list {
			if obj, ok := it.(map[string]any); ok && obj[f.kind] != nil {
				it = obj[f.kind]
			}
			if obj, ok := it.(map[string]any); ok {
				it = obj["url"]
			}
			u, _ := it.(string)
			if strings.TrimSpace(u) == "" {
				return fmt.Errorf("请检查 %s 素材地址", f.key)
			}
			if f.key == "image_id" && !strings.Contains(u, "://") {
				u = "asset://" + u
			}
			blocks = append(blocks, map[string]any{"type": f.kind, "role": f.role, f.kind: map[string]string{"url": u}})
		}
	}
	if m["content"] == nil {
		m["content"] = blocks
	} else if len(blocks) > 0 {
		return errors.New("content 不能与 prompt 或快捷素材字段混用")
	}
	return nil
}

type arkMetadata struct {
	Draft, Deleted                                     bool
	Timeout, HTTPStatus                                int
	Tier, Output, DraftID, Status, ErrorCode, SafetyID string
}

func (t *VideoTask) arkMeta() *arkMetadata {
	if t.Ark == nil {
		t.Ark = &arkMetadata{}
	}
	return t.Ark
}
func (t *VideoTask) pollLimit() time.Duration {
	if t.Connection.Protocol != "ark" {
		return 24 * time.Hour
	}
	seconds := t.arkMeta().Timeout
	if seconds < 3600 || seconds > 259200 {
		seconds = 172800
	}
	return time.Duration(seconds)*time.Second + time.Hour
}

// 相同优先级且交付方式相同的候选按池轮转，已有任务不得重新选 Key。
var arkRotate = redis.NewScript("local n=redis.call('INCR',KEYS[1]);if n==1 then redis.call('EXPIRE',KEYS[1],86400) end;return n-1")

func (v *VideoTasks) rotateArk(ctx context.Context, t *VideoTask, accounts []Account, model, op string, g *Group) {
	if len(accounts) < 2 || (op != "" && op != "ark" && op != "generations") {
		return
	}
	var slots []int
	for i := range accounts {
		a := &accounts[i]
		cfg, ok := videoAccount(a, model, op)
		if !ok || cfg.Protocol != "ark" || !videoGroupAccount(g, a) {
			continue
		}
		if len(slots) > 0 {
			first := &accounts[slots[0]]
			if a.Priority != first.Priority || (cfg.Delivery == "proxy") != (first.VideoConnection().Delivery == "proxy") {
				break
			}
		}
		slots = append(slots, i)
	}
	if len(slots) < 2 {
		return
	}
	slices.SortFunc(slots, func(a, b int) int { return int(accounts[a].ID - accounts[b].ID) })
	// 轮转键只跟可用账号集合和分组有关，不为任意用户输入的模型名分配 Redis 键。
	ids := make([]int64, len(slots))
	for i, slot := range slots {
		ids[i] = accounts[slot].ID
	}
	n, err := arkRotate.Run(ctx, v.cache, []string{fmt.Sprintf("%sark:rr:%d:%s", videoNS, t.Group, videoHash(fmt.Sprint(ids))[:16])}).Int64()
	if err != nil {
		return
	}
	ordered := make([]Account, len(slots))
	for i := range slots {
		ordered[i] = accounts[slots[(int(n%int64(len(slots)))+i)%len(slots)]]
	}
	slices.Sort(slots)
	for i, slot := range slots {
		accounts[slot] = ordered[i]
	}
}

func (v *VideoTasks) arkDraft(ctx context.Context, t *VideoTask, m map[string]any) (*VideoTask, error) {
	blocks, _ := m["content"].([]any)
	for _, b := range blocks {
		item, _ := b.(map[string]any)
		if item["type"] != "draft_task" && item["draft_task"] == nil {
			continue
		}
		obj, _ := item["draft_task"].(map[string]any)
		id, _ := obj["id"].(string)
		if t.Admin || len(blocks) != 1 || id == "" || item["type"] != "draft_task" {
			return nil, errors.New("请单独提供本站的方舟样片任务号")
		}
		draft, e := v.Lookup(ctx, t.User, t.Key, t.Group, id)
		if e != nil {
			return nil, e
		}
		if draft.Connection.Protocol != "ark" || draft.Ark == nil || !draft.Ark.Draft || !draft.Ready() || draft.Remote == "" {
			return nil, errors.New("样片任务尚未就绪或已失效")
		}
		return draft, nil
	}
	return nil, nil
}

func (t *VideoTask) arkObserve(b []byte, status string, a *Account) {
	meta := t.arkMeta()
	if id := videoJSON(b, "safety_identifier"); len(id) <= 64 && videoIDPattern.MatchString(id) && !strings.Contains(id, a.GetCredential("api_key")) {
		meta.SafetyID = id
	}
	if d := gjson.GetBytes(b, "draft"); d.Type == gjson.True || d.Type == gjson.False {
		meta.Draft = d.Bool()
	}
	if tier := videoJSON(b, "service_tier"); tier == "flex" || tier == "default" {
		meta.Tier = tier
	}
	if format := videoJSON(b, "output_format"); format == "mov" || format == "mp4" {
		meta.Output = format
	}
	if status == "cancelled" || status == "expired" || status == "failed" || status == "canceled" {
		if status == "canceled" {
			status = "cancelled"
		}
		meta.Status = status
		meta.ErrorCode = arkErrorCode(b, a)
	}
}
func arkErrorCode(data []byte, a *Account) string {
	code := videoJSON(data, "error.code", "failure_reason.code")
	if videoIDPattern.MatchString(code) && !strings.Contains(code, a.GetCredential("api_key")) {
		return code
	}
	return ""
}

func (t *VideoTask) arkResult(d map[string]any) map[string]any {
	meta := t.arkMeta()
	result := map[string]any{"id": t.PublicID(), "model": t.Model, "status": d["status"], "created_at": t.Created.Unix(), "updated_at": t.Checked.Unix(), "draft": meta.Draft, "generate_audio": t.Facts.Audio, "resolution": t.Facts.Resolution}
	if t.Meta["frames"] == nil && (!t.Facts.Auto || t.Ready()) {
		result["duration"] = t.Facts.Seconds
	}
	if meta.Timeout > 0 {
		result["execution_expires_after"] = meta.Timeout
	}
	if meta.Output != "" {
		result["output_format"] = meta.Output
	}
	if meta.Tier != "" {
		result["service_tier"] = meta.Tier
	}
	if meta.SafetyID != "" {
		result["safety_identifier"] = meta.SafetyID
	}
	if meta.DraftID != "" {
		result["draft_task_id"] = meta.DraftID
	}
	for k, val := range t.Meta {
		result[k] = val
	}
	switch d["status"] {
	case "succeeded":
		result["content"] = d["content"]
		result["usage"] = d["usage"]
	case "failed", "expired", "review", "refunded":
		result["status"] = "failed"
		if meta.Status != "" {
			result["status"] = meta.Status
		}
		if meta.Status != "cancelled" {
			result["error"] = map[string]string{"code": meta.ErrorCode, "message": t.Reason}
		}
	}
	return result
}

func (v *VideoTasks) arkDelete(ctx context.Context, t *VideoTask, a *Account) error {
	// 方舟 DELETE 对已完成的任务是删除记录。仅在再次确认排队后取消，不能将完成误判为退款。
	if t.Phase == "queued" {
		resp, err := v.request(ctx, t, a, "status", nil, nil)
		if err != nil {
			return ErrVideoChanged
		}
		body, err := videoRead(resp)
		if err != nil || resp.StatusCode != http.StatusOK || videoJSON(body, "status") != "queued" || videoJSON(body, "id") != t.Remote {
			return ErrVideoChanged
		}
	}
	resp, err := v.request(ctx, t, a, "delete", nil, nil)
	if err != nil {
		return errors.New("暂时无法确认取消结果")
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("上游未确认取消或删除")
	}
	if t.Phase == "queued" {
		resp, err = v.request(ctx, t, a, "status", nil, nil)
		if err == nil {
			b, e := videoRead(resp)
			if e == nil && resp.StatusCode == 200 && videoJSON(b, "id") == t.Remote && videoJSON(b, "status") == "cancelled" {
				t.arkMeta().Status = "cancelled"
				t.Phase = "releasing"
				t.Reason = "上游确认取消"
				return v.change(ctx, t, "")
			}
		}
		v.enqueue(ctx, t.ID, 0)
		return ErrVideoChanged
	}
	t.arkMeta().Deleted = true
	if err = v.change(ctx, t, ""); err != nil {
		return err
	}
	v.cache.Del(ctx, videoNS+"link:"+t.ID, videoNS+"frame:"+t.ID)
	return nil
}

// 共享方舟 Key 时，上游列表会包含其他租户。只查询当前用户、密钥和分组已经绑定的本地任务。
func (v *VideoTasks) ListArk(ctx context.Context, k *APIKey, q url.Values) (map[string]any, error) {
	page, size := 1, 20
	if q.Has("page_num") {
		page, _ = strconv.Atoi(q.Get("page_num"))
	}
	if q.Has("page_size") {
		size, _ = strconv.Atoi(q.Get("page_size"))
	}
	if page < 1 || page > 2147483647 || size < 1 || size > 500 {
		return nil, errors.New("page_num 从 1 开始，page_size 为 1 到 500")
	}
	tier := q.Get("filter.service_tier")
	if tier == "" {
		tier = "default"
	}
	if tier != "default" && tier != "flex" {
		return nil, errors.New("请检查 filter.service_tier")
	}
	status := q.Get("filter.status")
	if !slices.Contains([]string{"", "queued", "running", "cancelled", "expired", "succeeded", "failed"}, status) {
		return nil, errors.New("请检查 filter.status")
	}
	ids, _ := json.Marshal(append([]string{}, q["filter.task_ids"]...))
	filter := ` FROM video_tasks WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND upstream_id IS NOT NULL AND snapshot->>'Operation'='ark'
 AND coalesce(snapshot#>>'{Ark,Deleted}','false')!='true'
 AND ($4='' OR model=$4 OR snapshot->>'Upstream'=$4)
 AND ($5::jsonb='[]'::jsonb OR upstream_id IN (SELECT jsonb_array_elements_text($5::jsonb)))
 AND coalesce(nullif(snapshot#>>'{Ark,Tier}',''),snapshot#>>'{Meta,service_tier}','default')=$6
 AND ($7='' OR $7=CASE WHEN phase IN ('completed','logging') THEN 'succeeded' WHEN phase IN ('releasing','failed','review','expired','refunded') THEN coalesce(nullif(snapshot#>>'{Ark,Status}',''),'failed') WHEN phase='queued' THEN 'queued' ELSE 'running' END)
 AND created_at>=now()-CASE WHEN snapshot#>>'{Ark,Draft}'='true' THEN interval '14 days' ELSE interval '7 days' END`
	args := []any{k.UserID, k.ID, k.Group.ID, q.Get("filter.model"), string(ids), tier, status}
	if k.Group.ModelAllowlistEnabled() {
		rows, e := v.db.QueryContext(ctx, "SELECT DISTINCT model"+filter, args...)
		if e != nil {
			return nil, e
		}
		models := []string{}
		for rows.Next() {
			var model string
			if e = rows.Scan(&model); e != nil {
				rows.Close()
				return nil, e
			}
			if k.Group.ModelAllowlist.Allows(model) {
				models = append(models, model)
			}
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return nil, e
		}
		allowed, _ := json.Marshal(models)
		args = append(args, string(allowed))
		filter += " AND model IN (SELECT jsonb_array_elements_text($8::jsonb))"
	}
	var count int
	if e := v.db.QueryRowContext(ctx, "SELECT count(*)"+filter, args...).Scan(&count); e != nil {
		return nil, e
	}
	rows, e := v.db.QueryContext(ctx, "SELECT snapshot"+filter+fmt.Sprintf(" ORDER BY created_at DESC,id DESC LIMIT %d OFFSET %d", size, int64(page-1)*int64(size)), args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	tasks := make([]VideoTask, 0, size)
	for rows.Next() {
		var b []byte
		var t VideoTask
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &t); e != nil {
			return nil, e
		}
		tasks = append(tasks, t)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	// 一页最多 500 条。只批量读短期链接，不因翻页为每个历史任务重新请求上游。
	keys := make([]string, 0, len(tasks)*2)
	for i := range tasks {
		if tasks[i].Ready() {
			keys = append(keys, videoNS+"link:"+tasks[i].ID, videoNS+"frame:"+tasks[i].ID)
		}
	}
	media := make(map[string]string, len(keys))
	if len(keys) > 0 {
		values, err := v.cache.MGet(ctx, keys...).Result()
		if err != nil {
			return nil, ErrVideoBusy
		}
		for i, value := range values {
			if link, ok := value.(string); ok {
				media[keys[i]] = link
			}
		}
	}
	items := make([]map[string]any, 0, len(tasks))
	for i := range tasks {
		items = append(items, v.describeVideo(ctx, &tasks[i], false, media))
	}
	return map[string]any{"total": count, "items": items}, nil
}
