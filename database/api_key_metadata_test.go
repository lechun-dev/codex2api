package database

import (
	"database/sql/driver"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/codex2api/security"
)

// 2026-12-14 coder(lq): Live keys must never enter the expensive historical-label fallback, even when their current name is empty.
func TestAPIKeyMetadataLiveQueryDoesNotReadHistory(t *testing.T) {
	capture := &mysqlCaptureDriver{queryRow: []driver.Value{int64(7), "", "sk-test-current"}}
	db := newMySQLCaptureDB(t, capture)
	got, err := db.usageAPIKeyMetadata(t.Context(), []int64{7, 7, 0, -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(capture.queries) != 1 || strings.Contains(capture.queries[0], "usage_logs") {
		t.Fatalf("live keys must use only one primary-key lookup: %v", capture.queries)
	}
	if len(capture.args) != 1 || capture.args[0].Value != int64(7) {
		t.Fatalf("IDs must be positive and deduplicated: %v", capture.args)
	}
	if got[7].masked != security.MaskAPIKey("sk-test-current") || got[7].name != "" {
		t.Fatalf("current identity not preserved: %+v", got[7])
	}
}

func TestAPIKeyMetadataFallbackOnlyQueriesMissingIDs(t *testing.T) {
	capture := &mysqlCaptureDriver{queryRows: [][]driver.Value{
		{int64(7), "current", "sk-test-current"},
		{int64(8), "historical", "historical-mask"},
	}}
	db := newMySQLCaptureDB(t, capture)
	got, err := db.usageAPIKeyMetadata(t.Context(), []int64{7, 8, 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(capture.queries) != 2 || len(capture.args) != 1 || capture.args[0].Value != int64(8) {
		t.Fatalf("history must only receive the missing ID: %v / %v", capture.queries, capture.args)
	}
	if got[7].name != "current" || got[8].name != "historical" || got[8].masked != "historical-mask" {
		t.Fatalf("mixed live/deleted identities: %+v", got)
	}
}

func TestAPIKeyMetadataFallbackSQLIsBounded(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	db := newMySQLCaptureDB(t, capture)
	ids := make([]int64, 260)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	got, err := db.usageAPIKeyMetadata(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(ids) || len(capture.queries) != 6 {
		t.Fatalf("expected three live and three history batches, got %d identities / %d queries", len(got), len(capture.queries))
	}
	for _, q := range capture.queries {
		assertNoMySQL56IncompatibleSQL(t, q)
		if strings.Contains(q, "LEFT JOIN") || strings.Contains(q, "WITH wanted") {
			t.Fatalf("correlated fallback returned: %s", q)
		}
		if strings.Contains(q, "usage_logs") && (!strings.Contains(q, "UNION ALL") || !strings.Contains(q, "ORDER BY l.api_key_id DESC, l.created_at DESC, l.id DESC")) {
			t.Fatalf("unbounded or unordered history: %s", q)
		}
	}
}

func TestAPIKeyMetadataHistory(t *testing.T) {
	db, err := New("sqlite", filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testAPIKeyMetadataHistory(t, db)
}

func TestMySQLAPIKeyMetadataIntegration(t *testing.T) {
	db, err := New("mysql", mysqlTempDatabase(t, mysqlIntelligenceDSN(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	testAPIKeyMetadataHistory(t, db)
	testUsageStatsGroupRenamedAPIKeysByID(t, db)
}

func testAPIKeyMetadataHistory(t *testing.T, db *DB) {
	t.Helper()
	ctx := t.Context()
	live, err := db.InsertAPIKey(ctx, "当前名称", "sk-test-live-metadata")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := db.InsertAPIKey(ctx, "已删除", "sk-test-deleted-metadata")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	insert := func(id int64, name, masked string, status int, at time.Time) {
		t.Helper()
		_, err := db.conn.ExecContext(ctx, `INSERT INTO usage_logs(api_key_id,api_key_name,api_key_masked,status_code,created_at) VALUES($1,$2,$3,$4,$5)`, id, name, masked, status, db.timeArg(at))
		if err != nil {
			t.Fatal(err)
		}
	}
	insert(live, "旧名", "old-mask", 200, now)
	insert(deleted, "older", "older-mask", 200, now.Add(-time.Second))
	insert(deleted, "同秒前一条", "first-mask", 200, now)
	insert(deleted, "最新中文", "latest-mask", 500, now)
	insert(deleted, "取消不参与", "cancelled", 499, now.Add(time.Second))
	insert(deleted, "", "", 200, now.Add(2*time.Second))
	if err := db.DeleteAPIKey(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	// Exercise more than two batches, including missing IDs with no historical snapshot.
	ids := []int64{live, deleted, live, 0, -1}
	for i := 0; i < 260; i++ {
		ids = append(ids, int64(1000000+i))
	}
	got, err := db.usageAPIKeyMetadata(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 262 {
		t.Fatalf("identity count: %d", len(got))
	}
	if got[live].name != "当前名称" || got[live].masked != security.MaskAPIKey("sk-test-live-metadata") {
		t.Fatalf("live identity: %+v", got[live])
	}
	if got[deleted].name != "最新中文" || got[deleted].masked != "latest-mask" {
		t.Fatalf("deleted identity: %+v", got[deleted])
	}
	if got[1000000] != (usageAPIKeyIdentity{id: 1000000}) {
		t.Fatalf("missing identity: %+v", got[1000000])
	}
	empty, err := db.usageAPIKeyMetadata(ctx, []int64{0, -1})
	if err != nil || len(empty) != 0 {
		t.Fatalf("invalid IDs: %+v %v", empty, err)
	}
	// The live-only result must not change when unrelated historical rows exist.
	liveOnly, err := db.usageAPIKeyMetadata(ctx, []int64{live})
	if err != nil || !reflect.DeepEqual(liveOnly[live], got[live]) {
		t.Fatalf("live-only identity: %+v %v", liveOnly, err)
	}
}
