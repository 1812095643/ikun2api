package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/gjson"
)

// 精确匹配，避免将同系列生图和提示词模型送入视频队列。
func miniMaxVideoModel(model string) string {
	for _, id := range []string{"MiniMax-H3", "MiniMax-H3-Highspeed", "MiniMax-H3-Lite", "MiniMax-H3-Max"} {
		if strings.EqualFold(model, id) {
			return id
		}
	}
	return ""
}

// 独立于原有 Grok 的三档清晰度，不能把 768P 或 2K 折算为低清价格。
func videoTaskResolution(size string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(size)) {
	case "768", "768p":
		return "768p", true
	case "4k":
		return "4k", true
	case "2k", "1440", "1440p":
		return "2k", true
	default:
		return LookupVideoBillingResolution(size)
	}
}

func miniMaxVideoBody(t *VideoTask, m map[string]any, audio string) ([]byte, error) {
	size := t.Facts.Resolution
	if t.Upstream == "MiniMax-H3" {
		if size != "768p" && size != "2k" {
			return nil, fmt.Errorf("MiniMax-H3 支持 768P、2K")
		}
	} else if size != "480p" && size != "768p" {
		return nil, fmt.Errorf("%s 支持 480P、768P", t.Upstream)
	}
	if m["callback_url"] != nil {
		return nil, fmt.Errorf("视频任务请通过任务号轮询，暂不支持 callback_url")
	}
	format := videoField(m, "response_format")
	if format != "" && format != "task" && format != "flat" {
		return nil, fmt.Errorf("response_format 请选择 task 或 flat")
	}
	t.FlatResponse = format == "flat"
	t.Facts.Audio = audio != "false"
	t.Facts.FreeImages = 5
	if t.Upstream == "MiniMax-H3-Max" {
		t.Facts.FreeImages = 2
	}
	blocks, err := miniMaxVideoContent(m)
	if err != nil {
		return nil, err
	}
	roles := map[string]int{}
	for _, value := range blocks {
		item, _ := value.(map[string]any)
		kind := videoField(item, "type")
		if kind == "text" {
			prompt, _ := item["text"].(string)
			if strings.TrimSpace(prompt) == "" || utf8.RuneCountInString(prompt) > 7000 {
				return nil, fmt.Errorf("请填写 1 到 7000 字的视频提示词")
			}
			roles["text"]++
			continue
		}
		role := videoField(item, "role")
		media, _ := item[kind].(map[string]any)
		raw, _ := media["url"].(string)
		if strings.TrimSpace(raw) == "" {
			return nil, fmt.Errorf("请检查视频素材类型和地址")
		}
		switch kind {
		case "image_url":
			if role == "" {
				role = "first_frame"
			}
			if role != "first_frame" && role != "last_frame" && role != "reference_image" {
				return nil, fmt.Errorf("请检查图片 role")
			}
			t.Facts.InputImages++
		case "video_url":
			if role != "reference_video" {
				return nil, fmt.Errorf("视频 role 需要 reference_video")
			}
		case "audio_url":
			if role != "reference_audio" {
				return nil, fmt.Errorf("音频 role 需要 reference_audio")
			}
		default:
			return nil, fmt.Errorf("暂不支持该视频素材类型")
		}
		roles[role]++
	}
	if roles["text"] != 1 {
		return nil, fmt.Errorf("H3 需要一条文本提示词")
	}
	if roles["first_frame"] > 1 || roles["last_frame"] > 1 || roles["reference_image"] > 9 || roles["reference_video"] > 3 || roles["reference_audio"] > 3 {
		return nil, fmt.Errorf("首尾帧各限 1 张，参考图片最多 9 张、视频和音频各 3 段")
	}
	frames := roles["first_frame"]+roles["last_frame"] > 0
	refs := roles["reference_image"]+roles["reference_video"]+roles["reference_audio"] > 0
	if frames && refs {
		return nil, fmt.Errorf("首尾帧与参考素材不能混用")
	}
	if t.Upstream == "MiniMax-H3-Max" && roles["last_frame"] > roles["first_frame"] {
		return nil, fmt.Errorf("H3 Max 使用尾帧时请同时提供首帧")
	}
	t.Facts.Reference = roles["reference_video"] > 0
	ratio := videoField(m, "ratio", "aspect_ratio")
	explicit := !frames && (!refs || t.Upstream == "MiniMax-H3-Lite")
	if ratio == "" || frames {
		ratio = "adaptive"
		if explicit {
			ratio = "16:9"
		}
	}
	switch ratio {
	case "adaptive":
		if explicit {
			return nil, fmt.Errorf("请指定具体宽高比，如 16:9")
		}
	case "21:9", "16:9", "4:3", "1:1", "3:4", "9:16":
	default:
		return nil, fmt.Errorf("请检查 H3 视频宽高比")
	}
	body := map[string]any{"model": t.Upstream, "resolution": strings.ToUpper(size), "duration": t.Facts.Seconds, "content": blocks, "ratio": ratio, "generate_audio": t.Facts.Audio}
	for _, k := range []string{"extra", "aigc_watermark", "response_format"} {
		if m[k] != nil {
			body[k] = m[k]
		}
	}
	return json.Marshal(body)
}

