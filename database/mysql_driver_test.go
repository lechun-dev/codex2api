package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var mysqlCaptureDriverSequence uint64

func TestRewriteSQLForMySQLPlaceholdersAndCasts(t *testing.T) {
	got := rewriteSQLForMySQL(`SELECT LOWER(COALESCE(CAST(a.credentials AS TEXT), '')) FROM accounts WHERE id = $1`)
	want := `SELECT LOWER(COALESCE(CAST(a.credentials AS CHAR), '')) FROM accounts WHERE id = ?`
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestRewriteSQLForMySQLJSONCasts(t *testing.T) {
	got := rewriteSQLForMySQL(`UPDATE accounts SET credentials = $1::jsonb WHERE id = $2`)
	want := `UPDATE accounts SET credentials = ? WHERE id = ?`
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestRewriteModelCooldownInsertForMySQL56(t *testing.T) {
	got := rewriteSQLForMySQL(`INSERT INTO system_settings (id) VALUES (1) ON CONFLICT(id) DO NOTHING`)
	if !strings.Contains(got, "INSERT IGNORE INTO system_settings") {
		t.Fatalf("model cooldown insert was not rewritten for MySQL: %s", got)
	}
	assertNoMySQL56IncompatibleSQL(t, got)
}

func TestAPIKeyAuthCacheStateDDLUsesMySQL56Syntax(t *testing.T) {
	query := apiKeyAuthCacheStateMySQLDDL()
	for _, fragment := range []string{
		"CREATE TABLE IF NOT EXISTS api_key_auth_cache_state",
		"namespace VARCHAR(64) CHARACTER SET ascii NOT NULL",
		"ENGINE=InnoDB DEFAULT CHARSET=utf8",
	} {
		if !strings.Contains(query, fragment) {
			t.Fatalf("API key auth cache DDL missing %q: %s", fragment, query)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, query)
}

func TestAccountChannelPredicateUsesMySQL56CompatibleSQL(t *testing.T) {
	db := &DB{driver: "mysql"}
	got := db.accountUpstreamTypeIsGrokPredicate()

	for _, fragment := range []string{"CAST(credentials AS CHAR)", "REGEXP", "[[:space:]]"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("MySQL account channel predicate missing %q: %s", fragment, got)
		}
	}
	for _, incompatible := range []string{"JSON_EXTRACT", "->>"} {
		if strings.Contains(strings.ToUpper(got), strings.ToUpper(incompatible)) {
			t.Fatalf("MySQL 5.6 incompatible syntax %q leaked into predicate: %s", incompatible, got)
		}
	}
}

func TestListActiveByChannelGeneratesMySQL56CompatibleSQL(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	if _, err := db.ListActiveByChannel(context.Background(), UpstreamChannelGrok); err != nil {
		t.Fatalf("ListActiveByChannel() error = %v", err)
	}

	for _, fragment := range []string{"CAST(credentials AS CHAR)", "REGEXP", "[[:space:]]"} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("rewritten channel query missing %q: %s", fragment, capture.query)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
}

func TestListAccountListProjectionGeneratesMySQL56CompatibleSQL(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	if _, err := db.ListAccountListProjection(context.Background(), UpstreamChannelGrok); err != nil {
		t.Fatalf("ListAccountListProjection() error = %v", err)
	}
	for _, fragment := range []string{
		"CAST(credentials AS CHAR)",
		"REGEXP",
		"FROM accounts",
		"credentials",
		"ORDER BY id",
	} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("MySQL account projection query missing %q: %s", fragment, capture.query)
		}
	}
	for _, incompatible := range []string{"JSONB", "JSONB_TO_RECORD", "CROSS JOIN LATERAL", "->>"} {
		if strings.Contains(strings.ToUpper(capture.query), strings.ToUpper(incompatible)) {
			t.Fatalf("MySQL account projection query contains PostgreSQL syntax %q: %s", incompatible, capture.query)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
}

func TestListAPIKeyAccountStatsGeneratesMySQL56CompatibleSQL(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	if _, err := db.ListAPIKeyAccountStats(context.Background(), 7, start, end); err != nil {
		t.Fatalf("ListAPIKeyAccountStats() error = %v", err)
	}

	for _, fragment := range []string{"CAST(a.credentials AS CHAR)", "api_key_id = ?", "created_at >= ?", "created_at < ?", "FROM ("} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("rewritten API key account query missing %q: %s", fragment, capture.query)
		}
	}
	if strings.Contains(strings.ToUpper(capture.query), "WITH AGGREGATED") {
		t.Fatalf("MySQL 5.6 query still uses a CTE: %s", capture.query)
	}
	if got := strings.Count(capture.query, "?"); got != 3 {
		t.Fatalf("rewritten API key account placeholder count = %d, want 3: %s", got, capture.query)
	}
	if len(capture.args) != 3 || capture.args[0].Value != int64(7) {
		t.Fatalf("rewritten API key account args = %#v", capture.args)
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
}

func TestAttachAPIKeyAccountGroupsGeneratesMySQL56CompatibleSQL(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	items := []APIKeyAccountStat{{AccountID: 11}, {AccountID: 22}, {AccountID: 11}}
	if err := db.attachAPIKeyAccountGroups(context.Background(), items); err != nil {
		t.Fatalf("attachAPIKeyAccountGroups() error = %v", err)
	}

	if !strings.Contains(capture.query, "m.account_id IN (?,?)") {
		t.Fatalf("rewritten account group query has unexpected placeholders: %s", capture.query)
	}
	if len(capture.args) != 2 || capture.args[0].Value != int64(11) || capture.args[1].Value != int64(22) {
		t.Fatalf("rewritten account group args = %#v", capture.args)
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
}

func TestRewriteSQLForMySQLRepeatedPlaceholders(t *testing.T) {
	query, order := rewriteSQLForMySQLWithParamOrder(`SELECT $1, $2, $2 FROM usage_logs WHERE created_at >= $1`)
	wantQuery := `SELECT ?, ?, ? FROM usage_logs WHERE created_at >= ?`
	if query != wantQuery {
		t.Fatalf("query = %q, want %q", query, wantQuery)
	}
	wantOrder := []int{1, 2, 2, 1}
	if len(order) != len(wantOrder) {
		t.Fatalf("order len = %d, want %d: %v", len(order), len(wantOrder), order)
	}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("order = %v, want %v", order, wantOrder)
		}
	}

	args, err := rewriteMySQLArgs([]driver.NamedValue{
		{Ordinal: 1, Value: "start"},
		{Ordinal: 2, Value: "minute"},
	}, order)
	if err != nil {
		t.Fatalf("rewriteMySQLArgs() error = %v", err)
	}
	gotValues := []interface{}{args[0].Value, args[1].Value, args[2].Value, args[3].Value}
	wantValues := []interface{}{"start", "minute", "minute", "start"}
	for i := range wantValues {
		if gotValues[i] != wantValues[i] {
			t.Fatalf("args values = %v, want %v", gotValues, wantValues)
		}
		if args[i].Ordinal != i+1 {
			t.Fatalf("arg %d ordinal = %d, want %d", i, args[i].Ordinal, i+1)
		}
	}
}

