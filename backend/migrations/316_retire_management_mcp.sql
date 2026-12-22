-- 管理 MCP 退役。保留历史记录，旧版本回退时也不能重新使用已签发的授权。
UPDATE mcp_oauth_grants SET revoked_at=NOW() WHERE revoked_at IS NULL;
UPDATE mcp_oauth_codes SET consumed_at=NOW() WHERE consumed_at IS NULL;
