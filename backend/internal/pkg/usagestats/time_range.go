package usagestats

import (
	"errors"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/timezone"
)

// ParseRangeBoundary 接受整天日期或带时区的精确时间。整天结束日期包含当天，精确结束时间为排他上界。
func ParseRangeBoundary(value, userTZ string, end bool) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if len(value) == len("2006-01-02") {
		date, err := timezone.ParseInUserLocation("2006-01-02", value, userTZ)
		if err == nil {
			if end {
				date = date.AddDate(0, 0, 1)
			}
			return &date, nil
		}
	} else if instant, err := time.Parse(time.RFC3339, value); err == nil {
		local := instant.In(timezone.NowInUserLocation(userTZ).Location())
		return &local, nil
	}
	return nil, errors.New("use YYYY-MM-DD or RFC3339")
}

// RangeEndDate 返回排他上界之前最后覆盖的本地日期。
func RangeEndDate(end time.Time) string {
	return end.Add(-time.Nanosecond).Format("2006-01-02")
}
