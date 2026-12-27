-- Opaque, one-time Telegram deep-link challenges. The token is random and
-- stored only as SHA-256; a /start payload can never expose or choose a phone.
CREATE TABLE telegram_link_challenges (
    token_hash  char(64) PRIMARY KEY,
    phone_hash  char(64) NOT NULL,
    chat_id     bigint,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX telegram_link_challenges_phone_active_idx
    ON telegram_link_challenges (phone_hash, expires_at)
    WHERE consumed_at IS NULL;
