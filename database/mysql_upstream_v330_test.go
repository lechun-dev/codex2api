package database

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// 2026-12-14 coder(lq): The existing CI matrix executes the same fresh/upgrade, quota and replay coverage against real 5.6 and 8.0 servers.
func TestMySQL330Integration(t *testing.T) {
	dsn := mysqlTempDatabase(t, mysqlIntelligenceDSN(t))
	db, err := New("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := db.migrateMySQL(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.UpdateSystemSettings(ctx, &SystemSettings{SiteName: "330", UpstreamHeaderOverrides: map[string]string{"X-Source": "mysql"}, CodexImagesNativeEnabled: true, PersistentSettingsJSON: `{"background_responses_enabled":true}`}); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetSystemSettings(ctx)
	if err != nil || got.UpstreamHeaderOverrides["X-Source"] != "mysql" || !got.CodexImagesNativeEnabled {
		t.Fatalf("settings: %+v %v", got, err)
	}
	// 2026-12-14 coder(lq): A missing new nullable TEXT column must upgrade idempotently and get its Go fallback, not cause a scan failure.
	if _, err := db.conn.ExecContext(ctx, `ALTER TABLE system_settings DROP COLUMN upstream_header_overrides`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := db.migrateMySQL(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := db.GetSystemSettings(ctx); err != nil || len(got.UpstreamHeaderOverrides) != 0 {
		t.Fatalf("upgrade: %+v %v", got, err)
	}
	t.Run("weekly", func(t *testing.T) { runWeeklyResetSuite(t, db) })
	t.Run("task_client_report", func(t *testing.T) { runPromptTaskClientMatchesOnlyExistingTurnAndPrunes(t, db) })
	replica, err := New("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer replica.Close()
	t.Run("response_reservation", func(t *testing.T) { testResponseReservation(t, db, replica) })
	t.Run("response_settlement", func(t *testing.T) { testResponseSettlement(t, db, replica) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	id, err := db.InsertPromptRequest(ctx, PromptRequestBody{PromptRequestRecord: PromptRequestRecord{CreatedAt: now, Endpoint: "/v1/responses", Model: "gpt-6.3-astra", APIKey: "测试"}, ContentType: "application/json", Body: []byte(`{"input":"兼容🙂"}`)})
	if err != nil || id == 0 {
		t.Fatalf("record insert: %d %v", id, err)
	}
	record, err := db.GetPromptRequest(ctx, id)
	if err != nil || !bytes.Contains(record.Body, []byte("🙂")) {
		t.Fatalf("record: %+v %v", record, err)
	}
	if _, err := db.ListPromptRequestConversations(ctx, 0, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ReadPromptRequestTaskBodies(ctx, []int64{id}, 1024); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueuePromptRequestTraceBackfill(ctx, "project", []int64{id}, now); err != nil {
		t.Fatal(err)
	}
	job, err := db.ClaimPromptRequestTrace(ctx, "project", now, now.Add(time.Minute))
	if err != nil || job == nil || job.RequestID != id {
		t.Fatalf("claim: %+v %v", job, err)
	}
	if next, err := replica.ClaimPromptRequestTrace(ctx, "project", now, now.Add(time.Minute)); err != nil || next != nil {
		t.Fatalf("duplicate lease: %+v %v", next, err)
	}
	if err := db.FinishPromptRequestTrace(ctx, "project", job, "trace-1", now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.conn.ExecContext(ctx, `DELETE FROM prompt_request_records WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM prompt_request_trace_exports WHERE request_id=$1`, id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("cascade: %d %v", n, err)
	}
	blob := IPGeoDatabase{Revision: strings.Repeat("a", 64), SourceURL: "test", InstalledAt: now, Data: []byte{0, 1, 255}}
	if err := db.SaveIPGeoDatabase(ctx, blob); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetIPGeoDatabase(ctx, true); err != nil || got == nil || !bytes.Equal(got.Data, blob.Data) {
		t.Fatalf("IP blob: %+v %v", got, err)
	}
	t.Run("filtered_chart_values", func(t *testing.T) {
		// 2026-12-14 coder(lq): Assert shared filters, half-open boundaries and UTC buckets with real rows, not just successful SQL parsing.
		start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		for _, row := range []struct {
			minute int
			status int
			model  string
		}{{5, 200, "chart330"}, {65, 500, "chart330"}, {120, 200, "chart330"}, {10, 499, "chart330"}, {10, 200, "other"}} {
			_, err := db.conn.ExecContext(ctx, `INSERT INTO usage_logs(created_at,status_code,model,effective_model,input_tokens,output_tokens,cached_tokens,user_billed,account_billed,first_token_ms)
			VALUES($1,$2,$3,$3,100,20,50,2,1,30)`, db.timeArg(start.Add(time.Duration(row.minute)*time.Minute)), row.status, row.model)
			if err != nil {
				t.Fatal(err)
			}
		}
		chart, err := db.GetChartAggregationFiltered(ctx, start, start.Add(2*time.Hour), 60, "", UsageLogFilter{Model: "chart330"})
		if err != nil {
			t.Fatal(err)
		}
		if len(chart.Timeline) != 2 || len(chart.Models) != 1 {
			t.Fatalf("chart dimensions: %+v", chart)
		}
		for i, point := range chart.Timeline {
			if point.Bucket != start.Add(time.Duration(i)*time.Hour).Format("2006-01-02T15:04:05Z") || point.Requests != 1 || point.InputTokens != 100 || point.CachedTokens != 50 || point.UserBilled != 2 || point.AccountBilled != 1 || point.AvgFirstTokenMs != 30 {
				t.Fatalf("bucket %d: %+v", i, point)
			}
		}
		if point := chart.Models[0]; point.Model != "chart330" || point.Requests != 2 || point.Tokens != 240 || point.ErrorCount != 1 || point.UserBilled != 4 {
			t.Fatalf("model: %+v", point)
		}
	})
	key, err := db.InsertAPIKey(ctx, "recorded key", "sk-mysql330-recording")
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"messages":[{"role":"user","content":"request one"}],"client_metadata":{"session_id":"session-330"}}`)
	recorded, err := db.InsertPromptRequest(ctx, PromptRequestBody{PromptRequestRecord: PromptRequestRecord{CreatedAt: now, Endpoint: "/v1/chat/completions", Transport: "http", APIKey: "recorded key"}, APIKeyID: key, Body: body, ConversationGroup: PromptRequestConversationGroup(body, key)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.IndexPromptRequestChat(ctx, recorded, body); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ReadPromptRequestTaskRows(ctx, recorded, 0, true, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetPromptRequestExcludedKeys(ctx, []int64{key}); err != nil {
		t.Fatal(err)
	}
	if visible, err := db.GetPromptRequest(ctx, recorded); err == nil || visible.ID != 0 {
		t.Fatalf("excluded recording remains visible: %+v %v", visible, err)
	}
	if _, err := db.StorePromptTaskClientSnapshot(ctx, []string{PromptRequestConversationGroup(body, key)}, PromptTaskClientUserDigest("request one"), PromptTaskClientSnapshot{TurnID: "turn", StartedAt: now, FinishedAt: &now, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetPromptRequestRetentionDays(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.PurgeExpiredPromptRequests(ctx, now.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	native, err := db.InsertAccountWithCredentials(ctx, "model sync", map[string]any{"refresh_token": "test-owned-token", "allowed_api_key_ids": []int64{key}}, "")
	if err != nil {
		t.Fatal(err)
	}
	state, saved, err := db.SaveCodexAccountModels(ctx, native, []string{"gpt-6.3-astra"}, nil, false, false)
	if err != nil || !saved || len(state.Models) != 1 {
		t.Fatalf("models: %+v %t %v", state, saved, err)
	}
	row, err := db.GetAccountByID(ctx, native)
	if err != nil || row.GetCredential("refresh_token") != "test-owned-token" || row.Credentials["allowed_api_key_ids"] == nil {
		t.Fatalf("credential preservation: %v", err)
	}

	rows, err := db.conn.QueryContext(ctx, `SELECT t.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES t WHERE t.TABLE_SCHEMA=DATABASE() AND t.TABLE_TYPE='BASE TABLE' AND NOT EXISTS(SELECT 1 FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS c WHERE c.TABLE_SCHEMA=t.TABLE_SCHEMA AND c.TABLE_NAME=t.TABLE_NAME AND c.CONSTRAINT_TYPE='PRIMARY KEY')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatal(err)
		}
		t.Errorf("table without primary key: %s", table)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
