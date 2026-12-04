ALTER TABLE invoice_requests ADD COLUMN removed_at TIMESTAMPTZ;

CREATE TABLE invoice_order_allocations (
    invoice_id BIGINT NOT NULL REFERENCES invoice_requests(id) ON DELETE CASCADE,
    order_id BIGINT NOT NULL REFERENCES payment_orders(id) ON DELETE RESTRICT,
    amount NUMERIC(24,3) NOT NULL CHECK (amount > 0),
    PRIMARY KEY(invoice_id, order_id)
);
CREATE INDEX idx_invoice_allocations_order ON invoice_order_allocations(order_id);
CREATE INDEX idx_invoice_requests_user_created ON invoice_requests(user_id, created_at);

-- 使用支付快照的币种及网关实付金额。部分退款按原单实付比例折算，余额赠送不参与。
CREATE VIEW invoice_order_credit AS
SELECT id,user_id,created_at,currency,
    GREATEST(0,pay_amount - CASE WHEN status='PARTIALLY_REFUNDED' THEN
        CASE WHEN amount<=0 THEN pay_amount ELSE ROUND(pay_amount * refund_amount / amount,
            CASE WHEN currency IN ('BIF','CLP','DJF','GNF','JPY','KMF','KRW','MGA','PYG','RWF','VND','VUV','XAF','XOF','XPF','ISK','UGX') THEN 0
                 WHEN currency IN ('BHD','IQD','JOD','KWD','LYD','OMR','TND') THEN 3 ELSE 2 END) END
        ELSE 0 END) AS credit
FROM (SELECT p.*,CASE WHEN UPPER(TRIM(provider_snapshot->>'currency')) ~ '^[A-Z]{3}$' THEN UPPER(TRIM(provider_snapshot->>'currency')) ELSE 'CNY' END AS currency
      FROM payment_orders p WHERE order_type IN ('balance','subscription') AND status IN ('COMPLETED','PARTIALLY_REFUNDED')) paid;

-- 旧申请优先占回来源单，再用该用户同币种订单补足。历史票面与审批状态保持原值。
DO $$
DECLARE r RECORD; o RECORD; remaining NUMERIC; portion NUMERIC;
BEGIN
    FOR r IN SELECT * FROM invoice_requests WHERE status<>'rejected' ORDER BY (source_order_id IS NULL),id LOOP
        remaining := r.requested_minor / CASE WHEN r.currency IN ('BIF','CLP','DJF','GNF','JPY','KMF','KRW','MGA','PYG','RWF','VND','VUV','XAF','XOF','XPF') THEN 1.0
            WHEN r.currency IN ('BHD','IQD','JOD','KWD','LYD','OMR','TND') THEN 1000.0 ELSE 100.0 END;
        FOR o IN SELECT c.id,c.credit - COALESCE((SELECT SUM(a.amount) FROM invoice_order_allocations a WHERE a.order_id=c.id),0) AS available
            FROM invoice_order_credit c WHERE c.user_id=r.user_id AND c.currency=r.currency
            ORDER BY (c.id IS DISTINCT FROM r.source_order_id),c.id LOOP
            portion := LEAST(remaining,o.available);
            IF portion>0 THEN
                INSERT INTO invoice_order_allocations VALUES(r.id,o.id,portion);
                remaining := remaining-portion;
            END IF;
            EXIT WHEN remaining<=0;
        END LOOP;
    END LOOP;
END $$;