func TestRewriteSQLForMySQLUpsert(t *testing.T) {
	got := rewriteSQLForMySQL(`
		INSERT INTO model_registry (id, enabled)
		VALUES ($1, $2)
		ON CONFLICT (id) DO UPDATE SET
			enabled = EXCLUDED.enabled
	`)
	if !containsAll(got, "ON DUPLICATE KEY UPDATE", "enabled = VALUES(enabled)", "VALUES (?, ?)") {
		t.Fatalf("unexpected MySQL upsert rewrite: %s", got)
	}
}

func TestRewriteSQLForMySQLUpsertDoesNotRewriteLiteralsOrComments(t *testing.T) {
	got := rewriteSQLForMySQL(`
		INSERT INTO model_registry (id, enabled)
		VALUES ($1, $2)
		-- excluded.comment should remain unchanged
		ON CONFLICT (id) DO UPDATE SET
			enabled = excluded.enabled,
			label = 'excluded.label'
	`)
	for _, want := range []string{
		"enabled = VALUES(enabled)",
		"-- excluded.comment should remain unchanged",
		"label = 'excluded.label'",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten upsert missing %q: %s", want, got)
		}
	}
}

func TestRewriteSQLForMySQLUpsertKeepsParameterOrder(t *testing.T) {
	got, order := rewriteSQLForMySQLWithParamOrder(`
		INSERT INTO model_registry (id, enabled)
		VALUES ($2, $1)
		ON CONFLICT (id) DO UPDATE SET enabled = excluded.enabled
	`)
	if !strings.Contains(got, "VALUES (?, ?)") || !strings.Contains(got, "enabled = VALUES(enabled)") {
		t.Fatalf("unexpected MySQL upsert rewrite: %s", got)
	}
	wantOrder := []int{2, 1}
	if len(order) != len(wantOrder) {
		t.Fatalf("parameter order = %v, want %v", order, wantOrder)
	}
	for i, want := range wantOrder {
		if order[i] != want {
			t.Fatalf("parameter order = %v, want %v", order, wantOrder)
		}
	}
}

func TestRewriteSQLForMySQLModelRequestCounterUpsert(t *testing.T) {
	got := rewriteSQLForMySQL(`INSERT INTO api_key_model_request_counters (api_key_id,rule_id,window_start,reset_at,used_requests) VALUES ($1,$2,$3,$4,1) ON CONFLICT (api_key_id,rule_id,window_start) DO UPDATE SET used_requests=used_requests+1`)
	if !strings.Contains(got, "ON DUPLICATE KEY UPDATE used_requests=used_requests+1") {
		t.Fatalf("unexpected MySQL model request counter upsert: %s", got)
	}
	if strings.Contains(got, "api_key_model_request_counters.used_requests") {
		t.Fatalf("MySQL upsert retained a table-qualified assignment: %s", got)
	}
	assertNoMySQL56IncompatibleSQL(t, got)
}

func TestModelCapabilitiesMySQLDDLUsesMySQL56Types(t *testing.T) {
	ddl := modelCapabilitiesMySQLDDL()
	for _, want := range []string{"CREATE TABLE IF NOT EXISTS model_capability_snapshots", "MEDIUMTEXT", "ENGINE=InnoDB", "DEFAULT CHARSET=utf8"} {
		if !strings.Contains(ddl, want) {
			t.Fatalf("MySQL model capabilities DDL missing %q: %s", want, ddl)
		}
	}
	for _, incompatible := range []string{"REFERENCES", "ON CONFLICT", "JSONB", "TIMESTAMPTZ"} {
		if strings.Contains(strings.ToUpper(ddl), incompatible) {
			t.Fatalf("MySQL model capabilities DDL contains incompatible syntax %q: %s", incompatible, ddl)
		}
	}
}

func TestCodexClientVersionCacheMySQLDDLUsesMySQL56Types(t *testing.T) {
	ddl := codexClientVersionCacheMySQLDDL()
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS codex_client_version_cache",
		"client_kind VARCHAR(64) CHARACTER SET ascii NOT NULL",
		"target_platform VARCHAR(64) CHARACTER SET ascii NOT NULL",
		"payload MEDIUMTEXT NOT NULL",
		"PRIMARY KEY (client_kind, target_platform)",
		"ENGINE=InnoDB DEFAULT CHARSET=utf8",
	} {
		if !strings.Contains(ddl, want) {
			t.Fatalf("MySQL client version cache DDL missing %q: %s", want, ddl)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, ddl)
}

