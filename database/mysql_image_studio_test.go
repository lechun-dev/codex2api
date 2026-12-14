package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestImageGenerationJobsMySQLDDLUsesLongText(t *testing.T) {
	ddl := imageGenerationJobsMySQLDDL()
	if !strings.Contains(ddl, "params_json LONGTEXT NULL") {
		t.Fatal("image job parameters must support image data URLs larger than MySQL TEXT")
	}
	assertNoMySQL56IncompatibleSQL(t, ddl)
}

func TestEnsureMySQLImageJobParamsLongText(t *testing.T) {
	for _, dataType := range []string{"tinytext", "text", "mediumtext", "longtext"} {
		for _, nullable := range []string{"YES", "NO"} {
			t.Run(dataType+"/"+nullable, func(t *testing.T) {
				capture := &mysqlCaptureDriver{queryRow: []driver.Value{dataType, "utf8mb4", "utf8mb4_unicode_ci", nullable}}
				db := newMySQLCaptureDB(t, capture)
				if err := db.ensureMySQLImageJobParamsLongText(context.Background()); err != nil {
					t.Fatal(err)
				}
				if dataType == "longtext" {
					if capture.execCount != 0 {
						t.Fatal("already-upgraded column must not execute ALTER")
					}
					return
				}
				nullability := "NULL"
				if nullable == "NO" {
					nullability = "NOT NULL"
				}
				want := "ALTER TABLE image_generation_jobs MODIFY COLUMN params_json LONGTEXT CHARACTER SET `utf8mb4` COLLATE `utf8mb4_unicode_ci` " + nullability
				if capture.execCount != 1 || strings.Join(strings.Fields(capture.query), " ") != want {
					t.Fatalf("unexpected migration (%d ALTERs): %s", capture.execCount, capture.query)
				}
				assertNoMySQL56IncompatibleSQL(t, capture.query)
			})
		}
	}
}

func TestEnsureMySQLImageJobParamsLongTextIsIdempotent(t *testing.T) {
	capture := &mysqlCaptureDriver{queryRows: [][]driver.Value{
		{"text", "utf8", "utf8_general_ci", "YES"},
		{"longtext", "utf8", "utf8_general_ci", "YES"},
	}}
	db := newMySQLCaptureDB(t, capture)
	for range 2 {
		if err := db.ensureMySQLImageJobParamsLongText(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if capture.execCount != 1 {
		t.Fatalf("repeated migration executed %d ALTERs, want 1", capture.execCount)
	}
}

func TestEnsureMySQLImageJobParamsLongTextErrors(t *testing.T) {
	t.Run("missing column", func(t *testing.T) {
		db := newMySQLCaptureDB(t, &mysqlCaptureDriver{})
		if err := db.ensureMySQLImageJobParamsLongText(context.Background()); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("error = %v, want sql.ErrNoRows", err)
		}
	})
	t.Run("unexpected type", func(t *testing.T) {
		capture := &mysqlCaptureDriver{queryRow: []driver.Value{"varchar", "utf8", "utf8_general_ci", "YES"}}
		db := newMySQLCaptureDB(t, capture)
		if err := db.ensureMySQLImageJobParamsLongText(context.Background()); err == nil || capture.execCount != 0 {
			t.Fatalf("unexpected type must fail without ALTER: %v", err)
		}
	})
	t.Run("ALTER fails", func(t *testing.T) {
		want := errors.New("metadata lock timeout")
		capture := &mysqlCaptureDriver{
			queryRow:   []driver.Value{"text", "utf8", "utf8_general_ci", "YES"},
			execErrors: map[int]error{1: want},
		}
		db := newMySQLCaptureDB(t, capture)
		if err := db.ensureMySQLImageJobParamsLongText(context.Background()); !errors.Is(err, want) {
			t.Fatalf("error = %v, want wrapped ALTER error", err)
		}
	})
}

// This DSN must point to an isolated schema without image_generation_jobs.
// The test creates and removes that table; it never calls the full app migration.
func imageJobMySQLTestDB(t *testing.T, ddl string) *DB {
	t.Helper()
	dsn := os.Getenv("CODEX2API_TEST_MYSQL_IMAGE_DSN")
	if dsn == "" {
		t.Skip("requires CODEX2API_TEST_MYSQL_IMAGE_DSN pointing to an isolated MySQL schema")
	}
	conn, err := sql.Open(mysqlDriverName, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	ctx := context.Background()
	var count int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='image_generation_jobs'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("refusing to modify existing image_generation_jobs; use an empty isolated test schema")
	}
	if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode='STRICT_TRANS_TABLES'"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.ExecContext(context.Background(), "DROP TABLE image_generation_jobs"); err != nil {
			t.Error(err)
		}
	})
	return &DB{conn: conn, driver: "mysql"}
}

