-- Widen local quota and route constraints; retain every previously supported platform.
-- NOT VALID avoids scanning the quota table under ACCESS EXCLUSIVE. Migration
-- 386 validates separately with a lock compatible with ordinary reads/writes.
ALTER TABLE user_platform_quotas DROP CONSTRAINT IF EXISTS user_platform_quotas_platform_check;
ALTER TABLE user_platform_quotas ADD CONSTRAINT user_platform_quotas_platform_check
    CHECK (platform IN ('anthropic', 'openai', 'gemini', 'antigravity', 'grok',
        'kimi', 'zhipu', 'deepseek', 'minimax', 'opencode_go', 'typesafe',
        'multimodal', 'command_code', 'cline', 'ollama_cloud')) NOT VALID;
ALTER TABLE composite_model_routes DROP CONSTRAINT IF EXISTS composite_model_routes_target_platform_check;
ALTER TABLE composite_model_routes ADD CONSTRAINT composite_model_routes_target_platform_check
    CHECK (target_platform IN ('anthropic', 'openai', 'gemini', 'antigravity', 'grok',
        'kimi', 'zhipu', 'deepseek', 'minimax', 'opencode_go', 'typesafe',
        'multimodal', 'command_code', 'cline', 'ollama_cloud')) NOT VALID;
