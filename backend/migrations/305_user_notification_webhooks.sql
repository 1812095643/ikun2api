CREATE TABLE IF NOT EXISTS user_notification_webhooks (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('webhook', 'feishu_webhook', 'wecom')),
    endpoint_cipher TEXT NOT NULL,
    secret_cipher TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (user_id, kind)
);
