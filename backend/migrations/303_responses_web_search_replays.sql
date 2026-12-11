CREATE TABLE IF NOT EXISTS responses_web_search_replays (
    scope TEXT NOT NULL,
    replay_id TEXT NOT NULL,
    fingerprint BYTEA NOT NULL CHECK (octet_length(fingerprint) = 32),
    payload BYTEA NOT NULL,
    has_evidence BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (CURRENT_TIMESTAMP + INTERVAL '24 hours'),
    PRIMARY KEY (scope, replay_id),
    CHECK (expires_at = created_at + INTERVAL '24 hours')
);

CREATE INDEX IF NOT EXISTS responses_web_search_replays_fingerprint_idx
    ON responses_web_search_replays (scope, fingerprint, expires_at)
    WHERE has_evidence;
CREATE INDEX IF NOT EXISTS responses_web_search_replays_expiry_idx
    ON responses_web_search_replays (expires_at);
