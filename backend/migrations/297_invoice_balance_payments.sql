CREATE TABLE IF NOT EXISTS invoice_balance_payments (
    invoice_id BIGINT PRIMARY KEY REFERENCES invoice_requests(id),
    fee_cents BIGINT NOT NULL CHECK (fee_cents > 0),
    debit_usd NUMERIC(24,8) NOT NULL CHECK (debit_usd > 0),
    cny_per_usd NUMERIC(16,6) NOT NULL CHECK (cny_per_usd > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
