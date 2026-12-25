package adminassistant

import (
	"regexp"
	"strings"
)

// 这些页面的返回结构和通用摘要不同。只在对应工具内展开，不扩大其他工具能读取的字段。
func columns(row map[string]any, fields string) map[string]any {
	out := map[string]any{}
	for _, k := range strings.Fields(fields) {
		switch v := row[k].(type) {
		case bool, float64:
			out[k] = v
		case string:
			if len([]rune(v)) <= 256 && !secretLike.MatchString(v) && !strings.ContainsAny(v, "<>") {
				out[k] = v
			}
		}
	}
	return out
}

func shortLabels(values any, limit int) []string {
	list, _ := values.([]any)
	out := []string{}
	for _, v := range list[:min(len(list), limit)] {
		if label, ok := v.(string); ok && len(label) <= 256 && !secretLike.MatchString(label) && !strings.ContainsAny(label, "<>") {
			out = append(out, label)
		}
	}
	return out
}

func rowsOf(value any, limit int, selectRow func(map[string]any) map[string]any) []map[string]any {
	list, _ := value.([]any)
	out := []map[string]any{}
	for _, v := range list[:min(len(list), limit)] {
		if row, ok := v.(map[string]any); ok {
			if item := selectRow(row); len(item) > 0 {
				out = append(out, item)
			}
		}
	}
	return out
}

func pageOf(row map[string]any, selectRow func(map[string]any) map[string]any) map[string]any {
	out := columns(row, "page page_size total pages total_pages")
	out["items"] = rowsOf(row["items"], 20, selectRow)
	return out
}

const priceColumns = "input_price output_price cache_read_price cache_write_price cache_write_1h_price cache_write_12h_price image_input_price image_output_price image_cache_read_price image_price cache_storage_price fast_multiplier threshold long_input_multiplier long_output_multiplier long_read_multiplier second_threshold second_input_multiplier second_output_multiplier short_output_threshold short_input_multiplier short_output_multiplier peak_multiplier priority_input_price priority_output_price priority_read_price priority_write_price"
const offerColumns = "first_rebate_percent repeat_rebate_percent pay_percent max_discount_usd"
const policyColumns = "rebate_rate freeze_hours duration_days per_invitee_cap admin_recharge"

func modelSummary(row map[string]any) map[string]any {
	out := columns(row, "name source has_default")
	if m, ok := row["metadata"].(map[string]any); ok {
		info := columns(m, "vendor description_zh description_en context_window catalog_context max_output_tokens ultra_effort")
		for _, field := range []string{"tags_zh", "tags_en", "catalog_endpoints", "capabilities"} {
			if m[field] != nil {
				info[field] = shortLabels(m[field], 24)
			}
		}
		out["metadata"] = info
	}
	if row["groups"] != nil {
		out["groups"] = shortLabels(row["groups"], 20)
	}
	if p, ok := row["pricing"].(map[string]any); ok {
		pricing := columns(p, "source provider mode")
		for _, field := range []string{"base", "prices"} {
			if values, ok := p[field].(map[string]any); ok {
				pricing[field] = columns(values, priceColumns)
			}
		}
		out["pricing"] = pricing
	}
	return out
}

func orderSummary(row map[string]any) map[string]any {
	out := columns(row, "id user_id amount pay_amount fee_rate bonus_amount currency payment_type order_type plan_id subscription_days status refund_amount refund_at refund_requested_at full_refund_only expires_at paid_at completed_at failed_at created_at updated_at")
	out["first_recharge"] = row["first_recharge"] == true
	out["easypay"] = row["provider_key"] == "easypay"
	return out
}

