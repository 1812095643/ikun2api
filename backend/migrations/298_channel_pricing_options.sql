SET LOCAL lock_timeout = '5s';

ALTER TABLE channel_model_pricing ADD COLUMN IF NOT EXISTS pricing_options JSONB;
