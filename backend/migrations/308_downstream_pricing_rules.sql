CREATE TABLE IF NOT EXISTS downstream_group_rate_defaults (
    group_id BIGINT PRIMARY KEY REFERENCES groups(id) ON DELETE CASCADE,
    rate_multiplier NUMERIC(10,4) NOT NULL CHECK (rate_multiplier > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS downstream_rate_tiers (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(32) NOT NULL,
    spend_threshold NUMERIC(20,8) NOT NULL CHECK (spend_threshold > 0),
    discount_percent NUMERIC(5,2) NOT NULL CHECK (discount_percent > 0 AND discount_percent <= 100),
    sort_order INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_downstream_rate_tiers_threshold
    ON downstream_rate_tiers(spend_threshold);
CREATE UNIQUE INDEX IF NOT EXISTS idx_downstream_rate_tiers_name
    ON downstream_rate_tiers(LOWER(name));

CREATE TABLE IF NOT EXISTS downstream_user_group_rate_snapshots (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    base_rate_multiplier NUMERIC(10,4) NOT NULL CHECK (base_rate_multiplier >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, group_id)
);

CREATE INDEX IF NOT EXISTS idx_downstream_user_group_rate_snapshots_group
    ON downstream_user_group_rate_snapshots(group_id);

INSERT INTO downstream_user_group_rate_snapshots(user_id, group_id, base_rate_multiplier)
SELECT u.id, g.id, COALESCE(d.rate_multiplier, g.rate_multiplier)
FROM users u
CROSS JOIN groups g
LEFT JOIN downstream_group_rate_defaults d ON d.group_id = g.id
WHERE u.is_downstream
  AND u.deleted_at IS NULL
  AND g.deleted_at IS NULL
ON CONFLICT (user_id, group_id) DO NOTHING;

-- 用户管理和下游批量操作共用身份字段，只有身份切换时才重建基准价。
CREATE OR REPLACE FUNCTION sync_downstream_rate_snapshots() RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.is_downstream IS NOT DISTINCT FROM OLD.is_downstream THEN
        RETURN NEW;
    END IF;
    IF NEW.is_downstream THEN
        INSERT INTO downstream_user_group_rate_snapshots(user_id, group_id, base_rate_multiplier)
        SELECT NEW.id, g.id, COALESCE(d.rate_multiplier, g.rate_multiplier)
        FROM groups g
        LEFT JOIN downstream_group_rate_defaults d ON d.group_id = g.id
        WHERE g.deleted_at IS NULL
        ON CONFLICT (user_id, group_id) DO UPDATE
        SET base_rate_multiplier = EXCLUDED.base_rate_multiplier, created_at = NOW();
    ELSIF TG_OP = 'UPDATE' THEN
        DELETE FROM downstream_user_group_rate_snapshots WHERE user_id = NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_downstream_rate_snapshots ON users;
CREATE TRIGGER trg_downstream_rate_snapshots
AFTER INSERT OR UPDATE OF is_downstream ON users
FOR EACH ROW EXECUTE FUNCTION sync_downstream_rate_snapshots();
