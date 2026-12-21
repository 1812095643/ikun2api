-- Zero denotes an uncapped discount. Leave all ledger entries and orders untouched.
ALTER TABLE affiliate_first_recharges DROP CONSTRAINT IF EXISTS affiliate_first_recharges_max_discount_usd_check;
ALTER TABLE affiliate_first_recharges ADD CONSTRAINT affiliate_first_recharges_max_discount_usd_check CHECK (max_discount_usd >= 0);
-- The reservation tracks the first reward even when no invitation discount applies.
ALTER TABLE affiliate_first_recharges DROP CONSTRAINT IF EXISTS affiliate_first_recharges_pay_percent_check;
ALTER TABLE affiliate_first_recharges ADD CONSTRAINT affiliate_first_recharges_pay_percent_check CHECK (pay_percent BETWEEN 1 AND 100);
CREATE INDEX IF NOT EXISTS idx_payment_orders_balance_history
    ON payment_orders (user_id, status, paid_at) WHERE order_type = 'balance';

-- Explicit cutover. Do not copy the legacy rate to either stage or
-- touch the code, binding, wallet, frozen or historical ledger amounts.
ALTER TABLE user_affiliates
 ADD COLUMN IF NOT EXISTS aff_first_rebate_percent NUMERIC(5,2) CHECK (aff_first_rebate_percent BETWEEN 0 AND 100),
 ADD COLUMN IF NOT EXISTS aff_repeat_rebate_percent NUMERIC(5,2) CHECK (aff_repeat_rebate_percent BETWEEN 0 AND 100);
UPDATE user_affiliates SET aff_rebate_rate_percent=NULL WHERE aff_rebate_rate_percent IS NOT NULL;
DROP INDEX IF EXISTS idx_user_affiliates_admin_settings;
CREATE INDEX idx_user_affiliates_admin_settings ON user_affiliates(updated_at)
 WHERE aff_code_custom OR aff_first_rebate_percent IS NOT NULL OR aff_repeat_rebate_percent IS NOT NULL;

-- Seed the policy only for installations already using referrals and online payments.
INSERT INTO settings (key, value, updated_at)
SELECT 'affiliate_first_recharge',
       '{"enabled":true,"all_inviters":true,"inviter_ids":[],"pay_percent":90,"max_discount_usd":0,"first_rebate_percent":10,"repeat_rebate_percent":0,"rebate_after_first":false}', NOW()
WHERE EXISTS (SELECT 1 FROM settings WHERE key='affiliate_enabled' AND value='true')
  AND EXISTS (SELECT 1 FROM settings WHERE key='payment_enabled' AND value='true')
  AND EXISTS (SELECT 1 FROM payment_provider_instances WHERE enabled AND
        (provider_key='easypay' OR (refund_enabled AND provider_key IN ('alipay','wxpay','stripe'))))
-- Preserve an existing campaign switch, scope and saved selection during the rate cutover.
ON CONFLICT (key) DO UPDATE SET value=(settings.value::jsonb ||
    (EXCLUDED.value::jsonb - 'enabled' - 'all_inviters' - 'inviter_ids'))::text, updated_at=NOW()
WHERE settings.value NOT LIKE '%"first_rebate_percent"%';
