CREATE TABLE IF NOT EXISTS downstream_user_tier_overrides (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    -- 无记录时按累计消费升级；有记录但未指定档位时固定为普通下游。
    tier_id BIGINT REFERENCES downstream_rate_tiers(id) DEFERRABLE INITIALLY DEFERRED
);

CREATE OR REPLACE FUNCTION clear_downstream_tier_override() RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM downstream_user_tier_overrides WHERE user_id = NEW.id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_clear_downstream_tier_override ON users;
CREATE TRIGGER trg_clear_downstream_tier_override
AFTER UPDATE OF is_downstream, deleted_at ON users
FOR EACH ROW WHEN (OLD.is_downstream AND (NOT NEW.is_downstream OR NEW.deleted_at IS NOT NULL))
EXECUTE FUNCTION clear_downstream_tier_override();
