-- 不把旧账号或单分组密钥转给其他供应商。
DELETE FROM scheduled_test_plans WHERE account_id IN (SELECT id FROM accounts WHERE platform = 'openai_bps');
DELETE FROM account_schedulable_recurring WHERE account_id IN (SELECT id FROM accounts WHERE platform = 'openai_bps');
DELETE FROM account_schedulable_timers WHERE account_id IN (SELECT id FROM accounts WHERE platform = 'openai_bps');

UPDATE groups SET status = 'disabled', deleted_at = COALESCE(deleted_at, now()), updated_at = now()
WHERE platform = 'openai_bps' AND (deleted_at IS NULL OR status <> 'disabled');
UPDATE groups SET fallback_group_id = NULL, updated_at = now()
WHERE fallback_group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');
UPDATE groups SET fallback_group_id_on_invalid_request = NULL, updated_at = now()
WHERE fallback_group_id_on_invalid_request IN (SELECT id FROM groups WHERE platform = 'openai_bps');
UPDATE subscription_plans SET for_sale = false, updated_at = now()
WHERE for_sale AND group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');

-- 智能路由只保留用户已选的其他分组，按原顺序提升首项；没有候选时禁用，不能变为无分组通用 Key。
WITH retired AS (SELECT id FROM groups WHERE platform = 'openai_bps'),
affected AS (
    SELECT DISTINCT k.id, k.route_group_ids
    FROM retired r JOIN api_keys k ON k.group_id = r.id OR k.route_group_ids @> jsonb_build_array(r.id)
    WHERE k.deleted_at IS NULL AND k.purpose = 'api'
), remaining AS (
    SELECT k.id, ARRAY(
        SELECT g.id FROM jsonb_array_elements_text(
            CASE WHEN jsonb_typeof(k.route_group_ids) = 'array' THEN k.route_group_ids ELSE '[]'::jsonb END
        ) WITH ORDINALITY AS ids(gid, pos)
        JOIN groups g ON g.id::text = ids.gid
        WHERE g.deleted_at IS NULL AND g.platform <> 'openai_bps' ORDER BY ids.pos
    ) AS ids FROM affected k
)
UPDATE api_keys k SET group_id = COALESCE(r.ids[1], k.group_id),
    route_group_ids = CASE WHEN cardinality(r.ids) > 1 THEN to_jsonb(r.ids) END,
    status = CASE WHEN cardinality(r.ids) = 0 THEN 'disabled' ELSE k.status END,
    updated_at = now()
FROM remaining r WHERE k.id = r.id AND (cardinality(r.ids) > 0 OR k.status <> 'disabled' OR k.route_group_ids IS NOT NULL);

DELETE FROM account_groups WHERE account_id IN (SELECT id FROM accounts WHERE platform = 'openai_bps')
    OR group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');
DELETE FROM user_allowed_groups WHERE group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');
DELETE FROM channel_groups WHERE group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');
DELETE FROM composite_model_routes WHERE target_platform = 'openai_bps' OR group_id IN (SELECT id FROM groups WHERE platform = 'openai_bps');
DELETE FROM user_platform_quotas WHERE platform = 'openai_bps';
DELETE FROM sub2api_plugin_bindings WHERE platform = 'openai_bps';

-- 渠道可以同时关联多个平台，不删除整个渠道，也不改同名模型在其他平台的价格。
DELETE FROM channel_model_pricing WHERE platform = 'openai_bps';
DELETE FROM channel_account_stats_model_pricing WHERE platform = 'openai_bps';
UPDATE channels SET model_mapping = model_mapping - 'openai_bps', updated_at = now()
WHERE model_mapping ? 'openai_bps';
UPDATE channels SET features_config = features_config #- '{web_search_emulation,openai_bps}', updated_at = now()
WHERE features_config->'web_search_emulation' ? 'openai_bps';
UPDATE groups g SET model_pricing = (
    SELECT COALESCE(jsonb_agg(item ORDER BY pos), '[]'::jsonb)
    FROM jsonb_array_elements(g.model_pricing) WITH ORDINALITY AS prices(item, pos)
    WHERE item->>'platform' IS DISTINCT FROM 'openai_bps'
), updated_at = now() WHERE model_pricing @> '[{"platform":"openai_bps"}]'::jsonb;

