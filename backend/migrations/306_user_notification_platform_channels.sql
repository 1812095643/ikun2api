ALTER TABLE user_notification_webhooks
    ADD COLUMN destination_cipher TEXT NOT NULL DEFAULT '',
    DROP CONSTRAINT user_notification_webhooks_kind_check,
    ADD CONSTRAINT user_notification_webhooks_kind_check CHECK (
        kind IN ('webhook', 'feishu_webhook', 'feishu_app', 'lark_webhook', 'lark_app', 'telegram', 'wecom', 'dingtalk', 'qq')
    );
