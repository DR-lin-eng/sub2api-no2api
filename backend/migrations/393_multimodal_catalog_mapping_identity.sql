-- Media model mappings change public aliases while the upstream catalog keeps
-- the original provider IDs. Preserve that catalog when only a multimodal
-- mapping changes. Other upstream identity changes still clear the snapshot.
CREATE OR REPLACE FUNCTION preserve_account_model_metadata()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    previous_snapshot jsonb := OLD.extra -> 'upstream_model_metadata';
    incoming_snapshot jsonb := NEW.extra -> 'upstream_model_metadata';
    preserve_previous boolean := false;
BEGIN
    -- A capability snapshot belongs to an exact upstream account identity.
    IF NEW.platform IS DISTINCT FROM OLD.platform
        OR NEW.type IS DISTINCT FROM OLD.type
        OR (CASE WHEN OLD.platform = 'multimodal' AND NEW.platform = 'multimodal'
            THEN (NEW.credentials - 'model_mapping') IS DISTINCT FROM (OLD.credentials - 'model_mapping')
            ELSE NEW.credentials IS DISTINCT FROM OLD.credentials END)
        OR NEW.proxy_id IS DISTINCT FROM OLD.proxy_id THEN
        NEW.extra := COALESCE(NEW.extra, '{}'::jsonb) - 'upstream_model_metadata';
        RETURN NEW;
    END IF;

    IF incoming_snapshot IS NOT DISTINCT FROM previous_snapshot THEN
        RETURN NEW;
    END IF;
    IF incoming_snapshot IS NULL OR incoming_snapshot = 'null'::jsonb THEN
        preserve_previous := true;
    ELSIF previous_snapshot ->> 'version' IS DISTINCT FROM '1' THEN
        -- This version must not overwrite a future owner's opaque snapshot.
        preserve_previous := incoming_snapshot ->> 'version' = '1';
    ELSIF incoming_snapshot ->> 'version' = '1'
        AND jsonb_typeof(previous_snapshot -> 'generation') = 'number' THEN
        IF jsonb_typeof(incoming_snapshot -> 'generation') = 'number' THEN
            preserve_previous := (incoming_snapshot ->> 'generation')::numeric
                <= (previous_snapshot ->> 'generation')::numeric;
        ELSE
            preserve_previous := true;
        END IF;
    END IF;

    IF preserve_previous THEN
        NEW.extra := COALESCE(NEW.extra, '{}'::jsonb)
            || jsonb_build_object('upstream_model_metadata', previous_snapshot);
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS accounts_preserve_model_metadata ON accounts;
CREATE TRIGGER accounts_preserve_model_metadata
BEFORE UPDATE OF extra, credentials, platform, type, proxy_id ON accounts
FOR EACH ROW
WHEN (OLD.extra ? 'upstream_model_metadata')
EXECUTE FUNCTION preserve_account_model_metadata();
