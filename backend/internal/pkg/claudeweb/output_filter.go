package claudeweb

import (
	"strings"
	"unicode/utf8"
)

type OutputFilter struct {
	stop      []string
	maxTokens int
	pending   string
	units     int
	reason    string
	matched   string
}

func NewOutputFilter(stop []string, maxTokens int) *OutputFilter {
	return &OutputFilter{stop: stop, maxTokens: maxTokens}
}

func (f *OutputFilter) Push(text string, final bool) string {
	if f.reason != "" {
		return ""
	}
	f.pending += text
	cut := len(f.pending)
	stopAt, keep := -1, 0
	matched := ""
	for _, stop := range f.stop {
		if stop == "" {
			continue
		}
		if i := strings.Index(f.pending, stop); i >= 0 {
			if stopAt < 0 || i < stopAt {
				stopAt, matched = i, stop
			}
		} else {
			keep = max(keep, len(stop)-1)
		}
	}
	if !final && keep > 0 {
		cut = max(0, len(f.pending)-keep)
		if stopAt >= cut {
			// 更早的长停止串可能跨分片，暂不采用已经读到的较短停止串。
			stopAt = -1
		}
	}
	if stopAt >= 0 {
		cut = stopAt
	}
	end := 0
	for end < cut && utf8.FullRuneInString(f.pending[end:cut]) {
		r, size := utf8.DecodeRuneInString(f.pending[end:cut])
		// 在写出前检查每个完整字符；权重在阈值处下跳，不能对估算量做全局二分。
		next := f.units + tokenRuneUnits(r)
		if f.maxTokens > 0 && estimateTokenUnits(next) > f.maxTokens {
			f.reason = "max_tokens"
			break
		}
		f.units = next
		end += size
	}
	out := f.pending[:end]
	f.pending = f.pending[end:]
	if f.reason == "" && stopAt >= 0 {
		f.reason, f.matched = "stop_sequence", matched
	}
	if f.reason != "" || final {
		f.pending = ""
	}
	return out
}

func (f *OutputFilter) StopReason() string  { return f.reason }
func (f *OutputFilter) MatchedStop() string { return f.matched }
