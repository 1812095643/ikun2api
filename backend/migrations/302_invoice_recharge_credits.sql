CREATE TABLE invoice_recharge_credits (
    redeem_id BIGINT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('redeem', 'manual')),
    amount NUMERIC(20,8) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_invoice_recharge_credits_user ON invoice_recharge_credits(user_id, created_at DESC, redeem_id DESC);

-- 历史兑换码和入账记录可被删除或改状态，实际到账记录需要独立留存。
CREATE FUNCTION record_invoice_recharge_credit(entry redeem_codes) RETURNS void LANGUAGE sql AS $$
    INSERT INTO invoice_recharge_credits(redeem_id, user_id, source, amount, created_at)
    SELECT entry.id, entry.used_by, CASE WHEN entry.type = 'balance' THEN 'redeem' ELSE 'manual' END,
           entry.value, COALESCE(entry.used_at, entry.created_at)
    WHERE entry.status = 'used' AND entry.used_by IS NOT NULL AND entry.value > 0
      AND COALESCE(entry.notes, '') NOT LIKE '[赠送]%'
      AND (
        (entry.type = 'balance' AND entry.credit_source IN ('redeem', 'legacy')
         AND NOT EXISTS (SELECT 1 FROM payment_orders p
                         WHERE p.user_id = entry.used_by AND p.order_type = 'balance' AND p.recharge_code = entry.code))
        OR (entry.type = 'admin_balance' AND entry.credit_source IN ('manual', 'legacy'))
      )
    ON CONFLICT (redeem_id) DO NOTHING;
$$;

CREATE FUNCTION capture_invoice_recharge_credit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'used' THEN
        PERFORM record_invoice_recharge_credit(NEW);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER capture_invoice_recharge_credit
    AFTER INSERT OR UPDATE OF status ON redeem_codes
    FOR EACH ROW EXECUTE FUNCTION capture_invoice_recharge_credit();

DO $$
BEGIN
    PERFORM record_invoice_recharge_credit(r)
    FROM redeem_codes r
    WHERE r.status = 'used' AND r.used_by IS NOT NULL AND r.value > 0
      AND r.type IN ('balance', 'admin_balance') AND r.credit_source IN ('redeem', 'manual', 'legacy');
END;
$$;

ALTER TABLE invoice_order_allocations
    ADD COLUMN redeem_id BIGINT REFERENCES invoice_recharge_credits(redeem_id) ON DELETE RESTRICT,
    ADD COLUMN funding_id BIGINT GENERATED ALWAYS AS (COALESCE(order_id, -redeem_id)) STORED;
ALTER TABLE invoice_order_allocations
    DROP CONSTRAINT invoice_order_allocations_pkey,
    ALTER COLUMN order_id DROP NOT NULL,
    ADD PRIMARY KEY (invoice_id, funding_id),
    ADD CHECK ((order_id IS NULL) <> (redeem_id IS NULL));
CREATE INDEX idx_invoice_allocations_funding ON invoice_order_allocations(funding_id);

-- 兑换码及手动充值只有 USD 入账金额，没有外币支付凭据，不推算汇率、不向上取整。
CREATE VIEW invoice_funding_credit AS
SELECT id, user_id, created_at, currency, credit FROM invoice_order_credit
UNION ALL
SELECT -redeem_id, user_id, created_at, 'USD', trunc(amount, 2)
FROM invoice_recharge_credits WHERE amount >= 0.01;