func TestHydrateGrokDisplayUsesMySQL56CompatibleSQL(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	capture := &mysqlCaptureDriver{
		queryRows: [][]driver.Value{
			{int64(7), int64(1), "settings", "ok", int64(200), `{"subscription_tier_display":" SuperGrok "}`, now, now.Add(time.Hour)},
			{int64(7), int64(1), "ok", now, now.Add(time.Hour), "grok-4.6", false, true, `{"supported_in_api":"value"}`},
		},
	}
	db := newMySQLCaptureDB(t, capture)
	account := &AccountRow{
		ID:                   7,
		CredentialGeneration: 1,
		Credentials: map[string]interface{}{
			"upstream_type": "grok",
			"plan_type":     "Free",
		},
	}

	if err := db.HydrateGrokDisplay(context.Background(), []*AccountRow{account}); err != nil {
		t.Fatalf("HydrateGrokDisplay() error = %v", err)
	}
	if account.GrokPlanDisplay == nil || account.GrokPlanDisplay.Plan != "SuperGrok" || account.GrokPlanDisplay.Status != "fresh" {
		t.Fatalf("GrokPlanDisplay = %+v, want fresh SuperGrok", account.GrokPlanDisplay)
	}
	if account.GrokModels == nil || len(account.GrokModels.Models) != 1 || account.GrokModels.Models[0] != "grok-4.6" {
		t.Fatalf("GrokModels = %+v, want grok-4.6", account.GrokModels)
	}
	if len(capture.queries) != 2 {
		t.Fatalf("HydrateGrokDisplay() queries = %d, want 2", len(capture.queries))
	}
	for _, query := range capture.queries {
		assertNoMySQL56IncompatibleSQL(t, query)
		if strings.Contains(strings.ToUpper(query), "BTRIM(") {
			t.Fatalf("PostgreSQL BTRIM leaked into MySQL query: %s", query)
		}
	}
	if !strings.Contains(capture.queries[0], "s.payload_json") {
		t.Fatalf("MySQL Grok display query must select raw payload_json: %s", capture.queries[0])
	}
}

func TestSaveModelCapabilitiesUsesMySQL56Upsert(t *testing.T) {
	capture := &mysqlCaptureDriver{
		queryRows: [][]driver.Value{
			{int64(1)},
			{},
		},
	}
	db := newMySQLCaptureDB(t, capture)
	err := db.SaveModelCapabilities(context.Background(), ModelCapabilitySnapshot{
		AccountID:            7,
		CredentialGeneration: 1,
		ObservedAt:           10,
		Models:               map[string]map[string]json.RawMessage{"gpt-5.6": {"context_window": json.RawMessage(`1000`)}},
	})
	if err != nil {
		t.Fatalf("SaveModelCapabilities() error = %v", err)
	}
	if len(capture.queries) != 3 {
		t.Fatalf("SaveModelCapabilities() queries = %#v, want account lookup, snapshot lookup, upsert", capture.queries)
	}
	query := capture.queries[2]
	if !strings.Contains(query, "ON DUPLICATE KEY UPDATE") || !strings.Contains(query, "VALUES(models_json)") {
		t.Fatalf("SaveModelCapabilities() did not use MySQL 5.6 upsert: %s", query)
	}
	assertNoMySQL56IncompatibleSQL(t, query)
}

func TestSaveVisibleChannelsConfigUsesMySQL56InsertIgnore(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	db := newMySQLCaptureDB(t, capture)
	if err := db.SaveVisibleChannelsConfig(context.Background(), VisibleChannelsConfig{Channels: []string{"grok"}}); err != nil {
		t.Fatalf("SaveVisibleChannelsConfig() error = %v", err)
	}
	if len(capture.queries) != 2 {
		t.Fatalf("SaveVisibleChannelsConfig() queries = %#v, want insert and update", capture.queries)
	}
	if !strings.Contains(capture.queries[0], "INSERT IGNORE INTO system_settings") {
		t.Fatalf("SaveVisibleChannelsConfig() did not use MySQL 5.6 insert-if-missing: %s", capture.queries[0])
	}
	assertNoMySQL56IncompatibleSQL(t, capture.queries[0])
	assertNoMySQL56IncompatibleSQL(t, capture.queries[1])
}

func TestRewriteSQLForMySQLDoNothingHandlesSemicolonAndText(t *testing.T) {
	got := rewriteSQLForMySQL(`INSERT INTO proxies (url, label) VALUES ($1, $2) ON CONFLICT(url) DO NOTHING;`)
	if !strings.Contains(got, "INSERT IGNORE INTO proxies") {
		t.Fatalf("DO NOTHING with semicolon was not rewritten: %s", got)
	}
	if strings.Contains(strings.ToUpper(got), "ON CONFLICT") {
		t.Fatalf("PostgreSQL ON CONFLICT leaked into rewritten query: %s", got)
	}

	literal := rewriteSQLForMySQL(`INSERT INTO proxies (url) VALUES ('on conflict do nothing')`)
	if literal != `INSERT INTO proxies (url) VALUES ('on conflict do nothing')` {
		t.Fatalf("upsert keywords in a literal changed the query: %s", literal)
	}

	comment := rewriteSQLForMySQL("-- on conflict do nothing\nINSERT INTO proxies (url) VALUES ('http://example.test')")
	if comment != "-- on conflict do nothing\nINSERT INTO proxies (url) VALUES ('http://example.test')" {
		t.Fatalf("upsert keywords in a comment changed the query: %s", comment)
	}

	withFollowingStatement := rewriteSQLForMySQL(`INSERT INTO proxies (url) VALUES ($1) ON CONFLICT(url) DO NOTHING RETURNING id; SELECT 'on conflict do nothing'`)
	if !strings.Contains(withFollowingStatement, "INSERT IGNORE INTO proxies") {
		t.Fatalf("DO NOTHING RETURNING was not rewritten: %s", withFollowingStatement)
	}
	if !strings.Contains(withFollowingStatement, "; SELECT 'on conflict do nothing'") {
		t.Fatalf("following SQL statement was removed: %s", withFollowingStatement)
	}
	if strings.Contains(strings.ToUpper(withFollowingStatement), "RETURNING") {
		t.Fatalf("MySQL RETURNING clause was not removed: %s", withFollowingStatement)
	}
}

