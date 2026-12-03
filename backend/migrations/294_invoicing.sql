CREATE TABLE invoice_headers (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    details JSONB NOT NULL,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_invoice_headers_user ON invoice_headers(user_id, id);
CREATE UNIQUE INDEX idx_invoice_headers_default ON invoice_headers(user_id) WHERE is_default;

CREATE TABLE invoice_requests (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source_order_id BIGINT REFERENCES payment_orders(id) ON DELETE SET NULL,
    header JSONB NOT NULL,
    requested_minor BIGINT NOT NULL CHECK (requested_minor > 0),
    currency VARCHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending_review' CHECK (status IN (
        'pending_review', 'awaiting_confirmation', 'needs_revision', 'rejected',
        'awaiting_payment', 'awaiting_issue', 'awaiting_delivery', 'delivery_failed', 'completed'
    )),
    preview JSONB,
    version INT NOT NULL DEFAULT 0,
    confirmed_at TIMESTAMPTZ,
    fee_cents BIGINT NOT NULL DEFAULT 0 CHECK (fee_cents >= 0),
    platform_pays BOOLEAN NOT NULL DEFAULT FALSE,
    payment_order_id BIGINT REFERENCES payment_orders(id) ON DELETE RESTRICT,
    invoice_number TEXT,
    attachment_expires_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    resend_requested_at TIMESTAMPTZ,
    resent_at TIMESTAMPTZ,
    mail_next_at TIMESTAMPTZ,
    mail_lease TEXT,
    mail_attempts INT NOT NULL DEFAULT 0,
    mail_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_invoice_requests_user ON invoice_requests(user_id, id DESC);
CREATE INDEX idx_invoice_requests_status ON invoice_requests(status, id DESC);
CREATE INDEX idx_invoice_requests_source ON invoice_requests(user_id, source_order_id, id DESC) WHERE source_order_id IS NOT NULL;
CREATE INDEX idx_invoice_mail_queue ON invoice_requests(mail_next_at) WHERE mail_next_at IS NOT NULL;

CREATE TABLE invoice_events (
    id BIGSERIAL PRIMARY KEY,
    invoice_id BIGINT NOT NULL REFERENCES invoice_requests(id) ON DELETE CASCADE,
    actor_id BIGINT,
    kind TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_invoice_events_request ON invoice_events(invoice_id, id);

CREATE TABLE invoice_payment_links (
    order_id BIGINT PRIMARY KEY REFERENCES payment_orders(id) ON DELETE RESTRICT,
    invoice_id BIGINT NOT NULL REFERENCES invoice_requests(id) ON DELETE CASCADE
);
CREATE INDEX idx_invoice_payment_links_request ON invoice_payment_links(invoice_id);

CREATE TABLE invoice_files (
    invoice_id BIGINT PRIMARY KEY REFERENCES invoice_requests(id) ON DELETE CASCADE,
    content_type TEXT NOT NULL CHECK (content_type IN ('application/pdf', 'image/png', 'image/jpeg', 'image/webp')),
    content BYTEA NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 8388608),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_invoice_files_expiration ON invoice_files(expires_at);
