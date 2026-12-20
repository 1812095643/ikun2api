CREATE TABLE IF NOT EXISTS invoice_status_mail_jobs (
    event_id BIGINT NOT NULL REFERENCES invoice_events(id) ON DELETE CASCADE,
    audience TEXT NOT NULL CHECK (audience IN ('applicant', 'finance')),
    invoice_status TEXT NOT NULL,
    invoice_version INT NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '48 hours'),
    attempts INT NOT NULL DEFAULT 0,
    lease TEXT,
    PRIMARY KEY (event_id, audience)
);
CREATE INDEX IF NOT EXISTS idx_invoice_status_mail_due ON invoice_status_mail_jobs(next_attempt_at, event_id, audience);
CREATE INDEX IF NOT EXISTS idx_invoice_status_mail_expires ON invoice_status_mail_jobs(expires_at);
