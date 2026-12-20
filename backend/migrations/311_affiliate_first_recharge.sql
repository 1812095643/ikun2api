ALTER TABLE payment_orders ADD COLUMN IF NOT EXISTS first_recharge_snapshot JSONB;

CREATE TABLE affiliate_first_recharges (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    inviter_id BIGINT NOT NULL,
    pay_percent SMALLINT NOT NULL CHECK (pay_percent BETWEEN 1 AND 99),
    max_discount_usd NUMERIC(12,2) NOT NULL CHECK (max_discount_usd > 0),
    rebate_after_first BOOLEAN NOT NULL DEFAULT TRUE,
    order_id BIGINT UNIQUE REFERENCES payment_orders(id) ON DELETE RESTRICT,
    redeemed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (user_id <> inviter_id),
    CHECK (redeemed_at IS NULL OR order_id IS NOT NULL)
);

CREATE INDEX idx_affiliate_first_recharges_inviter ON affiliate_first_recharges (inviter_id, created_at);

ALTER TABLE user_affiliate_ledger ADD COLUMN IF NOT EXISTS reversed_amount NUMERIC(20,8) NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX idx_affiliate_first_recharge_reversal
    ON user_affiliate_ledger (source_order_id) WHERE action = 'reverse';
