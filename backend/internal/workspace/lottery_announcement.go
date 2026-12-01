package workspace

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func lotteryAnnouncementContent(item lotteryActivity, status string, now time.Time) (string, string, *time.Time) {
	title := "抽奖活动 · " + strings.TrimSpace(item.Spec.Title)
	// 公告编辑接口按 200 字节校验，裁剪时保留完整字符。
	for len(title) > 200 {
		_, size := utf8.DecodeLastRuneInString(title)
		title = title[:len(title)-size]
	}
	content := "新一轮抽奖已发布，请及时前往「幸运抽奖」报名。开奖后记得查看结果，中奖后主动领取奖励。"
	var endsAt *time.Time
	if item.Spec.DrawAt != nil {
		date := item.Spec.DrawAt.In(lotteryLocation)
		end := time.Date(date.Year(), date.Month(), date.Day()+1, 0, 0, 0, 0, lotteryLocation)
		endsAt = &end
		content += "\n\n开奖时间：" + date.Format("2006年01月02日 15:04") + "（北京时间）。"
	}
	if item.Spec.DrawMode == "full" {
		content += fmt.Sprintf("\n\n满 %d 人自动开奖，请留意活动结果。", item.Spec.Capacity)
	} else if item.Spec.DrawMode == "either" {
		content += fmt.Sprintf("\n\n满 %d 人可提前开奖，请留意活动结果。", item.Spec.Capacity)
	}
	if status == "drawn" {
		date := now.In(lotteryLocation)
		end := time.Date(date.Year(), date.Month(), date.Day()+1, 0, 0, 0, 0, lotteryLocation)
		endsAt = &end
		content = "本轮抽奖已开奖，请前往「幸运抽奖」查看结果，中奖用户记得及时领取奖励。"
	}
	content += "\n\n[前往报名和领奖](/lottery)"
	return title, content, endsAt
}

// 公告与发布、规则修改及开奖共用事务；每场仅保留一条绑定公告。
func syncLotteryAnnouncement(ctx context.Context, tx *sql.Tx, item lotteryActivity, status string, create bool) error {
	title, content, endsAt := lotteryAnnouncementContent(item, status, time.Now())
	if status == "cancelled" {
		_, err := tx.ExecContext(ctx, `UPDATE announcements SET status='archived',updated_at=NOW()
			WHERE source_lottery_id=$1`, item.ID)
		return err
	}
	if !create {
		_, err := tx.ExecContext(ctx, `UPDATE announcements SET title=$2,content=$3,ends_at=$4,updated_at=NOW()
			WHERE source_lottery_id=$1`, item.ID, title, content, endsAt)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO announcements(title,content,status,targeting,starts_at,ends_at,created_by,updated_by,source_lottery_id)
		VALUES($1,$2,'active','{}'::jsonb,NOW(),$3,$4,$4,$5)
		ON CONFLICT(source_lottery_id) DO UPDATE SET title=EXCLUDED.title,content=EXCLUDED.content,
			status='active',ends_at=EXCLUDED.ends_at,updated_at=NOW()`, title, content, endsAt, item.CreatedBy, item.ID)
	return err
}
