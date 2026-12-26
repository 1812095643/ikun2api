-- 245、247 重新加入了 242 移除的旧枚举。平台统一由应用清单校验，避免拒绝千问等新平台。
ALTER TABLE user_platform_quotas DROP CONSTRAINT IF EXISTS user_platform_quotas_platform_check;
ALTER TABLE composite_model_routes DROP CONSTRAINT IF EXISTS composite_model_routes_target_platform_check;