func miniMaxVideoContent(m map[string]any) ([]any, error) {
	fields := []struct{ key, role, kind string }{
		{"image_url", "first_frame", "image_url"}, {"input_reference", "first_frame", "image_url"}, {"image_id", "first_frame", "image_url"}, {"first_frame", "first_frame", "image_url"}, {"last_frame", "last_frame", "image_url"},
		{"reference_images", "reference_image", "image_url"}, {"reference_video", "reference_video", "video_url"}, {"reference_videos", "reference_video", "video_url"}, {"video", "reference_video", "video_url"}, {"video_url", "reference_video", "video_url"},
		{"reference_audio", "reference_audio", "audio_url"}, {"audio_url", "reference_audio", "audio_url"}, {"reference_audios", "reference_audio", "audio_url"},
	}
	blocks := []any{map[string]any{"type": "text", "text": m["prompt"]}}
	for _, field := range fields {
		raw := m[field.key]
		if raw == nil {
			continue
		}
		values, ok := raw.([]any)
		if !ok {
			values = []any{raw}
		}
		for _, value := range values {
			if obj, ok := value.(map[string]any); ok {
				value = obj[field.kind]
				if value == nil {
					value = obj["url"]
				}
			}
			if obj, ok := value.(map[string]any); ok {
				value = obj["url"]
			}
			s, _ := value.(string)
			if field.key == "image_id" && s != "" && !strings.HasPrefix(s, "mm_file://") {
				s = "mm_file://" + s
			}
			blocks = append(blocks, map[string]any{"type": field.kind, field.kind: map[string]any{"url": s}, "role": field.role})
		}
	}
	if m["content"] != nil {
		native, ok := m["content"].([]any)
		if !ok || len(blocks) > 1 || m["prompt"] != nil {
			return nil, fmt.Errorf("content 请使用数组，不能与 prompt 或其他素材字段混用")
		}
		return native, nil
	}
	return blocks, nil
}

// 用量字段与素材分开保存，签名地址只存入短期缓存。
func (t *VideoTask) miniMaxUsage(b []byte) bool {
	input := gjson.GetBytes(b, "usage.input_seconds")
	if t.Facts.Reference && (!input.Exists() || input.Int() <= 0 || input.Int() > 15) {
		return false
	}
	if !t.Facts.Reference && input.Int() != 0 {
		return false
	}
	t.Facts.InputSeconds = int(input.Int())
	if images := gjson.GetBytes(b, "usage.input_image_count"); images.Exists() && images.Int() != int64(t.Facts.InputImages) {
		return false
	}
	if secs := gjson.GetBytes(b, "usage.output_seconds"); secs.Exists() && secs.Int() != int64(t.Facts.Seconds) {
		return false
	}
	t.Facts.InputAudioSeconds = int(gjson.GetBytes(b, "usage.input_audio_seconds").Int())
	t.Facts.PromptTokens = int(gjson.GetBytes(b, "usage.prompt_tokens").Int())
	t.Facts.CompletionTokens = int(gjson.GetBytes(b, "usage.completion_tokens").Int())
	if total := gjson.GetBytes(b, "usage.total_tokens"); total.Exists() {
		t.Facts.Tokens = int(total.Int())
	}
	if t.Facts.Tokens == 0 {
		t.Facts.Tokens = t.Facts.PromptTokens + t.Facts.CompletionTokens
	}
	return true
}

func (t *VideoTask) miniMaxResponse(d map[string]any) map[string]any {
	status := d["status"]
	task := map[string]any{"id": t.PublicID(), "model": t.Model, "status": status, "created_at": t.Created.Unix(), "updated_at": t.Checked.Unix(), "resolution": strings.ToUpper(t.Facts.Resolution), "duration": t.Facts.Seconds, "task_type": "generation", "modality": "video"}
	if ratio, ok := d["ratio"]; ok {
		task["ratio"] = ratio
	}
	if status == "completed" {
		task["status"] = "succeeded"
		task["content"] = map[string]any{"url": d["video_url"]}
		task["usage"] = d["usage"]
	} else if status == "failed" || status == "expired" || status == "review" || status == "refunded" {
		task["status"] = "failed"
		task["error"] = map[string]any{"code": "video_error", "message": t.Reason}
	}
	if t.FlatResponse {
		return task
	}
	return map[string]any{"task": task}
}
