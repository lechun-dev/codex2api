package database

import (
	"context"
	"fmt"
	"strings"
)

// Keep fresh MySQL image-job schemas and upgrade tests on the same DDL.
func imageGenerationJobsMySQLDDL() string {
	return `CREATE TABLE IF NOT EXISTS image_generation_jobs (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			status VARCHAR(32) NOT NULL DEFAULT 'queued',
			prompt MEDIUMTEXT NOT NULL,
			params_json LONGTEXT NULL,
			api_key_id BIGINT DEFAULT 0,
			api_key_name VARCHAR(255) DEFAULT '',
			api_key_masked VARCHAR(64) DEFAULT '',
			error_message TEXT NULL,
			duration_ms INT DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			started_at DATETIME NULL,
			completed_at DATETIME NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8`
}

// Image edit requests can persist base64 references well beyond TEXT's 64 KiB
// limit. Check metadata first so already-upgraded databases do not ALTER on
// every startup. Keep the column's existing encoding and nullability.
func (db *DB) ensureMySQLImageJobParamsLongText(ctx context.Context) error {
	var dataType, charset, collation, nullable string
	if err := db.conn.QueryRowContext(ctx, `
		SELECT DATA_TYPE, CHARACTER_SET_NAME, COLLATION_NAME, IS_NULLABLE
		FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = 'image_generation_jobs'
		  AND COLUMN_NAME = 'params_json'
	`).Scan(&dataType, &charset, &collation, &nullable); err != nil {
		return fmt.Errorf("inspect image_generation_jobs.params_json: %w", err)
	}
	switch strings.ToLower(dataType) {
	case "longtext":
		return nil
	case "tinytext", "text", "mediumtext":
		// Only widen legacy text columns; do not reinterpret unexpected types.
	default:
		return fmt.Errorf("unexpected image_generation_jobs.params_json type %q", dataType)
	}
	nullability := "NULL"
	if nullable == "NO" {
		nullability = "NOT NULL"
	} else if nullable != "YES" {
		return fmt.Errorf("unexpected image_generation_jobs.params_json nullability %q", nullable)
	}
	quoteIdentifier := func(value string) string {
		return "`" + strings.ReplaceAll(value, "`", "``") + "`"
	}
	_, err := db.conn.ExecContext(ctx, `ALTER TABLE image_generation_jobs
		MODIFY COLUMN params_json LONGTEXT CHARACTER SET `+quoteIdentifier(charset)+
		` COLLATE `+quoteIdentifier(collation)+` `+nullability)
	if err != nil {
		return fmt.Errorf("widen image_generation_jobs.params_json: %w", err)
	}
	return nil
}
