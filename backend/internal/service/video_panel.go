package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (v *VideoTasks) AdminTask(ctx context.Context, id string) (*VideoTask, error) {
	return taskFromRow(v.db.QueryRowContext(ctx, "SELECT snapshot FROM video_tasks WHERE id=$1", id))
}
func (v *VideoTasks) Delete(ctx context.Context, t *VideoTask) error {
	if t.Connection.Protocol != "ark" || t.Remote == "" || t.arkMeta().Deleted || (t.Phase != "queued" && t.Phase != "completed" && t.Phase != "failed" && t.Phase != "expired") {
		return ErrVideoChanged
	}
	a, e := v.s.accountRepo.GetByID(ctx, t.Account)
	if e != nil {
		return e
	}
	return v.arkDelete(ctx, t, a)
}
func (v *VideoTasks) Reconcile(ctx context.Context, t *VideoTask, actor int64, action, reason, remote string) error {
	if strings.TrimSpace(reason) == "" || len(reason) > 800 {
		return errors.New("请填写核对依据")
	}
	t.Actor = actor
	t.Note = reason
	switch action {
	case "refund":
		if t.Funds != "charged" || t.Phase != "review" && t.Phase != "completed" {
			return ErrVideoChanged
		}
		t.Funds = "refunded"
		t.Phase = "refunded"
		return v.change(ctx, t, "refund")
	case "release":
		if t.Phase != "review" || t.Funds != "reserved" {
			return ErrVideoChanged
		}
		t.Phase = "releasing"
		return v.change(ctx, t, "")
	case "retry":
		if t.Phase != "review" {
			return ErrVideoChanged
		}
		if t.Remote == "" {
			if !videoIDPattern.MatchString(remote) {
				return errors.New("请填写已核实的上游任务号")
			}
			t.Remote = remote
		}
		t.Phase = "queued"
		t.Rechecked = time.Now().UTC()
		if t.DeliveryChecks > 0 {
			t.Phase = "verifying"
			t.DeliveryChecks = 0
		}
		if t.Funds != "reserved" {
			t.Phase = "refresh"
		}
		if t.Funds == "charged" && t.Reason == "使用明细金额不一致" {
			t.Phase = "logging"
			t.Reason = ""
			return v.change(ctx, t, "")
		}
		t.Reason = ""
		if e := v.change(ctx, t, ""); e != nil {
			return e
		}
		v.enqueue(ctx, t.ID, 0)
		return nil
	default:
		return errors.New("请选择核对操作")
	}
}
func (v *VideoTasks) List(ctx context.Context, user int64, admin bool, q url.Values) (map[string]any, error) {
	if admin {
		user = 0
	}
	filter := ` WHERE ($1::bigint=0 OR user_id=$1 AND api_key_id<>0) AND ($2='' OR phase=$2) AND ($3='' OR funds=$3) AND ($4='' OR model=$4) AND ($5::bigint=0 OR group_id=$5) AND ($6::bigint=0 OR account_id=$6) AND ($7='' OR provider=$7)`
	g, _ := strconv.ParseInt(q.Get("group_id"), 10, 64)
	a, _ := strconv.ParseInt(q.Get("account_id"), 10, 64)
	if !admin {
		a = 0
		q.Del("provider")
	}
	args := []any{user, q.Get("phase"), q.Get("funds"), q.Get("model"), g, a, q.Get("provider")}
	out := map[string]any{}
	if admin && q.Get("report") == "1" {
		window := "date_trunc('month',now())"
		var count, direct, ingress, egress, unknown int64
		var tests, refunds, revenue, cost float64
		err := v.db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE funds IN ('charged','test')),count(*) FILTER(WHERE funds IN ('charged','test') AND snapshot->>'Delivery'='direct'),
  count(*) FILTER(WHERE snapshot->>'BaseCost' IS NULL AND funds IN ('charged','test')),
  coalesce(sum((snapshot->>'BaseCost')::numeric*(snapshot->>'CostRate')::numeric) FILTER(WHERE funds='test'),0),
  coalesce(sum((snapshot->>'Charge')::numeric) FILTER(WHERE funds='refunded'),0),
  coalesce(sum((snapshot->>'Charge')::numeric) FILTER(WHERE funds='charged'),0),
  coalesce(sum((snapshot->>'BaseCost')::numeric*(snapshot->>'CostRate')::numeric) FILTER(WHERE funds IN ('charged','refunded')),0)
  FROM video_tasks`+filter+" AND created_at>="+window, args...).Scan(&count, &direct, &unknown, &tests, &refunds, &revenue, &cost)
		if err != nil {
			return nil, err
		}
		daily := []map[string]any{}
		transfers, err := v.db.QueryContext(ctx, `SELECT day.key,sum((day.value->>0)::bigint),sum((day.value->>1)::bigint) FROM video_tasks CROSS JOIN LATERAL jsonb_each(traffic_days) day`+filter+` AND last_transfer_at>=date_trunc('month',now()) AND day.key>=to_char(date_trunc('month',now()),'YYYY-MM-DD') GROUP BY 1 ORDER BY 1`, args...)
		if err != nil {
			return nil, err
		}
		for transfers.Next() {
			var day string
			var i, o int64
			if e := transfers.Scan(&day, &i, &o); e != nil {
				transfers.Close()
				return nil, e
			}
			ingress += i
			egress += o
			daily = append(daily, map[string]any{"day": day, "ingress": i, "egress": o})
		}
		transfers.Close()
		if e := transfers.Err(); e != nil {
			return nil, e
		}
		filter += " AND (created_at>=" + window + " OR last_transfer_at>=" + window + ")"
		report := map[string]any{"count": count, "direct": direct, "ingress": ingress, "egress": egress, "unknown": unknown, "tests": tests, "refunds": refunds, "revenue": revenue, "cost": cost}
		out["report"] = report
		out["daily"] = daily
		if v.s.settingService != nil {
			raw, _ := v.s.settingService.settingRepo.GetValue(ctx, videoTariffKey)
			var plan VideoTariff
			if json.Unmarshal([]byte(raw), &plan) == nil {
				out["tariff"] = plan
				if plan.Rate != nil {
					charge := plan.increment(ingress, egress)
					report["traffic_cost"] = charge
					report["over_budget"] = plan.Budget > 0 && charge >= plan.Budget
				}
			}
		}
	}
	if cursor := q.Get("before"); cursor != "" {
		filter += " AND (created_at,id)<(SELECT created_at,id FROM video_tasks WHERE id=$8 AND ($1=0 OR user_id=$1))"
		args = append(args, cursor)
	}
	rows, err := v.db.QueryContext(ctx, "SELECT snapshot,ingress,egress FROM video_tasks"+filter+" ORDER BY created_at DESC,id DESC LIMIT 51", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var t VideoTask
		var b []byte
		var in, eg int64
		if e := rows.Scan(&b, &in, &eg); e != nil {
			return nil, e
		}
		if e := json.Unmarshal(b, &t); e != nil {
			return nil, e
		}
		if len(items) == 50 {
			out["more"] = true
			break
		}
		d := map[string]any{"id": t.ID, "model": t.Model, "status": t.Phase, "funds": t.Funds, "group_id": t.Group, "amount": t.Charge, "hold": t.Hold, "duration": t.Facts.Seconds, "resolution": t.Facts.Resolution, "created_at": t.Created, "message": t.Reason, "source": t.Sale.Source, "delivery_mode": t.Delivery}
		if admin {
			d["provider"] = t.Provider
			d["upstream_id"] = t.Remote
			d["account_id"] = t.Account
			d["account_name"] = t.AccountName
			d["cost_source"] = t.Cost.Source
			d["ingress"] = in
			d["egress"] = eg
			d["note"] = t.Note
			d["actor"] = t.Actor
			if t.BaseCost != nil {
				d["cost"] = QuantizeUsageBillingAmount(*t.BaseCost * t.CostRate)
			}
		}
		items = append(items, d)
	}
	out["items"] = items
	out["time"] = time.Now()
	return out, rows.Err()
}

const videoTariffKey = "video_traffic_tariff"

type VideoTariff struct {
	Rate     *float64 `json:"rate"`
	Included float64  `json:"included"`
	Other    float64  `json:"other"`
	Both     bool     `json:"both"`
	Budget   float64  `json:"budget"`
}

func (p VideoTariff) increment(in, out int64) float64 {
	if p.Rate == nil {
		return 0
	}
	if p.Both {
		out += in
	}
	gb := float64(out) / 1e9
	return QuantizeUsageBillingAmount((math.Max(0, p.Other+gb-p.Included) - math.Max(0, p.Other-p.Included)) * *p.Rate)
}
func (v *VideoTasks) SaveTariff(ctx context.Context, p VideoTariff) error {
	if v.s.settingService == nil || p.Rate != nil && (*p.Rate < 0 || *p.Rate > 100000) || p.Included < 0 || p.Other < 0 || p.Budget < 0 {
		return errors.New("请检查流量费率和额度")
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return v.s.settingService.settingRepo.Set(ctx, videoTariffKey, string(b))
}
