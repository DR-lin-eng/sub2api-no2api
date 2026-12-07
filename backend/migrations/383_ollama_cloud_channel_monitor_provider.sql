-- 把 Ollama Cloud 加入渠道监控 provider 白名单（channel_monitors /
-- channel_monitor_request_templates 的 provider CHECK）。
--
-- 本迁移仅处理渠道监控；330 重建的配额与组合路由平台约束由迁移 385 扩展。
-- 渠道监控 provider 表示已实现的探测能力，仍由数据库约束维护：
-- 保留 253_add_multimodal_platform.sql 的全部 provider，另并入新平台。
--
-- 守卫以 pg_get_constraintdef 探测：约束已含 ollama_cloud 时整段跳过，保证可重入。
-- 新约束是旧约束的超集。先 NOT VALID 快速替换，避免在 ACCESS EXCLUSIVE
-- 锁下扫描存量行；386 在独立事务中验证，期间允许普通读写。零 DML。

DO $$
DECLARE
    monitor_constraint_def TEXT;
    template_constraint_def TEXT;
BEGIN
    SELECT pg_get_constraintdef(c.oid)
      INTO monitor_constraint_def
      FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
     WHERE t.relname = 'channel_monitors'
       AND c.conname = 'channel_monitors_provider_check';

    IF monitor_constraint_def IS NULL OR position('ollama_cloud' IN monitor_constraint_def) = 0 THEN
        ALTER TABLE channel_monitors
            DROP CONSTRAINT IF EXISTS channel_monitors_provider_check;
        ALTER TABLE channel_monitors
            ADD CONSTRAINT channel_monitors_provider_check
            CHECK (provider IN ('openai', 'anthropic', 'gemini', 'grok',
                                'antigravity', 'kimi', 'zhipu', 'deepseek', 'minimax', 'opencode_go',
                                'multimodal', 'ollama_cloud')) NOT VALID;
    END IF;

    SELECT pg_get_constraintdef(c.oid)
      INTO template_constraint_def
      FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
     WHERE t.relname = 'channel_monitor_request_templates'
       AND c.conname = 'channel_monitor_request_templates_provider_check';

    IF template_constraint_def IS NULL OR position('ollama_cloud' IN template_constraint_def) = 0 THEN
        ALTER TABLE channel_monitor_request_templates
            DROP CONSTRAINT IF EXISTS channel_monitor_request_templates_provider_check;
        ALTER TABLE channel_monitor_request_templates
            ADD CONSTRAINT channel_monitor_request_templates_provider_check
            CHECK (provider IN ('openai', 'anthropic', 'gemini', 'grok',
                                'antigravity', 'kimi', 'zhipu', 'deepseek', 'minimax', 'opencode_go',
                                'multimodal', 'ollama_cloud')) NOT VALID;
    END IF;
END $$;
