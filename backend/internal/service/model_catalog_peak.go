package service

import (
	"fmt"
	"math"
	"time"
)

var catalogBeijing = time.FixedZone("Asia/Shanghai", 8*3600)

// 以北京时间周一至周五为准，周末即使调休上班也不加价。
// 国办发明电〔2025〕7号、〔2026〕10号；按年度公布的放假安排维护，起止日均包含。
var catalogHolidays = map[int][][2]int{
	2026: {{101, 103}, {215, 223}, {404, 406}, {501, 505}, {619, 621}, {925, 927}, {1001, 1007}},
	2027: {{101, 103}, {205, 213}, {403, 405}, {501, 505}, {609, 609}, {915, 915}, {1001, 1007}},
}

var deepseekWindows = [][2]int{{9, 12}, {14, 18}}

func deepseekPeakMultiplierAt(at time.Time) float64 {
	local := at.In(catalogBeijing)
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		return 1
	}
	day := int(local.Month())*100 + local.Day()
	for _, span := range catalogHolidays[local.Year()] {
		if day >= span[0] && day <= span[1] {
			return 1
		}
	}
	for _, window := range deepseekWindows {
		if h := local.Hour(); h >= window[0] && h < window[1] {
			return 2
		}
	}
	return 1
}

func catalogPeakFactor(model string, p *ModelPricing) float64 {
	if p == nil || !isDeepSeekModel(lastSegment(model)) {
		return 1
	}
	if p.manual != nil {
		return math.Max(1, p.manual.PeakMultiplier)
	}
	if p.peakMultiplier > 0 {
		return p.peakMultiplier
	}
	return 2
}

func catalogPeakSchedule(factor float64) *TimePricingSchedule {
	if factor <= 1 {
		return nil
	}
	s := &TimePricingSchedule{Timezone: catalogBeijing.String(), WeekdaysOnly: true, ExcludeChinaHolidays: true}
	for _, window := range deepseekWindows {
		s.Periods = append(s.Periods, TimePricingPeriod{
			StartTime: fmt.Sprintf("%02d:00", window[0]), EndTime: fmt.Sprintf("%02d:00", window[1]), Multiplier: factor,
		})
	}
	return s
}

// 只用于系统默认价。历史手动价不启用峰谷；文件中单独覆盖的字段保持固定价。
func catalogPricingAt(model string, p *ModelPricing, at time.Time) *ModelPricing {
	factor := catalogPeakFactor(model, p)
	if factor <= 1 || deepseekPeakMultiplierAt(at) == 1 {
		return p
	}
	peak := *p
	if p.manual != nil || !p.priceOverrides.input {
		peak.InputPricePerToken *= factor
	}
	if p.manual != nil || !p.priceOverrides.output {
		peak.OutputPricePerToken *= factor
	}
	if p.manual != nil || !p.priceOverrides.cacheRead {
		peak.CacheReadPricePerToken *= factor
	}
	return &peak
}
