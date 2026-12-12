-- Reuse the durable outbox for changes to a user's group pricing. A change
-- may affect a secondary binding even when api_keys.group_id is unchanged.
CREATE OR REPLACE FUNCTION enqueue_user_rate_auth_invalidation()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    uid BIGINT;
    gid BIGINT;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.rate_multiplier IS NOT DISTINCT FROM NEW.rate_multiplier THEN
        RETURN NULL;
    ELSIF TG_OP = 'DELETE' THEN
        IF OLD.rate_multiplier IS NULL THEN RETURN NULL; END IF;
        uid := OLD.user_id;
        gid := OLD.group_id;
    ELSE
        IF TG_OP = 'INSERT' AND NEW.rate_multiplier IS NULL THEN RETURN NULL; END IF;
        uid := NEW.user_id;
        gid := NEW.group_id;
    END IF;
    -- One marker per modifying transaction, including users without keys.
    IF current_setting('sub2api.rate_invalidation', true) IS DISTINCT FROM 'sent' THEN
        INSERT INTO auth_cache_invalidation_outbox (cache_key)
        VALUES (encode(sha256(convert_to('billing:rates:invalidate', 'UTF8')), 'hex'));
        PERFORM set_config('sub2api.rate_invalidation', 'sent', true);
    END IF;
    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys k
    WHERE k.user_id = uid AND k.deleted_at IS NULL AND k.key <> ''
      AND (k.group_id = gid OR k.group_bindings @> jsonb_build_array(jsonb_build_object('group_id', gid)));
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_user_rate_auth_invalidation ON user_group_rate_multipliers;
CREATE TRIGGER trg_user_rate_auth_invalidation
AFTER INSERT OR UPDATE OF rate_multiplier OR DELETE ON user_group_rate_multipliers
FOR EACH ROW EXECUTE FUNCTION enqueue_user_rate_auth_invalidation();

-- Extend migration 199 to ordered secondary bindings and media rates.
CREATE OR REPLACE FUNCTION enqueue_group_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_group_id BIGINT;
BEGIN
    target_group_id := OLD.id;
    IF TG_OP = 'UPDATE'
       AND OLD.status IS NOT DISTINCT FROM NEW.status
       AND OLD.is_exclusive IS NOT DISTINCT FROM NEW.is_exclusive
       AND OLD.allow_image_generation IS NOT DISTINCT FROM NEW.allow_image_generation
       AND OLD.platform IS NOT DISTINCT FROM NEW.platform
       AND OLD.subscription_type IS NOT DISTINCT FROM NEW.subscription_type
       AND OLD.rate_multiplier IS NOT DISTINCT FROM NEW.rate_multiplier
       AND OLD.image_rate_independent IS NOT DISTINCT FROM NEW.image_rate_independent
       AND OLD.image_rate_multiplier IS NOT DISTINCT FROM NEW.image_rate_multiplier
       AND OLD.video_rate_independent IS NOT DISTINCT FROM NEW.video_rate_independent
       AND OLD.video_rate_multiplier IS NOT DISTINCT FROM NEW.video_rate_multiplier
       AND OLD.peak_rate_enabled IS NOT DISTINCT FROM NEW.peak_rate_enabled
       AND OLD.peak_start IS NOT DISTINCT FROM NEW.peak_start
       AND OLD.peak_end IS NOT DISTINCT FROM NEW.peak_end
       AND OLD.peak_rate_multiplier IS NOT DISTINCT FROM NEW.peak_rate_multiplier
       AND OLD.profit_control_enabled IS NOT DISTINCT FROM NEW.profit_control_enabled
       AND OLD.profit_min_margin IS NOT DISTINCT FROM NEW.profit_min_margin
       AND OLD.profit_safety_buffer IS NOT DISTINCT FROM NEW.profit_safety_buffer
       AND OLD.deleted_at IS NOT DISTINCT FROM NEW.deleted_at THEN
        RETURN NEW;
    END IF;

    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE (k.group_id = target_group_id
           OR k.group_bindings @> jsonb_build_array(jsonb_build_object('group_id', target_group_id)))
      AND k.deleted_at IS NULL
      AND k.key <> '';
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
