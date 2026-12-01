package workspace

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestLotteryAnnouncementUsesDrawDayAndClaimReminder(t *testing.T) {
	item := futureEditableLottery()
	draw := time.Date(2026, 12, 3, 20, 30, 0, 0, time.UTC)
	item.Spec.Title, item.Spec.DrawMode, item.Spec.DrawAt = "十二月抽奖", "either", &draw
	title, content, end := lotteryAnnouncementContent(item, "open", time.Now())
	require.Equal(t, "抽奖活动 · 十二月抽奖", title)
	require.Contains(t, content, "报名")
	require.Contains(t, content, "领取奖励")
	require.Contains(t, content, "2026年12月04日 04:30")
	require.Equal(t, time.Date(2026, 12, 5, 0, 0, 0, 0, lotteryLocation), *end)
	_, content, end = lotteryAnnouncementContent(item, "drawn", time.Date(2026, 12, 2, 23, 59, 0, 0, lotteryLocation))
	require.Contains(t, content, "已开奖")
	require.Equal(t, time.Date(2026, 12, 3, 0, 0, 0, 0, lotteryLocation), *end)
	item.Spec.DrawMode, item.Spec.DrawAt = "full", nil
	_, content, end = lotteryAnnouncementContent(item, "open", time.Now())
	require.Nil(t, end)
	require.Contains(t, content, "自动开奖")
	item.Spec.Title = strings.Repeat("奖🎁", 40)
	title, _, _ = lotteryAnnouncementContent(item, "open", time.Now())
	require.LessOrEqual(t, len(title), 200)
	require.True(t, utf8.ValidString(title))
}
