-- 覆盖模型广场 6 小时被动健康度聚合的时间窗口扫描，避免大表回表
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_usage_logs_plaza_health_created
    ON usage_logs (created_at DESC)
    INCLUDE (group_id, requested_model, model, first_token_ms, duration_ms, output_tokens, image_count, video_count, actual_cost)
    WHERE group_id IS NOT NULL AND actual_cost > 0;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_plaza_health_created
    ON ops_error_logs (created_at DESC)
    INCLUDE (group_id, requested_model, model, status_code)
    WHERE group_id IS NOT NULL
      AND is_business_limited = FALSE
      AND is_count_tokens = FALSE
      AND (status_code >= 500 OR status_code IN (408, 429));
