ALTER TABLE announcements
    ADD COLUMN IF NOT EXISTS source_lottery_id BIGINT REFERENCES workspace_lotteries(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_announcements_source_lottery
    ON announcements(source_lottery_id);
