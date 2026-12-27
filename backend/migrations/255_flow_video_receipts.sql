-- Store the validated upstream delivery and the original quote before billing.
-- Envelopes contain no prompts, input images, API credentials or video bytes.
CREATE TABLE IF NOT EXISTS flow_video_receipts (
    task_id TEXT PRIMARY KEY,
    group_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('processing', 'settling', 'completed', 'failed')),
    envelope TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS flow_video_receipts_expiry ON flow_video_receipts (expires_at);
