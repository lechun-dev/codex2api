package database_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/database"
	mysql "github.com/go-sql-driver/mysql"
)

// 2026-12-14 coder(lq): Exercise the real account-store startup boundary with an existing settings row, before a full settings write hides nullable upgrade columns.
func TestMySQLAccountStoreStartupIntegration(t *testing.T) {
	dsn := os.Getenv("CODEX2API_MYSQL_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("CODEX2API_TEST_MYSQL_DSN")
	}
	if dsn == "" {
		t.Skip("requires an isolated MySQL test instance with CREATE DATABASE permission")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("c2a_startup_%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name+" CHARACTER SET utf8 COLLATE utf8_general_ci"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	}()
	cfg.DBName = name
	db, err := database.New("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.UpdateClaudeConfig(ctx, "{}"); err != nil {
		t.Fatal(err)
	}
	settings, err := db.GetSystemSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(db, nil, settings)
	defer store.Stop()
	if err := store.Init(ctx); err != nil {
		t.Fatalf("account store must start with NULL upgrade settings: %v", err)
	}
}
