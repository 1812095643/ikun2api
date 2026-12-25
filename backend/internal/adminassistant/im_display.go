package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
)

const imReplyRules = " 手机消息优先用短段落、加粗和列表，不用链接、表格或提及。补问用 ask_admin，选择题提供简短独立选项，不带序号、个人信息或业务数值。需要选择时尽量先问再查询。"

func imStage(state string) string {
	switch state {
	case "queued", "running", "executing":
		return "processing"
	}
	return state
}

func imDuration(ms int64) string {
	seconds := max(1, (ms+500)/1000)
	if seconds >= 3600 {
		return fmt.Sprintf("%d小时%d分", seconds/3600, seconds/60%60)
	}
	if seconds >= 60 {
		return fmt.Sprintf("%d分%d秒", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%d秒", seconds)
}

func imStatusText(run RunStatus) string {
	switch run.State {
	case "queued":
		return "已收到任务，正在排队。"
	case "running":
		switch run.Phase {
		case "thinking":
			return "正在分析任务和已有结果。"
		case "searching":
			return "正在查找合适的工具。"
		case "receipts":
			return "正在核对订单和各币种实收。"
		case "usage":
			return "正在核对请求量、Token 和扣费。"
		case "checking":
			return "正在核对操作条件。"
		}
		return "正在准备任务。"
	case "executing":
		return "正在校验并提交操作。"
	case "waiting_input":
		return "需要你补充信息。"
	case "waiting_approval":
		return "请到站内核对预览并确认。"
	case "paused_auth":
		return "请到站内重新授权。"
	case "completed":
		return "已完成。"
	case "stopped":
		return "已停止，未执行部分不会继续。"
	case "failed":
		return "任务未完成，请在站内查看详情。"
	}
	return "执行结果待核实，请勿重复提交。"
}

// 不外发模型草稿、参数和用户补充。工具详情与最终答复共用同一套回执字段和金额授权。
func (r *Runtime) imProcess(ctx context.Context, j imJob, amounts bool) ([]notify.IMStep, error) {
	const limit = 12
	rows, err := r.store.db.QueryContext(ctx, `SELECT s.kind,r.receipt,s.text='开始处理'
		FROM task_steps s LEFT JOIN tool_receipts r ON r.task=s.task AND r.invocation=s.invocation
		WHERE s.task=? AND s.agent=? AND s.kind IN ('tool','phase','approval','supplement')
		ORDER BY s.seq DESC LIMIT ?`, j.task, j.agent, limit+1)
	steps, err := collect(rows, err, func(row *sql.Rows, step *notify.IMStep) error {
		var kind string
		var raw []byte
		var initial bool
		if e := row.Scan(&kind, &raw, &initial); e != nil {
			return e
		}
		switch kind {
		case "phase":
			step.Title = "开始处理"
			if !initial {
				step.Title = "等待恢复授权"
			}
		case "approval":
			step.Title = "请求确认操作"
		case "supplement":
			step.Title = "已收到补充"
		case "tool":
			var ev toolEvent
			if json.Unmarshal(raw, &ev) != nil || ev.Agent != j.agent || ev.TaskID != j.task {
				return ErrConflict
			}
			step.Title = imToolTitle(ev.Name)
			result := "已完成"
			if !ev.Success {
				result = "未完成"
			}
			step.Detail = fmt.Sprintf("%s · %d ms", result, max(0, ev.Duration))
			if ev.Success {
				for _, line := range imFactLines(ev, amounts) {
					step.Detail += "\n" + line
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(steps) > limit {
		steps[limit] = notify.IMStep{Title: "更早的记录请在站内查看"}
	}
	slices.Reverse(steps)
	return steps, nil
}

func imToolTitle(name string) string {
	switch name {
	case "tool_search":
		return "搜索业务工具"
	case "ask_admin":
		return "向管理员提问"
	case "admin_dashboard_stats":
		return "查询今日用量和扣费"
	case "admin_payment_dashboard":
		return "查询今日支付流水"
	case "admin_announcement_draft":
		return "保存公告草稿"
	case "admin_announcement_publish":
		return "发布公告"
	case "admin_lottery_draft":
		return "保存抽奖草稿"
	default:
		return "调用业务工具"
	}
}

func (r *Runtime) imConversationOnly(ctx context.Context, task string) bool {
	var clean bool
	err := r.store.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM tool_receipts
		WHERE task=? AND coalesce(json_extract(receipt,'$.tool'),'') NOT IN ('tool_search','ask_admin'))`, task).Scan(&clean)
	return err == nil && clean
}

var imUnsafeContent = regexp.MustCompile(`(?i)(\[[^]]*\]\s*[\[(]|[a-z0-9-]+\.[a-z]{2,}\b|\b(?:https?|ftp|file|mailto|javascript|data):|(?:cookie|authorization|token|令牌|口令)\s*[:=：]|\p{Cf}|[\x7f-\x9f])`)
var imNumber = regexp.MustCompile(`\pN`)

func safeIMText(text string) bool {
	return !privateUnsafe.MatchString(text) && !imUnsafeContent.MatchString(text) && safeAnswerFields(text)
}

// 与序号解析共用同一套可见性判断；隐藏的选项不能通过猜测序号选中。
func (r *Runtime) imQuestion(ctx context.Context, task string, run RunStatus) (string, []string) {
	q := strings.TrimSpace(run.Question)
	fields := strings.Join(append([]string{q}, run.QuestionOptions...), "\n")
	if run.Phase == "credit_choice" || q == "" || len(fields) > 1500 || !safeIMText(fields) ||
		groupAmount.MatchString(fields) && imNumber.MatchString(fields) || !r.imConversationOnly(ctx, task) {
		return questionHint(q), nil
	}
	return q, run.QuestionOptions
}
