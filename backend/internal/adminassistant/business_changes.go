package adminassistant

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/service"
)

const easyPayReviewTool = "admin_payment_easypay_first_recharge_review"

// 只在已获授权的操作内读取其固定依赖。完整配置不进入对话、模型上下文或工具回执。
func (r *Runtime) prepareChange(ctx context.Context, l lease, card *Review, args map[string]any) (map[string]any, error) {
	body, ok := args["body"].(map[string]any)
	if !ok || l.session.binding != "" {
		return nil, ErrTool
	}
	query := map[string]any{}
	var readName string
	switch card.Tool {
	case "admin_model_metadata_save", "admin_model_catalog_price_save":
		readName = "admin_model_metadata"
		query["query"] = map[string]any{"model": body["name"]}
	case "admin_affiliate_user_rates_update":
		id, ok := args["user_id"].(float64)
		if !ok || id <= 0 {
			return nil, ErrInput
		}
		var current service.AffiliateOverrides
		err := r.db.QueryRowContext(ctx, `SELECT a.aff_first_rebate_percent,a.aff_repeat_rebate_percent FROM users u
			LEFT JOIN user_affiliates a ON a.user_id=u.id WHERE u.id=$1 AND u.deleted_at IS NULL`, int64(id)).Scan(&current.First, &current.Repeat)
		if err != nil {
			return nil, ErrConflict
		}
		return userRatesChange(card, id, current, body)
	case "admin_affiliate_policy_update":
		readName = "admin_affiliate_policy"
	case "admin_affiliate_first_recharge_update":
		readName = "admin_affiliate_first_recharge"
	case easyPayReviewTool:
		id, ok := args["id"].(float64)
		decision, _ := body["decision"].(string)
		if !ok || id < 1 || r.payment == nil {
			return nil, ErrInput
		}
		order, err := r.payment.PreviewEasyPayFirstRecharge(ctx, int64(id), decision)
		if err != nil {
			return nil, ErrConflict
		}
		return orderChange(card, id, decision, order)
	default:
		return nil, ErrTool
	}
	spec, ok := agenttools.Find(readName)
	if !ok || spec.Approval != agenttools.ApprovalNone || spec.Risk != agenttools.RiskReadOnly {
		return nil, ErrTool
	}
	value, err := r.invoke(ctx, l, spec, query, "", nil, "")
	if err != nil {
		return nil, err
	}
	if readName == "admin_model_metadata" {
		items, ok := value.([]any)
		if !ok || len(items) > 1 {
			return nil, ErrConflict
		}
		var item service.ModelMetadataItem
		if len(items) == 1 && (!decodeChange(items[0], &item) || !strings.EqualFold(item.Name, body["name"].(string))) {
			return nil, ErrConflict
		}
		return modelChange(card, body, item)
	}
	row, ok := value.(map[string]any)
	if !ok {
		return nil, ErrConflict
	}
	return affiliateChange(card, body, row)
}

func decodeChange(value, dest any) bool {
	data, err := json.Marshal(value)
	return err == nil && json.Unmarshal(data, dest) == nil
}

// 账本以 JSON 对象的规范化形式绑定预览、真实请求体和版本。不能用结构体字段顺序计算审批摘要。
func changeObject(v any) map[string]any {
	var out map[string]any
	if !decodeChange(v, &out) {
		return nil
	}
	return out
}

func changeFields(before, after map[string]any) []map[string]any {
	all := map[string]any{}
	maps.Copy(all, before)
	maps.Copy(all, after)
	changes := []map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(all)) {
		if !sameJSON(before[key], after[key]) {
			changes = append(changes, map[string]any{"field": key, "before": before[key], "after": after[key]})
		}
	}
	return changes
}

func modelChange(card *Review, body map[string]any, item service.ModelMetadataItem) (map[string]any, error) {
	name, _ := body["name"].(string)
	if item.Name != "" {
		name = item.Name
	}
	card.Preview["模型"] = name
	var before, after, request map[string]any
	if card.Tool == "admin_model_metadata_save" {
		var m service.PlazaModelMetadata
		if item.Metadata != nil {
			m = *item.Metadata
			if m.ContextWindow == 0 {
				m.ContextWindow = m.CatalogContext
			}
			m.CatalogContext, m.UltraEffort = 0, ""
		}
		before = changeObject(m)
		// 数组字段显式 [] 即清空，省略时完整保留原值。
		if !decodeChange(body["metadata"], &m) || m.Validate(name) != nil {
			return nil, ErrInput
		}
		after = changeObject(m)
		request = map[string]any{"name": name, "revision": item.Revision, "metadata": after}
		card.Title = "保存模型广场资料 · 不修改价格"
	} else {
		price := item.Pricing
		req := service.CatalogPriceChange{Name: name, Provider: price.Provider, Mode: price.Mode, Revision: price.Revision, BaseHash: price.BaseHash}
		before = changeObject(price.Prices)
		card.Title = "调整系统默认计费价"
		card.Preview["范围"] = "默认计费价，渠道与分组独立价格不变。单价为美元/Token，图片按张，存储按 Token·小时，阈值和倍率除外。"
		if body["reset"] == true {
			req.Reset = true
			if price.Source != "manual" || price.Revision == "" {
				return nil, ErrConflict
			}
			after = changeObject(price.Base)
			card.Title = "撤销手动价 · 恢复目录价"
			if len(after) == 0 {
				card.Preview["注意"] = "目录没有此模型的基价，撤销后可能无法正常计费。"
			}
			before["source"], after["source"] = "manual", "catalog"
			if price.BaseHash == "" {
				after["source"] = "missing"
			}
		} else {
			if v, ok := body["provider"].(string); ok {
				req.Provider = v
			}
			if v, ok := body["mode"].(string); ok {
				req.Mode = v
			}
			prices := price.Prices
			if body["prices"] == nil || !decodeChange(body["prices"], &prices) {
				return nil, ErrInput
			}
			req.Prices = &prices
			after = changeObject(prices)
			before["provider"], before["mode"] = price.Provider, price.Mode
			after["provider"], after["mode"] = req.Provider, req.Mode
		}
		if req.Validate() != nil {
			return nil, ErrInput
		}
		request = changeObject(req)
		delete(request, "confirmed")
	}
	diff := changeFields(before, after)
	if len(diff) == 0 || request == nil {
		return nil, ErrInput
	}
	card.Preview["变更"] = diff
	return map[string]any{"request": request}, nil
}

