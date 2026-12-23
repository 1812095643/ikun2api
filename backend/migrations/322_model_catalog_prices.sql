-- 与渠道、分组和展示资料分开保存。手动价为完整快照，不随价格文件的更新而改变。
CREATE TABLE IF NOT EXISTS model_catalog_prices (
    model_key TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    provider TEXT NOT NULL,
    mode TEXT NOT NULL,
    prices JSONB NOT NULL CHECK (jsonb_typeof(prices) = 'object'),
    revision UUID NOT NULL,
    updated_by BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 单行版本号使多实例可以检测修改和恢复操作，不必定时全表读取价格。
CREATE TABLE IF NOT EXISTS model_catalog_version (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    version BIGINT NOT NULL DEFAULT 0
);
INSERT INTO model_catalog_version(singleton) VALUES(TRUE) ON CONFLICT DO NOTHING;
