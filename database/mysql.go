package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type mysqlColumnDefinition struct {
	table string
	name  string
	def   string
}

const (
	mysql56AccountNoteDefinition         = "TEXT NULL"
	mysql56ClientUserAgentDefinition     = "TEXT NULL"
	mysql56UpstreamUserAgentDefinition   = "TEXT NULL"
	mysql56UserAgentOverriddenDefinition = "TINYINT(1) DEFAULT 0"
)

var mysql56SystemSettingsColumns = []mysqlColumnDefinition{
	// 2026-12-14 coder(lq): MySQL 5.6 rejects TEXT defaults; settings readers supply the JSON fallbacks.
	{table: "system_settings", name: "claude_oauth_keepalive_enabled", def: "TINYINT(1) NOT NULL DEFAULT 0"},
	{table: "system_settings", name: "codex_plan_model_allowlists", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_model_auto_sync_mode", def: "VARCHAR(16) NOT NULL DEFAULT 'off'"},
	{table: "system_settings", name: "upstream_header_overrides", def: "TEXT NULL"},
	{table: "system_settings", name: "persistent_settings", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_ws_fallback", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_images_native_enabled", def: "TINYINT(1) NOT NULL DEFAULT 0"},
	{table: "system_settings", name: "disable_chat_completions", def: "TINYINT(1) NOT NULL DEFAULT 0"},
	{table: "system_settings", name: "auto_reset_credits_on_5h_exhaustion_enabled", def: "TINYINT(1) NOT NULL DEFAULT 0"},
	// 2026-11-23 coder(lq): Keep upstream settings available on fresh and upgraded MySQL 5.6/8.0 schemas; JSON defaults stay in Go.
	{table: "system_settings", name: "kiro_config", def: "TEXT NULL"},
	{table: "system_settings", name: "background_quiet_hours", def: "TEXT NULL"},
	{table: "system_settings", name: "output_guard_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "output_guard_max_tool_argument_bytes", def: "BIGINT NOT NULL DEFAULT 262144"},
	{table: "system_settings", name: "output_guard_max_tool_argument_deltas", def: "INT NOT NULL DEFAULT 4096"},
	{table: "system_settings", name: "output_guard_max_channel_bytes", def: "BIGINT NOT NULL DEFAULT 2097152"},
	{table: "system_settings", name: "output_guard_max_request_bytes", def: "BIGINT NOT NULL DEFAULT 4194304"},
	{table: "system_settings", name: "output_guard_config_generation", def: "BIGINT NOT NULL DEFAULT 1"},

	// 2026-09-09 coder(lq): Use VARCHAR so MySQL 5.6 supports the empty deployment-default value.
	{table: "system_settings", name: "codex_images_main_model", def: "VARCHAR(128) DEFAULT ''"},
	// 2026-09-09 coder(lq): New upstream JSON settings use reader fallbacks instead of unsupported TEXT defaults.
	{table: "system_settings", name: "channel_test_config", def: "TEXT NULL"},
	{table: "system_settings", name: "antigravity_config", def: "TEXT NULL"},
	{table: "system_settings", name: "grok_config", def: "TEXT NULL"},
	{table: "system_settings", name: "claude_config", def: "TEXT NULL"},
	// 2026-09-03 coder(lq): Keep the Antigravity OAuth JSON setting available in existing MySQL 5.6 schemas.
	{table: "system_settings", name: "antigravity_oauth_config", def: "TEXT NULL"},
	{table: "system_settings", name: "payload_rules", def: "MEDIUMTEXT NULL"},
	{table: "system_settings", name: "prompt_filter_strict_terminal_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "prompt_filter_advanced_config", def: "MEDIUMTEXT NULL"},
	{table: "system_settings", name: "public_image_studio_page_enabled", def: "TINYINT(1) DEFAULT 1"},
	{table: "system_settings", name: "public_account_portal_page_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "model_pricing_overrides", def: "MEDIUMTEXT NULL"},
	{table: "system_settings", name: "model_pricing_sync_url", def: "TEXT NULL"},
	{table: "system_settings", name: "ignore_usage_limit_status", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "auto_reset_credits_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "auto_reset_credits_before_expiry_min", def: "INT DEFAULT 60"},
	{table: "system_settings", name: "codex_ws_size_router_enabled", def: "TINYINT(1) DEFAULT 1"},
	{table: "system_settings", name: "codex_ws_busy_acquire_max_wait_sec", def: "INT DEFAULT 30"},
	{table: "system_settings", name: "codex_ws_busy_overflow_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_ws_busy_patience_sec", def: "INT DEFAULT 2"},
	{table: "system_settings", name: "overflow_auto_compact_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "compact_via_responses_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "first_token_excludes_ws_acquire", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_preflight_sse_passthrough_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "utls_shutdown_timeout_minutes", def: "INT DEFAULT 30"},
	{table: "system_settings", name: "codex_fingerprint_default_mode", def: "VARCHAR(64) DEFAULT 'off'"},
	// 2026-09-03 coder(lq): Keep the Claude CLI sync marker available in existing MySQL 5.6 schemas.
	{table: "system_settings", name: "claude_synced_cli_version", def: "VARCHAR(64) DEFAULT ''"},
	{table: "system_settings", name: "response_cache_local_max_bytes", def: "BIGINT NOT NULL DEFAULT 67108864"},
	{table: "system_settings", name: "response_cache_local_max_entry_bytes", def: "BIGINT NOT NULL DEFAULT 8388608"},
	{table: "system_settings", name: "response_cache_reconstruct_max_bytes", def: "BIGINT NOT NULL DEFAULT 67108864"},
	// 2026-09-03 lq: Ensure the response cache write policy is added to existing MySQL 5.6 schemas before settings are read.
	{table: "system_settings", name: "response_cache_write_policy", def: "VARCHAR(20) NOT NULL DEFAULT 'always'"},
	{table: "system_settings", name: "response_cache_config_generation", def: "BIGINT NOT NULL DEFAULT 1"},
	{table: "system_settings", name: "continuous_retry_policy", def: "TEXT NULL"},
	{table: "system_settings", name: "session_slot_buffer_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "session_slot_buffer_seconds", def: "INT DEFAULT 10"},
	{table: "system_settings", name: "models_list_read_max_bytes", def: "BIGINT NOT NULL DEFAULT 8388608"},
	{table: "system_settings", name: "auto_activate_5h_window_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "session_affinity_spread", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "relay_model_cooldown_mode", def: "VARCHAR(20) NOT NULL DEFAULT 'off'"},
	{table: "system_settings", name: "relay_model_cooldown_seconds", def: "INT NOT NULL DEFAULT 2"},
	{table: "system_settings", name: "relay_model_cooldown_backoff_enabled", def: "TINYINT(1) NOT NULL DEFAULT 0"},
	{table: "system_settings", name: "oauth_model_cooldown_mode", def: "VARCHAR(20) NOT NULL DEFAULT 'adaptive'"},
	{table: "system_settings", name: "oauth_model_cooldown_seconds", def: "INT NOT NULL DEFAULT 300"},
	{table: "system_settings", name: "oauth_model_cooldown_backoff_enabled", def: "TINYINT(1) NOT NULL DEFAULT 1"},
	// 2026-10-26 coder(lq): 上游 v3.1.1 新增的不支持模型冷却时长，默认 1800s。
	{table: "system_settings", name: "oauth_unsupported_model_cooldown_seconds", def: "INT NOT NULL DEFAULT 1800"},
	{table: "system_settings", name: "codex_min_cli_version", def: "VARCHAR(32) DEFAULT '0.170.0'"},
	{table: "system_settings", name: "codex_ws_stateless_slots", def: "INT DEFAULT 8"},
	// 2026-10-10 coder(lq): Add the independent chat retention budget to both upgraded and fresh MySQL schemas.
	{table: "system_settings", name: "codex_ws_downstream_keepalive_slots", def: "INT DEFAULT 8"},
	{table: "system_settings", name: "github_token", def: "TEXT NULL"},
	{table: "system_settings", name: "github_proxy_url", def: "TEXT NULL"},
	// 2026-09-06 coder(lq): MySQL 5.6 cannot define defaults on TEXT columns; readers supply the empty JSON fallback.
	{table: "system_settings", name: "invite_guide_config", def: "TEXT NULL"},
	{table: "system_settings", name: "visible_channels_config", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_overload_pause_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_overload_threshold_percent", def: "INT DEFAULT 20"},
	{table: "system_settings", name: "codex_overload_pause_minutes", def: "INT DEFAULT 30"},
	{table: "system_settings", name: "codex_overload_window_minutes", def: "INT DEFAULT 5"},
	{table: "system_settings", name: "scheduler_engine", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_request_compression", def: "TINYINT(1) DEFAULT 1"},
	{table: "system_settings", name: "codex_telemetry_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_oauth_keepalive_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_telemetry_timing_debug", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_turn_state_template_cache_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_turn_state_account_mode", def: "VARCHAR(20) DEFAULT 'auto'"},
	{table: "system_settings", name: "show_upstream_model_mismatch", def: "TINYINT(1) DEFAULT 1"},
	{table: "system_settings", name: "codex_synced_desktop_mac_build", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_synced_desktop_windows_build", def: "TEXT NULL"},
	{table: "system_settings", name: "codex_synced_vscode_build", def: "TEXT NULL"},
	{table: "system_settings", name: "auto_reset_credits_on_exhaustion_enabled", def: "TINYINT(1) DEFAULT 0"},
	{table: "system_settings", name: "codex_unified_client_identity_enabled", def: "TINYINT(1) DEFAULT 0"},
}

var mysql56PromptFilterLogColumns = []mysqlColumnDefinition{
	{table: "prompt_filter_logs", name: "request_protocol", def: "VARCHAR(64) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "request_provider", def: "VARCHAR(64) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "audit_score", def: "INT DEFAULT 0"},
	{table: "prompt_filter_logs", name: "policy_profile", def: "VARCHAR(32) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "reason_code", def: "VARCHAR(100) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "primary_origin", def: "VARCHAR(50) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "strike_eligible", def: "TINYINT(1) DEFAULT 0"},
	{table: "prompt_filter_logs", name: "match_context", def: "TEXT NULL"},
	{table: "prompt_filter_logs", name: "reviewed", def: "TINYINT(1) DEFAULT 0"},
	{table: "prompt_filter_logs", name: "review_confidence", def: "DOUBLE NULL"},
	{table: "prompt_filter_logs", name: "review_threshold", def: "DOUBLE NULL"},
	{table: "prompt_filter_logs", name: "review_reason", def: "TEXT NULL"},
	{table: "prompt_filter_logs", name: "review_endpoint", def: "VARCHAR(512) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "review_request_mode", def: "VARCHAR(32) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "review_latency_ms", def: "BIGINT NULL"},
	{table: "prompt_filter_logs", name: "request_correlation_id", def: "VARCHAR(64) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "newapi_policy_status", def: "VARCHAR(32) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "newapi_platform", def: "VARCHAR(100) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "newapi_user_id", def: "VARCHAR(255) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "newapi_request_id", def: "VARCHAR(255) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "newapi_decision_id", def: "VARCHAR(64) DEFAULT ''"},
	{table: "prompt_filter_logs", name: "session_hash", def: "VARCHAR(64) DEFAULT ''"},
}

var mysql56AccountGroupColumns = []mysqlColumnDefinition{
	{table: "account_groups", name: "channel", def: "VARCHAR(16) NOT NULL DEFAULT 'codex'"},
}

// 2026-11-23 coder(lq): Portal reset identifiers are ASCII UUIDs/scopes; bounded binary keys fit MySQL 5.6's 767-byte index limit.
func keyUsageAccountMySQLDDL() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS key_usage_account_permissions (key_id BIGINT NOT NULL PRIMARY KEY, view_enabled TINYINT(1) NOT NULL DEFAULT 0, reset_enabled TINYINT(1) NOT NULL DEFAULT 0) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS key_usage_reset_attempts (request_id VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY, key_id BIGINT NOT NULL, account_id BIGINT NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS key_usage_reset_leases (scope VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY, owner VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL, expires_at BIGINT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS key_usage_reset_cooldowns (scope VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY, expires_at BIGINT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
	}
}

func (db *DB) migrateMySQL(ctx context.Context) error {
	statements := append(keyUsageAccountMySQLDDL(), []string{
		`CREATE TABLE IF NOT EXISTS accounts (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(255) DEFAULT '',
			platform VARCHAR(50) DEFAULT 'openai',
			type VARCHAR(50) DEFAULT 'oauth',
			credentials MEDIUMTEXT NOT NULL,
			credential_generation BIGINT NOT NULL DEFAULT 1,
			credential_family_id VARCHAR(255) CHARACTER SET ascii NOT NULL DEFAULT '',
			proxy_url VARCHAR(500) DEFAULT '',
			status VARCHAR(50) DEFAULT 'active',
			cooldown_reason VARCHAR(50) DEFAULT '',
			cooldown_until DATETIME NULL,
			score_bias_override INT NULL,
			base_concurrency_override INT NULL,
			skip_warm_tier TINYINT(1) DEFAULT 0,
			note ` + mysql56AccountNoteDefinition + `,
			error_message VARCHAR(2048) DEFAULT '',
			deleted_at DATETIME NULL,
			tags TEXT NULL,
			enabled TINYINT(1) DEFAULT 1,
			locked TINYINT(1) DEFAULT 0,
			credit_enabled TINYINT(1) DEFAULT 0,
			credit_skip_usage_window TINYINT(1) DEFAULT 0,
			image_quota_remaining INT NULL,
			image_quota_total INT NULL,
			today_used_count INT DEFAULT 0,
			image_quota_reset_at DATETIME NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS usage_logs (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			account_id BIGINT DEFAULT 0,
			credential_generation BIGINT NOT NULL DEFAULT 0,
			channel VARCHAR(16) DEFAULT '',
			client_ip VARCHAR(64) DEFAULT '',
			session_id VARCHAR(255) DEFAULT '',
			conversation_id VARCHAR(255) DEFAULT '',
			previous_response_id VARCHAR(255) DEFAULT '',
			request_text MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL,
			client_user_agent ` + mysql56ClientUserAgentDefinition + `,
			upstream_user_agent ` + mysql56UpstreamUserAgentDefinition + `,
			user_agent_overridden ` + mysql56UserAgentOverriddenDefinition + `,
			endpoint VARCHAR(100) DEFAULT '',
			model VARCHAR(100) DEFAULT '',
			prompt_tokens INT DEFAULT 0,
			completion_tokens INT DEFAULT 0,
			total_tokens INT DEFAULT 0,
			status_code INT DEFAULT 0,
			duration_ms INT DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			input_tokens INT DEFAULT 0,
			output_tokens INT DEFAULT 0,
			reasoning_tokens INT DEFAULT 0,
			first_token_ms INT DEFAULT 0,
			ws_acquire_ms INT DEFAULT 0,
			reasoning_effort VARCHAR(100) DEFAULT '',
			effective_model VARCHAR(100) DEFAULT '',
			inbound_endpoint VARCHAR(100) DEFAULT '',
			upstream_endpoint VARCHAR(100) DEFAULT '',
			stream TINYINT(1) DEFAULT 0,
			compact TINYINT(1) DEFAULT 0,
			has_compaction_history TINYINT(1) DEFAULT 0,
			ultra TINYINT(1) DEFAULT 0,
			via_websocket TINYINT(1) DEFAULT 0,
			daybreak_program VARCHAR(32) NOT NULL DEFAULT '',
			upstream_response_model VARCHAR(200) NULL,
			upstream_model_mismatch TINYINT(1) NULL,
			turn_state_overridden TINYINT(1) DEFAULT 0,
			turn_state_rewrite_note TEXT NULL,
			injected_turn_state TEXT NULL,
			upstream_turn_state TEXT NULL,
			video_seconds INT DEFAULT 0,
			cached_tokens INT DEFAULT 0,
			cache_write_5m_tokens INT DEFAULT 0,
			cache_write_1h_tokens INT DEFAULT 0,
			service_tier VARCHAR(100) DEFAULT '',
			requested_service_tier VARCHAR(100) DEFAULT '',
			actual_service_tier VARCHAR(100) DEFAULT '',
			billing_service_tier VARCHAR(100) DEFAULT '',
			api_key_id BIGINT DEFAULT 0,
			api_key_name VARCHAR(255) DEFAULT '',
			api_key_masked VARCHAR(64) DEFAULT '',
			image_count INT DEFAULT 0,
			image_width INT DEFAULT 0,
			image_height INT DEFAULT 0,
			image_bytes INT DEFAULT 0,
			image_input_tokens INT DEFAULT 0,
			image_output_tokens INT DEFAULT 0,
			cached_image_input_tokens INT DEFAULT 0,
			image_format VARCHAR(100) DEFAULT '',
			image_size VARCHAR(32) DEFAULT '',
			account_billed DOUBLE DEFAULT 0,
			user_billed DOUBLE DEFAULT 0,
			user_billing_mode VARCHAR(32) DEFAULT '',
			image_unit_price DOUBLE DEFAULT 0,
			billed_image_count INT DEFAULT 0,
			is_retry_attempt TINYINT(1) DEFAULT 0,
			attempt_index INT DEFAULT 0,
			upstream_error_kind VARCHAR(64) DEFAULT '',
			error_message VARCHAR(2048) DEFAULT '',
			internal_reason VARCHAR(64) DEFAULT '',
			parent_request_id VARCHAR(128) DEFAULT '',
			request_id VARCHAR(128) DEFAULT '',
			upstream_request_id VARCHAR(128) DEFAULT '',
			upstream_proxy_id BIGINT DEFAULT 0,
			upstream_proxy_name VARCHAR(255) DEFAULT '',
			prompt_policy_incident_id VARCHAR(64) NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(255) DEFAULT '',
			owner_email VARCHAR(255) NOT NULL DEFAULT '',
			` + "`key`" + ` VARCHAR(255) NOT NULL UNIQUE,
			enabled TINYINT(1) NOT NULL DEFAULT 1,
			quota_limit DOUBLE DEFAULT 0,
			quota_used DOUBLE DEFAULT 0,
			total_used DOUBLE DEFAULT 0,
			reset_count INT DEFAULT 0,
			last_reset_at DATETIME NULL,
			allowed_group_ids TEXT NULL,
			limits TEXT NULL,
			expires_at DATETIME NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		apiKeyAuthCacheStateMySQLDDL(),
		apiKeyScopeCountersMySQLDDL(),
		accountGroupsMySQLDDL(),
		apiKeyModelRequestCountersMySQLDDL(),
		apiKeyModelRequestLedgerMySQLDDL(),
		modelCapabilitiesMySQLDDL(),
		`CREATE TABLE IF NOT EXISTS account_group_members (
			account_id BIGINT NOT NULL,
			group_id BIGINT NOT NULL,
			PRIMARY KEY (account_id, group_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS account_model_cooldowns (
			account_id BIGINT NOT NULL,
			model VARCHAR(100) NOT NULL,
			reason VARCHAR(64) DEFAULT '',
			reset_at DATETIME NOT NULL,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (account_id, model)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS scheduler_outbox (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			entity_type VARCHAR(32) NOT NULL,
			entity_id BIGINT NOT NULL DEFAULT 0,
			event_type VARCHAR(64) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS maintenance_jobs (
			entity_id BIGINT NOT NULL,
			job_kind VARCHAR(64) NOT NULL,
			due_at DATETIME NOT NULL,
			lease_owner VARCHAR(255) NOT NULL DEFAULT '',
			lease_until DATETIME NULL,
			attempts BIGINT NOT NULL DEFAULT 0,
			last_error VARCHAR(2048) NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (entity_id, job_kind)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		systemSettingsMySQLDDL(),
		codexClientVersionCacheMySQLDDL(),
		`CREATE TABLE IF NOT EXISTS model_registry (
			id VARCHAR(100) NOT NULL PRIMARY KEY,
			enabled TINYINT(1) DEFAULT 1,
			category VARCHAR(50) DEFAULT 'codex',
			source VARCHAR(50) DEFAULT 'manual',
			pro_only TINYINT(1) DEFAULT 0,
			api_key_auth_available TINYINT(1) DEFAULT 1,
			last_seen_at DATETIME NULL,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS model_registry_sync (
			id INT NOT NULL PRIMARY KEY,
			source_url TEXT NULL,
			last_synced_at DATETIME NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS proxies (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			url VARCHAR(255) NOT NULL,
			label VARCHAR(255) DEFAULT '',
			enabled TINYINT(1) DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			test_ip VARCHAR(100) DEFAULT '',
			test_location VARCHAR(255) DEFAULT '',
			test_latency_ms INT DEFAULT 0,
			test_status VARCHAR(20) NOT NULL DEFAULT 'untested',
			UNIQUE KEY uniq_proxies_url (url)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS account_events (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			account_id BIGINT NOT NULL DEFAULT 0,
			event_type VARCHAR(20) NOT NULL,
			source VARCHAR(30) DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS image_prompt_templates (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(255) NOT NULL DEFAULT '',
			prompt MEDIUMTEXT NOT NULL,
			model VARCHAR(100) DEFAULT '',
			size VARCHAR(32) DEFAULT '',
			quality VARCHAR(32) DEFAULT '',
			output_format VARCHAR(32) DEFAULT '',
			background VARCHAR(32) DEFAULT '',
			style VARCHAR(64) DEFAULT '',
			tags TEXT NULL,
			favorite TINYINT(1) DEFAULT 0,
			usage_count INT DEFAULT 0,
			last_used_at DATETIME NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		`CREATE TABLE IF NOT EXISTS image_prompt_sources (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			owner VARCHAR(100) NOT NULL DEFAULT '',
			repo VARCHAR(100) NOT NULL DEFAULT '',
			ref VARCHAR(200) NOT NULL DEFAULT '',
			path VARCHAR(500) NOT NULL DEFAULT '',
			name VARCHAR(255) NOT NULL DEFAULT '',
			enabled TINYINT(1) NOT NULL DEFAULT 1,
			last_commit_sha VARCHAR(64) NOT NULL DEFAULT '',
			parser_version INT NOT NULL DEFAULT 0,
			last_status VARCHAR(32) NOT NULL DEFAULT '',
			last_error MEDIUMTEXT NOT NULL,
			last_warnings MEDIUMTEXT NOT NULL,
			last_synced_at DATETIME NULL,
			item_count INT NOT NULL DEFAULT 0,
			files_scanned INT NOT NULL DEFAULT 0,
			files_matched INT NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS image_prompt_source_items (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			source_id INT NOT NULL,
			title MEDIUMTEXT NOT NULL,
			prompt MEDIUMTEXT NOT NULL,
			tags TEXT NOT NULL,
			model VARCHAR(255) NOT NULL DEFAULT '',
			file_path VARCHAR(1024) NOT NULL DEFAULT '',
			line INT NOT NULL DEFAULT 0,
			source_url VARCHAR(1024) NOT NULL DEFAULT '',
			origin_url VARCHAR(1024) NOT NULL DEFAULT '',
			image_url VARCHAR(1024) NOT NULL DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		imageGenerationJobsMySQLDDL(),
		`CREATE TABLE IF NOT EXISTS image_assets (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			job_id BIGINT NOT NULL DEFAULT 0,
			template_id BIGINT DEFAULT 0,
			filename VARCHAR(255) NOT NULL DEFAULT '',
			storage_path TEXT NULL,
			mime_type VARCHAR(100) NOT NULL DEFAULT '',
			bytes INT DEFAULT 0,
			width INT DEFAULT 0,
			height INT DEFAULT 0,
			model VARCHAR(100) DEFAULT '',
			requested_size VARCHAR(32) DEFAULT '',
			actual_size VARCHAR(32) DEFAULT '',
			quality VARCHAR(32) DEFAULT '',
			output_format VARCHAR(32) DEFAULT '',
			revised_prompt MEDIUMTEXT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`,
		promptFilterLogsMySQLDDL(),
		`DROP TABLE IF EXISTS prompt_filter_secrets`,
	}...)
	for _, stmt := range statements {
		if _, err := db.conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}

	columns := []mysqlColumnDefinition{
		{"accounts", "cooldown_reason", "VARCHAR(50) DEFAULT ''"},
		{"accounts", "cooldown_until", "DATETIME NULL"},
		{"accounts", "score_bias_override", "INT NULL"},
		{"accounts", "base_concurrency_override", "INT NULL"},
		{"accounts", "tags", "TEXT NULL"},
		{"accounts", "note", mysql56AccountNoteDefinition},
		{"accounts", "deleted_at", "DATETIME NULL"},
		{"accounts", "enabled", "TINYINT(1) DEFAULT 1"},
		{"accounts", "locked", "TINYINT(1) DEFAULT 0"},
		{"accounts", "credit_enabled", "TINYINT(1) DEFAULT 0"},
		{"accounts", "credit_skip_usage_window", "TINYINT(1) DEFAULT 0"},
		{"accounts", "skip_warm_tier", "TINYINT(1) DEFAULT 0"},
		{"accounts", "credential_generation", "BIGINT NOT NULL DEFAULT 1"},
		{"accounts", "credential_family_id", "VARCHAR(255) CHARACTER SET ascii NOT NULL DEFAULT ''"},
		{"accounts", "image_quota_remaining", "INT NULL"},
		{"accounts", "image_quota_total", "INT NULL"},
		{"accounts", "today_used_count", "INT DEFAULT 0"},
		{"accounts", "image_quota_reset_at", "DATETIME NULL"},
		{"account_groups", "proxy_urls", "TEXT NULL"},
		{"usage_logs", "credential_generation", "BIGINT NOT NULL DEFAULT 0"},
		{"usage_logs", "channel", "VARCHAR(16) DEFAULT ''"},
		{"usage_logs", "client_ip", "VARCHAR(64) DEFAULT ''"},
		{"usage_logs", "input_tokens", "INT DEFAULT 0"},
		{"usage_logs", "output_tokens", "INT DEFAULT 0"},
		{"usage_logs", "reasoning_tokens", "INT DEFAULT 0"},
		{"usage_logs", "first_token_ms", "INT DEFAULT 0"},
		{"usage_logs", "ws_acquire_ms", "INT DEFAULT 0"},
		{"usage_logs", "reasoning_effort", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "requested_reasoning_effort", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "effective_model", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "inbound_endpoint", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "upstream_endpoint", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "stream", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "compact", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "has_compaction_history", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "ultra", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "via_websocket", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "daybreak_program", "VARCHAR(32) NOT NULL DEFAULT ''"},
		{"usage_logs", "upstream_response_model", "VARCHAR(200) NULL"},
		{"usage_logs", "upstream_model_mismatch", "TINYINT(1) NULL"},
		{"usage_logs", "turn_state_overridden", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "turn_state_rewrite_note", "TEXT NULL"},
		{"usage_logs", "injected_turn_state", "TEXT NULL"},
		{"usage_logs", "upstream_turn_state", "TEXT NULL"},
		{"usage_logs", "video_seconds", "INT DEFAULT 0"},
		{"usage_logs", "cached_tokens", "INT DEFAULT 0"},
		// 2026-09-03 coder(lq): Add Claude cache-write token buckets to legacy MySQL 5.6 usage tables.
		{"usage_logs", "cache_write_5m_tokens", "INT DEFAULT 0"},
		{"usage_logs", "cache_write_1h_tokens", "INT DEFAULT 0"},
		{"usage_logs", "service_tier", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "requested_service_tier", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "actual_service_tier", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "billing_service_tier", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "api_key_id", "BIGINT DEFAULT 0"},
		{"usage_logs", "api_key_name", "VARCHAR(255) DEFAULT ''"},
		{"usage_logs", "api_key_masked", "VARCHAR(64) DEFAULT ''"},
		{"usage_logs", "image_count", "INT DEFAULT 0"},
		{"usage_logs", "session_id", "VARCHAR(255) DEFAULT ''"},
		{"usage_logs", "conversation_id", "VARCHAR(255) DEFAULT ''"},
		{"usage_logs", "previous_response_id", "VARCHAR(255) DEFAULT ''"},
		{"usage_logs", "request_text", "MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL"},
		{"usage_logs", "client_user_agent", mysql56ClientUserAgentDefinition},
		{"usage_logs", "upstream_user_agent", mysql56UpstreamUserAgentDefinition},
		{"usage_logs", "user_agent_overridden", mysql56UserAgentOverriddenDefinition},
		{"usage_logs", "image_width", "INT DEFAULT 0"},
		{"usage_logs", "image_height", "INT DEFAULT 0"},
		{"usage_logs", "image_bytes", "INT DEFAULT 0"},
		{"usage_logs", "image_input_tokens", "INT DEFAULT 0"},
		{"usage_logs", "image_output_tokens", "INT DEFAULT 0"},
		{"usage_logs", "cached_image_input_tokens", "INT DEFAULT 0"},
		{"usage_logs", "image_format", "VARCHAR(100) DEFAULT ''"},
		{"usage_logs", "image_size", "VARCHAR(32) DEFAULT ''"},
		{"usage_logs", "account_billed", "DOUBLE DEFAULT 0"},
		{"usage_logs", "user_billed", "DOUBLE DEFAULT 0"},
		{"usage_logs", "user_billing_mode", "VARCHAR(32) DEFAULT ''"},
		{"usage_logs", "image_unit_price", "DOUBLE DEFAULT 0"},
		{"usage_logs", "billed_image_count", "INT DEFAULT 0"},
		{"usage_logs", "is_retry_attempt", "TINYINT(1) DEFAULT 0"},
		{"usage_logs", "attempt_index", "INT DEFAULT 0"},
		{"usage_logs", "upstream_error_kind", "VARCHAR(64) DEFAULT ''"},
		{"usage_logs", "error_message", "VARCHAR(2048) DEFAULT ''"},
		{"usage_logs", "internal_reason", "VARCHAR(64) DEFAULT ''"},
		{"usage_logs", "parent_request_id", "VARCHAR(128) DEFAULT ''"},
		{"usage_logs", "request_id", "VARCHAR(128) DEFAULT ''"},
		{"usage_logs", "upstream_request_id", "VARCHAR(128) DEFAULT ''"},
		{"usage_logs", "upstream_proxy_id", "BIGINT DEFAULT 0"},
		{"usage_logs", "upstream_proxy_name", "VARCHAR(255) DEFAULT ''"},
		{"usage_logs", "prompt_policy_incident_id", "VARCHAR(64) NULL"},
		{"api_keys", "total_used", "DOUBLE DEFAULT 0"},
		{"api_keys", "reset_count", "INT DEFAULT 0"},
		{"api_keys", "last_reset_at", "DATETIME NULL"},
		{"api_keys", "allowed_group_ids", "TEXT NULL"},
		{"api_keys", "limits", "TEXT NULL"},
		{"api_keys", "expires_at", "DATETIME NULL"},
		{"api_keys", "enabled", "TINYINT(1) NOT NULL DEFAULT 1"},
		{"account_groups", "description", "VARCHAR(1024) DEFAULT ''"},
		{"account_groups", "color", "VARCHAR(20) DEFAULT ''"},
		{"account_groups", "sort_order", "INT DEFAULT 0"},
		{"account_groups", "base_concurrency_override", "INT NULL"},
		{"account_groups", "created_at", "DATETIME DEFAULT CURRENT_TIMESTAMP"},
		{"account_groups", "updated_at", "DATETIME DEFAULT CURRENT_TIMESTAMP"},
		{"account_groups", "auto_pause_5h_threshold", "DOUBLE DEFAULT 0"},
		{"account_groups", "auto_pause_7d_threshold", "DOUBLE DEFAULT 0"},
		{"system_settings", "site_name", "VARCHAR(255) DEFAULT 'CodexProxy'"},
		{"system_settings", "site_logo", "VARCHAR(1024) DEFAULT ''"},
		{"system_settings", "reasoning_effort_models", "TEXT NULL"},
		{"system_settings", "background_config", "TEXT NULL"},
		{"system_settings", "pg_max_conns", "INT DEFAULT 50"},
		{"system_settings", "redis_pool_size", "INT DEFAULT 30"},
		{"system_settings", "auto_clean_unauthorized", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "auto_clean_rate_limited", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "background_refresh_interval_minutes", "INT DEFAULT 2"},
		{"system_settings", "usage_probe_max_age_minutes", "INT DEFAULT 10"},
		{"system_settings", "usage_probe_concurrency", "INT DEFAULT 16"},
		{"system_settings", "usage_probe_responses_fallback_enabled", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "recovery_probe_interval_minutes", "INT DEFAULT 30"},
		{"system_settings", "admin_secret", "VARCHAR(255) DEFAULT ''"},
		{"system_settings", "auto_clean_full_usage", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "auto_clean_error", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "auto_clean_expired", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "lazy_mode", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "proxy_pool_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "fast_scheduler_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "max_retries", "INT DEFAULT 2"},
		{"system_settings", "max_rate_limit_retries", "INT DEFAULT 1"},
		{"system_settings", "allow_remote_migration", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "model_mapping", "TEXT NULL"},
		{"system_settings", "codex_model_mapping", "TEXT NULL"},
		{"system_settings", "resin_url", "TEXT NULL"},
		{"system_settings", "resin_platform_name", "VARCHAR(255) DEFAULT ''"},
		{"system_settings", "prompt_filter_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "prompt_filter_mode", "VARCHAR(20) DEFAULT 'monitor'"},
		{"system_settings", "prompt_filter_threshold", "INT DEFAULT 50"},
		{"system_settings", "prompt_filter_strict_threshold", "INT DEFAULT 90"},
		{"system_settings", "prompt_filter_log_matches", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "prompt_filter_max_text_length", "INT DEFAULT 81920"},
		{"system_settings", "prompt_filter_sensitive_words", "TEXT NULL"},
		{"system_settings", "prompt_filter_custom_patterns", "TEXT NULL"},
		{"system_settings", "prompt_filter_disabled_patterns", "TEXT NULL"},
		{"system_settings", "prompt_filter_review_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "prompt_filter_review_api_key", "TEXT NULL"},
		{"system_settings", "prompt_filter_review_base_url", "TEXT NULL"},
		{"system_settings", "prompt_filter_review_model", "VARCHAR(100) DEFAULT 'deepseek-v4-flash'"},
		{"system_settings", "prompt_filter_review_timeout_seconds", "INT DEFAULT 10"},
		{"system_settings", "prompt_filter_review_fail_closed", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "image_storage_config", "TEXT NULL"},
		{"system_settings", "billing_tier_policy", "VARCHAR(20) DEFAULT 'actual'"},
		{"system_settings", "show_full_usage_numbers", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "public_key_usage_page_enabled", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "scheduler_mode", "VARCHAR(20) DEFAULT 'round_robin'"},
		{"system_settings", "affinity_mode", "VARCHAR(16) DEFAULT 'bounded'"},
		{"system_settings", "client_compat_mode", "VARCHAR(20) DEFAULT 'preserve'"},
		{"system_settings", "codex_min_cli_version", "VARCHAR(32) DEFAULT '0.170.0'"},
		{"system_settings", "codex_user_agent_config", "TEXT NULL"},
		{"system_settings", "usage_log_mode", "VARCHAR(20) DEFAULT 'full'"},
		{"system_settings", "usage_log_batch_size", "INT DEFAULT 200"},
		{"system_settings", "usage_log_flush_interval_seconds", "INT DEFAULT 5"},
		{"system_settings", "stream_flush_policy", "VARCHAR(20) DEFAULT 'immediate'"},
		{"system_settings", "stream_flush_interval_ms", "INT DEFAULT 20"},
		{"system_settings", "first_token_mode", "VARCHAR(20) DEFAULT 'loose'"},
		{"system_settings", "first_token_timeout_seconds", "INT DEFAULT 0"},
		{"system_settings", "test_content", "TEXT NULL"},
		{"system_settings", "auto_pause_5h_threshold", "DOUBLE DEFAULT 0"},
		{"system_settings", "auto_pause_7d_threshold", "DOUBLE DEFAULT 0"},
		{"system_settings", "auto_pause_5h_guard_band_percent", "DOUBLE DEFAULT 5"},
		{"system_settings", "auto_pause_5h_guard_concurrency", "INT DEFAULT 1"},
		{"system_settings", "smart_pacing_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "smart_pacing_min_concurrency", "INT DEFAULT 1"},
		{"system_settings", "smart_pacing_windows", "VARCHAR(16) DEFAULT '5h,7d'"},
		{"system_settings", "retry_interval_ms", "INT DEFAULT 0"},
		{"system_settings", "transport_retry_policy", "VARCHAR(20) DEFAULT 'rotate'"},
		{"system_settings", "codex_continue_thinking_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "codex_continue_max_rounds", "INT DEFAULT 8"},
		{"system_settings", "codex_synced_cli_version", "VARCHAR(64) DEFAULT ''"},
		{"system_settings", "codex_cli_version_sync_enabled", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "codex_cli_version_sync_interval_hours", "INT DEFAULT 12"},
		{"prompt_filter_logs", "review_model", "VARCHAR(100) DEFAULT ''"},
		{"prompt_filter_logs", "review_flagged", "TINYINT(1) DEFAULT 0"},
		{"prompt_filter_logs", "review_error", "TEXT NULL"},
		{"prompt_filter_logs", "full_text", "MEDIUMTEXT NULL"},
		{"system_settings", "codex_force_websocket", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "codex_ws_keepalive_enabled", "TINYINT(1) DEFAULT 0"},
		{"system_settings", "codex_ws_keepalive_interval_sec", "INT DEFAULT 60"},
		{"system_settings", "codex_ws_hide_upstream_errors", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "codex_ws_silent_retry_enabled", "TINYINT(1) DEFAULT 1"},
		{"system_settings", "codex_ws_silent_max_retries", "INT DEFAULT 2"},
		{"system_settings", "codex_ws_weak_network_mode", "TINYINT(1) DEFAULT 0"},
		{"proxies", "test_ip", "VARCHAR(100) DEFAULT ''"},
		{"proxies", "test_location", "VARCHAR(255) DEFAULT ''"},
		{"proxies", "test_latency_ms", "INT DEFAULT 0"},
		{"proxies", "test_status", "VARCHAR(20) NOT NULL DEFAULT 'untested'"},
	}
	// 2026-12-14 coder(lq): Apply v3.3.0 log fields on fresh and upgraded schemas through the same idempotent path.
	for _, name := range []string{"upstream_connect_ms", "upstream_sent_ms", "upstream_header_ms", "upstream_first_token_ms"} {
		columns = append(columns, mysqlColumnDefinition{"usage_logs", name, "INT NOT NULL DEFAULT 0"})
	}
	for _, name := range []string{"image_sent_model", "image_driver_model", "image_reported_model", "imagegen_request_id"} {
		columns = append(columns, mysqlColumnDefinition{"usage_logs", name, "VARCHAR(200) NULL"})
	}
	columns = append(columns, mysqlColumnDefinition{"usage_logs", "codex_subscription", "TINYINT(1) NOT NULL DEFAULT 0"})
	if _, err := db.conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS api_key_scope_unaudited_usage (
        id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, api_key_id BIGINT NOT NULL, account_id BIGINT NOT NULL,
        created_at DATETIME(6) NOT NULL, total_tokens BIGINT NOT NULL, user_billed DOUBLE NOT NULL,
        INDEX idx_scope_unaudited_key_time(api_key_id, created_at), INDEX idx_scope_unaudited_time(created_at)
    ) ENGINE=InnoDB DEFAULT CHARSET=utf8 COLLATE=utf8_general_ci`); err != nil {
		return err
	}
	columns = append(columns, mysql56AccountGroupColumns...)
	columns = append(columns, mysql56SystemSettingsColumns...)
	columns = append(columns, mysql56PromptFilterLogColumns...)
	for _, column := range columns {
		if err := db.ensureMySQLColumn(ctx, column.table, column.name, column.def); err != nil {
			return err
		}
	}
	if err := db.ensureMySQLImageJobParamsLongText(ctx); err != nil {
		return err
	}
	if err := db.ensureMySQLColumnDefault(
		ctx,
		"system_settings",
		"codex_min_cli_version",
		"0.170.0",
		"VARCHAR(32) DEFAULT '0.170.0'",
	); err != nil {
		return err
	}
	if err := db.ensureMySQLColumnDefault(
		ctx,
		"system_settings",
		"prompt_filter_review_model",
		"deepseek-v4-flash",
		"VARCHAR(100) DEFAULT 'deepseek-v4-flash'",
	); err != nil {
		return err
	}
	if err := db.ensureMySQLColumnDefault(ctx, "system_settings", "test_model", "gpt-5.5", "VARCHAR(100) DEFAULT 'gpt-5.5'"); err != nil {
		return err
	}
	if _, err := db.conn.ExecContext(ctx, `UPDATE system_settings SET test_model = 'gpt-5.5' WHERE LOWER(COALESCE(test_model, '')) IN ('gpt-5.4', 'gpt-5.4-mini')`); err != nil {
		return err
	}
	// Only move untouched, disabled review settings to the new upstream default.
	if _, err := db.conn.ExecContext(ctx, `
		UPDATE system_settings
		SET prompt_filter_review_base_url = 'https://api.deepseek.com',
			prompt_filter_review_model = 'deepseek-v4-flash'
		WHERE COALESCE(prompt_filter_review_api_key, '') = ''
		  AND COALESCE(prompt_filter_review_enabled, 0) = 0
		  AND COALESCE(prompt_filter_review_base_url, '') = 'https://api.openai.com'
		  AND COALESCE(prompt_filter_review_model, '') = 'omni-moderation-latest'
	`); err != nil {
		return err
	}
	if _, err := db.conn.ExecContext(ctx, `
		UPDATE proxies
		SET test_status = 'success'
		WHERE COALESCE(test_status, 'untested') = 'untested'
		  AND (COALESCE(test_ip, '') <> '' OR COALESCE(test_location, '') <> '' OR COALESCE(test_latency_ms, 0) > 0)
	`); err != nil {
		return err
	}
	if err := db.ensureMySQLVarcharMinLength(ctx, "prompt_filter_logs", "endpoint", 256, "VARCHAR(256) DEFAULT ''"); err != nil {
		return err
	}
	for _, column := range []string{
		"reasoning_effort",
		"service_tier",
		"requested_service_tier",
		"actual_service_tier",
		"billing_service_tier",
		"image_format",
	} {
		if err := db.ensureMySQLVarcharMinLength(ctx, "usage_logs", column, 100, "VARCHAR(100) DEFAULT ''"); err != nil {
			return err
		}
	}

	indexes := []struct {
		table string
		name  string
		stmt  string
	}{
		{"accounts", "idx_accounts_status", "CREATE INDEX idx_accounts_status ON accounts(status)"},
		{"accounts", "idx_accounts_platform", "CREATE INDEX idx_accounts_platform ON accounts(platform)"},
		{"accounts", "idx_accounts_cooldown_until", "CREATE INDEX idx_accounts_cooldown_until ON accounts(cooldown_until)"},
		{"usage_logs", "idx_usage_logs_created_at", "CREATE INDEX idx_usage_logs_created_at ON usage_logs(created_at)"},
		{"usage_logs", "idx_usage_logs_account_id", "CREATE INDEX idx_usage_logs_account_id ON usage_logs(account_id)"},
		{"usage_logs", "idx_usage_logs_account_created_at", "CREATE INDEX idx_usage_logs_account_created_at ON usage_logs(account_id, created_at)"},
		{"usage_logs", "idx_usage_logs_account_generation_created_at", "CREATE INDEX idx_usage_logs_account_generation_created_at ON usage_logs(account_id, credential_generation, created_at)"},
		{"usage_logs", "idx_usage_logs_created_status", "CREATE INDEX idx_usage_logs_created_status ON usage_logs(created_at, status_code)"},
		{"usage_logs", "idx_usage_logs_account_status", "CREATE INDEX idx_usage_logs_account_status ON usage_logs(account_id, status_code)"},
		{"usage_logs", "idx_usage_logs_api_key_created_at", "CREATE INDEX idx_usage_logs_api_key_created_at ON usage_logs(api_key_id, created_at)"},
		{"usage_logs", "idx_usage_logs_channel_created_at", "CREATE INDEX idx_usage_logs_channel_created_at ON usage_logs(channel, created_at)"},
		{"api_keys", "idx_api_keys_expires_at", "CREATE INDEX idx_api_keys_expires_at ON api_keys(expires_at)"},
		{"account_group_members", "idx_account_group_members_group", "CREATE INDEX idx_account_group_members_group ON account_group_members(group_id)"},
		{"account_group_members", "idx_account_group_members_account", "CREATE INDEX idx_account_group_members_account ON account_group_members(account_id)"},
		{"account_model_cooldowns", "idx_account_model_cooldowns_reset_at", "CREATE INDEX idx_account_model_cooldowns_reset_at ON account_model_cooldowns(reset_at)"},
		{"scheduler_outbox", "idx_scheduler_outbox_created", "CREATE INDEX idx_scheduler_outbox_created ON scheduler_outbox(created_at, id)"},
		{"maintenance_jobs", "idx_maintenance_jobs_due", "CREATE INDEX idx_maintenance_jobs_due ON maintenance_jobs(job_kind, due_at, entity_id)"},
		{"account_events", "idx_account_events_created", "CREATE INDEX idx_account_events_created ON account_events(created_at)"},
		{"account_events", "idx_account_events_type_created", "CREATE INDEX idx_account_events_type_created ON account_events(event_type, created_at)"},
		{"image_prompt_templates", "idx_image_prompt_templates_updated", "CREATE INDEX idx_image_prompt_templates_updated ON image_prompt_templates(updated_at)"},
		{"image_prompt_templates", "idx_image_prompt_templates_favorite", "CREATE INDEX idx_image_prompt_templates_favorite ON image_prompt_templates(favorite, updated_at)"},
		{"image_prompt_source_items", "idx_image_prompt_source_items_source", "CREATE INDEX idx_image_prompt_source_items_source ON image_prompt_source_items(source_id, id)"},
		{"image_prompt_sources", "idx_image_prompt_sources_target", "CREATE INDEX idx_image_prompt_sources_target ON image_prompt_sources(owner(20), repo(30), ref(40), path(60))"},
		{"image_generation_jobs", "idx_image_generation_jobs_created", "CREATE INDEX idx_image_generation_jobs_created ON image_generation_jobs(created_at)"},
		{"image_generation_jobs", "idx_image_generation_jobs_status", "CREATE INDEX idx_image_generation_jobs_status ON image_generation_jobs(status, created_at)"},
		{"image_assets", "idx_image_assets_created", "CREATE INDEX idx_image_assets_created ON image_assets(created_at)"},
		{"image_assets", "idx_image_assets_job_id", "CREATE INDEX idx_image_assets_job_id ON image_assets(job_id)"},
		{"prompt_filter_logs", "idx_prompt_filter_logs_created_at", "CREATE INDEX idx_prompt_filter_logs_created_at ON prompt_filter_logs(created_at)"},
		{"prompt_filter_logs", "idx_prompt_filter_logs_action_created_at", "CREATE INDEX idx_prompt_filter_logs_action_created_at ON prompt_filter_logs(action, created_at)"},
	}
	for _, idx := range indexes {
		if err := db.ensureMySQLIndex(ctx, idx.table, idx.name, idx.stmt); err != nil {
			return err
		}
	}

	_, err := db.conn.ExecContext(ctx, `
		UPDATE accounts
		SET status = 'deleted',
			error_message = '',
			cooldown_reason = '',
			cooldown_until = NULL,
			deleted_at = COALESCE(deleted_at, updated_at, CURRENT_TIMESTAMP),
			updated_at = CURRENT_TIMESTAMP
		WHERE status <> 'deleted' AND COALESCE(error_message, '') = 'deleted'
	`)
	if err != nil {
		return err
	}

	if err := db.installSchedulerOutboxTriggers(ctx); err != nil {
		return err
	}

	if _, err := db.conn.ExecContext(ctx, daybreakMySQLSchema); err != nil {
		return err
	}
	if err := db.ensureMySQLVarcharMinLength(ctx, "system_settings", "codex_fingerprint_default_mode", 64, "VARCHAR(64) DEFAULT 'off'"); err != nil {
		return err
	}

	return db.runDataMigrationsWithTimeout()
}

// 2026-07-13 coder(lq): 单独维护 MySQL 5.6 账号组 DDL，确保新建库与旧库补列定义一致。
func accountGroupsMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS account_groups (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(80) NOT NULL UNIQUE,
		description VARCHAR(1024) DEFAULT '',
		color VARCHAR(20) DEFAULT '',
		sort_order INT DEFAULT 0,
		auto_pause_5h_threshold DOUBLE DEFAULT 0,
		auto_pause_7d_threshold DOUBLE DEFAULT 0,
		base_concurrency_override INT NULL,
		proxy_urls TEXT NULL,
		channel VARCHAR(16) NOT NULL DEFAULT 'codex',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

func apiKeyScopeCountersMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS api_key_scope_counters (
		api_key_id BIGINT NOT NULL,
		scope_type VARCHAR(16) NOT NULL,
		scope_id BIGINT NOT NULL,
		used_cost DOUBLE NOT NULL DEFAULT 0,
		used_tokens BIGINT NOT NULL DEFAULT 0,
		used_requests BIGINT NOT NULL DEFAULT 0,
		reset_count INT NOT NULL DEFAULT 0,
		last_reset_at DATETIME NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (api_key_id, scope_type, scope_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

// 2026-09-05 coder(lq): Keep request-limit counters available on MySQL 5.6
// without relying on PostgreSQL upsert syntax or multi-statement execution.
func apiKeyModelRequestCountersMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS api_key_model_request_counters (
		api_key_id BIGINT NOT NULL,
		rule_id VARCHAR(80) CHARACTER SET ascii NOT NULL,
		window_start BIGINT NOT NULL,
		reset_at BIGINT NOT NULL,
		used_requests BIGINT NOT NULL DEFAULT 0,
		PRIMARY KEY (api_key_id, rule_id, window_start)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

func apiKeyModelRequestLedgerMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS api_key_model_request_ledger (
		api_key_id BIGINT NOT NULL,
		rule_id VARCHAR(80) CHARACTER SET ascii NOT NULL,
		request_id VARCHAR(200) CHARACTER SET ascii NOT NULL,
		window_start BIGINT NOT NULL,
		created_at BIGINT NOT NULL,
		PRIMARY KEY (api_key_id, rule_id, request_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

func promptFilterLogsMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS prompt_filter_logs (
		id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		source VARCHAR(50) DEFAULT '',
		endpoint VARCHAR(256) DEFAULT '',
		request_protocol VARCHAR(64) DEFAULT '',
		request_provider VARCHAR(64) DEFAULT '',
		model VARCHAR(100) DEFAULT '',
		action VARCHAR(20) DEFAULT '',
		mode VARCHAR(20) DEFAULT '',
		score INT DEFAULT 0,
		audit_score INT DEFAULT 0,
		threshold_value INT DEFAULT 0,
		policy_profile VARCHAR(32) DEFAULT '',
		reason_code VARCHAR(100) DEFAULT '',
		primary_origin VARCHAR(50) DEFAULT '',
		strike_eligible TINYINT(1) DEFAULT 0,
		matched_patterns TEXT NULL,
		text_preview TEXT NULL,
		match_context TEXT NULL,
		request_correlation_id VARCHAR(64) DEFAULT '',
		newapi_policy_status VARCHAR(32) DEFAULT '',
		newapi_platform VARCHAR(100) DEFAULT '',
		newapi_user_id VARCHAR(255) DEFAULT '',
		newapi_request_id VARCHAR(255) DEFAULT '',
		newapi_decision_id VARCHAR(64) DEFAULT '',
		session_hash VARCHAR(64) DEFAULT '',
		api_key_id BIGINT DEFAULT 0,
		api_key_name VARCHAR(255) DEFAULT '',
		api_key_masked VARCHAR(64) DEFAULT '',
		client_ip VARCHAR(64) DEFAULT '',
		error_code VARCHAR(100) DEFAULT '',
		review_model VARCHAR(100) DEFAULT '',
		review_flagged TINYINT(1) DEFAULT 0,
		review_error TEXT NULL,
		reviewed TINYINT(1) DEFAULT 0,
		review_confidence DOUBLE NULL,
		review_threshold DOUBLE NULL,
		review_reason TEXT NULL,
		review_endpoint VARCHAR(512) DEFAULT '',
		review_request_mode VARCHAR(32) DEFAULT '',
		review_latency_ms BIGINT NULL,
		full_text MEDIUMTEXT NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

// 2026-07-04 coder(lq): 单独抽出 MySQL 的 system_settings DDL，便于测试并避免再次漏掉新字段。
// MySQL 5.6/5.7 不支持 TEXT/BLOB 默认值，因此 JSON 文本配置列统一使用 TEXT NULL，
// 运行时再由读取逻辑做 COALESCE/兜底。
func systemSettingsMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS system_settings (
        claude_oauth_keepalive_enabled TINYINT(1) NOT NULL DEFAULT 0,
        codex_plan_model_allowlists TEXT NULL,
        codex_model_auto_sync_mode VARCHAR(16) NOT NULL DEFAULT 'off',
        upstream_header_overrides TEXT NULL,
        persistent_settings TEXT NULL,
        codex_ws_fallback TEXT NULL,
        codex_images_native_enabled TINYINT(1) NOT NULL DEFAULT 0,
        disable_chat_completions TINYINT(1) NOT NULL DEFAULT 0,
        auto_reset_credits_on_5h_exhaustion_enabled TINYINT(1) NOT NULL DEFAULT 0,
		kiro_config TEXT NULL,
		background_quiet_hours TEXT NULL,
		output_guard_enabled TINYINT(1) DEFAULT 0,
		output_guard_max_tool_argument_bytes BIGINT NOT NULL DEFAULT 262144,
		output_guard_max_tool_argument_deltas INT NOT NULL DEFAULT 4096,
		output_guard_max_channel_bytes BIGINT NOT NULL DEFAULT 2097152,
		output_guard_max_request_bytes BIGINT NOT NULL DEFAULT 4194304,
		output_guard_config_generation BIGINT NOT NULL DEFAULT 1,

		id INT NOT NULL PRIMARY KEY,
		site_name VARCHAR(255) DEFAULT 'CodexProxy',
		site_logo VARCHAR(1024) DEFAULT '',
		background_config TEXT NULL,
		grok_config TEXT NULL,
		max_concurrency INT DEFAULT 2,
		global_rpm INT DEFAULT 0,
		test_model VARCHAR(100) DEFAULT 'gpt-5.5',
		test_concurrency INT DEFAULT 50,
		proxy_url VARCHAR(500) DEFAULT '',
		pg_max_conns INT DEFAULT 50,
		redis_pool_size INT DEFAULT 30,
		auto_clean_unauthorized TINYINT(1) DEFAULT 0,
		auto_clean_rate_limited TINYINT(1) DEFAULT 0,
		background_refresh_interval_minutes INT DEFAULT 2,
		usage_probe_max_age_minutes INT DEFAULT 10,
		usage_probe_concurrency INT DEFAULT 16,
		usage_probe_responses_fallback_enabled TINYINT(1) DEFAULT 1,
		recovery_probe_interval_minutes INT DEFAULT 30,
		admin_secret VARCHAR(255) DEFAULT '',
		auto_clean_full_usage TINYINT(1) DEFAULT 0,
		auto_clean_error TINYINT(1) DEFAULT 0,
		auto_clean_expired TINYINT(1) DEFAULT 0,
		lazy_mode TINYINT(1) DEFAULT 0,
		proxy_pool_enabled TINYINT(1) DEFAULT 0,
		fast_scheduler_enabled TINYINT(1) DEFAULT 0,
		claude_config TEXT NULL,
		antigravity_oauth_config TEXT NULL,
		max_retries INT DEFAULT 2,
		max_rate_limit_retries INT DEFAULT 1,
		reasoning_effort_models TEXT NULL,
		allow_remote_migration TINYINT(1) DEFAULT 0,
		model_mapping TEXT NULL,
		codex_model_mapping TEXT NULL,
		resin_url TEXT NULL,
		resin_platform_name VARCHAR(255) DEFAULT '',
		prompt_filter_enabled TINYINT(1) DEFAULT 0,
		prompt_filter_mode VARCHAR(20) DEFAULT 'monitor',
		prompt_filter_threshold INT DEFAULT 50,
		prompt_filter_strict_threshold INT DEFAULT 90,
		prompt_filter_strict_terminal_enabled TINYINT(1) DEFAULT 0,
		prompt_filter_advanced_config MEDIUMTEXT NULL,
		prompt_filter_log_matches TINYINT(1) DEFAULT 1,
		prompt_filter_max_text_length INT DEFAULT 81920,
		prompt_filter_sensitive_words TEXT NULL,
		prompt_filter_custom_patterns TEXT NULL,
		prompt_filter_disabled_patterns TEXT NULL,
		prompt_filter_review_enabled TINYINT(1) DEFAULT 0,
		prompt_filter_review_api_key TEXT NULL,
		prompt_filter_review_base_url TEXT NULL,
		prompt_filter_review_model VARCHAR(100) DEFAULT 'deepseek-v4-flash',
		prompt_filter_review_timeout_seconds INT DEFAULT 10,
		prompt_filter_review_fail_closed TINYINT(1) DEFAULT 1,
		client_compat_mode VARCHAR(20) DEFAULT 'preserve',
		codex_min_cli_version VARCHAR(32) DEFAULT '0.170.0',
		codex_user_agent_config TEXT NULL,
		codex_images_main_model VARCHAR(128) DEFAULT '',
		usage_log_mode VARCHAR(20) DEFAULT 'full',
		usage_log_batch_size INT DEFAULT 200,
		usage_log_flush_interval_seconds INT DEFAULT 5,
		stream_flush_policy VARCHAR(20) DEFAULT 'immediate',
		stream_flush_interval_ms INT DEFAULT 20,
		first_token_mode VARCHAR(20) DEFAULT 'loose',
		first_token_timeout_seconds INT DEFAULT 0,
		first_token_excludes_ws_acquire TINYINT(1) DEFAULT 0,
		test_content TEXT NULL,
		billing_tier_policy VARCHAR(20) DEFAULT 'actual',
		image_storage_config TEXT NULL,
		show_full_usage_numbers TINYINT(1) DEFAULT 0,
		show_upstream_model_mismatch TINYINT(1) DEFAULT 1,
		public_key_usage_page_enabled TINYINT(1) DEFAULT 1,
		public_image_studio_page_enabled TINYINT(1) DEFAULT 1,
		public_account_portal_page_enabled TINYINT(1) DEFAULT 0,
		auto_pause_5h_threshold DOUBLE DEFAULT 0,
		auto_pause_7d_threshold DOUBLE DEFAULT 0,
		auto_pause_5h_guard_band_percent DOUBLE DEFAULT 5,
		auto_pause_5h_guard_concurrency INT DEFAULT 1,
		smart_pacing_enabled TINYINT(1) DEFAULT 0,
		smart_pacing_min_concurrency INT DEFAULT 1,
		smart_pacing_windows VARCHAR(16) DEFAULT '5h,7d',
		scheduler_mode VARCHAR(20) DEFAULT 'round_robin',
		affinity_mode VARCHAR(16) DEFAULT 'bounded',
		session_affinity_spread TINYINT(1) DEFAULT 0,
		codex_force_websocket TINYINT(1) DEFAULT 0,
		codex_ws_keepalive_enabled TINYINT(1) DEFAULT 0,
		codex_ws_keepalive_interval_sec INT DEFAULT 60,
		codex_ws_hide_upstream_errors TINYINT(1) DEFAULT 1,
		codex_ws_silent_retry_enabled TINYINT(1) DEFAULT 1,
		codex_ws_silent_max_retries INT DEFAULT 2,
		codex_ws_weak_network_mode TINYINT(1) DEFAULT 0,
		codex_ws_size_router_enabled TINYINT(1) DEFAULT 1,
		codex_ws_busy_acquire_max_wait_sec INT DEFAULT 30,
		codex_ws_busy_overflow_enabled TINYINT(1) DEFAULT 0,
		codex_ws_busy_patience_sec INT DEFAULT 2,
		overflow_auto_compact_enabled TINYINT(1) DEFAULT 0,
		compact_via_responses_enabled TINYINT(1) DEFAULT 0,
		codex_preflight_sse_passthrough_enabled TINYINT(1) DEFAULT 0,
		codex_continue_thinking_enabled TINYINT(1) DEFAULT 0,
		codex_continue_max_rounds INT DEFAULT 8,
		retry_interval_ms INT DEFAULT 0,
		transport_retry_policy VARCHAR(20) DEFAULT 'rotate',
		codex_synced_cli_version VARCHAR(64) DEFAULT '',
		codex_cli_version_sync_enabled TINYINT(1) DEFAULT 1,
		codex_cli_version_sync_interval_hours INT DEFAULT 12,
		claude_synced_cli_version VARCHAR(64) DEFAULT '',
		model_pricing_overrides MEDIUMTEXT NULL,
		model_pricing_sync_url TEXT NULL,
		payload_rules MEDIUMTEXT NULL,
		ignore_usage_limit_status TINYINT(1) DEFAULT 0,
		auto_reset_credits_enabled TINYINT(1) DEFAULT 0,
		auto_reset_credits_before_expiry_min INT DEFAULT 60,
		utls_shutdown_timeout_minutes INT DEFAULT 30,
		codex_fingerprint_default_mode VARCHAR(64) DEFAULT 'off',
		response_cache_local_max_bytes BIGINT NOT NULL DEFAULT 67108864,
		response_cache_local_max_entry_bytes BIGINT NOT NULL DEFAULT 8388608,
		response_cache_reconstruct_max_bytes BIGINT NOT NULL DEFAULT 67108864,
		response_cache_write_policy VARCHAR(20) NOT NULL DEFAULT 'always',
		response_cache_config_generation BIGINT NOT NULL DEFAULT 1,
		continuous_retry_policy TEXT NULL,
		session_slot_buffer_enabled TINYINT(1) DEFAULT 0,
		session_slot_buffer_seconds INT DEFAULT 10,
		models_list_read_max_bytes BIGINT NOT NULL DEFAULT 8388608,
		auto_activate_5h_window_enabled TINYINT(1) DEFAULT 0,
		scheduler_engine TEXT NULL,
		codex_request_compression TINYINT(1) DEFAULT 1,
		codex_telemetry_enabled TINYINT(1) DEFAULT 0,
		codex_oauth_keepalive_enabled TINYINT(1) DEFAULT 0,
		codex_turn_state_template_cache_enabled TINYINT(1) DEFAULT 0,
		codex_turn_state_account_mode VARCHAR(20) DEFAULT 'auto',
		codex_synced_desktop_mac_build TEXT NULL,
		codex_synced_desktop_windows_build TEXT NULL,
		codex_synced_vscode_build TEXT NULL,
		auto_reset_credits_on_exhaustion_enabled TINYINT(1) DEFAULT 0,
		codex_unified_client_identity_enabled TINYINT(1) DEFAULT 0,
		codex_telemetry_timing_debug TINYINT(1) DEFAULT 0,
		relay_model_cooldown_mode VARCHAR(20) NOT NULL DEFAULT 'off',
		relay_model_cooldown_seconds INT NOT NULL DEFAULT 2,
		relay_model_cooldown_backoff_enabled TINYINT(1) NOT NULL DEFAULT 0,
		oauth_model_cooldown_mode VARCHAR(20) NOT NULL DEFAULT 'adaptive',
		oauth_model_cooldown_seconds INT NOT NULL DEFAULT 300,
		oauth_model_cooldown_backoff_enabled TINYINT(1) NOT NULL DEFAULT 1,
		oauth_unsupported_model_cooldown_seconds INT NOT NULL DEFAULT 1800,
		codex_ws_stateless_slots INT DEFAULT 8,
		codex_ws_downstream_keepalive_slots INT DEFAULT 8,
		github_token TEXT NULL,
		github_proxy_url TEXT NULL,
		invite_guide_config TEXT NULL,
		visible_channels_config TEXT NULL,
		channel_test_config TEXT NULL,
		antigravity_config TEXT NULL,
		codex_overload_pause_enabled TINYINT(1) DEFAULT 0,
		codex_overload_threshold_percent INT DEFAULT 20,
		codex_overload_pause_minutes INT DEFAULT 30,
		codex_overload_window_minutes INT DEFAULT 5
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

// 2026-10-08 coder(lq): MySQL 5.6 cannot use TEXT columns in a primary key or assign them defaults.
func codexClientVersionCacheMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS codex_client_version_cache (
		client_kind VARCHAR(64) CHARACTER SET ascii NOT NULL,
		target_platform VARCHAR(64) CHARACTER SET ascii NOT NULL,
		payload MEDIUMTEXT NOT NULL,
		PRIMARY KEY (client_kind, target_platform)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

func (db *DB) ensureMySQLColumn(ctx context.Context, table, name, columnDef string) error {
	var count int
	if err := db.conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?
	`, table, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := db.conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", table, name, columnDef))
	return err
}

func (db *DB) ensureMySQLColumnDefault(ctx context.Context, table, name, expectedDefault, columnDef string) error {
	var currentDefault sql.NullString
	if err := db.conn.QueryRowContext(ctx, `
		SELECT COLUMN_DEFAULT
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?
	`, table, name).Scan(&currentDefault); err != nil {
		return err
	}
	if currentDefault.Valid && currentDefault.String == expectedDefault {
		return nil
	}
	_, err := db.conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` %s", table, name, columnDef))
	return err
}

func (db *DB) ensureMySQLVarcharMinLength(ctx context.Context, table, name string, minLength int64, columnDef string) error {
	var length sql.NullInt64
	if err := db.conn.QueryRowContext(ctx, `
		SELECT CHARACTER_MAXIMUM_LENGTH
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?
	`, table, name).Scan(&length); err != nil {
		return err
	}
	if length.Valid && length.Int64 >= minLength {
		return nil
	}
	_, err := db.conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` %s", table, name, columnDef))
	return err
}

func (db *DB) ensureMySQLIndex(ctx context.Context, table, name, stmt string) error {
	var count int
	if err := db.conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM INFORMATION_SCHEMA.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND INDEX_NAME = ?
	`, table, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := db.conn.ExecContext(ctx, stmt)
	return err
}

func (db *DB) resetMySQLAutoIncrement(ctx context.Context, table string) error {
	_, err := db.conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE `%s` AUTO_INCREMENT = 1", table))
	if err == nil || err == sql.ErrNoRows {
		return nil
	}
	return err
}

func (db *DB) getTrafficSnapshotMySQL(ctx context.Context) (*TrafficSnapshot, error) {
	snapshot := &TrafficSnapshot{}
	if err := db.conn.QueryRowContext(ctx, `
		SELECT
			COUNT(*) / 10.0 AS qps,
			COALESCE(SUM(total_tokens), 0) / 10.0 AS tps
		FROM usage_logs
		WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 10 SECOND
	`).Scan(&snapshot.QPS, &snapshot.TPS); err != nil {
		return nil, err
	}

	if err := db.conn.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(req_count), 0), COALESCE(MAX(token_count), 0)
		FROM (
			SELECT
				COUNT(*) AS req_count,
				COALESCE(SUM(total_tokens), 0) AS token_count
			FROM usage_logs
			WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 5 MINUTE
			GROUP BY UNIX_TIMESTAMP(created_at)
		) per_second
	`).Scan(&snapshot.QPSPeak, &snapshot.TPSPeak); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (db *DB) getChartAggregationMySQL(ctx context.Context, start, end time.Time, bucketMinutes int, channel string) (*ChartAggregation, error) {
	return db.GetChartAggregationFiltered(ctx, start, end, bucketMinutes, channel, UsageLogFilter{})
}

func (db *DB) getAccountEventTrendMySQL(ctx context.Context, start, end time.Time, bucketMinutes int) ([]AccountEventPoint, error) {
	if bucketMinutes < 1 {
		bucketMinutes = 60
	}
	startArg, endArg := db.timeRangeArgs(start, end)
	rows, err := db.conn.QueryContext(ctx, `
		SELECT
			DATE_FORMAT(FROM_UNIXTIME(FLOOR(UNIX_TIMESTAMP(created_at) / (? * 60)) * (? * 60)), '%Y-%m-%dT%H:%i:%s') AS bucket,
			COALESCE(SUM(CASE WHEN event_type = 'added' THEN 1 ELSE 0 END), 0) AS added,
			COALESCE(SUM(CASE WHEN event_type = 'deleted' AND source = 'manual' THEN 1 ELSE 0 END), 0) AS deleted
		FROM account_events
		WHERE created_at >= ? AND created_at <= ?
		  AND (event_type = 'added' OR (event_type = 'deleted' AND source = 'manual'))
		GROUP BY bucket
		ORDER BY bucket
	`, bucketMinutes, bucketMinutes, startArg, endArg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []AccountEventPoint
	for rows.Next() {
		var p AccountEventPoint
		if err := rows.Scan(&p.Bucket, &p.Added, &p.Deleted); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if result == nil {
		result = []AccountEventPoint{}
	}
	return result, nil
}

func (db *DB) getAccountsBilledSinceChunkMySQL(ctx context.Context, ids []int64, windows map[int64]time.Time, result map[int64]float64) error {
	clauses := make([]string, 0, len(ids))
	args := make([]interface{}, 0, len(ids)*2)
	for _, accountID := range ids {
		clauses = append(clauses, "(account_id = ? AND created_at >= ?)")
		args = append(args, accountID, db.timeArg(windows[accountID]))
	}
	query := fmt.Sprintf(`
		SELECT account_id, COALESCE(SUM(account_billed), 0) AS account_billed
		FROM usage_logs
		WHERE status_code <> 499
		  AND (%s)
		GROUP BY account_id
	`, strings.Join(clauses, " OR "))

	rows, err := db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var accountID int64
		var billed float64
		if err := rows.Scan(&accountID, &billed); err != nil {
			return err
		}
		result[accountID] = billed
	}
	return rows.Err()
}
