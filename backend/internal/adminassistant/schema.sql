CREATE TABLE IF NOT EXISTS conversations (
    id TEXT PRIMARY KEY, owner INTEGER NOT NULL, title TEXT NOT NULL,
    seq INTEGER NOT NULL DEFAULT 0, updated INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS conversations_owner ON conversations(owner, updated DESC);
CREATE INDEX IF NOT EXISTS conversations_retention ON conversations(updated);

CREATE TABLE IF NOT EXISTS agent_settings (
    owner INTEGER NOT NULL, agent TEXT NOT NULL, revision INTEGER NOT NULL, config TEXT NOT NULL,
    PRIMARY KEY(owner, agent)
);
CREATE TABLE IF NOT EXISTS memories (
    owner INTEGER NOT NULL, scope TEXT NOT NULL, content TEXT NOT NULL, updated INTEGER NOT NULL,
    PRIMARY KEY(owner, scope)
);
CREATE TRIGGER IF NOT EXISTS remove_conversation_memory AFTER DELETE ON conversations
BEGIN
    DELETE FROM memories WHERE owner=OLD.owner AND scope=OLD.id;
END;

CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY, conversation TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    request_id TEXT NOT NULL, allow_handoff INTEGER NOT NULL, created INTEGER NOT NULL,
    fingerprint BLOB NOT NULL, active_since INTEGER NOT NULL DEFAULT 0, elapsed INTEGER NOT NULL DEFAULT 0,
    UNIQUE(conversation, request_id)
);
CREATE INDEX IF NOT EXISTS tasks_recent ON tasks(conversation, created DESC);

CREATE TABLE IF NOT EXISTS runs (
    task TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    agent TEXT NOT NULL CHECK(agent IN ('meijiaoyang','zhengxiatou')),
    state TEXT NOT NULL CHECK(state IN ('queued','running','waiting_input','paused_auth','completed','stopped','failed','review_required')),
    phase TEXT NOT NULL DEFAULT '', question TEXT NOT NULL DEFAULT '', draft TEXT NOT NULL DEFAULT '',
    detail TEXT NOT NULL DEFAULT '', updated INTEGER NOT NULL, enqueued INTEGER NOT NULL,
    session_id TEXT NOT NULL, token_version INTEGER NOT NULL, session_exp INTEGER NOT NULL,
    revision INTEGER NOT NULL, config TEXT NOT NULL, generation INTEGER NOT NULL DEFAULT 0,
    lease_until INTEGER NOT NULL DEFAULT 0, deadline INTEGER NOT NULL DEFAULT 0,
    starts INTEGER NOT NULL DEFAULT 0, steps INTEGER NOT NULL DEFAULT 0,
    rounds INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY(task, agent)
);
CREATE UNIQUE INDEX IF NOT EXISTS runs_unique_slot ON runs(agent) WHERE state='running';
CREATE INDEX IF NOT EXISTS runs_queue ON runs(agent, enqueued) WHERE state='queued';
CREATE INDEX IF NOT EXISTS runs_open ON runs(state, updated) WHERE state IN ('queued','running','waiting_input','paused_auth');

