package database

import (
	"bytes"
	"context"
	"database/sql"
	"strconv"
	"testing"
	"time"
)

// 2026-12-14 coder(lq): Exercise the actual error-summary SQL and require view reads to avoid the server's prepared-statement metadata path (1615 on older 5.6).
func TestMySQL330ReadRegressionIntegration(t *testing.T) {
	dsn := mysqlTempDatabase(t, mysqlIntelligenceDSN(t))
	db, err := New("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	t.Run("error_summary", func(t *testing.T) {
		start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		for _, row := range []struct{ status, duration int }{{401, 100}, {429, 200}, {500, 300}, {499, 401}, {200, 900}} {
			if _, err := db.conn.ExecContext(ctx, `INSERT INTO usage_logs(created_at,status_code,duration_ms,model) VALUES($1,$2,$3,$4)`, db.timeArg(start.Add(10*time.Minute)), row.status, row.duration, "read-regression"); err != nil {
				t.Fatal(err)
			}
		}
		stream := false
		filter := UsageLogFilter{Start: start, End: start.Add(time.Hour), Model: "read-regression", StreamOnly: &stream}
		check := func() {
			t.Helper()
			got, err := db.GetUsageErrorSummary(ctx, filter)
			if err != nil {
				t.Fatal(err)
			}
			if got.TotalErrors != 4 || got.Status4xx != 3 || got.Status5xx != 1 || got.Unauthorized != 1 || got.RateLimited != 1 || got.Canceled != 1 || got.AvgDurationMs != 250.25 {
				t.Fatalf("summary: %+v", got)
			}
		}
		check()
		if err := db.RebuildUsageHourlyRollup(ctx); err != nil {
			t.Fatal(err)
		}
		if !db.usageHourlyRollupUsable(ctx) {
			t.Fatal("rollup not ready")
		}
		filter.StreamOnly = nil
		if !db.usageLogFilterRollupPlan(ctx, filter).useRollup {
			t.Fatal("summary must exercise the hourly rollup branch")
		}
		check()
		filter.Model = "absent"
		got, err := db.GetUsageErrorSummary(ctx, filter)
		if err != nil || got.TotalErrors != 0 || got.AvgDurationMs != 0 {
			t.Fatalf("empty summary: %+v %v", got, err)
		}
	})
	t.Run("visible_records_without_server_prepare", func(t *testing.T) {
		// 2026-12-14 coder(lq): A dedicated read handle has no background workers, so session counters cannot be polluted by unrelated rollup repair queries.
		conn, err := sql.Open(mysqlDriverName, dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetMaxOpenConns(1)
		conn.SetMaxIdleConns(1)
		reader := &DB{conn: conn, driver: "mysql"}
		now := time.Now().UTC().Truncate(time.Microsecond)
		id, err := db.InsertPromptRequest(ctx, PromptRequestBody{PromptRequestRecord: PromptRequestRecord{CreatedAt: now, Endpoint: "/v1/responses", APIKey: "测试'\\?🙂"}, ContentType: "application/json", Body: []byte(`{"input":"quoted ' \\ ? 🙂"}`)})
		if err != nil {
			t.Fatal(err)
		}
		hidden, err := db.InsertPromptRequest(ctx, PromptRequestBody{PromptRequestRecord: PromptRequestRecord{CreatedAt: now, Endpoint: "/v1/responses"}, Body: []byte(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.conn.ExecContext(ctx, `UPDATE prompt_request_records SET recording_hidden=TRUE WHERE id=$1`, hidden); err != nil {
			t.Fatal(err)
		}
		prepared := func() int64 {
			t.Helper()
			var name, value string
			if err := reader.conn.QueryRowContext(ctx, `SHOW SESSION STATUS LIKE 'Com_stmt_prepare'`).Scan(&name, &value); err != nil {
				t.Fatal(err)
			}
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		before := prepared()
		for i := 0; i < 3; i++ {
			rows, err := reader.ListPromptRequests(ctx, 0, 10)
			if err != nil || len(rows) != 1 || rows[0].ID != id {
				t.Fatalf("list: %+v %v", rows, err)
			}
			groups, err := reader.ListPromptRequestConversations(ctx, 0, 10)
			if err != nil || len(groups) != 1 || groups[0].ID != id {
				t.Fatalf("conversations: %+v %v", groups, err)
			}
			record, err := reader.GetPromptRequest(ctx, id)
			if err != nil || record.APIKey != "测试'\\?🙂" {
				t.Fatalf("record escaping: %+v %v", record.PromptRequestRecord, err)
			}
		}
		if after := prepared(); after != before {
			t.Fatalf("view reads used server prepare: before=%d after=%d", before, after)
		}
		// 2026-12-14 coder(lq): Verify driver escaping in both SQL modes, including repeated/reordered $n parameters and binary bodies; never interpolate user input ourselves.
		var originalMode string
		if err := reader.conn.QueryRowContext(ctx, `SELECT @@SESSION.sql_mode`).Scan(&originalMode); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := reader.conn.ExecContext(ctx, `SET SESSION sql_mode=$1`, originalMode); err != nil {
				t.Error(err)
			}
		}()
		for _, mode := range []string{"", "NO_BACKSLASH_ESCAPES"} {
			if _, err := reader.conn.ExecContext(ctx, `SET SESSION sql_mode=$1`, mode); err != nil {
				t.Fatal(err)
			}
			payload := "测试'\\\x00?🙂'); DROP TABLE prompt_request_records; --"
			blob := []byte{0, 39, 92, 255, 63}
			var got, repeated string
			var binary []byte
			before := prepared()
			if err := reader.conn.QueryRowContext(ctx, `SELECT $2,$1,$2 FROM prompt_request_visible_records WHERE id=$3`, blob, payload, id).Scan(&got, &binary, &repeated); err != nil {
				t.Fatal(err)
			}
			if got != payload || repeated != payload || !bytes.Equal(binary, blob) {
				t.Fatalf("parameter escaping failed in mode %q", mode)
			}
			if after := prepared(); after != before {
				t.Fatalf("view read used server prepare in mode %q", mode)
			}
		}
	})
}
