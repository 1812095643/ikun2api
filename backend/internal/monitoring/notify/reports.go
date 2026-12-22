package notify

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/detectors"
	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
)

var reportLabel = regexp.MustCompile(`^[\p{Han}A-Za-z0-9 ·_-]{1,24}$`)

func safeLabel(v, fallback string) string {
	if reportLabel.MatchString(strings.TrimSpace(v)) {
		return strings.TrimSpace(v)
	}
	return fallback
}

// 只用服务端结构化证据、固定文案与建议枚举组装外发内容。即使模型返回链接或指令也不透传。
func ReportMessage(d domain.Delivery, name, address string) Message {
	i := d.Payload
	rule := detectors.DefinitionFor(i.Rule)
	label := map[string]string{"firing": "首次确认", "escalated": "级别升级", "reminder": "持续异常", "resolved": "已恢复"}[d.Report.Trigger]
	title := fmt.Sprintf("%s · %s · %s", safeLabel(name, "AI 助理"), i.Severity, label)
	zone := time.FixedZone("UTC+8", 8*3600)
	stamp := func(v time.Time) string { return v.In(zone).Format("01-02 15:04") }
	var lines []string
	lines = append(lines, safeLabel(address, "老板")+"，"+rule.Title+"（"+label+"）")
	if x := i.Rate; x != nil {
		base := "上一窗口证据不足"
		if x.Previous > 0 {
			base = fmt.Sprintf("较上一窗口 %+.2f 个百分点", x.Percent()-100*float64(x.PrevFailed)/float64(x.Previous))
		}
		category := "未观察到异常"
		if x.MainCode > 0 {
			category = fmt.Sprintf("主要错误 HTTP %d", x.MainCode)
		} else if x.Failed > 0 {
			category = "上游请求异常，状态码证据不足"
		}
		lines = append(lines, fmt.Sprintf("账号 #%d · %s 至 %s（UTC+8）", x.Account, stamp(x.End.Add(-time.Duration(x.Minutes)*time.Minute)), stamp(x.End)),
			fmt.Sprintf("%d 次请求中 %d 次异常，错误率 %.2f%%，%s。%s。", x.Requests, x.Failed, x.Percent(), base, category))
	} else {
		scope := "站点"
		if i.GroupID > 0 {
			scope = fmt.Sprintf("分组 #%d", i.GroupID)
		}
		if i.Sample != nil {
			scope += fmt.Sprintf(" · 样本账号 #%d", i.Sample.AccountID)
		}
		lines = append(lines, fmt.Sprintf("%s · %s 至 %s（UTC+8）", scope, stamp(i.FirstSeen), stamp(i.LastSeen)),
			fmt.Sprintf("关联 %d 次请求、%d 个账号、%d 位用户。错误率及环比证据不足。", i.RequestCount, i.AccountCount, i.UserCount))
	}
	advice := rule.Advice
	switch d.Report.Advice {
	case "records":
		advice = "先核对事件详情和相同时间段的使用记录。"
	case "compare":
		advice = "对照前后窗口的影响范围，确认是否仍在持续。"
	}
	if d.Report.Trigger == "resolved" {
		advice = "检查后续窗口，确认是否稳定。"
	}
	lines = append(lines, "建议："+advice, fmt.Sprintf("事件 %s / v%d", i.ID, i.Revision))
	return Message{Kind: domain.ReportSummary, Title: title, Text: strings.Join(lines, "\n"), Event: i, WebhookEvent: map[string]any{"incident_id": i.ID, "revision": i.Revision, "agent": d.Report.Agent, "trigger": d.Report.Trigger}}
}

// 生成和投递分离，外发重试不重复消耗模型额度，也不触碰原告警的消息映射。
func (w *Center) FinishReport(ctx context.Context, d domain.Delivery, p *domain.ReportPolicy) error {
	out := make([]domain.Delivery, 0, len(p.Targets))
	now := time.Now().UTC()
	for _, id := range p.Targets {
		channel, rev, err := w.Store.ReportTarget(ctx, id)
		state, reason := "report_pending", ""
		if err != nil || rev != d.Report.TargetRevisions[id] {
			state, reason = "suppressed", "disabled"
		}
		r := *d.Report
		r.TargetRevisions = nil
		r.ChannelVersion = rev
		out = append(out, domain.Delivery{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(d.ID+":"+id))), IncidentID: d.IncidentID, Revision: d.Revision, Target: id, Channel: channel, Kind: domain.ReportSummary, Report: &r, NextAttempt: now, State: state, ErrorClass: reason, Payload: d.Payload})
	}
	d.State = "generated"
	return w.Store.CompleteDelivery(ctx, d, out...)
}

type ReportIdentity func(context.Context, domain.Delivery, int64) (name, address string, ok bool)

func (w *Center) SendSummary(ctx context.Context, identity ReportIdentity) error {
	d, err := w.Store.LeaseSummary(ctx)
	if err != nil || d == nil {
		return err
	}
	now := time.Now().UTC()
	finish := func(state, reason string) error {
		d.State, d.ErrorClass = state, reason
		return w.Store.CompleteDelivery(ctx, *d)
	}
	if d.RecoveredLease {
		return finish("uncertain", "uncertain")
	}
	unlock, ok, err := w.Store.LockChannel(ctx, d.Channel)
	if err != nil || !ok {
		return w.Store.ReturnLease(ctx, *d, now)
	}
	defer unlock()
	p, err := w.Store.ReportPolicy(ctx, *d)
	if err != nil || !slices.Contains(p.Targets, d.Target) {
		return finish("suppressed", "stale")
	}
	t, err := w.Store.Target(ctx, d.Target)
	if err != nil || !t.Enabled || t.ChannelID != d.Channel {
		return finish("suppressed", "disabled")
	}
	c, secrets, err := w.Store.ChannelSecret(ctx, d.Channel, w.Cipher)
	if err != nil {
		return finish("dead", "credentials")
	}
	defer clear(secrets)
	if !c.Enabled || c.Revision != d.Report.ChannelVersion || c.Settings["allow_reports"] != "true" {
		return finish("suppressed", "disabled")
	}
	delete(t.Settings, "mentions")
	name, address, ok := identity(ctx, *d, p.Owner)
	if !ok {
		return finish("suppressed", "report_paused")
	}
	msg := ReportMessage(*d, name, address)
	if err = w.Store.MarkDeliverySending(ctx, *d, time.Now()); err != nil {
		return err
	}
	res, err := w.Sender.Send(ctx, c, secrets, t, msg, "")
	if err == nil {
		d.MessageID = res.MessageID
		d.AcceptedAt = time.Now().UTC()
		return finish("accepted", "")
	}
	var f *Failure
	if !errors.As(err, &f) || f.Uncertain {
		return finish("uncertain", "uncertain")
	}
	if f.Permanent || d.Attempts >= 4 {
		return finish("dead", f.Class)
	}
	d.NextAttempt = now.Add(max(f.RetryAfter, retryDelay(d.ID, d.Attempts)))
	if d.NextAttempt.After(d.Report.Created.Add(5 * time.Minute)) {
		return finish("dead", f.Class)
	}
	return finish("report_pending", f.Class)
}
