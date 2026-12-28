//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MACOS-DO/sub4api/internal/payment"
	"github.com/MACOS-DO/sub4api/internal/payment/provider"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// Exercise both visible methods through the actual selector, merchant snapshot,
// pricing, fulfillment, audit and quota transactions against disposable PostgreSQL.
func TestAffiliateEasyPayCheckout(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	sr := NewSettingRepository(client)
	set := func(k, v string) {
		old, err := sr.GetValue(ctx, k)
		t.Cleanup(func() {
			if err != nil {
				_ = sr.Delete(ctx, k)
			} else {
				_ = sr.Set(ctx, k, old)
			}
		})
		require.NoError(t, sr.Set(ctx, k, v))
	}
	for k, v := range map[string]string{
		service.SettingKeyAffiliateEnabled: "true", service.SettingPaymentEnabled: "true",
		service.SettingRechargeFeeRate: "0.6", service.SettingEnabledPaymentTypes: "wxpay,alipay",
		service.SettingPaymentVisibleMethodAlipayEnabled: "true", service.SettingPaymentVisibleMethodWxpayEnabled: "true",
		service.SettingPaymentVisibleMethodAlipaySource: service.VisibleMethodSourceEasyPayAlipay,
		service.SettingPaymentVisibleMethodWxpaySource:  service.VisibleMethodSourceEasyPayWechat,
		"affiliate_first_recharge":                      "{}",
	} {
		set(k, v)
	}
	var refunds, unpaid, fullPrice sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.Form.Get("out_trade_no")
		price, half := "90.54", "45.27"
		if _, ok := fullPrice.Load(id); ok {
			price, half = "100.60", "50.30"
		}
		if r.Form.Get("act") == "refund" {
			if _, duplicate := refunds.LoadOrStore(id, r.Form.Get("out_refund_no")); duplicate {
				t.Error("duplicate refund submission")
			}
			if r.Form.Get("money") != half {
				t.Error("unexpected refund amount")
			}
			fmt.Fprint(w, `{"code":1}`)
			return
		}
		if r.Form.Get("act") == "order" {
			if _, ok := unpaid.Load(id); ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 1, "out_trade_no": id, "trade_no": "pay-" + id, "status": 0})
				return
			}
			if attempt, ok := refunds.Load(id); ok {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 1, "out_trade_no": id, "trade_no": "pay-" + id, "refund_status": "SUCCESS", "out_refund_no": attempt, "refund_money": half})
				return
			}
			fmt.Fprintf(w, `{"code":1,"pid":"1001","trade_no":"pay-%s","out_trade_no":"%s","status":1,"money":"%s"}`, id, id, price)
			return
		}
		fmt.Fprintf(w, `{"code":1,"trade_no":"pay-%s","qrcode":"https://example.test/pay"}`, r.Form.Get("out_trade_no"))
	}))
	defer server.Close()
	key := make([]byte, 32)
	cfg := service.NewPaymentConfigService(client, sr, key)
	config := map[string]string{"pid": "1001", "pkey": "fixture", "apiBase": server.URL, "notifyUrl": "https://example.test/notify", "returnUrl": "https://example.test/return"}
	inst, err := cfg.CreateProviderInstance(ctx, service.CreateProviderInstanceRequest{ProviderKey: "easypay", Name: "fixture", Enabled: true, Config: config, SupportedTypes: []string{"wxpay", "alipay"}})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.PaymentProviderInstance.DeleteOneID(inst.ID).Exec(ctx) })
	prov, err := provider.NewEasyPay(fmt.Sprint(inst.ID), config)
	require.NoError(t, err)
	repo := NewAffiliateRepository(client, integrationDB)
	aff := service.NewAffiliateService(repo, service.NewSettingService(sr, nil), nil, nil)
	users := NewUserRepository(client, integrationDB)
	redeem := service.NewRedeemService(NewRedeemCodeRepository(client), users, nil, nil, nil, client, nil, aff)
	svc := service.NewPaymentService(client, payment.NewRegistry(), payment.NewDefaultLoadBalancer(client, key), redeem, nil, cfg, users, nil, aff)
	makeUser := func() *service.User {
		u := mustCreateUser(t, client, &service.User{Email: fmt.Sprintf("checkout-%d@example.test", time.Now().UnixNano()), PasswordHash: "unused", Role: service.RoleUser, Status: service.StatusActive, Concurrency: 1})
		t.Cleanup(func() {
			// 删除用户会清空兑换码的 used_by，先回收本用例的支付兑换记录。
			_, err := integrationDB.ExecContext(ctx, "DELETE FROM redeem_codes WHERE used_by=$1", u.ID)
			require.NoError(t, err)
			_, err = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id=$1", u.ID)
			require.NoError(t, err)
		})
		return u
	}
	inviter := makeUser()
	ref, err := repo.EnsureUserAffiliate(ctx, inviter.ID)
	require.NoError(t, err)
	// A stale legacy writer must not affect either new rate.
	_, err = integrationDB.ExecContext(ctx, "UPDATE user_affiliates SET aff_rebate_rate_percent=35 WHERE user_id=$1", inviter.ID)
	require.NoError(t, err)
	policy := service.AffiliateFirstRechargeCampaign{Enabled: true, AllInviters: true, AffiliateFirstRechargeOffer: service.AffiliateFirstRechargeOffer{PayPercent: 90, FirstRebatePercent: 10}}
	for _, method := range []string{"wxpay", "alipay"} {
		t.Run(method, func(t *testing.T) {
			policy.RepeatRebatePercent = 0
			expected := []float64{10, 10, 15}
			if method == "alipay" {
				first, repeat := 18.0, 3.0
				require.NoError(t, aff.AdminChangeAffiliateSettings(ctx, []int64{inviter.ID}, service.AffiliateSettingsChange{AffiliateOverrides: service.AffiliateOverrides{First: &first, Repeat: &repeat}}))
				expected = []float64{18, 21, 21}
			}
			u := makeUser()
			if method == "wxpay" {
				// Existing referral without an activity registration.
				bound, err := repo.BindInviter(ctx, u.ID, inviter.ID)
				require.NoError(t, err)
				require.True(t, bound)
			}
			require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, policy))
			if method == "alipay" {
				require.NoError(t, aff.BindInviterByCode(ctx, u.ID, ref.AffCode))
			}
			q, err := svc.QuoteFirstRecharge(ctx, u.ID, 100, method)
			require.NoError(t, err)
			require.Equal(t, 90.54, q.PayAmount)
			req := service.CreateOrderRequest{UserID: u.ID, Amount: 100, PaymentType: method, ClientIP: "127.0.0.1", SrcHost: "example.test", FirstRechargeExpected: &service.FirstRechargeExpectation{PayAmount: q.PayAmount, CreditedAmount: 100, Currency: q.Currency}}
			var firstID int64
			detail, err := aff.GetAffiliateDetail(ctx, inviter.ID)
			require.NoError(t, err)
			require.NotNil(t, detail.FirstRechargeOffer)
			require.Equal(t, expected[0], detail.FirstRechargeOffer.FirstRebatePercent)
			require.Equal(t, expected[1]-expected[0], detail.FirstRechargeOffer.RepeatRebatePercent)
			for i, want := range expected {
				order, err := svc.CreateOrder(ctx, req)
				require.NoError(t, err)
				require.Equal(t, 100.0, order.Amount)
				o, err := client.PaymentOrder.Get(ctx, order.OrderID)
				require.NoError(t, err)
				note := &payment.PaymentNotification{TradeNo: "pay-" + o.OutTradeNo, OrderID: o.OutTradeNo, Amount: o.PayAmount, Status: payment.NotificationStatusSuccess, Metadata: map[string]string{"pid": "1001"}}
				if i == 0 {
					firstID = o.ID
					require.Equal(t, 90.54, order.PayAmount)
					_, err = svc.CreateOrder(ctx, req)
					require.Error(t, err)
					require.NoError(t, svc.ConfirmNotificationUpstream(ctx, prov, note))
					wrong := *note
					wrong.Amount = 90.53
					require.Error(t, svc.HandlePaymentNotification(ctx, &wrong, "easypay"))
				} else {
					require.Equal(t, 100.60, order.PayAmount)
					require.Empty(t, o.FirstRechargeSnapshot)
					// Changing the rate before the callback only affects the NEXT order.
					policy.RepeatRebatePercent = 5
					if method == "alipay" && i == 1 {
						zero := 0.0
						require.NoError(t, aff.AdminChangeAffiliateSettings(ctx, []int64{inviter.ID}, service.AffiliateSettingsChange{ClearFirst: true, AffiliateOverrides: service.AffiliateOverrides{Repeat: &zero}}))
					}
					require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, policy))
				}
				req.FirstRechargeExpected = nil
				require.NoError(t, svc.HandlePaymentNotification(ctx, note, "easypay"))
				require.NoError(t, svc.HandlePaymentNotification(ctx, note, "easypay"))
				current, err := client.User.Get(ctx, u.ID)
				require.NoError(t, err)
				require.Equal(t, float64((i+1)*100), current.Balance)
				paid, err := repo.GetAccruedRebateFromInvitee(ctx, inviter.ID, u.ID)
				require.NoError(t, err)
				require.Equal(t, want, paid)
			}
			_, _, err = svc.PrepareRefund(ctx, firstID, 50, "test", false, true)
			require.Error(t, err)
			require.NoError(t, inst.Update().SetRefundEnabled(true).Exec(ctx))
			defer func() { require.NoError(t, inst.Update().SetRefundEnabled(false).Exec(ctx)) }()
			plan, early, err := svc.PrepareRefund(ctx, firstID, 50, "test", false, true)
			require.NoError(t, err)
			require.Nil(t, early)
			require.Equal(t, 45.27, plan.GatewayAmount)
			result, err := svc.ExecuteRefund(ctx, plan)
			require.NoError(t, err)
			require.False(t, result.Pending)
			_, err = svc.QueryAndFinalizeRefund(ctx, firstID)
			require.Error(t, err)
			net, err := repo.GetAccruedRebateFromInvitee(ctx, inviter.ID, u.ID)
			require.NoError(t, err)
			require.Equal(t, expected[2]-expected[0]/2, net)
			user, err := client.User.Get(ctx, u.ID)
			require.NoError(t, err)
			require.Equal(t, 250.0, user.Balance)
			offer, err := svc.GetFirstRechargeCheckout(ctx, u.ID)
			require.NoError(t, err)
			require.Nil(t, offer)
		})
	}

	t.Run("discount scope does not gate commissions", func(t *testing.T) {
		other := makeUser()
		otherRef, err := repo.EnsureUserAffiliate(ctx, other.ID)
		require.NoError(t, err)
		selected := service.AffiliateFirstRechargeCampaign{Enabled: true, InviterIDs: []int64{inviter.ID, inviter.ID},
			AffiliateFirstRechargeOffer: service.AffiliateFirstRechargeOffer{PayPercent: 90, FirstRebatePercent: 10}}
		require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, selected))
		defer func() { require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, policy)) }()
		admin, err := aff.AdminGetFirstRechargeCampaign(ctx)
		require.NoError(t, err)
		require.False(t, admin.AllInviters)
		require.Equal(t, []int64{inviter.ID}, admin.InviterIDs)
		require.Len(t, admin.InviterUsers, 1)
		require.Equal(t, inviter.Email, admin.InviterUsers[0].Email)
		inside, err := aff.PreviewFirstRechargeCode(ctx, ref.AffCode)
		require.NoError(t, err)
		require.NotNil(t, inside)
		require.Equal(t, 90, inside.PayPercent)
		preview, err := aff.PreviewFirstRechargeCode(ctx, otherRef.AffCode)
		require.NoError(t, err)
		require.Nil(t, preview)
		// Move an existing invitee out of scope between quote and checkout.
		old := makeUser()
		require.NoError(t, aff.BindInviterByCode(ctx, old.ID, ref.AffCode))
		q, err := svc.QuoteFirstRecharge(ctx, old.ID, 100, "wxpay")
		require.NoError(t, err)
		onlyOther := selected
		onlyOther.InviterIDs = []int64{other.ID}
		require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, onlyOther))
		_, err = svc.CreateOrder(ctx, service.CreateOrderRequest{UserID: old.ID, Amount: 100, PaymentType: "wxpay",
			FirstRechargeExpected: &service.FirstRechargeExpectation{PayAmount: q.PayAmount, CreditedAmount: 100, Currency: q.Currency}})
		require.ErrorContains(t, err, "FIRST_RECHARGE_QUOTE_CHANGED")
		checkout, err := svc.GetFirstRechargeCheckout(ctx, old.ID)
		require.NoError(t, err)
		require.Nil(t, checkout)
		require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, selected))

		for _, method := range []string{"wxpay", "alipay"} {
			first, repeat := 10.0, 0.0
			if method == "alipay" {
				first, repeat = 16, 3
				require.NoError(t, aff.AdminChangeAffiliateSettings(ctx, []int64{other.ID}, service.AffiliateSettingsChange{
					AffiliateOverrides: service.AffiliateOverrides{First: &first, Repeat: &repeat}}))
			}
			u := makeUser()
			require.NoError(t, aff.BindInviterByCode(ctx, u.ID, otherRef.AffCode))
			registered, err := repo.(*affiliateRepository).GetFirstRecharge(ctx, u.ID)
			require.NoError(t, err)
			require.NotNil(t, registered)
			require.Equal(t, 100, registered.PayPercent)
			require.Zero(t, registered.OrderID)
			detail, err := aff.GetAffiliateDetail(ctx, other.ID)
			require.NoError(t, err)
			require.Nil(t, detail.FirstRechargeOffer)
			require.NotNil(t, detail.RechargeRates)
			require.Equal(t, first, detail.RechargeRates.FirstRebatePercent)
			require.Equal(t, repeat, detail.RechargeRates.RepeatRebatePercent)
			require.Equal(t, first, detail.EffectiveRebateRatePercent)
			_, err = svc.QuoteFirstRecharge(ctx, u.ID, 100, method)
			require.Error(t, err)
			req := service.CreateOrderRequest{UserID: u.ID, Amount: 100, PaymentType: method, ClientIP: "127.0.0.1", SrcHost: "example.test"}
			var firstID int64
			for i, want := range []float64{first, first + repeat} {
				o, err := svc.CreateOrder(ctx, req)
				require.NoError(t, err)
				fullPrice.Store(o.OutTradeNo, true)
				require.Equal(t, 100.60, o.PayAmount)
				require.Equal(t, 100.0, o.Amount)
				if i == 0 {
					firstID = o.OrderID
					grant, err := repo.(*affiliateRepository).GetFirstRecharge(ctx, u.ID)
					require.NoError(t, err)
					require.NotNil(t, grant)
					require.Equal(t, 100, grant.PayPercent)
					require.Equal(t, firstID, grant.OrderID)
					// A pending full-price order cannot turn into a discounted one.
					changed := selected
					changed.AllInviters = true
					changed.FirstRebatePercent = 40
					require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, changed))
					checkout, err := svc.GetFirstRechargeCheckout(ctx, u.ID)
					require.NoError(t, err)
					require.Nil(t, checkout)
					_, err = svc.CreateOrder(ctx, req)
					require.Error(t, err)
				}
				note := &payment.PaymentNotification{TradeNo: "pay-" + o.OutTradeNo, OrderID: o.OutTradeNo, Amount: o.PayAmount,
					Status: payment.NotificationStatusSuccess, Metadata: map[string]string{"pid": "1001"}}
				require.NoError(t, svc.ConfirmNotificationUpstream(ctx, prov, note))
				require.NoError(t, svc.HandlePaymentNotification(ctx, note, "easypay"))
				require.NoError(t, svc.HandlePaymentNotification(ctx, note, "easypay"))
				total, err := repo.GetAccruedRebateFromInvitee(ctx, other.ID, u.ID)
				require.NoError(t, err)
				require.Equal(t, want, total)
				checkout, err := svc.GetFirstRechargeCheckout(ctx, u.ID)
				require.NoError(t, err)
				require.Nil(t, checkout)
				require.NoError(t, aff.UpdateFirstRechargeCampaign(ctx, selected))
			}
			require.NoError(t, inst.Update().SetRefundEnabled(true).Exec(ctx))
			plan, early, err := svc.PrepareRefund(ctx, firstID, 50, "test", false, true)
			require.NoError(t, err)
			require.Nil(t, early)
			require.Equal(t, 50.30, plan.GatewayAmount)
			result, err := svc.ExecuteRefund(ctx, plan)
			require.NoError(t, err)
			require.False(t, result.Pending)
			require.NoError(t, inst.Update().SetRefundEnabled(false).Exec(ctx))
			total, err := repo.GetAccruedRebateFromInvitee(ctx, other.ID, u.ID)
			require.NoError(t, err)
			require.Equal(t, first/2+repeat, total)
		}
	})

	// Two concurrent checkouts for one old referral must share a reservation.
	u := makeUser()
	ok, err := repo.BindInviter(ctx, u.ID, inviter.ID)
	require.NoError(t, err)
	require.True(t, ok)
	var orders [2]*service.CreateOrderResponse
	var errs [2]error
	var wg sync.WaitGroup
	for i := range orders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			orders[i], errs[i] = svc.CreateOrder(ctx, service.CreateOrderRequest{UserID: u.ID, Amount: 100, PaymentType: "wxpay", ClientIP: "127.0.0.1", SrcHost: "example.test"})
		}()
	}
	wg.Wait()
	require.NotEqual(t, errs[0] == nil, errs[1] == nil, "%v", errs)
	o := orders[0]
	if o == nil {
		o = orders[1]
	}
	require.NotNil(t, o)
	unpaid.Store(o.OutTradeNo, true)
	_, err = svc.AdminCancelOrder(ctx, o.OrderID)
	require.Error(t, err)
	review := service.EasyPayReview{Decision: "closed_unpaid", Evidence: "checked merchant closure", OrderNo: o.OutTradeNo, Amount: 90.54}
	require.Error(t, svc.ReviewEasyPayFirstRecharge(ctx, o.OrderID, inviter.ID, review))
	require.NoError(t, client.PaymentOrder.UpdateOneID(o.OrderID).SetExpiresAt(time.Now().Add(-time.Minute)).Exec(ctx))
	require.NoError(t, svc.ReviewEasyPayFirstRecharge(ctx, o.OrderID, inviter.ID, review))
	require.Error(t, svc.ReviewEasyPayFirstRecharge(ctx, o.OrderID, inviter.ID, review))
	require.Error(t, svc.HandlePaymentNotification(ctx, &payment.PaymentNotification{OrderID: o.OutTradeNo, TradeNo: "pay-" + o.OutTradeNo, Amount: 90.54, Status: payment.NotificationStatusSuccess, Metadata: map[string]string{"pid": "1001"}}, "easypay"))
	q, err := svc.QuoteFirstRecharge(ctx, u.ID, 100, "alipay")
	require.NoError(t, err)
	require.Equal(t, 90.54, q.PayAmount)
}
