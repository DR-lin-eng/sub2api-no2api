-- Per-user public group restriction (upstream #6303). When enabled, the public
-- (non-exclusive) groups a user may bind and call are narrowed to the ones listed
-- in user_allowed_groups. The constant default is metadata-only on PostgreSQL 11+,
-- so the column is added without rewriting users, and every existing user stays
-- unrestricted after upgrade.
ALTER TABLE users ADD COLUMN IF NOT EXISTS restrict_public_groups BOOLEAN NOT NULL DEFAULT false;
