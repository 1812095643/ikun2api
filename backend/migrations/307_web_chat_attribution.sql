ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS purpose VARCHAR(16) NOT NULL DEFAULT 'api';

-- 网页计费行只用于外键归属。旧版密钥查询同样会排除软删除且非活跃的记录。
ALTER TABLE api_keys ADD CONSTRAINT api_keys_web_chat_isolation CHECK (
    (purpose = 'api' AND status <> 'web_chat') OR
    (purpose = 'web_chat' AND status = 'web_chat' AND deleted_at IS NOT NULL
        AND team_id IS NULL AND key LIKE 'internal:chat:%' AND funding_source IN ('balance','universal_subscription'))
);
CREATE UNIQUE INDEX IF NOT EXISTS api_keys_web_chat_owner ON api_keys(user_id,group_id,funding_source) WHERE purpose='web_chat';
