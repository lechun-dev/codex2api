package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTrustSchemaCaptureDB(t *testing.T, capture *mysqlCaptureDriver) *DB {
	t.Helper()
	name := fmt.Sprintf("trust-schema-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(name, capture)
	conn, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &DB{conn: conn, driver: "postgres"}
}

// 2026-12-14 coder(lq): Successful initialization is cached per DB, not globally; concurrent callers must not repeat DDL.
func TestPromptRiskTrustSchemaInitializesOncePerDB(t *testing.T) {
	for _, dialect := range []string{"postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			for i := 0; i < 2; i++ {
				capture := &mysqlCaptureDriver{queryRow: []driver.Value{int64(1)}}
				var db *DB
				if dialect == "mysql" {
					db = newMySQLCaptureDB(t, capture)
				} else {
					db = newTrustSchemaCaptureDB(t, capture)
				}
				var wg sync.WaitGroup
				errs := make(chan error, 32)
				for j := 0; j < cap(errs); j++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						errs <- db.ensurePromptRiskTrustTables(t.Context())
					}()
				}
				wg.Wait()
				close(errs)
				for err := range errs {
					if err != nil {
						t.Fatal(err)
					}
				}
				if len(capture.queries) != 8 {
					t.Fatalf("DB %d: got %d schema statements, want one complete initialization (8)", i, len(capture.queries))
				}
				if dialect == "mysql" {
					for _, query := range capture.queries {
						assertNoMySQL56IncompatibleSQL(t, query)
					}
				}
			}
		})
	}
}

func TestPromptRiskTrustSchemaRetriesPartialFailure(t *testing.T) {
	want := errors.New("temporary schema failure")
	capture := &mysqlCaptureDriver{execErrors: map[int]error{8: want}}
	db := newTrustSchemaCaptureDB(t, capture)
	if err := db.ensurePromptRiskTrustTables(t.Context()); !errors.Is(err, want) {
		t.Fatalf("partial failure: %v", err)
	}
	if err := db.ensurePromptRiskTrustTables(t.Context()); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if err := db.ensurePromptRiskTrustTables(t.Context()); err != nil {
		t.Fatal(err)
	}
	if capture.execCount != 16 {
		t.Fatalf("got %d schema statements, want failed attempt + successful retry only", capture.execCount)
	}
}

func TestPromptRiskTrustSchemaRetriesCancelledContext(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	db := newTrustSchemaCaptureDB(t, capture)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := db.ensurePromptRiskTrustTables(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled initialization: %v", err)
	}
	if err := db.ensurePromptRiskTrustTables(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := db.ensurePromptRiskTrustTables(t.Context()); err != nil {
		t.Fatal(err)
	}
	if capture.execCount != 8 {
		t.Fatalf("cancelled attempt must not poison initialization: %d statements", capture.execCount)
	}
}

func TestPromptRiskTrustSchemaUnavailableDB(t *testing.T) {
	for _, db := range []*DB{nil, {}} {
		if err := db.ensurePromptRiskTrustTables(t.Context()); err == nil {
			t.Fatal("unavailable database must fail without caching success")
		}
	}
}

func TestMySQLPromptRiskTrustSchemaIntegration(t *testing.T) {
	db, err := New("mysql", mysqlTempDatabase(t, mysqlIntelligenceDSN(t)))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	policy, err := db.UpsertPromptRiskTrustPolicy(ctx, PromptRiskTrustPolicyInput{
		SubjectType: PromptRiskSubjectNewAPIUser, SubjectKey: "schema-test-user", Reason: "兼容性测试",
		RiskThreshold: 35, ValidUntil: time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for i := 0; i < 20; i++ {
		if err := db.ensurePromptRiskTrustTables(ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("20 warm schema checks: %s", time.Since(start))
	if err := db.RecordPromptRiskTrustBypass(ctx, policy.ID, policy.SubjectType, policy.SubjectKey, "request-test"); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetPromptRiskTrustPolicy(ctx, policy.SubjectType, policy.SubjectKey)
	if err != nil || got == nil || got.BypassCount != 1 {
		t.Fatalf("cached schema must preserve auditing: %+v / %v", got, err)
	}
}
