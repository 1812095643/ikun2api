CREATE TABLE IF NOT EXISTS admin_ai_assistant_coordinator (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    store_id UUID NOT NULL
);