func TestMySQLRewriteAppliesInsideSQLTransaction(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	db := newMySQLCaptureDB(t, capture)

	tx, err := db.conn.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("BeginTx() error = %v", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(context.Background(), `INSERT INTO model_registry (id, enabled) VALUES ($2, $1) ON CONFLICT (id) DO UPDATE SET enabled = excluded.enabled`, true, 7); err != nil {
		t.Fatalf("transaction ExecContext() error = %v", err)
	}
	if !strings.Contains(capture.query, "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("transaction query was not rewritten: %s", capture.query)
	}
	if len(capture.args) != 2 || capture.args[0].Value != int64(7) || capture.args[1].Value != true {
		t.Fatalf("transaction arguments were not reordered: %#v", capture.args)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit() error = %v", err)
	}
}

func TestAccountDailyUsageUpsertUsesMySQL56Syntax(t *testing.T) {
	capture := &mysqlCaptureDriver{queryRow: []driver.Value{int64(0)}}
	driverName := fmt.Sprintf("codex2api-mysql-daily-usage-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})
	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	err = db.UpsertAccountDailyUsage(context.Background(), AccountDailyUsageInput{
		AccountID:   7,
		Day:         "2026-08-14",
		ClientsJSON: `[{"client_id":"CODEX_CLI"}]`,
		ModelsJSON:  `[{"model":"gpt-5"}]`,
	})
	if err != nil {
		t.Fatalf("UpsertAccountDailyUsage() error = %v", err)
	}
	if !strings.Contains(capture.query, "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("daily usage upsert was not rewritten: %s", capture.query)
	}
	if !strings.Contains(capture.query, "VALUES(credits)") || !strings.Contains(capture.query, "VALUES(total_tokens)") {
		t.Fatalf("daily usage EXCLUDED references were not rewritten: %s", capture.query)
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
}

func TestPromptRiskIdentityUpsertUsesMySQL56Syntax(t *testing.T) {
	capture := &mysqlCaptureDriver{queryRow: []driver.Value{int64(0)}}
	driverName := fmt.Sprintf("codex2api-mysql-risk-identity-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})
	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	err = db.UpsertPromptRiskIdentities(context.Background(), []PromptRiskIdentityInput{{
		Platform:       "gateway-a",
		ExternalUserID: "user-42",
		UserName:       "test-user",
		Source:         "test",
	}})
	if err != nil {
		t.Fatalf("UpsertPromptRiskIdentities() error = %v", err)
	}
	if !strings.Contains(capture.query, "ON DUPLICATE KEY UPDATE") {
		t.Fatalf("prompt risk identity upsert was not rewritten: %s", capture.query)
	}
	if !strings.Contains(capture.query, "VALUES(platform)") || !strings.Contains(capture.query, "VALUES(updated_at)") {
		t.Fatalf("prompt risk EXCLUDED references were not rewritten: %s", capture.query)
	}
	for _, query := range capture.queries {
		assertNoMySQL56IncompatibleSQL(t, query)
	}
}

func TestRewriteSQLForMySQLDoNothing(t *testing.T) {
	got := rewriteSQLForMySQL(`INSERT INTO proxies (url, label) VALUES ($1, $2)
ON CONFLICT(url) DO NOTHING RETURNING id`)
	want := `INSERT IGNORE INTO proxies (url, label) VALUES (?, ?)`
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestResponseCacheSettingsSQLUsesMySQL56Syntax(t *testing.T) {
	insert := rewriteSQLForMySQL(`
		INSERT INTO system_settings (id) VALUES (1)
		ON CONFLICT (id) DO NOTHING
	`)
	if !strings.Contains(insert, "INSERT IGNORE INTO system_settings") {
		t.Fatalf("response cache settings insert was not rewritten: %s", insert)
	}

	selectForUpdate := rewriteSQLForMySQL(responseCacheSettingsSelectQuery(true))
	for _, fragment := range []string{
		"response_cache_local_max_bytes",
		"response_cache_local_max_entry_bytes",
		"response_cache_reconstruct_max_bytes",
		"response_cache_config_generation",
		"FOR UPDATE",
	} {
		if !strings.Contains(selectForUpdate, fragment) {
			t.Fatalf("response cache settings query missing %q: %s", fragment, selectForUpdate)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, insert)
	assertNoMySQL56IncompatibleSQL(t, selectForUpdate)
}

func TestRewriteSQLForMySQLAPIKeyIdentifier(t *testing.T) {
	got := rewriteSQLForMySQL(`SELECT id, name, key, created_at FROM api_keys WHERE key = $1`)
	want := "SELECT id, name, `key`, created_at FROM api_keys WHERE `key` = ?"
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestRewriteSQLForMySQLAPIKeyInsertIdentifier(t *testing.T) {
	got := rewriteSQLForMySQL(`INSERT INTO api_keys (name, key, quota_limit) VALUES ($1, $2, $3)`)
	want := "INSERT INTO api_keys (name, `key`, quota_limit) VALUES (?, ?, ?)"
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestRewriteSQLForMySQLAPIKeyRegeneration(t *testing.T) {
	selectQuery := rewriteSQLForMySQL(`SELECT key, name FROM api_keys WHERE id = $1 FOR UPDATE`)
	if selectQuery != "SELECT `key`, name FROM api_keys WHERE id = ? FOR UPDATE" {
		t.Fatalf("rewritten select = %q", selectQuery)
	}
	updateQuery := rewriteSQLForMySQL(`UPDATE api_keys SET key = $1 WHERE id = $2`)
	if updateQuery != "UPDATE api_keys SET `key` = ? WHERE id = ?" {
		t.Fatalf("rewritten update = %q", updateQuery)
	}
	assertNoMySQL56IncompatibleSQL(t, selectQuery)
	assertNoMySQL56IncompatibleSQL(t, updateQuery)
}

func TestRewriteSQLForMySQLAPIKeyEnabledQueries(t *testing.T) {
	selectQuery := rewriteSQLForMySQL(`SELECT ` + apiKeySelectColumns + ` FROM api_keys WHERE key = $1 AND enabled = TRUE`)
	if !strings.Contains(selectQuery, "WHERE `key` = ? AND enabled = TRUE") {
		t.Fatalf("rewritten select = %q", selectQuery)
	}
	updateQuery := rewriteSQLForMySQL(`UPDATE api_keys SET enabled = $1 WHERE id = $2`)
	if updateQuery != "UPDATE api_keys SET enabled = ? WHERE id = ?" {
		t.Fatalf("rewritten update = %q", updateQuery)
	}
	assertNoMySQL56IncompatibleSQL(t, selectQuery)
	assertNoMySQL56IncompatibleSQL(t, updateQuery)
}

func TestRewriteSQLForMySQLAPIKeyDDLDoesNotRewritePrimaryKey(t *testing.T) {
	got := rewriteSQLForMySQL("CREATE TABLE api_keys (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, `key` VARCHAR(255) NOT NULL UNIQUE)")
	want := "CREATE TABLE api_keys (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, `key` VARCHAR(255) NOT NULL UNIQUE)"
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestRewriteSQLForMySQLAPIKeyStringLiteral(t *testing.T) {
	got := rewriteSQLForMySQL(`SELECT id FROM api_keys WHERE name = 'key' AND key = $1`)
	want := "SELECT id FROM api_keys WHERE name = 'key' AND `key` = ?"
	if got != want {
		t.Fatalf("rewriteSQLForMySQL() = %q, want %q", got, want)
	}
}

func TestUpdateSystemSettingsRewritesNewFieldsForMySQL56(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	settings := &SystemSettings{
		PayloadRules:                        `{"override":[{"path":"service_tier","value":"priority"}]}`,
		PromptFilterStrictTerminalEnabled:   true,
		PromptFilterAdvancedConfig:          `{"normalization":{"enabled":true}}`,
		PublicImageStudioPageEnabled:        true,
		PublicAccountPortalPageEnabled:      true,
		ModelPricingOverrides:               `{"gpt-5.4":{"input":2.5,"source":"custom"}}`,
		ModelPricingSyncURL:                 "https://example.test/pricing.json",
		IgnoreUsageLimitStatus:              true,
		AutoResetCreditsEnabled:             true,
		AutoResetCreditsBeforeExpiryMin:     75,
		CodexWSSizeRouterEnabled:            true,
		CodexWSBusyAcquireMaxWaitSec:        45,
		CodexWSBusyOverflowEnabled:          true,
		CodexWSBusyPatienceSec:              3,
		CodexWSStatelessSlots:               12,
		CodexWSDownstreamKeepaliveSlots:     17,
		GithubToken:                         "github-token-test",
		GithubProxyURL:                      "http://127.0.0.1:7890",
		CodexOverloadPauseEnabled:           true,
		CodexOverloadThresholdPercent:       35,
		CodexOverloadPauseMinutes:           45,
		CodexOverloadWindowMinutes:          10,
		CodexWSWeakNetworkMode:              true,
		OverflowAutoCompactEnabled:          true,
		FirstTokenExcludesWsAcquire:         true,
		CodexPreflightSSEPassthroughEnabled: true,
		UTLSShutdownTimeoutMinutes:          45,
		ClaudeConfig:                        `{"base_url":"https://claude.example.test"}`,
		SchedulerEngine:                     "outbox",
		CodexRequestCompression:             true,
		CodexImagesMainModel:                "gpt-5.6-luna",
		CodexTelemetryEnabled:               true,
		CodexOAuthKeepaliveEnabled:          true,
		CodexTelemetryTimingDebug:           true,
	}
	if err := db.UpdateSystemSettings(context.Background(), settings); err != nil {
		t.Fatalf("UpdateSystemSettings() error = %v", err)
	}

	if strings.Contains(strings.ToUpper(capture.query), "ON CONFLICT") {
		t.Fatalf("PostgreSQL ON CONFLICT leaked into MySQL query: %s", capture.query)
	}
	for _, fragment := range []string{
		"ON DUPLICATE KEY UPDATE",
		"payload_rules = VALUES(payload_rules)",
		"prompt_filter_strict_terminal_enabled = VALUES(prompt_filter_strict_terminal_enabled)",
		"prompt_filter_advanced_config = VALUES(prompt_filter_advanced_config)",
		"public_image_studio_page_enabled = VALUES(public_image_studio_page_enabled)",
		"public_account_portal_page_enabled = VALUES(public_account_portal_page_enabled)",
		"ignore_usage_limit_status = VALUES(ignore_usage_limit_status)",
		"auto_reset_credits_enabled = VALUES(auto_reset_credits_enabled)",
		"auto_reset_credits_before_expiry_min = VALUES(auto_reset_credits_before_expiry_min)",
		"codex_ws_size_router_enabled = VALUES(codex_ws_size_router_enabled)",
		"codex_ws_busy_acquire_max_wait_sec = VALUES(codex_ws_busy_acquire_max_wait_sec)",
		"codex_ws_busy_overflow_enabled = VALUES(codex_ws_busy_overflow_enabled)",
		"codex_ws_busy_patience_sec = VALUES(codex_ws_busy_patience_sec)",
		"codex_ws_stateless_slots = VALUES(codex_ws_stateless_slots)",
		"codex_ws_downstream_keepalive_slots = VALUES(codex_ws_downstream_keepalive_slots)",
		"github_token = VALUES(github_token)",
		"github_proxy_url = VALUES(github_proxy_url)",
		"codex_overload_pause_enabled = VALUES(codex_overload_pause_enabled)",
		"codex_overload_threshold_percent = VALUES(codex_overload_threshold_percent)",
		"codex_overload_pause_minutes = VALUES(codex_overload_pause_minutes)",
		"codex_overload_window_minutes = VALUES(codex_overload_window_minutes)",
		"codex_ws_weak_network_mode = VALUES(codex_ws_weak_network_mode)",
		"overflow_auto_compact_enabled = VALUES(overflow_auto_compact_enabled)",
		"first_token_excludes_ws_acquire = VALUES(first_token_excludes_ws_acquire)",
		"grok_config = VALUES(grok_config)",
		"claude_config = VALUES(claude_config)",
		"show_upstream_model_mismatch = VALUES(show_upstream_model_mismatch)",
		"codex_preflight_sse_passthrough_enabled = VALUES(codex_preflight_sse_passthrough_enabled)",
		"utls_shutdown_timeout_minutes = VALUES(utls_shutdown_timeout_minutes)",
		"session_affinity_spread = VALUES(session_affinity_spread)",
		"scheduler_engine = VALUES(scheduler_engine)",
		"codex_request_compression = VALUES(codex_request_compression)",
		"codex_images_main_model = VALUES(codex_images_main_model)",
		"codex_telemetry_enabled = VALUES(codex_telemetry_enabled)",
		"codex_oauth_keepalive_enabled = VALUES(codex_oauth_keepalive_enabled)",
		"codex_telemetry_timing_debug = VALUES(codex_telemetry_timing_debug)",
		"background_quiet_hours = VALUES(background_quiet_hours)",
	} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("rewritten settings query missing %q: %s", fragment, capture.query)
		}
	}
	if got := strings.Count(capture.query, "?"); got != 144 {
		t.Fatalf("rewritten settings placeholder count = %d, want 144", got)
	}
	if len(capture.args) != 144 {
		t.Fatalf("rewritten settings argument count = %d, want 144", len(capture.args))
	}
	wantTail := []interface{}{
		settings.GithubToken,
		settings.GithubProxyURL,
		settings.CodexOverloadPauseEnabled,
		int64(settings.CodexOverloadThresholdPercent),
		int64(settings.CodexOverloadPauseMinutes),
		int64(settings.CodexOverloadWindowMinutes),
		settings.SessionSlotBufferEnabled,
		int64(NormalizeSessionSlotBufferSeconds(settings.SessionSlotBufferSeconds)),
		settings.AutoActivate5hWindowEnabled,
		settings.SchedulerEngine,
		settings.CodexRequestCompression,
		settings.CodexImagesMainModel,
		settings.CodexTelemetryEnabled,
		false,
		"auto",
		settings.CodexOAuthKeepaliveEnabled,
		settings.CodexTelemetryTimingDebug,
		settings.AutoResetCreditsOnExhaustionEnabled,
		int64(settings.CodexWSDownstreamKeepaliveSlots),
		"[]",
		settings.ClaudeOAuthKeepaliveEnabled,
		nil,
		"",
		settings.CodexImagesNativeEnabled,
		settings.DisableChatCompletions,
		settings.AutoResetCredits5hExhaustionEnabled,
		"",
		nil,
		settings.PreservePromptFilterCustomPatterns,
		settings.PreservePromptFilterReviewAPIKey,
		nil, "", "", nil,
	}
	for i, want := range wantTail {
		got := capture.args[len(capture.args)-len(wantTail)+i].Value
		if got != want {
			t.Fatalf("settings tail argument %d = %#v, want %#v", i, got, want)
		}
	}
}

func TestAPIKeyScopeCounterSQLUsesMySQL56Upserts(t *testing.T) {
	db := &DB{driver: "mysql"}
	queries := []string{db.resetAPIKeyScopeCounterSQL()}
	accountQuery, groupQuery := db.apiKeyScopeCounterUpsertSQL()
	queries = append(queries, accountQuery, groupQuery)

	for _, query := range queries {
		rewritten, order := rewriteSQLForMySQLWithParamOrder(query)
		assertNoMySQL56IncompatibleSQL(t, rewritten)
		if !strings.Contains(rewritten, "ON DUPLICATE KEY UPDATE") {
			t.Fatalf("MySQL scope counter query is not an upsert: %s", rewritten)
		}
		if len(order) == 0 {
			t.Fatalf("MySQL scope counter query lost placeholder order: %s", rewritten)
		}
	}
	for _, fragment := range []string{
		"VALUES(used_cost)",
		"VALUES(used_tokens)",
		"VALUES(used_requests)",
	} {
		if !strings.Contains(rewriteSQLForMySQL(accountQuery), fragment) {
			t.Fatalf("MySQL account scope upsert missing %q: %s", fragment, accountQuery)
		}
		if !strings.Contains(rewriteSQLForMySQL(groupQuery), fragment) {
			t.Fatalf("MySQL group scope upsert missing %q: %s", fragment, groupQuery)
		}
	}
}

func TestCreatePromptFilterNewAPIBindingRewritesForMySQL56(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	const secret = "01234567890123456789012345678901"
	if err := db.CreatePromptFilterNewAPIBinding(context.Background(), &PromptFilterNewAPIBinding{
		APIKeyID:              17,
		PlatformCode:          "newapi-test",
		PlatformName:          "NewAPI Test",
		Secret:                secret,
		Enabled:               true,
		RequireSignedIdentity: true,
	}); err != nil {
		t.Fatalf("CreatePromptFilterNewAPIBinding() error = %v", err)
	}

	for _, fragment := range []string{
		"INSERT INTO prompt_filter_newapi_bindings",
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', NULL, CURRENT_TIMESTAMP)",
	} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("rewritten prompt-filter binding query missing %q: %s", fragment, capture.query)
		}
	}
	assertNoMySQL56IncompatibleSQL(t, capture.query)
	if len(capture.args) != 9 || capture.args[0].Value != int64(17) || capture.args[3].Value != secret {
		t.Fatalf("rewritten prompt-filter binding args = %#v", capture.args)
	}
}

func TestUsageLogBatchInsertRewritesAuditFieldsForMySQL56(t *testing.T) {
	capture := &mysqlCaptureDriver{}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	entry := usageLogEntry{
		AccountID:              7,
		ClientIP:               "127.0.0.1",
		SessionID:              "session-1",
		ConversationID:         "conversation-1",
		PreviousResponseID:     "response-1",
		RequestText:            "hello",
		ImageInputTokens:       123,
		ImageOutputTokens:      456,
		CachedImageInputTokens: 78,
		HasCompactionHistory:   true,
		WsAcquireMs:            1234,
		ClientUserAgent:        "Codex Desktop/0.144.2",
		UpstreamUserAgent:      "codex_cli_rs/0.144.2",
		UserAgentOverridden:    true,
		InternalReason:         "policy_intercept",
		ParentRequestID:        "parent-request-1",
		PromptPolicyIncidentID: "incident-1",
	}
	if _, err := db.batchInsertLogsChunk(context.Background(), conn, []usageLogEntry{entry}); err != nil {
		t.Fatalf("batchInsertLogsChunk() error = %v", err)
	}

	for _, fragment := range []string{
		"session_id",
		"request_text",
		"ws_acquire_ms",
		"has_compaction_history",
		"ultra",
		"client_user_agent",
		"upstream_user_agent",
		"user_agent_overridden",
		"internal_reason",
		"parent_request_id",
		"prompt_policy_incident_id",
		"image_input_tokens",
		"image_output_tokens",
		"cached_image_input_tokens",
	} {
		if !strings.Contains(capture.query, fragment) {
			t.Fatalf("rewritten usage-log insert missing %q: %s", fragment, capture.query)
		}
	}
	if got := strings.Count(capture.query, "?"); got != usageLogInsertColumnCount {
		t.Fatalf("rewritten usage-log placeholder count = %d, want %d", got, usageLogInsertColumnCount)
	}
	if len(capture.args) != usageLogInsertColumnCount {
		t.Fatalf("rewritten usage-log argument count = %d, want %d", len(capture.args), usageLogInsertColumnCount)
	}
	// 2026-09-09 coder(lq): Match values by column so image additions cannot shift existing audit fields.
	columns := strings.Split(strings.SplitN(strings.SplitN(capture.query, "(", 2)[1], ")", 2)[0], ",")
	for i, column := range columns {
		want, ok := map[string]interface{}{
			"image_input_tokens": int64(123), "image_output_tokens": int64(456),
			"cached_image_input_tokens": int64(78), "session_id": entry.SessionID,
			"conversation_id": entry.ConversationID, "request_text": entry.RequestText,
			"client_user_agent": entry.ClientUserAgent, "upstream_user_agent": entry.UpstreamUserAgent,
			"user_agent_overridden": entry.UserAgentOverridden, "internal_reason": entry.InternalReason,
			"parent_request_id": entry.ParentRequestID, "prompt_policy_incident_id": entry.PromptPolicyIncidentID,
			"request_id": entry.RequestID, "upstream_request_id": entry.UpstreamRequestID,
			"upstream_proxy_id": entry.UpstreamProxyID, "upstream_proxy_name": entry.UpstreamProxyName,
		}[strings.TrimSpace(column)]
		if ok && capture.args[i].Value != want {
			t.Fatalf("column %s = %#v, want %#v", column, capture.args[i].Value, want)
		}
	}
}

func TestCreateAccountGroupUsesMySQL56InsertPath(t *testing.T) {
	capture := &mysqlCaptureDriver{lastInsertID: 42}
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	id, err := db.CreateAccountGroup(context.Background(), "mysql56", "", "", 0, 0, sql.NullInt64{Int64: 6, Valid: true})
	if err != nil {
		t.Fatalf("CreateAccountGroup() error = %v", err)
	}
	if id != 42 {
		t.Fatalf("CreateAccountGroup() id = %d, want 42", id)
	}
	if strings.Contains(strings.ToUpper(capture.query), "RETURNING") {
		t.Fatalf("PostgreSQL RETURNING leaked into MySQL query: %s", capture.query)
	}
	if !strings.Contains(capture.query, "base_concurrency_override") || strings.Count(capture.query, "?") != 7 {
		t.Fatalf("unexpected MySQL account group insert: %s", capture.query)
	}
	if len(capture.args) != 7 || capture.args[6].Value != int64(6) {
		t.Fatalf("unexpected MySQL account group args: %#v", capture.args)
	}
}

func TestInsertAccountWithCredentialsUsesMySQL56InsertPath(t *testing.T) {
	capture := &mysqlCaptureDriver{lastInsertID: 88, queryRows: [][]driver.Value{{`{"new_accounts_enabled":false}`}, {"codex"}}}
	driverName := fmt.Sprintf("codex2api-mysql-account-insert-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})

	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	db := &DB{conn: conn, driver: "mysql"}
	id, err := db.InsertAccountWithCredentials(context.Background(), "oauth-account", map[string]interface{}{
		"refresh_token": "rt-test",
		"email":         "user@example.com",
	}, "")
	if err != nil {
		t.Fatalf("InsertAccountWithCredentials() error = %v", err)
	}
	if id != 88 {
		t.Fatalf("InsertAccountWithCredentials() id = %d, want 88", id)
	}
	for _, query := range capture.queries {
		if strings.Contains(strings.ToUpper(query), "RETURNING") {
			t.Fatalf("PostgreSQL RETURNING leaked into MySQL query: %s", query)
		}
	}
	if !strings.Contains(capture.queries[0], "INSERT INTO accounts") {
		t.Fatalf("unexpected MySQL account insert: %#v", capture.queries)
	}
}

func TestEnsureMySQLClientFoundRows(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"user:pass@tcp(127.0.0.1:3306)/codex2api", "user:pass@tcp(127.0.0.1:3306)/codex2api?clientFoundRows=true"},
		{"user:pass@tcp(127.0.0.1:3306)/codex2api?parseTime=true", "user:pass@tcp(127.0.0.1:3306)/codex2api?parseTime=true&clientFoundRows=true"},
		{"user:pass@tcp(127.0.0.1:3306)/codex2api?clientFoundRows=true", "user:pass@tcp(127.0.0.1:3306)/codex2api?clientFoundRows=true"},
		{"user:pass@tcp(127.0.0.1:3306)/codex2api?clientfoundrows=false", "user:pass@tcp(127.0.0.1:3306)/codex2api?clientfoundrows=false"},
	}
	for _, tc := range cases {
		if got := ensureMySQLClientFoundRows(tc.in); got != tc.want {
			t.Fatalf("ensureMySQLClientFoundRows(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestUpdateAPIKeyUsesMySQL56ExecPath(t *testing.T) {
	t.Run("unchanged values still succeed", func(t *testing.T) {
		capture := &mysqlCaptureDriver{
			execRowsAffectedSet: true,
			execRowsAffected:    0,
			queryRow:            []driver.Value{int64(1)},
		}
		db := newMySQLCaptureDB(t, capture)
		err := db.UpdateAPIKey(context.Background(), 14, APIKeyUpdate{Name: "李群Grok", NameSet: true})
		if err != nil {
			t.Fatalf("UpdateAPIKey() error = %v", err)
		}
		if len(capture.queries) != 2 {
			t.Fatalf("UpdateAPIKey() queries = %#v, want UPDATE then existence check", capture.queries)
		}
		assertNoMySQL56IncompatibleSQL(t, capture.queries[0])
		assertNoMySQL56IncompatibleSQL(t, capture.queries[1])
		if !strings.Contains(capture.queries[0], "UPDATE api_keys SET") {
			t.Fatalf("unexpected MySQL API key update: %#v", capture.queries)
		}
		if !strings.Contains(capture.queries[1], "SELECT 1 FROM api_keys") {
			t.Fatalf("missing MySQL API key existence check: %#v", capture.queries)
		}
	})

	t.Run("missing key still returns no rows", func(t *testing.T) {
		capture := &mysqlCaptureDriver{
			execRowsAffectedSet: true,
			execRowsAffected:    0,
		}
		db := newMySQLCaptureDB(t, capture)
		err := db.UpdateAPIKey(context.Background(), 99, APIKeyUpdate{Name: "missing", NameSet: true})
		if err != sql.ErrNoRows {
			t.Fatalf("UpdateAPIKey() error = %v, want %v", err, sql.ErrNoRows)
		}
	})
}

func newMySQLCaptureDB(t *testing.T, capture *mysqlCaptureDriver) *DB {
	t.Helper()
	driverName := fmt.Sprintf("codex2api-mysql-capture-%d", atomic.AddUint64(&mysqlCaptureDriverSequence, 1))
	sql.Register(driverName, mysqlRewriteDriver{inner: capture})
	conn, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &DB{conn: conn, driver: "mysql"}
}

type mysqlCaptureDriver struct {
	query               string
	queries             []string
	args                []driver.NamedValue
	lastInsertID        int64
	execRowsAffected    int64
	execRowsAffectedSet bool
	queryRow            []driver.Value
	queryRows           [][]driver.Value
	queryRowByFragment  map[string][]driver.Value
	queryRowPos         int
	execCount           int
	execErrors          map[int]error
	commitErrors        []error
	commits             int
	rollbacks           int
}

func (d *mysqlCaptureDriver) Open(string) (driver.Conn, error) {
	return &mysqlCaptureConn{capture: d}, nil
}

type mysqlCaptureConn struct {
	capture *mysqlCaptureDriver
}

func (c *mysqlCaptureConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported by capture driver")
}

func (c *mysqlCaptureConn) Close() error { return nil }

func (c *mysqlCaptureConn) Begin() (driver.Tx, error) {
	return mysqlCaptureTx{capture: c.capture}, nil
}

func (c *mysqlCaptureConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.capture.query = query
	c.capture.queries = append(c.capture.queries, query)
	c.capture.args = append([]driver.NamedValue(nil), args...)
	c.capture.execCount++
	if err := c.capture.execErrors[c.capture.execCount]; err != nil {
		return nil, err
	}
	affected := int64(1)
	if c.capture.execRowsAffectedSet {
		affected = c.capture.execRowsAffected
	}
	return mysqlCaptureResult{lastInsertID: c.capture.lastInsertID, rowsAffected: affected}, nil
}

func (c *mysqlCaptureConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.capture.query = query
	c.capture.queries = append(c.capture.queries, query)
	c.capture.args = append([]driver.NamedValue(nil), args...)
	values := c.capture.queryRow
	if c.capture.queryRowPos < len(c.capture.queryRows) {
		values = c.capture.queryRows[c.capture.queryRowPos]
	}
	for fragment, row := range c.capture.queryRowByFragment {
		if strings.Contains(query, fragment) {
			values = row
			break
		}
	}
	c.capture.queryRowPos++
	return &mysqlCaptureRows{values: values}, nil
}

type mysqlCaptureRows struct {
	values  []driver.Value
	emitted bool
}

func (r *mysqlCaptureRows) Columns() []string {
	columns := make([]string, len(r.values))
	for i := range columns {
		columns[i] = fmt.Sprintf("column_%d", i)
	}
	return columns
}

func (*mysqlCaptureRows) Close() error { return nil }

func (r *mysqlCaptureRows) Next(dest []driver.Value) error {
	if r.emitted || len(r.values) == 0 {
		return io.EOF
	}
	copy(dest, r.values)
	r.emitted = true
	return nil
}

type mysqlCaptureResult struct {
	lastInsertID int64
	rowsAffected int64
}

func (r mysqlCaptureResult) LastInsertId() (int64, error) { return r.lastInsertID, nil }
func (r mysqlCaptureResult) RowsAffected() (int64, error) { return r.rowsAffected, nil }

type mysqlCaptureTx struct{ capture *mysqlCaptureDriver }

func (tx mysqlCaptureTx) Commit() error {
	i := tx.capture.commits
	tx.capture.commits++
	if i < len(tx.capture.commitErrors) {
		return tx.capture.commitErrors[i]
	}
	return nil
}
func (tx mysqlCaptureTx) Rollback() error {
	tx.capture.rollbacks++
	return nil
}

func containsAll(value string, needles ...string) bool {
	for _, needle := range needles {
		if !strings.Contains(value, needle) {
			return false
		}
	}
	return true
}

func assertNoMySQL56IncompatibleSQL(t *testing.T, query string) {
	t.Helper()
	for _, incompatible := range []string{
		"JSON_EXTRACT",
		"->>",
		" AS TEXT)",
		"::",
		"ON CONFLICT",
		"RETURNING",
		"TIMESTAMPTZ",
		"AS MATERIALIZED",
		"ROW_NUMBER(",
		"CREATE INDEX IF NOT EXISTS",
		"BIGSERIAL",
	} {
		if strings.Contains(strings.ToUpper(query), incompatible) {
			t.Fatalf("MySQL 5.6 incompatible syntax %q leaked into query: %s", incompatible, query)
		}
	}
	for i := 0; i+1 < len(query); i++ {
		if query[i] == '$' && query[i+1] >= '0' && query[i+1] <= '9' {
			t.Fatalf("PostgreSQL placeholders leaked into MySQL query: %s", query)
		}
	}
}
