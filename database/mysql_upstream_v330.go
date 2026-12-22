package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// 2026-12-14 coder(lq): Bounded binary identifiers preserve exact routing ownership and fit even the 5.6 767-byte index limit.
func (db *DB) ensureResponseBindingsMySQL(ctx context.Context) error {
	_, err := db.conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS response_bindings (
 response_id VARCHAR(200) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
 api_key_id BIGINT NOT NULL, account_id BIGINT NOT NULL, credential_generation BIGINT NOT NULL,
 status VARCHAR(64) NOT NULL, created_at BIGINT NOT NULL, expires_at BIGINT NOT NULL,
 background BOOLEAN NOT NULL, stream BOOLEAN NOT NULL, settled BOOLEAN NOT NULL, next_poll BIGINT NOT NULL, metadata MEDIUMTEXT NOT NULL,
 INDEX response_bindings_active(api_key_id,background,settled,expires_at),
 INDEX response_bindings_poll(background,settled,next_poll), INDEX response_bindings_expiry(expires_at)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	return err
}

func (db *DB) ensureAPIKeyWeeklyResetMySQL(ctx context.Context) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS api_key_weekly_resets (
 api_key_id BIGINT NOT NULL, request_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 reset_at DATETIME(6) NOT NULL, cost_limit_7d DOUBLE NOT NULL, exempted_cost DOUBLE NOT NULL DEFAULT 0,
 PRIMARY KEY(api_key_id,request_id)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS api_key_weekly_reset_usage (
 api_key_id BIGINT NOT NULL, usage_log_id BIGINT NOT NULL, request_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 exempted_cost DOUBLE NOT NULL DEFAULT 0, PRIMARY KEY(api_key_id,usage_log_id),
 INDEX idx_api_key_weekly_reset_request(api_key_id,request_id)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS usage_cleanup_quota (
 id BIGINT NOT NULL PRIMARY KEY, api_key_id BIGINT NOT NULL, account_id BIGINT NULL,
 created_at DATETIME(6) NOT NULL, total_tokens BIGINT NULL, user_billed DOUBLE NULL, status_code INT NULL,
 INDEX idx_cleanup_quota_time(api_key_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	} {
		if _, err := db.conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// 2026-12-14 coder(lq): Keyset batches replace window SUM on 5.6 without variables or an unbounded in-memory ledger. All reads/writes use the reset's transaction.
func (db *DB) snapshotWeeklyResetMySQL(ctx context.Context, tx *sql.Tx, id int64, requestID string, remaining float64, start, end time.Time) error {
	var cursor time.Time
	var cursorID int64
	for {
		rows, err := tx.QueryContext(ctx, `SELECT u.id,u.created_at,CASE WHEN u.user_billed>0 THEN u.user_billed ELSE 0 END
 FROM usage_logs u JOIN api_keys k ON k.id=u.api_key_id
 WHERE u.api_key_id=$1 AND u.created_at >= $2 AND u.created_at <= $3 AND u.status_code<>499
 AND (k.last_reset_at IS NULL OR u.created_at>=k.last_reset_at)
 AND ($4=0 OR u.created_at>$5 OR (u.created_at=$5 AND u.id>$4))
 AND NOT EXISTS(SELECT 1 FROM api_key_weekly_reset_usage e WHERE e.api_key_id=u.api_key_id AND e.usage_log_id=u.id)
 ORDER BY u.created_at,u.id LIMIT 500`, id, start.UTC(), end.UTC(), cursorID, cursor.UTC())
		if err != nil {
			return err
		}
		type bill struct {
			id   int64
			at   time.Time
			cost float64
		}
		batch := make([]bill, 0, 500)
		for rows.Next() {
			var b bill
			if err := rows.Scan(&b.id, &b.at, &b.cost); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, b)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		values := make([]string, 0, len(batch))
		args := make([]any, 0, len(batch)*4)
		for _, b := range batch {
			credit := math.Min(remaining, b.cost)
			remaining = math.Max(0, remaining-credit)
			values = append(values, "(?,?,?,?)")
			args = append(args, id, b.id, requestID, credit)
			cursor, cursorID = b.at, b.id
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO api_key_weekly_reset_usage(api_key_id,usage_log_id,request_id,exempted_cost) VALUES `+strings.Join(values, ","), args...); err != nil {
			return err
		}
	}
}

// 2026-12-14 coder(lq): Recording/replay and exclusions share a transactional mutex, not connection-scoped GET_LOCK. Never allow a concurrent visibility change to leak an excluded recording.
func lockPromptRequestsMySQL(ctx context.Context, tx *sql.Tx) error {
	var id int
	return tx.QueryRowContext(ctx, `SELECT id FROM prompt_request_mutex WHERE id=1 FOR UPDATE`).Scan(&id)
}

func (db *DB) ensurePromptRequestsMySQL(ctx context.Context) error {
	for _, stmt := range promptRequestsMySQLDDL() {
		if _, err := db.conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("MySQL request recording schema: %w", err)
		}
	}
	if err := db.ensureMySQLColumn(ctx, "api_keys", "prompt_request_excluded", "BOOLEAN NOT NULL DEFAULT FALSE"); err != nil {
		return err
	}
	_, err := db.conn.ExecContext(ctx, `CREATE OR REPLACE VIEW prompt_request_visible_records AS SELECT * FROM prompt_request_records WHERE recording_hidden=FALSE`)
	return err
}

// 2026-12-14 coder(lq): Full bodies use utf8mb4/LONGBLOB, indexed digests use ASCII, and every child has an explicit cascading FK (inline REFERENCES is ignored on 5.6).
func promptRequestsMySQLDDL() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS prompt_request_mutex(id INT NOT NULL PRIMARY KEY) ENGINE=InnoDB DEFAULT CHARSET=utf8 COLLATE=utf8_general_ci`,
		`INSERT IGNORE INTO prompt_request_mutex(id) VALUES(1)`,
		`CREATE TABLE IF NOT EXISTS prompt_request_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, created_at DATETIME(6) NOT NULL,
 endpoint VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 transport VARCHAR(32) NOT NULL, model TEXT NOT NULL, api_key_name TEXT NOT NULL,
 action VARCHAR(64) NOT NULL DEFAULT 'received', status INT NOT NULL DEFAULT 0,
 content_type TEXT NOT NULL, body LONGBLOB NOT NULL,
 conversation_scope VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 conversation_group VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 task_anchor VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NULL,
 task_turn VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '', task_preview TEXT NULL,
 chat_key_id BIGINT NULL, chat_indexed INT NOT NULL DEFAULT 0, chat_turn_root BIGINT NOT NULL DEFAULT 0,
 chat_replay_kind VARCHAR(64) NOT NULL DEFAULT '', recording_hidden BOOLEAN NOT NULL DEFAULT FALSE,
 INDEX idx_prompt_request_records_conversation(conversation_scope,id),
 INDEX idx_prompt_request_records_group(conversation_group,created_at,id),
 INDEX idx_prompt_request_records_expiry(created_at,id),
 INDEX idx_prompt_request_records_task_pending(task_anchor,id),
 INDEX idx_prompt_request_chat_replay_pending(chat_indexed,id),
 INDEX idx_prompt_request_chat_anchor(chat_key_id,endpoint,task_anchor,id),
 INDEX idx_prompt_request_chat_history(chat_key_id,endpoint,id), INDEX idx_prompt_request_recording_key(chat_key_id,recording_hidden)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS prompt_request_settings(id INT NOT NULL PRIMARY KEY,retention_days INT NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8 COLLATE=utf8_general_ci`,
		`CREATE TABLE IF NOT EXISTS prompt_request_responses(request_id BIGINT NOT NULL PRIMARY KEY,response LONGTEXT NOT NULL,
 FOREIGN KEY(request_id) REFERENCES prompt_request_records(id) ON DELETE CASCADE) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS prompt_request_trace_exports (
 request_id BIGINT NOT NULL,destination VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 finished_at DATETIME(6) NULL,next_attempt_at DATETIME(6) NOT NULL,delivery_try INT NOT NULL DEFAULT 0,
 exported_at DATETIME(6) NULL,trace_id VARCHAR(191) NOT NULL DEFAULT '',metrics MEDIUMTEXT NULL,
 PRIMARY KEY(request_id,destination),FOREIGN KEY(request_id) REFERENCES prompt_request_records(id) ON DELETE CASCADE,
 INDEX idx_prompt_request_trace_ready(destination,exported_at,next_attempt_at,request_id)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS prompt_task_client_snapshots(
 request_id BIGINT NOT NULL PRIMARY KEY,conversation_group VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 turn_id TEXT NOT NULL,user_digest VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 started_at DATETIME(6) NOT NULL,finished_at DATETIME(6) NOT NULL,snapshot LONGTEXT NOT NULL,
 FOREIGN KEY(request_id) REFERENCES prompt_request_records(id) ON DELETE CASCADE,
 INDEX idx_prompt_task_client_digest(conversation_group,user_digest,started_at),INDEX idx_prompt_task_client_expiry(started_at)
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
}

func (db *DB) claimPromptRequestTraceMySQL(ctx context.Context, destination string, now, leaseUntil time.Time) (*PromptRequestTraceJob, error) {
	var job PromptRequestTraceJob
	var finished sql.NullTime
	var metrics string
	err := db.withWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT request_id,finished_at,delivery_try,COALESCE(metrics,'{}') FROM prompt_request_trace_exports
 WHERE destination=$1 AND exported_at IS NULL AND next_attempt_at<=$2 ORDER BY next_attempt_at,request_id LIMIT 1 FOR UPDATE`, destination, now).Scan(&job.RequestID, &finished, &job.DeliveryTry, &metrics); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE prompt_request_trace_exports SET next_attempt_at=$3,delivery_try=delivery_try+1 WHERE destination=$1 AND request_id=$2`, destination, job.RequestID, leaseUntil)
		job.DeliveryTry++
		return err
	})
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	job.FinishedAt = finished.Time
	if err := json.Unmarshal([]byte(metrics), &job.Metrics); err != nil {
		return nil, err
	}
	return &job, nil
}

// 2026-12-14 coder(lq): UNION of two ordinary GROUP BY queries replaces PostgreSQL GROUPING SETS; both share exactly the same filters and half-open interval.
func chartAggregationMySQLSQL(where string) string {
	aggregates := `,COUNT(*) AS requests, COALESCE(AVG(duration_ms),0) AS avg_latency,
 COALESCE(AVG(CASE WHEN first_token_ms>0 THEN first_token_ms END),0) AS avg_first_token_ms,
 COALESCE(SUM(input_tokens),0) AS input_tokens, COALESCE(SUM(output_tokens),0) AS output_tokens,
 COALESCE(SUM(reasoning_tokens),0) AS reasoning_tokens,COALESCE(SUM(cached_tokens),0) AS cached_tokens,
 COALESCE(SUM(CASE WHEN status_code>=400 AND status_code<500 THEN 1 ELSE 0 END),0) AS errors_4xx,
 COALESCE(SUM(CASE WHEN status_code>=500 AND status_code<600 THEN 1 ELSE 0 END),0) AS errors_5xx,
 COALESCE(SUM(user_billed),0) AS user_billed,COALESCE(SUM(account_billed),0) AS account_billed`
	return `SELECT 'timeline' AS row_kind,DATE_FORMAT(TIMESTAMPADD(SECOND,FLOOR(TIMESTAMPDIFF(SECOND,'1970-01-01 00:00:00',created_at)/($3*60))*($3*60),'1970-01-01 00:00:00'),'%Y-%m-%dT%H:%i:%sZ') AS row_key` + aggregates + `
 FROM usage_logs u WHERE ` + where + ` GROUP BY row_key
 UNION ALL SELECT 'model' AS row_kind,COALESCE(NULLIF(effective_model,''),NULLIF(model,''),'unknown') AS row_key` + aggregates + `
 FROM usage_logs u WHERE ` + where + ` GROUP BY row_key ORDER BY row_kind DESC, CASE WHEN row_kind='timeline' THEN row_key END,requests DESC,row_key`
}

// 2026-12-14 coder(lq): Bound the transfer before loading bodies; prefix accounting includes duplicates exactly like the upstream priority window.
func (db *DB) readPromptRequestTaskBodiesMySQL(ctx context.Context, ids []int64, budget int) (map[int64]PromptRequestBody, error) {
	result := make(map[int64]PromptRequestBody, len(ids))
	rows, err := db.conn.QueryContext(ctx, `SELECT id,LENGTH(body) FROM prompt_request_visible_records WHERE id IN (`+strings.Join(dbPlaceholders(false, 1, len(ids)), ",")+`)`, argsFromInt64s(ids)...)
	if err != nil {
		return nil, err
	}
	sizes := map[int64]int{}
	for rows.Next() {
		var id int64
		var size int
		if err := rows.Scan(&id, &size); err != nil {
			rows.Close()
			return nil, err
		}
		sizes[id] = size
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	admitted := make([]int64, 0, len(ids))
	used := 0
	for _, id := range ids {
		size, ok := sizes[id]
		if !ok || size > promptRequestTaskMaxBody {
			continue
		}
		used += size
		if used <= budget {
			admitted = append(admitted, id)
		}
	}
	if len(admitted) == 0 {
		return result, nil
	}
	rows, err = db.conn.QueryContext(ctx, `SELECT id,content_type,body FROM prompt_request_visible_records WHERE id IN (`+strings.Join(dbPlaceholders(false, 1, len(admitted)), ",")+`)`, argsFromInt64s(admitted)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b PromptRequestBody
		if err := rows.Scan(&b.ID, &b.ContentType, &b.Body); err != nil {
			return nil, err
		}
		result[b.ID] = b
	}
	return result, rows.Err()
}
