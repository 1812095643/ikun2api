package detectors

import (
	"fmt"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

type rateRequest struct {
	at   time.Time
	code int
}

// 按账号和请求去重。换号成功不能抹掉原账号的失败，同一账号的多次重试也不重复计数。
func (e *evaluation) accountRates() {
	r := e.cfg.Rule("U04")
	if !r.Enabled || r.WindowMinutes < 1 || r.WindowMinutes > 10 || r.HoldMinutes < 0 || r.HoldMinutes >= r.WindowMinutes || r.MinRequests < 1 || r.ErrorPercent < 1 {
		return
	}
	end := e.now.Truncate(time.Minute)
	window := time.Duration(r.WindowMinutes) * time.Minute
	buckets := map[int64]map[string]rateRequest{}
	for _, o := range e.rows {
		if !fresh(o) || o.Source != "gateway" || o.RequestID == "" || o.AccountID <= 0 || o.Site != e.cfg.Site || o.OccurredAt.Before(end.Add(-2*window)) || !o.OccurredAt.Before(end) {
			continue
		}
		code := 0
		switch {
		case o.Kind == "attempt.failed":
			code = o.UpstreamStatus
			if code < 400 || code > 599 {
				code = -1
			}
		case o.Kind == "request.finished" && o.Outcome == "success":
		case o.Kind == "request.finished" && o.Outcome == "failed" && o.UpstreamStatus >= 400 && o.UpstreamStatus <= 599:
			code = o.UpstreamStatus
		default:
			continue
		}
		if buckets[o.AccountID] == nil {
			buckets[o.AccountID] = map[string]rateRequest{}
		}
		bucket := buckets[o.AccountID]
		prev, ok := bucket[o.RequestID]
		if ok && prev.code != 0 {
			continue
		}
		bucket[o.RequestID] = rateRequest{o.OccurredAt, code}
	}
	for account, bucket := range buckets {
		current := measureRate(bucket, end, window)
		if current.Requests < r.MinRequests {
			continue
		}
		bad := current.Percent() >= float64(r.ErrorPercent)
		sustained := true
		for m := 1; bad && m <= r.HoldMinutes; m++ {
			prior := measureRate(bucket, end.Add(-time.Duration(m)*time.Minute), window)
			if prior.Requests < r.MinRequests || prior.Percent() < float64(r.ErrorPercent) {
				sustained = false
				break
			}
		}
		if !sustained {
			continue
		}
		prev := measureRate(bucket, end.Add(-window), window)
		current.Account, current.Previous, current.PrevFailed = account, prev.Requests, prev.Failed
		o := domain.Observation{Source: "gateway", Site: e.cfg.Site, AccountID: account, OccurredAt: end, Quality: domain.Fresh, EventID: fmt.Sprintf("rate:%d:%d", account, end.Unix())}
		facts := []string{fmt.Sprintf("账号 #%d 近 %d 分钟 %d 次请求中 %d 次出现上游异常，错误率 %.2f%%，阈值 %d%%", account, r.WindowMinutes, current.Requests, current.Failed, current.Percent(), r.ErrorPercent)}
		f := e.add("U04", o, fmt.Sprintf("account:%d", account), "error_ratio", "P1", !bad, facts, nil)
		if f != nil {
			f.Rate = &current
		}
	}
}

func measureRate(bucket map[string]rateRequest, end time.Time, window time.Duration) domain.RateEvidence {
	e := domain.RateEvidence{End: end, Minutes: int(window / time.Minute)}
	codes := map[int]int{}
	start := end.Add(-window)
	for _, req := range bucket {
		if req.at.Before(start) || !req.at.Before(end) {
			continue
		}
		e.Requests++
		if req.code == 0 {
			continue
		}
		e.Failed++
		codes[req.code]++
		if codes[req.code] > codes[e.MainCode] || codes[req.code] == codes[e.MainCode] && req.code < e.MainCode {
			e.MainCode = req.code
		}
	}
	return e
}