-- 每项任务最多一次加款。用户和金额在提问时固定，入账方式只能由本人在站内补充。
CREATE TABLE IF NOT EXISTS credit_requests (
    task TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
    agent TEXT NOT NULL, user_id INTEGER NOT NULL, amount TEXT NOT NULL, identity_hash TEXT NOT NULL,
    method TEXT NOT NULL DEFAULT '', approval TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS messages (
    pos INTEGER PRIMARY KEY AUTOINCREMENT,
    conversation TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    task TEXT NOT NULL, agent TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, created INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS messages_recent ON messages(conversation, pos DESC);
CREATE INDEX IF NOT EXISTS messages_task ON messages(task, pos DESC);

CREATE TABLE IF NOT EXISTS tool_receipts (
    task TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    invocation TEXT NOT NULL UNIQUE, created INTEGER NOT NULL,
    receipt TEXT NOT NULL CHECK(length(CAST(receipt AS BLOB)) <= 65536)
);
CREATE INDEX IF NOT EXISTS receipts_task ON tool_receipts(task, created);

-- 过程与事件流使用同一序号；回执仅保留引用，重连不依赖短期事件窗口。
CREATE TABLE IF NOT EXISTS task_steps (
    task TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL, agent TEXT NOT NULL, kind TEXT NOT NULL,
    text TEXT NOT NULL, invocation TEXT, created INTEGER NOT NULL,
    PRIMARY KEY(task, seq)
);

CREATE TABLE IF NOT EXISTS events (
    conversation TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL, kind TEXT NOT NULL, data TEXT NOT NULL,
    PRIMARY KEY(conversation, seq)
);

CREATE TABLE IF NOT EXISTS token_budgets (
    owner INTEGER NOT NULL, agent TEXT NOT NULL, day TEXT NOT NULL, reserved INTEGER NOT NULL,
    PRIMARY KEY(owner, agent, day)
);
CREATE INDEX IF NOT EXISTS token_budgets_retention ON token_budgets(day);
CREATE TABLE IF NOT EXISTS ticket_jobs (
    ticket INTEGER PRIMARY KEY, source INTEGER NOT NULL, id TEXT NOT NULL UNIQUE,
    agent TEXT NOT NULL, owner INTEGER NOT NULL, config_rev INTEGER NOT NULL, seat_rev INTEGER NOT NULL,
    ticket_rev INTEGER NOT NULL, allow_auto INTEGER NOT NULL, state TEXT NOT NULL,
    result TEXT NOT NULL DEFAULT '', updated INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS ticket_jobs_queue ON ticket_jobs(state, updated);
UPDATE ticket_jobs SET state='manual', result='服务已重启，请核对后重新生成' WHERE state IN ('working','queued','sending');
CREATE TABLE IF NOT EXISTS controls (
    agent TEXT PRIMARY KEY, paused INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS identity (singleton INTEGER PRIMARY KEY CHECK(singleton=1), store_id TEXT NOT NULL);
INSERT OR IGNORE INTO controls VALUES ('all', 0), ('meijiaoyang', 0), ('zhengxiatou', 0);
INSERT OR IGNORE INTO controls VALUES ('reports',0);
CREATE TABLE IF NOT EXISTS report_cards (
 task TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
 incident TEXT NOT NULL, revision INTEGER NOT NULL, account INTEGER NOT NULL,
 agent TEXT NOT NULL, name TEXT NOT NULL, avatar TEXT NOT NULL, state TEXT NOT NULL,
 detail TEXT NOT NULL, updated INTEGER NOT NULL, UNIQUE(incident,revision)
);
CREATE INDEX IF NOT EXISTS report_cards_running ON report_cards(agent) WHERE state='running';
UPDATE report_cards SET state='failed',detail='服务重启，汇报已中断' WHERE state='running';
CREATE TABLE IF NOT EXISTS report_cutoffs (scope TEXT PRIMARY KEY, changed INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS assistant_switch (singleton INTEGER PRIMARY KEY CHECK(singleton=1),enabled INTEGER NOT NULL);
INSERT OR IGNORE INTO assistant_switch VALUES(1,0);
CREATE TABLE IF NOT EXISTS runtime_limits (
    singleton INTEGER PRIMARY KEY CHECK(singleton=1),
    slots INTEGER NOT NULL CHECK(slots BETWEEN 1 AND 2),
    retention_days INTEGER NOT NULL CHECK(retention_days BETWEEN 1 AND 90)
);
CREATE TABLE IF NOT EXISTS avatars (
 id TEXT PRIMARY KEY,owner INTEGER NOT NULL,image BLOB NOT NULL,created INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS avatars_owner ON avatars(owner,created);
CREATE TABLE IF NOT EXISTS im_bindings (
 id TEXT PRIMARY KEY, owner INTEGER NOT NULL, channel TEXT NOT NULL, stamp TEXT NOT NULL, platform TEXT NOT NULL,
 room TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE, session_id TEXT NOT NULL, token_version INTEGER NOT NULL,
 expires INTEGER NOT NULL, options TEXT NOT NULL, sender TEXT NOT NULL DEFAULT '', chat TEXT NOT NULL DEFAULT '',
 challenge TEXT NOT NULL, proof TEXT NOT NULL DEFAULT '', deadline INTEGER NOT NULL, attempts INTEGER NOT NULL DEFAULT 0,
 active INTEGER NOT NULL DEFAULT 0, created INTEGER NOT NULL, UNIQUE(owner,channel)
);
CREATE UNIQUE INDEX IF NOT EXISTS im_identity ON im_bindings(channel,sender) WHERE sender<>'';
CREATE TABLE IF NOT EXISTS im_origins (
 task TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE, binding TEXT NOT NULL, platform TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS im_origin_binding ON im_origins(binding);
CREATE TABLE IF NOT EXISTS im_feishu_groups (
 binding TEXT PRIMARY KEY REFERENCES im_bindings(id) ON DELETE CASCADE,
 chat_hash TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS im_feishu_replies (
 task TEXT PRIMARY KEY REFERENCES im_origins(task) ON DELETE CASCADE,
 binding TEXT NOT NULL REFERENCES im_feishu_groups(binding) ON DELETE CASCADE,
 message_id TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS im_inbox (
 event_id TEXT PRIMARY KEY, binding TEXT NOT NULL, received INTEGER NOT NULL, state TEXT NOT NULL, body TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS im_received ON im_inbox(received);
CREATE INDEX IF NOT EXISTS im_ready ON im_inbox(received) WHERE state='pending';
CREATE TABLE IF NOT EXISTS im_outbox (
 binding TEXT NOT NULL, task TEXT NOT NULL, agent TEXT NOT NULL, stage TEXT NOT NULL, updated INTEGER NOT NULL,
 state TEXT NOT NULL, due INTEGER NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, message TEXT NOT NULL DEFAULT '',
 approval TEXT NOT NULL DEFAULT '', action TEXT NOT NULL DEFAULT '', PRIMARY KEY(binding,task,agent)
);
CREATE INDEX IF NOT EXISTS im_due ON im_outbox(due) WHERE state='pending';
CREATE INDEX IF NOT EXISTS im_action ON im_outbox(action) WHERE action<>'';
CREATE TRIGGER IF NOT EXISTS im_revoke AFTER DELETE ON im_bindings BEGIN
 UPDATE im_inbox SET state='revoked',body='' WHERE binding=OLD.id AND state IN ('pending','working');
 DELETE FROM im_outbox WHERE binding=OLD.id;
END;
UPDATE im_outbox SET state='uncertain',action='' WHERE state='sending';
UPDATE im_inbox SET state='interrupted',body='' WHERE state='working';

CREATE TABLE IF NOT EXISTS reviews (
 task TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,agent TEXT NOT NULL,approval TEXT NOT NULL UNIQUE,
 card TEXT NOT NULL,expires INTEGER NOT NULL,PRIMARY KEY(task,agent)
);