func opsSummary(row map[string]any) map[string]any {
	out := columns(row, "start_time end_time platform group_id window health_score success_count error_count_total business_limited_count error_count_sla request_count_total request_count_sla token_consumed sla error_rate upstream_error_rate upstream_error_count_excl_429_529 upstream_429_count upstream_529_count")
	for _, field := range []string{"qps", "tps", "duration", "ttft"} {
		if m, ok := row[field].(map[string]any); ok {
			out[field] = columns(m, "current peak avg p50_ms p90_ms p95_ms p99_ms avg_ms max_ms")
		}
	}
	if m, ok := row["system_metrics"].(map[string]any); ok {
		metrics := columns(m, "created_at window_minutes cpu_usage_percent memory_used_mb memory_total_mb memory_usage_percent db_ok redis_ok db_max_open_conns redis_pool_size redis_conn_total redis_conn_idle db_conn_active db_conn_idle db_conn_waiting goroutine_count concurrency_queue_depth disk_used_mb disk_total_mb disk_free_mb disk_usage_percent network_rx_bps network_tx_bps")
		// 采集器原始单位是字节/秒；任一方向缺测时，不能把缺测当作零。
		rx, rok := m["network_rx_bps"].(float64)
		tx, tok := m["network_tx_bps"].(float64)
		if rok && tok && rx >= 0 && tx >= 0 {
			metrics["network_total_bps"] = rx + tx
		}
		metrics["network_rate_unit"] = "B/s"
		out["system_metrics"] = metrics
	}
	if m, ok := row["network_traffic"].(map[string]any); ok {
		traffic := columns(m, "rx_bytes tx_bytes covered_seconds")
		rx, rok := m["rx_bytes"].(float64)
		tx, tok := m["tx_bytes"].(float64)
		if rok && tok && rx >= 0 && tx >= 0 {
			traffic["total_bytes"] = rx + tx
		}
		out["network_traffic"] = traffic
	}
	return out
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3,4}$`)

func projectTool(name string, value any) any {
	if value == nil {
		return nil
	}
	row, _ := value.(map[string]any)
	switch name {
	case "admin_usage_search_users":
		return rowsOf(value, 30, func(user map[string]any) map[string]any {
			return columns(user, "id deleted")
		})
	case "admin_usage_search_api_keys":
		return rowsOf(value, 30, func(key map[string]any) map[string]any {
			return columns(key, "id user_id name")
		})
	case "admin_usage_stats":
		return columns(row, "total_requests total_tokens total_input_tokens total_output_tokens total_cache_tokens total_cache_creation_tokens total_cache_read_tokens total_cost total_actual_cost total_account_cost average_duration_ms")
	case "admin_model_metadata":
		items := rowsOf(value, 1, modelSummary)
		if len(items) == 0 {
			return map[string]bool{"found": false}
		}
		return items[0]
	case "admin_model_metadata_list":
		return pageOf(row, modelSummary)
	case "admin_channel_model_pricing":
		out := columns(row, "found "+priceColumns)
		if ratios, ok := row["reasoning_effort_multipliers"].(map[string]any); ok {
			out["reasoning_effort_multipliers"] = columns(ratios, "none minimal low medium high xhigh max ultra")
		}
		return out
	case "admin_channel_sync_pricing_models":
		out := columns(row, "page page_size total pages")
		out["models"] = shortLabels(row["items"], 20)
		return out
	case "admin_channel_reference_prices":
		prices := map[string]any{}
		entries, _ := row["prices"].(map[string]any)
		for model, v := range entries {
			if m, ok := v.(map[string]any); ok && len(model) <= 256 && !secretLike.MatchString(model) && !strings.ContainsAny(model, "<>") && len(prices) < 10 {
				prices[model] = columns(m, "source matched_model "+priceColumns)
			}
		}
		return map[string]any{"prices": prices, "missing": shortLabels(row["missing"], 10)}
	case "admin_model_metadata_save", "admin_model_catalog_price_save":
		return columns(row, "saved")
	case "admin_account_claude_oauth_protection":
		if row["applicable"] != true {
			return columns(row, "account_id applicable")
		}
		return columns(row, "account_id applicable threshold window_minutes cooldown_minutes session_limit_enabled max_sessions session_idle_timeout_minutes rpm_enabled base_rpm rpm_strategy rpm_sticky_buffer")
	case "admin_ops_dashboard_overview":
		return opsSummary(row)
	case "admin_ops_realtime_traffic":
		out := columns(row, "enabled timestamp")
		if m, ok := row["summary"].(map[string]any); ok {
			out["summary"] = opsSummary(m)
		}
		return out
	case "admin_affiliate_policy", "admin_affiliate_policy_update":
		return columns(row, policyColumns)
	case "admin_affiliate_first_recharge", "admin_affiliate_first_recharge_update", "admin_affiliate_inviter_scope":
		out := columns(row, offerColumns+" enabled all_inviters rebate_after_first")
		list, _ := row["inviter_ids"].([]any)
		out["inviter_count"] = len(list)
		if name == "admin_affiliate_inviter_scope" {
			ids := []int64{}
			for _, v := range list[:min(len(list), 100)] {
				if n, ok := v.(float64); ok && n >= 1 && n <= 9007199254740991 && float64(int64(n)) == n {
					ids = append(ids, int64(n))
				}
			}
			out["inviter_ids"] = ids
		}
		return out
	case "admin_affiliate_first_recharge_summary":
		out := columns(row, "enabled registrations paid discount_usd rebate_usd")
		if totals, ok := row["net_paid"].(map[string]any); ok {
			currencies := map[string]float64{}
			for currency, v := range totals {
				if n, ok := v.(float64); ok && currencyCode.MatchString(currency) {
					currencies[currency] = n
				}
			}
			out["net_paid"] = currencies
		}
		return out
	case "admin_affiliate_summary":
		return columns(row, "invite_count inviter_count rebate_count rebate_amount transfer_count transfer_total withdraw_count withdraw_total")
	case "admin_affiliate_trends":
		out := columns(row, "bucket default_range")
		out["points"] = rowsOf(row["points"], 366, func(p map[string]any) map[string]any {
			return columns(p, "date invitations first_recharge net_rebate transfer withdraw")
		})
		return out
	case "admin_affiliate_users", "admin_affiliate_invites", "admin_affiliate_rebates", "admin_affiliate_transfers":
		return pageOf(row, func(p map[string]any) map[string]any {
			return columns(p, "user_id username aff_count aff_code_custom aff_first_rebate_percent aff_repeat_rebate_percent inviter_id invitee_id total_rebate ledger_id order_id order_amount pay_amount rebate_amount payment_type order_status created_at action amount balance_after available_quota_after frozen_quota_after history_quota_after snapshot_available")
		})
	case "admin_affiliate_user_lookup":
		return rowsOf(value, 20, func(p map[string]any) map[string]any { return columns(p, "id username") })
	case "admin_affiliate_user_overview":
		out := columns(row, "user_id username aff_first_rebate_percent aff_repeat_rebate_percent rebate_rate_percent invited_count rebated_invitee_count available_quota history_quota")
		if offer, ok := row["recharge_offer"].(map[string]any); ok {
			out["recharge_offer"] = columns(offer, offerColumns)
		}
		return out
	case "admin_workspace_tickets":
		out := pageOf(row, ticketSummary)
		if stats, ok := row["stats"].(map[string]any); ok {
			out["stats"] = columns(stats, "active unread ended")
		}
		if queue, ok := row["queue"].(map[string]any); ok {
			out["queue"] = columns(queue, "total")
		}
		return out
	case "admin_workspace_ticket_detail":
		return ticketSummary(row)
	case "admin_workspace_navigation":
		return columns(row, "tickets")
	case "admin_lottery_history", "admin_lottery_entries":
		out := pageOf(row, func(entry map[string]any) map[string]any {
			return columns(entry, "id lottery_id title activity_status user_id joined_at drawn_at result amount claimed_at claimed")
		})
		if summary, ok := row["summary"].(map[string]any); ok {
			out["summary"] = columns(summary, "entries pending won lost cancelled credited unclaimed amount credited_amount")
		}
		return out
	case "admin_invoice_template":
		out := columns(row, "enabled default_tax_rate")
		if policy, ok := row["policy"].(map[string]any); ok {
			out["policy"] = columns(policy, "minimum daily_limit balance_pay_enabled balance_cny_per_usd")
		}
		return out
	case "admin_payment_config":
		out := columns(row, "enabled min_amount max_amount daily_limit order_timeout_minutes max_pending_orders balance_disabled balance_recharge_multiplier subscription_usd_to_cny_rate recharge_fee_rate recharge_bonus_mode cancel_rate_limit_enabled cancel_rate_limit_max cancel_rate_limit_window cancel_rate_limit_unit cancel_rate_limit_window_mode")
		out["enabled_payment_types"] = shortLabels(row["enabled_payment_types"], 20)
		out["recharge_bonus_tiers"] = rowsOf(row["recharge_bonus_tiers"], 20, func(tier map[string]any) map[string]any { return columns(tier, "min_amount bonus_percent") })
		if rates, ok := row["recharge_fee_rates"].(map[string]any); ok {
			out["recharge_fee_rates"] = columns(rates, "alipay wxpay stripe easypay paypal")
		}
		return out
	case "admin_payment_orders":
		return pageOf(row, orderSummary)
	case "admin_payment_order_detail":
		if order, ok := row["order"].(map[string]any); ok {
			return orderSummary(order)
		}
		return nil
	case "admin_payment_easypay_first_recharge_review":
		return columns(row, "reviewed")
	case "admin_site_settings_summary":
		return columns(row, "site_name site_logo_configured registration_enabled email_verify_enabled smtp_password_configured smtp_use_tls affiliate_enabled risk_control_enabled ops_monitoring_enabled channel_monitor_enabled payment_enabled")
	case "admin_setup_assistant_status":
		return columns(row, "enabled general_group_id preferred_group_id image_group_id image_rate text_model")
	case "admin_rate_limit_429_cooldown":
		return columns(row, "enabled cooldown_seconds")
	case "admin_email_templates":
		return rowsOf(row["templates"], 64, func(t map[string]any) map[string]any {
			out := columns(t, "event locale updated_at")
			out["is_custom"] = t["is_custom"] == true
			return out
		})
	case "admin_email_template_detail":
		out := columns(row, "event locale subject updated_at")
		out["is_custom"] = row["is_custom"] == true
		out["placeholders"] = shortLabels(row["placeholders"], 64)
		return out
	default:
		return project(value, 0)
	}
}
