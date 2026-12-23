package workspace

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func lotteryBody(c *gin.Context, target any) error {
	c.Request.Body = httpMaxLotteryBody(c)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return badRequest("提交内容无法读取，请检查填写的字段。")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return badRequest("一次只能提交一份内容。")
	}
	return nil
}
func httpMaxLotteryBody(c *gin.Context) io.ReadCloser {
	return http.MaxBytesReader(c.Writer, c.Request.Body, 64*1024)
}

// 只在为已授权的草稿或发布操作生成审批卡时调用，不返回参与人、样例或中奖记录。
func (h *Handler) reviewAssistantLottery(ctx context.Context, adminID, id int64, body []byte) (map[string]any, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if h.settings == nil {
		return nil, "", notFound()
	}
	if ok, err := h.settings.IsAdminComplianceAcknowledged(ctx, adminID); err != nil || !ok {
		return nil, "", notFound()
	}
	var spec lotterySpec
	var revision string
	if id != 0 {
		key, err := h.lotteryKey(ctx)
		if err != nil {
			return nil, "", err
		}
		item, err := h.loadLottery(ctx, h.db, id, false, key)
		if err != nil || item.Status != "draft" {
			return nil, "", badRequest("请重新选择抽奖草稿。")
		}
		spec, revision = item.Spec, lotteryRevision(item)
	} else if err := json.Unmarshal(body, &spec); err != nil {
		return nil, "", err
	}
	if err := normalizeLotterySpec(&spec); err != nil {
		return nil, "", err
	}
	count, _, err := h.lotteryPreview(ctx, spec)
	if err != nil {
		return nil, "", err
	}
	total, prizes := lotteryTotals(spec)
	// 将规则规范成与审批账本读取时相同的 JSON 对象。
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, "", err
	}
	var rules map[string]any
	if err = json.Unmarshal(raw, &rules); err != nil {
		return nil, "", err
	}
	return map[string]any{"eligible_count": count, "prize_total": total, "prize_count": prizes, "spec": rules}, revision, nil
}

func (h *Handler) previewLottery(c *gin.Context) {
	var s lotterySpec
	if err := lotteryBody(c, &s); err != nil {
		fail(c, err)
		return
	}
	if err := normalizeLotterySpec(&s); err != nil {
		fail(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	count, samples, err := h.lotteryPreview(ctx, s)
	if ctx.Err() == context.DeadlineExceeded {
		fail(c, &requestError{504, "人数核验超时，请稍后重试。"})
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	total, prizes := lotteryTotals(s)
	response.Success(c, gin.H{"eligible_count": count, "samples": samples, "prize_total": total, "prize_count": prizes, "spec": s})
}

func (h *Handler) saveLottery(c *gin.Context) {
	a, err := h.identity(c)
	if err != nil {
		fail(c, err)
		return
	}
	var spec lotterySpec
	if err = lotteryBody(c, &spec); err != nil {
		fail(c, err)
		return
	}
	if err = normalizeLotterySpec(&spec); err != nil {
		fail(c, err)
		return
	}
	id := int64(0)
	if c.Param("id") != "" {
		id, err = positiveID(c)
		if err != nil {
			fail(c, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	item, err := h.saveLotteryActivity(ctx, a, id, spec, c.GetHeader("If-Match"))
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"id": item.ID, "status": item.Status, "revision": lotteryRevision(item)})
}

func (h *Handler) publishLottery(c *gin.Context) { h.lotteryTransition(c, "publish") }
func (h *Handler) cancelLottery(c *gin.Context)  { h.lotteryTransition(c, "cancel") }
func (h *Handler) lotteryTransition(c *gin.Context, action string) {
	a, err := h.identity(c)
	if err != nil {
		fail(c, err)
		return
	}
	id, err := positiveID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var payload struct {
		Confirm bool `json:"confirm"`
	}
	if err = lotteryBody(c, &payload); err != nil {
		fail(c, err)
		return
	}
	if !payload.Confirm {
		fail(c, badRequest("请确认本次操作。"))
		return
	}
	ctx := c.Request.Context()
	key, err := h.lotteryKey(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		fail(c, err)
		return
	}
	defer tx.Rollback()
	item, err := h.loadLottery(ctx, tx, id, true, key)
	if err != nil {
		fail(c, err)
		return
	}
	if revision := c.GetHeader("If-Match"); revision != "" && (item.Status != "draft" || !lotterySignatureOK(revision, lotteryRevision(item))) {
		fail(c, &requestError{409, "活动已变化，请重新预览"})
		return
	}
	if (action == "publish" && item.Status == "open") || (action == "cancel" && item.Status == "cancelled") {
		response.Success(c, gin.H{"status": item.Status})
		return
	}
	if action == "publish" {
		if item.Status != "draft" {
			fail(c, badRequest("仅草稿可以发布。"))
			return
		}
		if item.Spec.DrawAt != nil && !item.Spec.DrawAt.After(time.Now()) {
			fail(c, badRequest("开奖时间已过，请先修改草稿。"))
			return
		}
		if _, err = tx.ExecContext(ctx, `UPDATE workspace_lotteries SET status='open',published_at=NOW() WHERE id=$1`, id); err != nil {
			fail(c, err)
			return
		}
	} else {
		if item.Status != "draft" && item.Status != "open" {
			fail(c, badRequest("已开奖活动无法取消。"))
			return
		}
		var count int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM workspace_lottery_entries WHERE lottery_id=$1`, id).Scan(&count); err != nil {
			fail(c, err)
			return
		}
		if lotteryDue(item, count, time.Now()) {
			fail(c, badRequest("活动已达到开奖条件，请等待系统开奖。"))
			return
		}
		if _, err = tx.ExecContext(ctx, `UPDATE workspace_lotteries SET status='cancelled' WHERE id=$1`, id); err != nil {
			fail(c, err)
			return
		}
	}
	if err = syncLotteryAnnouncement(ctx, tx, item, map[string]string{"publish": "open", "cancel": "cancelled"}[action], action == "publish"); err != nil {
		fail(c, err)
		return
	}
	if err = lotteryAudit(ctx, tx, id, &a.ID, action, gin.H{}); err != nil {
		fail(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, gin.H{"success": true})
}

func (h *Handler) lotteryEvents(ctx context.Context, id int64) ([]lotteryEvent, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT id,action,actor_id,detail,created_at FROM workspace_lottery_events WHERE lottery_id=$1 ORDER BY id DESC LIMIT 200`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []lotteryEvent{}
	for rows.Next() {
		var e lotteryEvent
		if err = rows.Scan(&e.ID, &e.Action, &e.ActorID, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}
