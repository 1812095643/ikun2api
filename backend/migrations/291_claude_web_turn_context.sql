-- 老轮次继续使用所属会话的上下文，新分支单独保存模型和系统提示的指纹。
ALTER TABLE claude_web_turns ADD COLUMN IF NOT EXISTS context_hash VARCHAR(64) NOT NULL DEFAULT '';
