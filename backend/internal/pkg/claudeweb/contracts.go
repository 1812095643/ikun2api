package claudeweb

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

type AccountModel struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Thinking      bool   `json:"thinking"`
	ContextWindow int    `json:"context_window"`
}

type TextUsage struct {
	InputTokens              int    `json:"input_tokens"`
	OutputTokens             int    `json:"output_tokens"`
	ThinkingTokens           int    `json:"thinking_tokens"`
	CacheCreationInputTokens int    `json:"cache_creation_input_tokens"`
	CacheCreation5mTokens    int    `json:"cache_creation_5m_tokens,omitempty"`
	CacheCreation1hTokens    int    `json:"cache_creation_1h_tokens,omitempty"`
	CacheReadInputTokens     int    `json:"cache_read_input_tokens"`
	CacheUsageSource         string `json:"cache_usage_source,omitempty"`
}

type UsageRecord struct {
	TextUsage
	Account          string
	Model            string
	CreatedAt        time.Time
	DurationMs       int64
	FirstTokenMs     int64
	MeteringStrategy string
	Success          bool
	Quota            *AccountUsage
}

type AccountUsage struct {
	Windows map[string]UsageWindow `json:"windows"`
}

type UsageWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    int64   `json:"resets_at"`
	Status      string  `json:"status"`
}

// QuotaWindow 使用网页只读接口的百分比单位；事件流的小数窗口单独归一化。
type QuotaWindow struct {
	Utilization *float64   `json:"utilization"`
	ResetsAt    *time.Time `json:"resets_at"`
}

type Quota struct {
	FiveHour  *QuotaWindow `json:"five_hour"`
	SevenDay  *QuotaWindow `json:"seven_day"`
	SampledAt time.Time    `json:"sampled_at"`
}

func (q *Quota) Validate(now time.Time) error {
	if q == nil {
		return errors.New("尚未读到 5 小时和 7 天额度，请检查账号和代理后重试")
	}
	for _, item := range []struct {
		name  string
		value *QuotaWindow
	}{{"5 小时", q.FiveHour}, {"7 天", q.SevenDay}} {
		w := item.value
		if w == nil || w.Utilization == nil || math.IsNaN(*w.Utilization) || math.IsInf(*w.Utilization, 0) || *w.Utilization < 0 {
			return fmt.Errorf("%s额度缺少有效数值，请刷新后重试", item.name)
		}
		if w.ResetsAt != nil && !w.ResetsAt.After(now) {
			return fmt.Errorf("%s额度快照已过期，请重新查询", item.name)
		}
		if *w.Utilization >= 100 {
			return fmt.Errorf("%s额度已用尽，请等待重置", item.name)
		}
	}
	return nil
}

// GetQuota 只读取额度，不建立对话或发送模型消息。
func (c *ClaudeAI) GetQuota() (*Quota, error) {
	if c.orgUUID == "" {
		return nil, errNoChatSubscription
	}
	req, err := c.request(http.MethodGet, fmt.Sprintf("%s/api/organizations/%s/usage", claudeAIBaseURL, c.orgUUID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Del("Content-Type")
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, upstreamHTTPResponseError("usage", resp, body, "Upstream quota query failed.")
	}
	var q Quota
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&q); err != nil {
		return nil, errors.New("额度响应格式暂无法识别，请稍后重试")
	}
	q.SampledAt = time.Now().UTC()
	return &q, nil
}

var errNoChatSubscription = errors.New("未找到可用的网页订阅组织，请核对账号订阅")

func upstreamHTTPError(stage string, status int, body []byte, retryAfter, message string) *CompletionError {
	e := &CompletionError{StatusCode: status, UpstreamStage: stage, Err: errors.New(message)}
	// 临时停调按上游关键词匹配，详情仍由独立诊断日志采集。
	e.ResponseBody = bytes.Clone(body[:min(len(body), 64<<10)])
	if status == 429 {
		now := time.Now().UTC()
		e.QuotaResetAt = explicitRateLimitReset(body, now)
		e.RetryAt = rateLimitUntil(e.QuotaResetAt, retryAfter, now)
		e.RetryAfterSeconds = retryAfterSeconds(retryAfter)
	}
	return e
}

func upstreamHTTPResponseError(stage string, response *http.Response, body []byte, message string) *CompletionError {
	err := upstreamHTTPError(stage, response.StatusCode, body, response.Header.Get("Retry-After"), message)
	err.ResponseHeaders = response.Header.Clone()
	return err
}
