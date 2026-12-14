package database

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"
	"time"

	mysql "github.com/go-sql-driver/mysql"
)

type mysqlDSNCaptureDriver struct {
	mysqlCaptureDriver
	dsn string
}

func (d *mysqlDSNCaptureDriver) Open(name string) (driver.Conn, error) {
	d.dsn = name
	return d.mysqlCaptureDriver.Open(name)
}

// 2026-12-14 coder(lq): Enabling driver interpolation must preserve credentials/options, apply to every new connection, and keep unsafe-collation validation enabled.
func TestMySQLConnectionInterpolation(t *testing.T) {
	inner := &mysqlDSNCaptureDriver{}
	d := mysqlRewriteDriver{inner: inner, interpolateViewReads: true}
	source := "user:p@ss@tcp(127.0.0.1:3306)/fixture?charset=utf8mb4&parseTime=true&loc=UTC&timeout=3s&interpolateParams=false"
	for i := 0; i < 2; i++ {
		conn, err := d.Open(source)
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		cfg, err := mysql.ParseDSN(inner.dsn)
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.InterpolateParams || cfg.User != "user" || cfg.Passwd != "p@ss" || cfg.DBName != "fixture" || !strings.Contains(inner.dsn, "charset=utf8mb4") || !cfg.ParseTime || cfg.Loc != time.UTC || cfg.Timeout != 3*time.Second {
			t.Fatal("connection options changed or interpolation not enabled")
		}
	}
	real := mysqlRewriteDriver{inner: &mysql.MySQLDriver{}, interpolateViewReads: true}
	for _, options := range []string{"collation=gbk_chinese_ci", "charset=GBK", "charset=utf8mb4%2Cgb18030", "charset=sjis"} {
		if conn, err := real.Open("user@tcp(127.0.0.1:1)/fixture?" + options); err == nil {
			conn.Close()
			t.Fatal("unsafe interpolation encoding must be rejected")
		} else if !strings.Contains(err.Error(), "unsafe") {
			t.Fatalf("must reject before dialing, got %v", err)
		}
	}
}

func TestMySQLViewInterpolationRouting(t *testing.T) {
	for _, tc := range []struct {
		query string
		view  bool
	}{
		{`SELECT id FROM prompt_request_visible_records WHERE id=$1`, true},
		{`SELECT r.id FROM prompt_request_records r JOIN prompt_request_visible_records v ON v.id=r.id WHERE r.id=$1`, true},
		{`SELECT id FROM accounts WHERE id=$1`, false},
		{`SELECT 'prompt_request_visible_records' FROM accounts WHERE id=$1`, false},
		{`SELECT id FROM accounts /* prompt_request_visible_records */ WHERE id=$1`, false},
	} {
		capture := &mysqlCaptureDriver{}
		c := mysqlRewriteConn{Conn: &mysqlCaptureConn{capture: capture}, interpolateViewReads: true}
		args := []driver.NamedValue{{Ordinal: 1, Value: int64(1)}}
		rows, err := c.QueryContext(context.Background(), tc.query, args)
		if tc.view {
			if err != nil {
				t.Fatal(err)
			}
			rows.Close()
		} else if err != driver.ErrSkip {
			t.Fatalf("non-view query must keep prepare semantics: %v", err)
		}
		if _, err := c.ExecContext(context.Background(), tc.query, args); err != driver.ErrSkip {
			t.Fatalf("writes must keep prepare semantics: %v", err)
		}
	}
}
