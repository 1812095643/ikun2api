package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/tidwall/gjson"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

func videoHash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func videoBase(a *Account) string {
	if a.IsGrok() {
		return a.GetGrokMediaBaseURL()
	}
	if a.IsMiniMax() && (a.IsAdaptiveAPIProtocol() || a.GetCredential("base_url") == "") {
		return a.GetCNProtocolBaseURL(APIProtocolChatCompletions)
	}
	return a.GetCredential("base_url")
}
func (v *VideoTasks) request(ctx context.Context, t *VideoTask, a *Account, action string, b []byte, headers http.Header) (*http.Response, error) {
	base, e := v.s.validateUpstreamBaseURL(videoBase(a))
	if e != nil || videoHash(videoBase(a)) != t.BaseHash {
		return nil, errors.New("视频账号地址变更，请核对原账号")
	}
	path := t.path(action)
	if action == "head" {
		path = t.path("content")
	}
	if path == "" || !validVideoPaths(t.Connection) || action != "create" && !videoIDPattern.MatchString(t.Remote) {
		return nil, errors.New("请检查视频接口路径或任务号")
	}
	token, _, e := v.s.GetAccessToken(ctx, a)
	if e != nil || token == "" {
		return nil, errors.New("请检查视频账号凭据")
	}
	if t.Connection.Protocol == "ark" && videoHash(t.BaseHash + a.GetCredential("api_key"))[:24] != t.Pool {
		return nil, errors.New("方舟账号密钥已变更，请核对原任务")
	}
	method := "GET"
	if action == "create" {
		method = "POST"
	} else if action == "delete" {
		method = "DELETE"
	} else if action == "head" {
		method = http.MethodHead
	}
	req, e := http.NewRequestWithContext(ctx, method, videoURL(base, path), bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if a.IsGrokOAuth() && isGrokCLIProxyTarget(req.URL.String()) {
		applyGrokCLIHeaders(req.Header)
	}
	if action == "create" {
		req.Header.Set("Content-Type", "application/json")
	}
	a.ApplyHeaderOverrides(req.Context(), req.Header)
	if t.Connection.Protocol == "ark" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	proxy := ""
	if a.Proxy != nil && a.ProxyID != nil {
		proxy = a.Proxy.URL()
	}
	lane := "metadata"
	if action == "create" {
		lane = "create"
	}
	if action == "content" || action == "head" {
		lane = "file"
		req.Header.Set("Accept", "video/*, application/octet-stream")
		req.Header.Set("Accept-Encoding", "identity")
		for _, k := range []string{"Range", "If-Range", "If-Match"} {
			if s := headers.Get(k); s != "" {
				req.Header.Set(k, s)
			}
		}
	}
	key := lane + videoHash(proxy)
	client, ok := v.transports.Load(key)
	if !ok {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		transport.ResponseHeaderTimeout = 20 * time.Second
		transport.MaxIdleConnsPerHost = 32
		transport.MaxConnsPerHost = 80
		transport.IdleConnTimeout = time.Minute
		if proxy != "" {
			u, e := url.Parse(proxy)
			if e != nil {
				return nil, e
			}
			transport.Proxy = http.ProxyURL(u)
		}
		client, _ = v.transports.LoadOrStore(key, &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	}
	return client.(*http.Client).Do(req)
}
func (t *VideoTask) direct(raw string, a *Account) bool {
	if raw == "" || strings.ContainsAny(raw, "\r\n\\") {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	if host == "localhost" || ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return false
	}
	for k := range u.Query() {
		switch strings.ToLower(k) {
		case "api_key", "apikey", "access_token", "authorization", "x-api-key":
			return false
		}
	}
	for _, credential := range []string{a.GetCredential("api_key"), a.GetCredential("access_token")} {
		if credential != "" && (strings.Contains(raw, credential) || strings.Contains(raw, url.QueryEscape(credential))) {
			return false
		}
	}
	base, _ := url.Parse(videoBase(a))
	if base == nil {
		return false
	}
	if path := t.path("content"); path != "" && strings.EqualFold(host, base.Hostname()) {
		file, err := url.Parse(videoURL(videoBase(a), path))
		if err != nil || u.Path == file.Path && u.RawQuery == "" {
			return false
		}
	}
	if host == base.Hostname() {
		return true
	}
	domains := strings.Split(t.Connection.Hosts, ",")
	switch t.Provider {
	case "grok":
		domains = append(domains, "x.ai", "grok.com", "xaiusercontent.com")
	case "muse":
		domains = append(domains, "fbcdn.net", "meta.ai")
	case PlatformMiniMax:
		domains = append(domains, "hailuoai.com", "minimax.cn", "minimax.io", "minimaxi.com")
	case "seedance":
		domains = append(domains, "volces.com", "volccdn.com", "byteimg.com")
	}
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d != "" && (host == d || strings.HasSuffix(host, "."+d)) {
			return true
		}
	}
	return false
}
func videoRead(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	data, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil || !gjson.ValidBytes(data) {
		return nil, errors.New("上游任务元数据格式异常")
	}
	return data, nil
}
func (v *VideoTasks) storeLink(ctx context.Context, t *VideoTask, a *Account, b []byte, link string) bool {
	if link == "" {
		link = videoJSON(b, "video.url", "content.video_url", "video_url", "url", "data.video_url", "data.url", "result.url", "output.url", "data.output.video_url", "data.0.url")
	}
	if !t.direct(link, a) {
		return false
	}
	exp := videoJSON(b, "url_expires_at", "video.expires_at", "expires_at", "data.expires_at")
	parsed, _ := url.Parse(link)
	if exp == "" {
		exp = parsed.Query().Get("Expires")
	}
	t.Expires, _ = time.Parse(time.RFC3339, exp)
	if unix, e := strconv.ParseInt(exp, 10, 64); e == nil {
		if unix > 1e12 {
			unix /= 1000
		}
		t.Expires = time.Unix(unix, 0)
	}
	if stamp, e := time.Parse("20060102T150405Z", parsed.Query().Get("X-Amz-Date")); e == nil {
		if n, e := strconv.Atoi(parsed.Query().Get("X-Amz-Expires")); e == nil {
			t.Expires = stamp.Add(time.Duration(n) * time.Second)
		}
	}
	ttl := 30 * time.Minute
	if !t.Expires.IsZero() {
		ttl = min(ttl, time.Until(t.Expires)-time.Second*3)
	}
	if ttl <= 0 {
		return false
	}
	return v.cache.Set(ctx, videoNS+"link:"+t.ID, link, ttl).Err() == nil
}
func (v *VideoTasks) link(ctx context.Context, t *VideoTask) string {
	if t.Delivery != "direct" || !t.Expires.IsZero() && time.Until(t.Expires) < 3*time.Second {
		return ""
	}
	return v.cache.Get(ctx, videoNS+"link:"+t.ID).Val()
}
func videoFileResponse(resp *http.Response) bool {
	if resp == nil || resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent || resp.ContentLength == 0 {
		return false
	}
	typ, _, _ := strings.Cut(strings.ToLower(resp.Header.Get("Content-Type")), ";")
	return strings.HasPrefix(typ, "video/") || typ == "application/octet-stream"
}

// 有些上游只设置 206 却返回整片。验证实际区间与长度后再向客户端写入响应头。
func matchesVideoRange(requested, actual string, length int64) bool {
	request, ok := strings.CutPrefix(requested, "bytes=")
	if !ok {
		return false
	}
	from, through, ok := strings.Cut(request, "-")
	if !ok {
		return false
	}
	interval, size, ok := strings.Cut(actual, "/")
	if !ok {
		return false
	}
	span, ok := strings.CutPrefix(interval, "bytes ")
	if !ok {
		return false
	}
	first, last, ok := strings.Cut(span, "-")
	start, e1 := strconv.ParseInt(first, 10, 64)
	end, e2 := strconv.ParseInt(last, 10, 64)
	if !ok || e1 != nil || e2 != nil || start < 0 || end < start || length >= 0 && end-start != length-1 {
		return false
	}
	total, err := strconv.ParseInt(size, 10, 64)
	if size != "*" && (err != nil || end >= total) {
		return false
	}
	if from == "" {
		suffix, e := strconv.ParseInt(through, 10, 64)
		return e == nil && suffix > 0 && total > 0 && start == total-min(total, suffix) && end == total-1
	}
	begin, err := strconv.ParseInt(from, 10, 64)
	if err != nil || begin != start {
		return false
	}
	if through == "" {
		return true
	}
	limit, err := strconv.ParseInt(through, 10, 64)
	return err == nil && end <= limit
}

func (v *VideoTasks) delivery(ctx context.Context, t *VideoTask, a *Account, b []byte) string {
	if t.Connection.Protocol == "ark" {
		if frame := videoJSON(b, "content.last_frame_url"); frame != "" && t.direct(frame, a) {
			v.cache.Set(ctx, videoNS+"frame:"+t.ID, frame, 30*time.Minute)
		}
	}
	if t.Connection.Protocol == PlatformMiniMax {
		if link := videoJSON(b, "content.url"); link != "" && v.storeLink(ctx, t, a, b, link) {
			return "direct"
		}
		return ""
	}
	if t.Connection.Delivery != "proxy" && v.storeLink(ctx, t, a, b, "") {
		return "direct"
	}
	if t.Connection.LinkPath != "" && t.Connection.Delivery != "proxy" {
		if resp, e := v.request(ctx, t, a, "link", nil, nil); e == nil {
			var data []byte
			if resp.StatusCode == 200 {
				data, _ = videoRead(resp)
			} else {
				resp.Body.Close()
			}
			if resp.StatusCode == 429 {
				v.pause(ctx, t, resp.Header)
				return ""
			}
			if (resp.StatusCode == 200 || resp.StatusCode >= 300 && resp.StatusCode < 400) && v.storeLink(ctx, t, a, data, resp.Header.Get("Location")) {
				return "direct"
			}
		}
	}
	if t.path("content") == "" || t.Connection.Delivery == "direct" {
		return ""
	}
	// 模板中的下载路径只能证明接口约定。先看文件就绪标记，否则只取响应头，不能靠试下载来决定扣费。
	t.Expires = time.Time{}
	for _, key := range []string{"file_ready", "content_available", "data.file_ready", "data.content_available"} {
		switch gjson.GetBytes(b, key).Type {
		case gjson.True:
			return "proxy"
		case gjson.False:
			return ""
		}
	}
	resp, err := v.request(ctx, t, a, "head", nil, nil)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		v.pause(ctx, t, resp.Header)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 && v.storeLink(ctx, t, a, nil, resp.Header.Get("Location")) {
		return "direct"
	}
	if !videoFileResponse(resp) {
		return ""
	}
	return "proxy"
}
func (t *VideoTask) Ready() bool {
	return (t.Ark == nil || !t.Ark.Deleted) && (t.Funds == "charged" || t.Funds == "test") && (t.Phase == "logging" || t.Phase == "completed")
}
func (v *VideoTasks) Describe(ctx context.Context, t *VideoTask, admin bool) map[string]any {
	return v.describeVideo(ctx, t, admin, nil)
}
func (v *VideoTasks) describeVideo(ctx context.Context, t *VideoTask, admin bool, media map[string]string) map[string]any {
	status := t.Phase
	switch status {
	case "sending", "prepared":
		status = "queued"
	case "settling", "refresh", "verifying":
		status = "running"
	case "releasing":
		status = "failed"
	}
	d := map[string]any{"id": t.PublicID(), "object": "video", "model": t.Model, "created_at": t.Created.Unix(), "checked_at": t.Checked.Unix(), "retry_after": 3, "funds": t.Funds, "duration": t.Facts.Seconds, "resolution": t.Facts.Resolution, "usage": map[string]int{"total_tokens": t.Facts.Tokens}, "amount": t.Charge}
	if t.Meta != nil {
		for k, val := range t.Meta {
			d[k] = val
		}
	}
	if t.Connection.Protocol == PlatformMiniMax {
		f := t.Facts
		d["usage"] = map[string]int{"input_seconds": f.InputSeconds, "input_image_count": f.InputImages, "input_audio_seconds": f.InputAudioSeconds, "output_seconds": f.Seconds, "total_seconds": f.Seconds + f.InputSeconds, "total_tokens": f.Tokens, "prompt_tokens": f.PromptTokens, "completion_tokens": f.CompletionTokens}
		d["generate_audio"] = f.Audio
	}
	if t.Connection.Protocol == "ark" {
		d["usage"] = map[string]int{"completion_tokens": t.Facts.Tokens, "total_tokens": t.Facts.Tokens}
		d["generate_audio"] = t.Facts.Audio
	}
	if t.Connection.Protocol == "xai" {
		d["request_id"] = t.PublicID()
	}
	if t.Reason != "" {
		d["message"] = t.Reason
	}
	if t.Ready() {
		status = "completed"
		raw := media[videoNS+"link:"+t.ID]
		if media == nil {
			raw = v.link(ctx, t)
		}
		if t.Delivery == "direct" && raw == "" && media == nil {
			v.refresh(ctx, t)
			status = "running"
		} else {
			if raw == "" && t.Delivery != "direct" {
				raw = "/v1/videos/" + t.PublicID() + "/content"
				if admin {
					raw = "/api/v1/video-test-preview/" + t.ID
				}
			}
			d["video_url"] = raw
			d["delivery_mode"] = t.Delivery
			d["video"] = map[string]any{"url": raw, "duration": t.Facts.Seconds}
			content := map[string]string{}
			if raw != "" {
				content["video_url"] = raw
			}
			if t.Connection.Protocol == "ark" {
				frame := media[videoNS+"frame:"+t.ID]
				if media == nil {
					frame = v.cache.Get(ctx, videoNS+"frame:"+t.ID).Val()
				}
				if frame != "" {
					content["last_frame_url"] = frame
				}
			}
			d["content"] = content
			if !t.Expires.IsZero() {
				d["url_expires_at"] = t.Expires.Unix()
			}
		}
	}
	if t.Native {
		switch t.Connection.Protocol {
		case "ark":
			if status == "completed" {
				status = "succeeded"
			}
		case "xai":
			switch status {
			case "completed":
				status = "done"
			case "queued", "running":
				status = "pending"
			}
		}
	}
	d["status"] = status
	if !admin && t.Operation == "ark" {
		return t.arkResult(d)
	}
	if !admin && t.Operation == PlatformMiniMax {
		return t.miniMaxResponse(d)
	}
	if admin {
		d["account_id"] = t.Account
		d["provider"] = t.Provider
		d["upstream_id"] = t.Remote
		d["cost_rate"] = t.CostRate
		d["cost_source"] = t.Cost.Source
		if t.BaseCost != nil {
			d["cost"] = QuantizeUsageBillingAmount(*t.BaseCost * t.CostRate)
		}
	}
	return d
}

type videoBytes struct{ in, out int64 }
type videoReader struct {
	r     io.Reader
	in    *atomic.Int64
	timer *time.Timer
}

func (r *videoReader) Read(b []byte) (int, error) {
	n, e := r.r.Read(b)
	r.in.Add(int64(n))
	if n > 0 {
		r.timer.Reset(45 * time.Second)
	}
	return n, e
}
func (v *VideoTasks) PreviewTicket(ctx context.Context, id, token string) string {
	key := videoNS + "preview:" + id
	if token != "" {
		if v.cache.Get(ctx, key+":"+videoHash(token)).Val() == "1" {
			return token
		}
		return ""
	}
	secret := uuid.NewString()
	if v.cache.Set(ctx, key+":"+videoHash(secret), 1, 10*time.Minute).Err() != nil {
		return ""
	}
	return secret
}
func (v *VideoTasks) Download(ctx context.Context, w http.ResponseWriter, h http.Header, t *VideoTask) error {
	if !t.Ready() {
		return errors.New("视频暂不可用")
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	redirect := func(link string) { w.Header().Set("Location", link); w.WriteHeader(302) }
	if t.Delivery == "direct" {
		if link := v.link(ctx, t); link != "" {
			redirect(link)
			return nil
		}
		v.refresh(ctx, t)
		return errors.New("正在刷新视频链接")
	}
	select {
	case v.streams <- struct{}{}:
		defer func() { <-v.streams }()
	default:
		return ErrVideoBusy
	}
	rangeHeader := h.Get("Range")
	if strings.Contains(rangeHeader, ",") {
		w.WriteHeader(416)
		return nil
	}
	noRangeKey := videoNS + "no-range:" + t.ID
	if rangeHeader != "" && !strings.HasPrefix(rangeHeader, "bytes=0-") && v.cache.Exists(ctx, noRangeKey).Val() > 0 {
		w.Header().Set("Accept-Ranges", "none")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return nil
	}
	a, e := v.s.accountRepo.GetByID(ctx, t.Account)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, e := v.request(ctx, t, a, "content", nil, h)
	if e != nil {
		return errors.New("原视频取流暂不可用")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 && v.storeLink(ctx, t, a, nil, resp.Header.Get("Location")) {
		if t.Phase == "completed" {
			t.Delivery = "direct"
			_ = v.change(ctx, t, "")
		}
		redirect(resp.Header.Get("Location"))
		return nil
	}
	if resp.StatusCode != 200 && resp.StatusCode != 206 {
		if resp.StatusCode == 410 || resp.StatusCode == 404 {
			v.refresh(ctx, t)
			http.Error(w, "视频文件已过期或暂不可用，请重新查询原任务", http.StatusGone)
			return nil
		}
		if resp.StatusCode == 416 {
			w.Header().Set("Content-Range", resp.Header.Get("Content-Range"))
			w.WriteHeader(416)
			return nil
		}
		return errors.New("上游文件暂不可用")
	}
	if !videoFileResponse(resp) {
		v.refresh(ctx, t)
		return errors.New("上游未返回视频文件")
	}
	if resp.StatusCode == http.StatusPartialContent && !matchesVideoRange(rangeHeader, resp.Header.Get("Content-Range"), resp.ContentLength) {
		v.cache.Set(ctx, noRangeKey, 1, 30*time.Minute)
		w.Header().Set("Accept-Ranges", "none")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return nil
	}
	if resp.StatusCode == http.StatusOK && rangeHeader != "" {
		if h.Get("If-Range") != "" {
			w.WriteHeader(http.StatusPreconditionFailed)
			return nil
		}
		v.cache.Set(ctx, noRangeKey, 1, 30*time.Minute)
		resp.Header.Set("Accept-Ranges", "none")
		if !strings.HasPrefix(rangeHeader, "bytes=0-") {
			w.Header().Set("Accept-Ranges", "none")
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return nil
		}
	}
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if val := resp.Header.Get(k); val != "" {
			w.Header().Set(k, val)
		}
	}
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(resp.StatusCode)
	timer := time.AfterFunc(45*time.Second, cancel)
	defer timer.Stop()
	var in atomic.Int64
	n, err := io.Copy(w, &videoReader{resp.Body, &in, timer})
	v.countTraffic(t.ID, in.Load(), n)
	return err
}
func (v *VideoTasks) countTraffic(id string, in, out int64) {
	v.trafficMu.Lock()
	defer v.trafficMu.Unlock()
	count := v.traffic[id]
	count.in += in
	count.out += out
	v.traffic[id] = count
}

// 在锁内交换整批计量，避免分段下载与定时刷新同时完成时遗漏字节。
func (v *VideoTasks) flush(ctx context.Context) {
	v.trafficMu.Lock()
	if len(v.traffic) == 0 {
		v.trafficMu.Unlock()
		return
	}
	batch := v.traffic
	v.traffic = make(map[string]videoBytes)
	v.trafficMu.Unlock()
	ids := make([]string, 0, 256)
	ins := make([]int64, 0, 256)
	outs := make([]int64, 0, 256)
	write := func() {
		if len(ids) == 0 {
			return
		}
		if _, err := v.db.ExecContext(ctx, `UPDATE video_tasks t SET ingress=t.ingress+b.incoming,egress=t.egress+b.outgoing,
 last_transfer_at=now(),traffic_days=jsonb_set(t.traffic_days,ARRAY[to_char(current_date,'YYYY-MM-DD')],jsonb_build_array(
 coalesce((t.traffic_days->to_char(current_date,'YYYY-MM-DD')->>0)::bigint,0)+b.incoming,
 coalesce((t.traffic_days->to_char(current_date,'YYYY-MM-DD')->>1)::bigint,0)+b.outgoing)) FROM unnest($1::text[],$2::bigint[],$3::bigint[]) AS b(id,incoming,outgoing) WHERE t.id=b.id`, pq.Array(ids), pq.Array(ins), pq.Array(outs)); err != nil {
			for i, id := range ids {
				v.countTraffic(id, ins[i], outs[i])
			}
		}
		ids = ids[:0]
		ins = ins[:0]
		outs = outs[:0]
	}
	for id, c := range batch {
		ids = append(ids, id)
		ins = append(ins, c.in)
		outs = append(outs, c.out)
		if len(ids) == 256 {
			write()
		}
	}
	write()
}
