ALTER TABLE invoice_order_allocations
    ALTER COLUMN amount TYPE NUMERIC(29,8),
    ADD COLUMN invoice_amount NUMERIC(24,3) CHECK (invoice_amount > 0);
