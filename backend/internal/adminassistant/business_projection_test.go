package adminassistant

import (
	"encoding/json"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/stretchr/testify/require"
)

func TestProjectFollowupBusinessFieldsWithoutSecrets(t *testing.T) {
	var source any
	err := json.Unmarshal([]byte(`{
		"name":"opus-6","pricing":{"source":"manual","prices":{"input_price":0.0001,"output_price":0.0002,"api_key":"secret"}},
		"metadata":{"vendor":"Anthropic","context_window":1000000,"max_output_tokens":32000,"capabilities":["vision","tools"],"private_key":"secret"},
		"system_metrics":{"disk_used_mb":200,"disk_total_mb":1000,"network_rx_bps":300,"network_tx_bps":400},
		"network_traffic":{"rx_bytes":1200,"tx_bytes":2300,"covered_seconds":60},
		"rebate_after_first":true,"first_rebate_percent":10,"repeat_rebate_percent":2,
		"order":{"out_trade_no":"order-1","payment_trade_no":"provider-2","provider_key":"credential","pay_amount":12.5},
		"api_key":"must-not-return","unknown_field":"must-not-return"
	}`), &source)
	require.NoError(t, err)
	for _, tc := range []struct {
		name  string
		value any
		want  []string
	}{
		{"admin_model_metadata", []any{source}, []string{"Anthropic", "1000000", "vision", "0.0001"}},
		{"admin_ops_dashboard_overview", source, []string{"disk_used_mb", "network_total_bps", "700", "3500", "B/s"}},
		{"admin_affiliate_first_recharge", source, []string{"first_rebate_percent", "repeat_rebate_percent"}},
		{"admin_payment_order_detail", source, []string{"pay_amount", "12.5"}},
		{"admin_email_template_detail", map[string]any{"subject": "验证码", "html": "secret", "placeholders": []any{"site_name"}}, []string{"验证码", "site_name"}},
		{"admin_invoice_template", map[string]any{"default_tax_rate": "6", "seller_tax_id": "secret"}, []string{"default_tax_rate"}},
		{"admin_payment_config", map[string]any{"stripe_publishable_key": "secret", "balance_recharge_multiplier": 1.5}, []string{"balance_recharge_multiplier"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(projectTool(tc.name, tc.value))
			require.NoError(t, err)
			for _, want := range tc.want {
				require.Contains(t, string(raw), want)
			}
			for _, denied := range []string{"secret", "order-1", "provider-2", "must-not-return", "api_key", "private_key", "provider_key", "html", "inviter_ids"} {
				require.NotContains(t, string(raw), denied)
			}
		})
	}
	out := opsSummary(map[string]any{"system_metrics": map[string]any{"network_rx_bps": float64(7)}, "network_traffic": map[string]any{"tx_bytes": float64(1)}})
	require.NotContains(t, out["system_metrics"], "network_total_bps")
	require.NotContains(t, out["network_traffic"], "total_bytes")
}

func TestFollowupManagementWritesRequireExplicitConfirmation(t *testing.T) {
	r := &Runtime{registered: map[string]bool{}}
	for _, name := range []string{
		"admin_model_metadata_save", "admin_model_catalog_price_save",
		"admin_affiliate_user_rates_update", "admin_affiliate_policy_update", "admin_affiliate_first_recharge_update",
		"admin_payment_easypay_first_recharge_review",
	} {
		spec, ok := agenttools.Find(name)
		require.True(t, ok, name)
		r.registered[spec.Method+" "+spec.Path] = true
		for _, mode := range []string{"chat", "", "read", "unknown"} {
			require.False(t, r.available(spec, mode), name)
		}
		require.False(t, imTool(name))
		require.True(t, r.available(spec, "confirm"), name+" should be available only to the confirm workflow")
	}
}
