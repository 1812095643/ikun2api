-- 业务账保留自己的采购凭据。日常删除账号和 Key 是软删除，不改变用量表原有约束。
CREATE FUNCTION business_oauth_email(kind TEXT, credentials JSONB, extra JSONB)
RETURNS TEXT LANGUAGE SQL IMMUTABLE PARALLEL SAFE AS $$
    SELECT CASE WHEN kind = 'oauth' AND LENGTH(email) <= 320
                     AND email ~ '^[^[:space:]@]+@[^[:space:]@]+$'
                THEN email ELSE '' END
    FROM (SELECT LOWER(COALESCE(
        NULLIF(BTRIM(credentials->>'email', E' \t\r\n'), ''),
        NULLIF(BTRIM(extra->>'email', E' \t\r\n'), ''), '')) AS email) AS identity
$$;

CREATE TABLE business_account_identities (
    account_id BIGINT NOT NULL,
    effective_at TIMESTAMPTZ NOT NULL,
    email TEXT NOT NULL,
    PRIMARY KEY (account_id, effective_at)
);

-- 旧日志只能按迁移时最近的身份识别；迁移后的换邮箱则按使用发生时的身份匹配。
LOCK TABLE accounts IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO business_account_identities (account_id, effective_at, email)
SELECT id, '-infinity', business_oauth_email(type, credentials, extra)
FROM accounts WHERE type = 'oauth' AND parent_account_id IS NULL;

CREATE FUNCTION business_record_account_identity()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    new_email TEXT := business_oauth_email(NEW.type, NEW.credentials, NEW.extra);
BEGIN
    IF NEW.parent_account_id IS NOT NULL THEN RETURN NEW; END IF;
    IF TG_OP = 'UPDATE' THEN
        IF new_email = business_oauth_email(OLD.type, OLD.credentials, OLD.extra) THEN RETURN NEW; END IF;
    ELSIF NEW.type <> 'oauth' THEN
        RETURN NEW;
    END IF;
    INSERT INTO business_account_identities (account_id, effective_at, email)
    VALUES (NEW.id, GREATEST(clock_timestamp(), (
        SELECT MAX(effective_at) + INTERVAL '1 microsecond'
        FROM business_account_identities WHERE account_id = NEW.id
    )), new_email);
    RETURN NEW;
END;
$$;

CREATE TRIGGER business_accounts_identity_changed
AFTER INSERT OR UPDATE OF credentials, extra, type ON accounts
FOR EACH ROW EXECUTE FUNCTION business_record_account_identity();

CREATE TABLE IF NOT EXISTS business_cost_entries (
    id BIGSERIAL PRIMARY KEY,
    cost_type VARCHAR(32) NOT NULL CHECK (cost_type IN ('account_purchase', 'proxy_purchase', 'operating_expense')),
    category VARCHAR(64) NOT NULL,
    account_email TEXT,
    proxy_id BIGINT,
    subject_name TEXT NOT NULL DEFAULT '',
    source_amount NUMERIC(20, 6) NOT NULL CHECK (source_amount >= 0),
    currency VARCHAR(16) NOT NULL CHECK (currency IN ('CNY', 'CREDIT')),
    exchange_rate NUMERIC(20, 6) NOT NULL CHECK (exchange_rate > 0),
    credit_amount NUMERIC(20, 6) NOT NULL CHECK (credit_amount >= 0),
    occurred_at DATE NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    voided_at TIMESTAMPTZ,
    void_reason TEXT NOT NULL DEFAULT '',
    CHECK (cost_type <> 'account_purchase' OR (account_email IS NOT NULL AND account_email <> '')),
    CHECK (cost_type <> 'proxy_purchase' OR proxy_id IS NOT NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_business_cost_account_email_unique
    ON business_cost_entries (account_email)
    WHERE cost_type = 'account_purchase' AND account_email IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_business_cost_proxy_unique
    ON business_cost_entries (proxy_id)
    WHERE cost_type = 'proxy_purchase' AND proxy_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_business_cost_entries_date
    ON business_cost_entries (occurred_at, cost_type)
    WHERE voided_at IS NULL;

CREATE TABLE IF NOT EXISTS business_cost_entry_revisions (
    id BIGSERIAL PRIMARY KEY,
    cost_entry_id BIGINT NOT NULL,
    before_value JSONB NOT NULL,
    after_value JSONB NOT NULL,
    changed_by BIGINT NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_business_cost_entry_revisions_entry
    ON business_cost_entry_revisions (cost_entry_id, changed_at DESC);

CREATE TABLE IF NOT EXISTS business_self_use_api_keys (
    id BIGSERIAL PRIMARY KEY,
    api_key_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    key_name TEXT NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL,
    effective_until TIMESTAMPTZ,
    changed_by BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (effective_until IS NULL OR effective_until >= effective_from)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_business_self_use_active_key
    ON business_self_use_api_keys (api_key_id)
    WHERE effective_until IS NULL;

CREATE INDEX IF NOT EXISTS idx_business_self_use_key_period
    ON business_self_use_api_keys (api_key_id, effective_from, effective_until);
