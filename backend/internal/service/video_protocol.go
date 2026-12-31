package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/tidwall/gjson"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var videoIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.:-]{0,255}$`)
var videoPathPattern = regexp.MustCompile(`^/[A-Za-z0-9_{}./:-]+$`)

func validVideoPaths(c VideoConnection) bool {
	switch c.Protocol {
	case "videos", "xai", "ark", "meta", "newapi", PlatformMiniMax:
	default:
		return false
	}
	for i, path := range []string{c.CreatePath, c.StatusPath, c.ContentPath, c.LinkPath} {
		if path == "" {
			continue
		}
		if !videoPathPattern.MatchString(path) || strings.Contains(path, "..") || strings.Contains(path, "//") || i != 0 && !strings.Contains(path, "{id}") {
			return false
		}
	}
	return true
}
func (t *VideoTask) path(action string) string {
	c := t.Connection
	create, status, content := "/v1/videos", "/v1/videos/{id}", "/v1/videos/{id}/content"
	switch c.Protocol {
	case PlatformMiniMax:
		create, status, content = "/v2/video_generation", "/v2/query/video_generation/{id}", ""
	case "ark":
		create = "/api/v3/contents/generations/tasks"
		status = create + "/{id}"
		content = ""
	case "xai":
		create += "/generations"
		if t.Operation == "edits" || t.Operation == "extensions" {
			create = "/v1/videos/" + t.Operation
		}
	case "newapi":
		create = "/v1/video/generations"
		status = create + "/{id}"
		content = ""
	}
	if c.CreatePath != "" {
		create = c.CreatePath
	}
	if c.StatusPath != "" {
		status = c.StatusPath
	}
	if c.ContentPath != "" {
		content = c.ContentPath
	}
	path := map[string]string{"create": create, "status": status, "delete": status, "link": c.LinkPath, "content": content}[action]
	return strings.ReplaceAll(path, "{id}", t.Remote)
}
func videoURL(base, path string) string {
	base = strings.TrimRight(base, "/")
	if strings.HasPrefix(path, "/api/v3/contents/generations/tasks") {
		base = strings.TrimSuffix(base, "/contents/generations/tasks")
	}
	// 切换协议时仅替换末尾的已知版本段，保留反代的租户路径。
	if strings.HasPrefix(path, "/v2/") {
		for _, suffix := range []string{"/anthropic/v1", "/anthropic", "/v1", "/v2"} {
			if strings.HasSuffix(base, suffix) {
				return strings.TrimSuffix(base, suffix) + path
			}
		}
	}
	if strings.HasPrefix(path, "/api/v3/") || strings.HasPrefix(path, "/v1/") {
		for _, suffix := range []string{"/api/v3", "/v3", "/v1"} {
			if strings.HasSuffix(base, suffix) {
				if suffix == "/v3" && strings.HasPrefix(path, "/api/v3/") {
					return base + strings.TrimPrefix(path, "/api/v3")
				}
				base = strings.TrimSuffix(base, suffix)
				break
			}
		}
	}
	return base + path
}
func ParseVideoInput(contentType string, b []byte) (map[string]any, error) {
	m := map[string]any{}
	typ, params, _ := mime.ParseMediaType(contentType)
	if typ == "multipart/form-data" {
		r := multipart.NewReader(bytes.NewReader(b), params["boundary"])
		for {
			p, e := r.NextPart()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, fmt.Errorf("multipart 格式不完整")
			}
			key := p.FormName()
			raw, e := io.ReadAll(p)
			if e != nil {
				return nil, e
			}
			if p.FileName() != "" {
				kind := http.DetectContentType(raw)
				if !strings.HasPrefix(kind, "image/") && !strings.HasPrefix(kind, "video/") {
					return nil, fmt.Errorf("%s 需要图片或视频", key)
				}
				m[key] = "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw)
			} else if json.Valid(raw) && (bytes.HasPrefix(raw, []byte("[")) || bytes.HasPrefix(raw, []byte("{")) || string(raw) == "true" || string(raw) == "false") {
				var val any
				_ = json.Unmarshal(raw, &val)
				m[key] = val
			} else {
				m[key] = string(raw)
			}
		}
	} else {
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.UseNumber()
		if decoder.Decode(&m) != nil || m == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, fmt.Errorf("需要 JSON 或 multipart 请求")
		}
	}
	if model, _ := m["model"].(string); strings.TrimSpace(model) == "" || len(model) > 256 {
		return nil, fmt.Errorf("请指定 model")
	}
	return m, nil
}
func videoField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if val := m[k]; val != nil {
			return strings.TrimSpace(fmt.Sprint(val))
		}
	}
	return ""
}
func videoBody(t *VideoTask, src map[string]any) ([]byte, error) {
	m := map[string]any{}
	for k, value := range src {
		m[k] = value
	}
	m["model"] = t.Upstream
	c := t.Connection
	minSec, maxSec, defSec, size := 1, c.MaxSeconds, 8, "720p"
	switch c.Protocol {
	case PlatformMiniMax:
		minSec, maxSec, defSec, size = 4, 15, 5, "768p"
		t.Upstream = miniMaxVideoModel(t.Upstream)
		if t.Upstream == "" {
			return nil, fmt.Errorf("请选择 MiniMax H3 视频模型")
		}
		if t.Upstream == "MiniMax-H3-Max" {
			minSec = 5
		}
	case "xai":
		maxSec = 15
		size = "480p"
	case "meta":
		minSec = 4
		maxSec = 30
		defSec = 10
	case "ark":
		return arkVideoBody(t, m)
	}
	duration := videoField(m, "duration", "seconds")
	if m["duration"] != nil && m["seconds"] != nil {
		return nil, fmt.Errorf("duration 与 seconds 只能选一个")
	}
	secs := defSec
	auto := duration == "auto" || duration == "-1"
	if auto {
		if c.Protocol == "meta" || c.Protocol == "xai" || c.Protocol == PlatformMiniMax {
			return nil, fmt.Errorf("duration 不支持自动时长")
		}
		secs = maxSec
	} else if duration != "" {
		secs, _ = strconv.Atoi(duration)
	}
	if secs < minSec || secs > maxSec {
		return nil, fmt.Errorf("duration 需要 %d 到 %d 秒", minSec, maxSec)
	}
	res := strings.ToLower(videoField(m, "resolution", "size"))
	if res != "" {
		var ok bool
		lookup := LookupVideoBillingResolution
		if c.Protocol == PlatformMiniMax {
			lookup = videoTaskResolution
		}
		size, ok = lookup(res)
		if !ok {
			dims := strings.Split(res, "x")
			if len(dims) == 2 {
				a, _ := strconv.Atoi(dims[0])
				b, _ := strconv.Atoi(dims[1])
				size, ok = lookup(strconv.Itoa(min(a, b)))
				if c.Protocol == PlatformMiniMax && m["aspect_ratio"] == nil && m["ratio"] == nil {
					if a > b {
						m["ratio"] = "16:9"
					} else if a < b {
						m["ratio"] = "9:16"
					} else {
						m["ratio"] = "1:1"
					}
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("不支持的 resolution 或 size")
		}
	}
	if c.Protocol == "meta" && size != "720p" {
		return nil, fmt.Errorf("Muse 需要 720p")
	}
	if m["size"] != nil && m["resolution"] != nil {
		return nil, fmt.Errorf("size 与 resolution 只能选一个")
	}
	if n := videoField(m, "n", "count"); n != "" && n != "1" {
		return nil, fmt.Errorf("一次只能创建一个视频")
	}
	ref := m["reference_video"] != nil || m["video"] != nil || m["video_url"] != nil || m["previous_video"] != nil || m["reference_videos"] != nil
	if blocks, ok := m["content"].([]any); ok {
		for _, item := range blocks {
			obj, _ := item.(map[string]any)
			if obj["type"] == "video_url" {
				ref = true
			}
		}
	}
	audio := videoField(m, "generate_audio", "audio", "with_audio")
	if audio != "" && audio != "true" && audio != "false" {
		return nil, fmt.Errorf("audio 需要布尔值")
	}
	t.Facts = VideoFacts{Seconds: secs, Resolution: size, Reference: ref, Audio: c.Protocol == "meta" || audio == "true", Auto: auto}
	if c.Protocol != "videos" && c.Protocol != "newapi" {
		delete(m, "seconds")
		delete(m, "size")
		m["resolution"] = size
		if auto {
			m["duration"] = -1
		} else if t.Operation != "edits" {
			m["duration"] = secs
		}
	}
	image := videoField(m, "image_url", "input_reference", "image_id")
	if c.Protocol == "meta" || c.Protocol == "xai" {
		delete(m, "input_reference")
		delete(m, "image_url")
		delete(m, "image_id")
	}
	switch c.Protocol {
	case PlatformMiniMax:
		return miniMaxVideoBody(t, m, audio)
	case "meta":
		if m["reference_images"] != nil && image != "" {
			return nil, fmt.Errorf("reference_images 和 input_reference 不能同时使用")
		}
		if image != "" {
			field := "image_url"
			if src["image_id"] != nil || strings.HasPrefix(image, "file_") {
				field = "file_id"
			}
			m["reference_images"] = []any{map[string]string{field: image}}
		}
		if images, ok := m["reference_images"].([]any); ok {
			if len(images) > 20 {
				return nil, fmt.Errorf("reference_images 最多 20 张")
			}
			for i, it := range images {
				if s, ok := it.(string); ok {
					images[i] = map[string]string{"image_url": s}
				}
			}
		}
		if m["aspect_ratio"] != nil {
			m["ratio"] = m["aspect_ratio"]
			delete(m, "aspect_ratio")
		}
		if m["reference_video"] != nil {
			m["reference_videos"] = []any{map[string]any{"video_url": m["reference_video"]}}
			delete(m, "reference_video")
		}
		delete(m, "audio")
		delete(m, "generate_audio")
	case "xai":
		if image != "" {
			m["image"] = map[string]string{"url": image}
		}
		if t.Operation == "edits" {
			delete(m, "resolution")
		}
		if input := videoField(m, "reference_video", "video_url"); input != "" {
			m["video"] = map[string]string{"url": input}
			delete(m, "reference_video")
			delete(m, "video_url")
		}
	}
	return json.Marshal(m)
}
func videoJSON(data []byte, keys ...string) string {
	for _, k := range keys {
		if val := gjson.GetBytes(data, k); val.Exists() && val.String() != "" {
			return val.String()
		}
	}
	return ""
}