func assertImageJobLargeParamsRoundTrip(t *testing.T, db *DB) {
	t.Helper()
	ctx := context.Background()
	params, err := json.Marshal(map[string]any{
		"prompt":       "edit reference image",
		"input_images": []string{"data:image/png;base64," + strings.Repeat("A", 128<<10)},
	})
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.InsertImageGenerationJob(ctx, ImageGenerationJobInput{
		Prompt: "edit reference image", ParamsJSON: string(params),
	})
	if err != nil {
		t.Fatalf("insert %d-byte image parameters: %v", len(params), err)
	}
	assertStored := func(want string) {
		t.Helper()
		var got string
		if err := db.conn.QueryRowContext(ctx, "SELECT params_json FROM image_generation_jobs WHERE id=$1", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want || !json.Valid([]byte(got)) {
			t.Fatalf("image parameters were changed or truncated: got %d bytes, want %d", len(got), len(want))
		}
	}
	assertStored(string(params))
	updated := strings.Replace(string(params), "edit reference image", "edit reference image again", 1)
	if err := db.UpdateImageGenerationJobParamsJSON(ctx, id, updated); err != nil {
		t.Fatalf("update large image parameters: %v", err)
	}
	assertStored(updated)
}

func TestImageJobMySQLFreshSchemaLargeParams(t *testing.T) {
	db := imageJobMySQLTestDB(t, imageGenerationJobsMySQLDDL())
	if err := db.ensureMySQLImageJobParamsLongText(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertImageJobLargeParamsRoundTrip(t, db)
}

func TestImageJobMySQLLegacySchemaLargeParams(t *testing.T) {
	for _, dataType := range []string{"TEXT", "MEDIUMTEXT"} {
		t.Run(dataType, func(t *testing.T) {
			ddl := strings.Replace(imageGenerationJobsMySQLDDL(), "params_json LONGTEXT NULL",
				"params_json "+dataType+" CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL", 1)
			db := imageJobMySQLTestDB(t, ddl)
			ctx := context.Background()
			id, err := db.InsertImageGenerationJob(ctx, ImageGenerationJobInput{Prompt: "existing job", ParamsJSON: `{"existing":true}`})
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := db.ensureMySQLImageJobParamsLongText(ctx); err != nil {
					t.Fatal(err)
				}
			}
			var kind, charset, collation, nullable string
			if err := db.conn.QueryRowContext(ctx, `SELECT DATA_TYPE,CHARACTER_SET_NAME,COLLATION_NAME,IS_NULLABLE
				FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
				AND TABLE_NAME='image_generation_jobs' AND COLUMN_NAME='params_json'`).Scan(&kind, &charset, &collation, &nullable); err != nil {
				t.Fatal(err)
			}
			if kind != "longtext" || charset != "utf8mb4" || collation != "utf8mb4_unicode_ci" || nullable != "YES" {
				t.Fatalf("unexpected upgraded definition: %s %s %s %s", kind, charset, collation, nullable)
			}
			var existing string
			if err := db.conn.QueryRowContext(ctx, "SELECT params_json FROM image_generation_jobs WHERE id=$1", id).Scan(&existing); err != nil {
				t.Fatal(err)
			}
			if existing != `{"existing":true}` {
				t.Fatal("migration changed existing image parameters")
			}
			assertImageJobLargeParamsRoundTrip(t, db)
		})
	}
}