-- 错误规则的空平台集合表示全平台，不能把原本仅限旧平台的规则扩大到全站。
DELETE FROM error_passthrough_rules WHERE platforms @> '["openai_bps"]'::jsonb AND (platforms - 'openai_bps') = '[]'::jsonb;
UPDATE error_passthrough_rules SET platforms = platforms - 'openai_bps', updated_at = now()
WHERE platforms @> '["openai_bps"]'::jsonb;

-- 清除旧平台的监控及模板，保留其他平台的监控。
DELETE FROM channel_monitors WHERE provider = 'openai_bps';
UPDATE channel_monitors SET enabled = false, account_id = NULL, updated_at = now()
WHERE account_id IN (SELECT id FROM accounts WHERE platform = 'openai_bps');
DELETE FROM channel_monitor_request_templates WHERE provider = 'openai_bps';
ALTER TABLE channel_monitors DROP CONSTRAINT IF EXISTS channel_monitors_provider_check;
ALTER TABLE channel_monitors ADD CONSTRAINT channel_monitors_provider_check
    CHECK (provider IN ('openai','anthropic','gemini','grok','antigravity','kimi','zhipu','deepseek','minimax','opencode_go','ollama_cloud'));
ALTER TABLE channel_monitor_request_templates DROP CONSTRAINT IF EXISTS channel_monitor_request_templates_provider_check;
ALTER TABLE channel_monitor_request_templates ADD CONSTRAINT channel_monitor_request_templates_provider_check
    CHECK (provider IN ('openai','anthropic','gemini','grok','antigravity','kimi','zhipu','deepseek','minimax','opencode_go','ollama_cloud'));
UPDATE channel_monitor_v2_config c SET platforms = (
    SELECT COALESCE(jsonb_agg(item ORDER BY pos), '[]'::jsonb)
    FROM jsonb_array_elements(c.platforms) WITH ORDINALITY AS providers(item, pos)
    WHERE item->>'platform' IS DISTINCT FROM 'openai_bps'
), version = version + 1, updated_at = now() WHERE platforms @> '[{"platform":"openai_bps"}]'::jsonb;

-- 物理删除没有历史引用的旧账号和分组。直接级联会抹掉用量账单和订阅，
-- 因此有引用时只保留已软删除的占位行，移除凭据、代理与配置。
DELETE FROM accounts a WHERE a.platform = 'openai_bps'
    AND NOT EXISTS (SELECT 1 FROM usage_logs u WHERE u.account_id = a.id)
    AND NOT EXISTS (SELECT 1 FROM accounts c WHERE c.parent_account_id = a.id)
    AND NOT EXISTS (SELECT 1 FROM claude_web_conversations w WHERE w.account_id = a.id);
UPDATE accounts SET status = 'disabled', schedulable = false, credentials = '{}', extra = '{}',
    proxy_id = NULL, error_message = NULL, deleted_at = COALESCE(deleted_at, now()), updated_at = now()
WHERE platform = 'openai_bps' AND (deleted_at IS NULL OR status <> 'disabled' OR schedulable
    OR credentials <> '{}' OR extra <> '{}' OR proxy_id IS NOT NULL OR error_message IS NOT NULL);
DELETE FROM groups g WHERE g.platform = 'openai_bps'
    AND NOT EXISTS (SELECT 1 FROM api_keys k WHERE k.group_id = g.id)
    AND NOT EXISTS (SELECT 1 FROM usage_logs u WHERE u.group_id = g.id)
    AND NOT EXISTS (SELECT 1 FROM user_subscriptions s WHERE s.group_id = g.id)
    AND NOT EXISTS (SELECT 1 FROM subscription_plans p WHERE p.group_id = g.id)
    AND NOT EXISTS (SELECT 1 FROM redeem_codes r WHERE r.group_id = g.id);

-- 历史设置采用文本存储；跳过损坏的 JSON，不影响其他配置或阻断升级。
DO $$
DECLARE
    entry RECORD;
    quotas JSONB;
BEGIN
    FOR entry IN SELECT key, value FROM settings
        WHERE (key = 'default_platform_quotas' OR key ~ '^auth_source_default_.+_platform_quotas$')
            AND value LIKE '%openai_bps%' FOR UPDATE
    LOOP
        BEGIN
            quotas := entry.value::jsonb;
        EXCEPTION WHEN invalid_text_representation THEN CONTINUE;
        END;
        IF jsonb_typeof(quotas) = 'object' AND quotas ? 'openai_bps' THEN
            UPDATE settings SET value = (quotas - 'openai_bps')::text, updated_at = now() WHERE key = entry.key;
        END IF;
    END LOOP;
END $$;
