package service

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const accountTestMetricsContextKey = "account_test_metrics"

type AccountTestMetrics struct {
	UsageAvailable      bool    `json:"usage_available"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	DurationMS          int64   `json:"duration_ms"`
	FirstTokenMS        int64   `json:"first_token_ms"`
	TokensPerSecond     float64 `json:"tokens_per_second"`
}

type accountTestMetricsState struct {
	AccountTestMetrics
	startedAt    time.Time
	firstTokenAt time.Time
}

func startAccountTestMetrics(c *gin.Context) {
	if _, exists := c.Get(accountTestMetricsContextKey); exists {
		return
	}
	c.Set(accountTestMetricsContextKey, &accountTestMetricsState{startedAt: time.Now()})
}

func markAccountTestFirstToken(c *gin.Context) {
	value, exists := c.Get(accountTestMetricsContextKey)
	state, ok := value.(*accountTestMetricsState)
	if exists && ok && state.firstTokenAt.IsZero() {
		state.firstTokenAt = time.Now()
	}
}

func updateAccountTestUsage(c *gin.Context, input, output, cacheRead, cacheCreation *int64) {
	value, exists := c.Get(accountTestMetricsContextKey)
	state, ok := value.(*accountTestMetricsState)
	if !exists || !ok {
		state = &accountTestMetricsState{}
		c.Set(accountTestMetricsContextKey, state)
	}
	state.UsageAvailable = true
	if input != nil {
		state.InputTokens = *input
	}
	if output != nil {
		state.OutputTokens = *output
	}
	if cacheRead != nil {
		state.CacheReadTokens = *cacheRead
	}
	if cacheCreation != nil {
		state.CacheCreationTokens = *cacheCreation
	}
}

func accountTestMetricValue(values map[string]any, key string) *int64 {
	value, exists := values[key]
	if !exists {
		return nil
	}
	var result int64
	switch number := value.(type) {
	case float64:
		result = int64(number)
	case float32:
		result = int64(number)
	case int:
		result = int64(number)
	case int64:
		result = number
	case json.Number:
		parsed, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil {
			return nil
		}
		result = parsed
	default:
		return nil
	}
	if result < 0 {
		return nil
	}
	return &result
}

func accountTestUncachedInput(input, cacheRead, cacheCreation *int64) *int64 {
	if input == nil {
		return nil
	}
	result := *input
	if cacheRead != nil {
		result -= *cacheRead
	}
	if cacheCreation != nil {
		result -= *cacheCreation
	}
	if result < 0 {
		result = 0
	}
	return &result
}

func accountTestMetricsForEvent(c *gin.Context) *AccountTestMetrics {
	value, exists := c.Get(accountTestMetricsContextKey)
	state, ok := value.(*accountTestMetricsState)
	if !exists || !ok {
		return nil
	}
	result := state.AccountTestMetrics
	if !state.startedAt.IsZero() {
		result.DurationMS = time.Since(state.startedAt).Milliseconds()
		if result.DurationMS < 1 {
			result.DurationMS = 1
		}
	}
	if !state.firstTokenAt.IsZero() && !state.startedAt.IsZero() {
		result.FirstTokenMS = state.firstTokenAt.Sub(state.startedAt).Milliseconds()
		if result.FirstTokenMS < 1 {
			result.FirstTokenMS = 1
		}
		generationMS := result.DurationMS - result.FirstTokenMS
		if result.OutputTokens > 0 && generationMS > 0 {
			result.TokensPerSecond = float64(result.OutputTokens) * 1000 / float64(generationMS)
		}
	}
	return &result
}
