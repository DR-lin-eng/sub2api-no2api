-- A provider team can serve unrelated gateway users. Never expose its
-- account-wide voice collection. Keep only caller-owned metadata and routing.
CREATE TABLE IF NOT EXISTS grok_voice_owners (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    voice_id VARCHAR(128) NOT NULL,
    metadata JSONB NOT NULL,
    PRIMARY KEY (user_id, api_key_id, group_id, voice_id),
    UNIQUE (account_id, voice_id)
);