func userRatesChange(card *Review, id float64, current service.AffiliateOverrides, patch map[string]any) (map[string]any, error) {
	before := changeObject(current)
	after := maps.Clone(before)
	for _, stage := range []string{"first", "repeat"} {
		field := "aff_" + stage + "_rebate_percent"
		if patch["clear_"+stage] == true {
			delete(after, field)
		} else if v, ok := patch[field]; ok {
			n, ok := v.(float64)
			if !ok || n < 0 || n > 100 || math.Round(n*100)/100 != n {
				return nil, ErrInput
			}
			after[field] = n
		}
	}
	diff := changeFields(before, after)
	if len(diff) == 0 {
		return nil, ErrInput
	}
	card.Title = "调整单个邀请人的专属返利"
	card.Preview = map[string]any{"邀请人编号": id, "范围": "只调整该邀请人的专属返利，不更换邀请码。未设置时跟随全站，0 表示不返利。", "变更": diff}
	return map[string]any{"expected": before}, nil
}

func affiliateChange(card *Review, patch, row map[string]any) (map[string]any, error) {
	revision, _ := row["revision"].(string)
	if revision == "" {
		return nil, ErrConflict
	}
	fields := policyColumns + " promotion_template"
	campaign := card.Tool == "admin_affiliate_first_recharge_update"
	if campaign {
		fields = offerColumns + " enabled all_inviters inviter_ids"
	}
	before := map[string]any{}
	for _, key := range strings.Fields(fields) {
		if row[key] == nil {
			return nil, ErrConflict
		}
		before[key] = row[key]
	}
	after := maps.Clone(before)
	for key, value := range patch {
		if _, ok := before[key]; !ok {
			return nil, ErrInput
		}
		after[key] = value
	}
	card.Title = "调整全站邀请返利规则"
	if campaign {
		var cfg service.AffiliateFirstRechargeCampaign
		if !decodeChange(after, &cfg) || !cfg.Valid() {
			return nil, ErrInput
		}
		slices.Sort(cfg.InviterIDs)
		ids := slices.Compact(cfg.InviterIDs)
		if len(ids) != len(cfg.InviterIDs) || (cfg.AllInviters && patch["inviter_ids"] != nil && len(ids) > 0) {
			return nil, ErrInput
		}
		after["inviter_ids"] = ids
		card.Title = "调整首充优惠与返利"
		card.Preview["范围"] = "指定邀请人只限制首充折扣，首充与续充返利比例适用于所有邀请关系。设为 0 表示该项不返利。"
	} else {
		var cfg service.AffiliatePolicy
		if !decodeChange(after, &cfg) || cfg.Validate() != nil {
			return nil, ErrInput
		}
	}
	diff := changeFields(before, after)
	if len(diff) == 0 {
		return nil, ErrInput
	}
	card.Preview["变更"] = diff
	return map[string]any{"request": after, "revision": revision}, nil
}

func orderChange(card *Review, id float64, decision string, v service.EasyPayReviewSnapshot) (map[string]any, error) {
	outcome := map[string]string{"closed_unpaid": "确认未付款并关闭，释放首充资格", "refunded": "确认退款成功并结算", "refund_failed": "确认退款未成功，恢复预扣额度"}[decision]
	if outcome == "" || v.OrderNo == "" || v.Amount <= 0 || v.Revision == "" {
		return nil, ErrInput
	}
	card.Title = "核对易支付首充订单 · 不发起退款"
	card.Preview = map[string]any{"订单编号": id, "商户订单号": v.OrderNo, "当前状态": v.Status, "核对金额": v.Amount, "币种": v.Currency, "核对结论": outcome}
	if v.AttemptID != "" {
		card.Preview["退款批次"] = v.AttemptID
	}
	return map[string]any{"revision": v.Revision, "request": map[string]any{"decision": decision, "order_no": v.OrderNo, "attempt_id": v.AttemptID, "amount": v.Amount}}, nil
}

func validateEvidence(tool string, approve bool, evidence string) bool {
	if !approve || tool != easyPayReviewTool {
		return evidence == ""
	}
	n := utf8.RuneCountInString(strings.TrimSpace(evidence))
	return n >= 6 && n <= 240 && !secretLike.MatchString(evidence) && !strings.ContainsAny(evidence, "<>")
}

// 只执行已消费且绑定原预览的请求，模型不能补填版本、付款证据或确认位。
func approvedChange(tool string, raw []byte, evidence string) (map[string]any, string, error) {
	var v struct {
		Request  map[string]any `json:"request"`
		Revision string         `json:"revision"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.Request) == 0 || !validateEvidence(tool, true, evidence) {
		return nil, "", ErrConflict
	}
	switch tool {
	case "admin_model_catalog_price_save":
		v.Request["confirmed"] = true
	case "admin_model_metadata_save":
	case easyPayReviewTool, "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update":
		if v.Revision == "" {
			return nil, "", ErrConflict
		}
		if tool == easyPayReviewTool {
			v.Request["evidence"] = evidence
		}
	default:
		return nil, "", ErrTool
	}
	return v.Request, v.Revision, nil
}
