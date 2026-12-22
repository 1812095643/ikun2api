-- 只保存管理员修改的展示字段，不复制内置目录，也不关联计费或路由配置。
CREATE TABLE IF NOT EXISTS model_plaza_metadata (
    model_key TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    overrides JSONB NOT NULL CHECK (jsonb_typeof(overrides) = 'object'),
    revision UUID NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
