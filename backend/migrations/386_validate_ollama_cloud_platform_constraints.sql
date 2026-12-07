-- Validate the widening checks after their metadata-only replacement commits.
-- PostgreSQL uses SHARE UPDATE EXCLUSIVE here, allowing ordinary reads/writes.
ALTER TABLE channel_monitors VALIDATE CONSTRAINT channel_monitors_provider_check;
ALTER TABLE channel_monitor_request_templates VALIDATE CONSTRAINT channel_monitor_request_templates_provider_check;
ALTER TABLE user_platform_quotas VALIDATE CONSTRAINT user_platform_quotas_platform_check;
ALTER TABLE composite_model_routes VALIDATE CONSTRAINT composite_model_routes_target_platform_check;
