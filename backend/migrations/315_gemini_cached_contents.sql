-- Gemini explicit context caching: binds a gateway cachedContents ID to its
-- owner (API key/user/group) and the upstream account holding the cache.
-- New table only; existing tables are not rewritten.
CREATE TABLE IF NOT EXISTS gemini_cached_contents (
    id                BIGSERIAL PRIMARY KEY,
    public_id         VARCHAR(64)  NOT NULL,
    user_id           BIGINT       NOT NULL,
    api_key_id        BIGINT       NOT NULL,
    group_id          BIGINT       NOT NULL DEFAULT 0,
    account_id        BIGINT       NOT NULL,
    upstream_name     TEXT         NOT NULL,
    model             VARCHAR(255) NOT NULL,
    upstream_model    VARCHAR(255) NOT NULL DEFAULT '',
    display_name      VARCHAR(512) NOT NULL DEFAULT '',
    total_token_count BIGINT       NOT NULL DEFAULT 0,
    expire_time       TIMESTAMPTZ  NOT NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    deleted_at        TIMESTAMPTZ  NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_gemini_cached_contents_public_id
    ON gemini_cached_contents (public_id);

CREATE INDEX IF NOT EXISTS idx_gemini_cached_contents_api_key_active
    ON gemini_cached_contents (api_key_id, id DESC)
    WHERE deleted_at IS NULL;
