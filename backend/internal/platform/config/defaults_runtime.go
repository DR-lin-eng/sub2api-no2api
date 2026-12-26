package config

import "github.com/spf13/viper"

func setRuntimeDefaults() {
	viper.SetDefault("payment_late_success_recovery_enabled", false)
	viper.SetDefault("ipv6_egress.enabled", false)
	viper.SetDefault("ipv6_egress.allocation_secret", "")
	viper.SetDefault("ipv6_egress.freebind", true)
	viper.SetDefault("ipv6_egress.reconcile_interval_seconds", 60)
	viper.SetDefault("ipv6_egress.probe_url", "https://api64.ipify.org")
	viper.SetDefault("ipv6_egress.probe_timeout_seconds", 10)
	viper.SetDefault("ipv6_egress.control_enabled", false)
	viper.SetDefault("ipv6_egress.control_dir", "/app/data/ipv6-egress-control")
	viper.SetDefault("ipv6_egress.control_agent_stale_seconds", 15)
	viper.SetDefault("run_mode", RunModeStandard)
	viper.SetDefault("simple_mode.auto_create_default_groups", true)
	viper.SetDefault("simple_mode.group_isolation", false)
	viper.SetDefault("simple_mode.key_rate_limit_enabled", false)

	// Deployment. API and frontend remain enabled on every node; this only
	// controls cluster identity and scheduled worker candidacy.
	viper.SetDefault("deployment.mode", DeploymentModeStandalone)
	viper.SetDefault("deployment.node_id", "")
	viper.SetDefault("deployment.node_id_file", "")
	viper.SetDefault("deployment.node_name", "")
	viper.SetDefault("deployment.worker_enabled", WorkerModeAuto)
	viper.SetDefault("deployment.heartbeat_interval_seconds", 30)
	viper.SetDefault("deployment.stale_after_seconds", 90)
	viper.SetDefault("deployment.task_lease_seconds", 60)
	viper.SetDefault("deployment.rollout_poll_seconds", 5)
	viper.SetDefault("deployment.rollout_drain_grace_seconds", 10)
	viper.SetDefault("deployment.rollout_drain_timeout_seconds", 900)
	viper.SetDefault("deployment.rollout_verify_heartbeats", 2)

	// Server
	viper.SetDefault("server.graceful_reload_enabled", false)
	viper.SetDefault("server.shutdown_drain_seconds", 0)
	viper.SetDefault("server.shutdown_timeout_seconds", 5)
	viper.SetDefault("server.graceful_reload_timeout_seconds", 600)
	viper.SetDefault("gateway.scheduling.skip_startup_slot_cleanup", false)
	viper.SetDefault("server.host", "0.0.0.0")
	viper.SetDefault("server.port", 8080)
	viper.SetDefault("server.mode", "release")
	viper.SetDefault("server.enable_server_timing", false)
	viper.SetDefault("server.frontend_url", "")
	viper.SetDefault("server.frontend_url_allowlist", []string{})
	viper.SetDefault("server.frontend_asset_origins", []string{})
	viper.SetDefault("server.local_asset_kib_per_second", 0)
	viper.SetDefault("server.local_asset_max_inflight", 0)
	viper.SetDefault("server.read_header_timeout", 10) // 10秒读取请求头
	viper.SetDefault("server.max_header_bytes", 64*1024)
	viper.SetDefault("server.idle_timeout", 120) // 120秒空闲超时
	viper.SetDefault("server.max_request_body_size", int64(256*1024*1024))
	// H2C 默认配置
	viper.SetDefault("server.h2c.enabled", false)
	viper.SetDefault("server.h2c.max_concurrent_streams", uint32(50))      // 50 个并发流
	viper.SetDefault("server.h2c.idle_timeout", 75)                        // 75 秒
	viper.SetDefault("server.h2c.max_read_frame_size", 1<<20)              // 1MB（够用）
	viper.SetDefault("server.h2c.max_upload_buffer_per_connection", 2<<20) // 2MB
	viper.SetDefault("server.h2c.max_upload_buffer_per_stream", 512<<10)   // 512KB

	// Log
	viper.SetDefault("log.level", "info")
	viper.SetDefault("log.format", "console")
	viper.SetDefault("log.service_name", "sub2api")
	viper.SetDefault("log.env", "production")
	viper.SetDefault("log.caller", true)
	viper.SetDefault("log.stacktrace_level", "error")
	viper.SetDefault("log.output.to_stdout", true)
	viper.SetDefault("log.output.to_file", true)
	viper.SetDefault("log.output.file_path", "")
	viper.SetDefault("log.rotation.max_size_mb", 100)
	viper.SetDefault("log.rotation.max_backups", 10)
	viper.SetDefault("log.rotation.max_age_days", 7)
	viper.SetDefault("log.rotation.compress", true)
	viper.SetDefault("log.rotation.local_time", true)
	viper.SetDefault("log.sampling.enabled", false)
	viper.SetDefault("log.sampling.initial", 100)
	viper.SetDefault("log.sampling.thereafter", 100)

	// CORS
	viper.SetDefault("cors.allowed_origins", []string{})
	viper.SetDefault("cors.allow_credentials", true)

	// Security
	viper.SetDefault("security.rasp.mode", "audit")
	viper.SetDefault("security.url_allowlist.enabled", false)
	viper.SetDefault("security.url_allowlist.upstream_hosts", []string{
		"api.openai.com",
		"api.anthropic.com",
		"api.kimi.com",
		"api.kimi.ai",
		"api.moonshot.ai",
		"api.moonshot.cn",
		"open.bigmodel.cn",
		"api.minimaxi.com",
		"api.minimax.cn",
		"generativelanguage.googleapis.com",
		"cloudcode-pa.googleapis.com",
		"*.openai.azure.com",
	})
	viper.SetDefault("security.url_allowlist.pricing_hosts", []string{
		"raw.githubusercontent.com",
	})
	viper.SetDefault("security.url_allowlist.crs_hosts", []string{})
	viper.SetDefault("security.url_allowlist.allow_private_hosts", false)
	viper.SetDefault("security.url_allowlist.allow_insecure_http", false)
	viper.SetDefault("security.response_headers.enabled", true)
	viper.SetDefault("security.response_headers.additional_allowed", []string{})
	viper.SetDefault("security.response_headers.force_remove", []string{})
	viper.SetDefault("security.csp.enabled", true)
	viper.SetDefault("security.csp.policy", DefaultCSPPolicy)
	viper.SetDefault("security.proxy_probe.insecure_skip_verify", false)
	viper.SetDefault("security.proxy_probe.urls", []ProbeURLConfig{})
	viper.SetDefault("security.trust_forwarded_ip_for_api_key_acl", false)

	// Security - disable direct fallback on proxy error
	viper.SetDefault("security.proxy_fallback.allow_direct_on_error", false)
}
