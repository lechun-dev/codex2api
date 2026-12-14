package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	mysql "github.com/go-sql-driver/mysql"
)

const mysqlDriverName = "mysql56"

var mysqlCastAsTextPattern = regexp.MustCompile(`(?i)CAST\(([^()]*)\s+AS\s+TEXT\)`)
var mysqlKeywordBeforeKey = map[string]struct{}{
	"duplicate": {},
	"foreign":   {},
	"primary":   {},
	"unique":    {},
}

func init() {
	sql.Register(mysqlDriverName, mysqlRewriteDriver{inner: &mysql.MySQLDriver{}, interpolateViewReads: true})
}

type mysqlRewriteDriver struct {
	inner                driver.Driver
	interpolateViewReads bool
}

func (d mysqlRewriteDriver) Open(name string) (driver.Conn, error) {
	if d.interpolateViewReads {
		config, err := mysql.ParseDSN(name)
		if err != nil {
			return nil, err
		}
		// 2026-12-14 coder(lq): Old 5.6 view reads can fail with 1615 during prepare. Enable driver escaping only for the view read path below; DSN validation still rejects unsafe collations.
		config.InterpolateParams = true
		name = config.FormatDSN()
		// 2026-12-14 coder(lq): The driver rejects unsafe collations, but charset= can also select a multibyte encoding; validate every fallback charset before opening a connection.
		options, err := url.ParseQuery(name[strings.LastIndex(name, "?")+1:])
		if err != nil {
			return nil, fmt.Errorf("invalid MySQL connection options")
		}
		for _, charset := range strings.Split(options.Get("charset"), ",") {
			switch strings.ToLower(strings.TrimSpace(charset)) {
			case "big5", "cp932", "gb2312", "gbk", "sjis", "gb18030":
				return nil, fmt.Errorf("MySQL view parameter interpolation does not support unsafe charset %q; use utf8 or utf8mb4", charset)
			}
		}
	}
	conn, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return mysqlRewriteConn{Conn: conn, interpolateViewReads: d.interpolateViewReads}, nil
}

type mysqlRewriteConn struct {
	driver.Conn
	interpolateViewReads bool
}

func (c mysqlRewriteConn) Prepare(query string) (driver.Stmt, error) {
	rewritten, paramOrder := rewriteSQLForMySQLWithParamOrder(query)
	stmt, err := c.Conn.Prepare(rewritten)
	if err != nil {
		return nil, err
	}
	return mysqlRewriteStmt{Stmt: stmt, paramOrder: paramOrder}, nil
}

func (c mysqlRewriteConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	rewritten, paramOrder := rewriteSQLForMySQLWithParamOrder(query)
	if pc, ok := c.Conn.(driver.ConnPrepareContext); ok {
		stmt, err := pc.PrepareContext(ctx, rewritten)
		if err != nil {
			return nil, err
		}
		return mysqlRewriteStmt{Stmt: stmt, paramOrder: paramOrder}, nil
	}
	stmt, err := c.Conn.Prepare(rewritten)
	if err != nil {
		return nil, err
	}
	return mysqlRewriteStmt{Stmt: stmt, paramOrder: paramOrder}, nil
}

func (c mysqlRewriteConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	// 2026-12-14 coder(lq): Keep existing binary parameter semantics for writes (notably zero-time cursors); database/sql falls back to our PrepareContext.
	if c.interpolateViewReads && len(args) > 0 {
		return nil, driver.ErrSkip
	}
	if execer, ok := c.Conn.(driver.ExecerContext); ok {
		rewritten, paramOrder := rewriteSQLForMySQLWithParamOrder(query)
		rewrittenArgs, err := rewriteMySQLArgs(args, paramOrder)
		if err != nil {
			return nil, err
		}
		return execer.ExecContext(ctx, rewritten, rewrittenArgs)
	}
	return nil, driver.ErrSkip
}

func (c mysqlRewriteConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.interpolateViewReads && len(args) > 0 && !mysqlReadsPromptVisibilityView(query) {
		return nil, driver.ErrSkip
	}
	if queryer, ok := c.Conn.(driver.QueryerContext); ok {
		rewritten, paramOrder := rewriteSQLForMySQLWithParamOrder(query)
		rewrittenArgs, err := rewriteMySQLArgs(args, paramOrder)
		if err != nil {
			return nil, err
		}
		return queryer.QueryContext(ctx, rewritten, rewrittenArgs)
	}
	return nil, driver.ErrSkip
}

func mysqlReadsPromptVisibilityView(query string) bool {
	for _, token := range scanMySQLSQLTokens(query) {
		if token.value == "prompt_request_visible_records" {
			return true
		}
	}
	return false
}

func (c mysqlRewriteConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if beginner, ok := c.Conn.(driver.ConnBeginTx); ok {
		return beginner.BeginTx(ctx, opts)
	}
	return c.Conn.Begin()
}

func (c mysqlRewriteConn) Ping(ctx context.Context) error {
	if pinger, ok := c.Conn.(driver.Pinger); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

func (c mysqlRewriteConn) ResetSession(ctx context.Context) error {
	if resetter, ok := c.Conn.(driver.SessionResetter); ok {
		return resetter.ResetSession(ctx)
	}
	return nil
}

func (c mysqlRewriteConn) CheckNamedValue(v *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(v)
	}
	return driver.ErrSkip
}

func (c mysqlRewriteConn) IsValid() bool {
	if validator, ok := c.Conn.(driver.Validator); ok {
		return validator.IsValid()
	}
	return true
}

func (c mysqlRewriteConn) Close() error {
	if closer, ok := c.Conn.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

type mysqlRewriteStmt struct {
	driver.Stmt
	paramOrder []int
}

func (s mysqlRewriteStmt) NumInput() int {
	if len(s.paramOrder) > 0 {
		max := 0
		for _, n := range s.paramOrder {
			if n > max {
				max = n
			}
		}
		return max
	}
	return s.Stmt.NumInput()
}

func (s mysqlRewriteStmt) Exec(args []driver.Value) (driver.Result, error) {
	rewrittenArgs, err := rewriteMySQLValues(args, s.paramOrder)
	if err != nil {
		return nil, err
	}
	return s.Stmt.Exec(rewrittenArgs)
}

func (s mysqlRewriteStmt) Query(args []driver.Value) (driver.Rows, error) {
	rewrittenArgs, err := rewriteMySQLValues(args, s.paramOrder)
	if err != nil {
		return nil, err
	}
	return s.Stmt.Query(rewrittenArgs)
}

func (s mysqlRewriteStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	rewrittenArgs, err := rewriteMySQLArgs(args, s.paramOrder)
	if err != nil {
		return nil, err
	}
	if execer, ok := s.Stmt.(driver.StmtExecContext); ok {
		return execer.ExecContext(ctx, rewrittenArgs)
	}
	values := namedValuesToValues(rewrittenArgs)
	return s.Stmt.Exec(values)
}

func (s mysqlRewriteStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	rewrittenArgs, err := rewriteMySQLArgs(args, s.paramOrder)
	if err != nil {
		return nil, err
	}
	if queryer, ok := s.Stmt.(driver.StmtQueryContext); ok {
		return queryer.QueryContext(ctx, rewrittenArgs)
	}
	values := namedValuesToValues(rewrittenArgs)
	return s.Stmt.Query(values)
}

func rewriteSQLForMySQL(query string) string {
	rewritten, _ := rewriteSQLForMySQLWithParamOrder(query)
	return rewritten
}

func rewriteSQLForMySQLWithParamOrder(query string) (string, []int) {
	if query == "" {
		return query, nil
	}
	query = rewritePostgresUpsertForMySQL(query)
	query = rewriteMySQLBigintCasts(query)
	query = mysqlCastAsTextPattern.ReplaceAllString(query, "CAST($1 AS CHAR)")
	if strings.Contains(strings.ToLower(query), "api_keys") {
		query = quoteMySQLAPIKeyIdentifier(query)
	}
	var b strings.Builder
	b.Grow(len(query))
	paramOrder := []int{}

	inSingle := false
	inDouble := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(query); i++ {
		ch := query[i]
		next := byte(0)
		if i+1 < len(query) {
			next = query[i+1]
		}

		if inLineComment {
			b.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			b.WriteByte(ch)
			if ch == '*' && next == '/' {
				b.WriteByte(next)
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			b.WriteByte(ch)
			if ch == '\'' {
				if next == '\'' || next == '\\' {
					b.WriteByte(next)
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			b.WriteByte(ch)
			if ch == '"' {
				inDouble = false
			}
			continue
		}

		switch {
		case ch == '-' && next == '-':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inLineComment = true
		case ch == '/' && next == '*':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inBlockComment = true
		case ch == '\'':
			b.WriteByte(ch)
			inSingle = true
		case ch == '"':
			b.WriteByte(ch)
			inDouble = true
		case ch == '$' && next >= '0' && next <= '9':
			start := i + 1
			b.WriteByte('?')
			i++
			for i+1 < len(query) && query[i+1] >= '0' && query[i+1] <= '9' {
				i++
			}
			if n, err := strconv.Atoi(query[start : i+1]); err == nil && n > 0 {
				paramOrder = append(paramOrder, n)
			}
		case ch == ':' && next == ':':
			i += 2
			for i < len(query) {
				r, size := rune(query[i]), 1
				if r >= utf8.RuneSelf {
					r, size = utf8.DecodeRuneInString(query[i:])
				}
				if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
					i--
					break
				}
				i += size
			}
		default:
			b.WriteByte(ch)
		}
	}
	return b.String(), paramOrder
}

func rewriteMySQLArgs(args []driver.NamedValue, paramOrder []int) ([]driver.NamedValue, error) {
	if len(paramOrder) == 0 {
		return args, nil
	}
	rewritten := make([]driver.NamedValue, 0, len(paramOrder))
	for i, paramIndex := range paramOrder {
		if paramIndex < 1 || paramIndex > len(args) {
			return nil, fmt.Errorf("mysql placeholder $%d has no matching argument", paramIndex)
		}
		arg := args[paramIndex-1]
		arg.Ordinal = i + 1
		arg.Name = ""
		rewritten = append(rewritten, arg)
	}
	return rewritten, nil
}

func rewriteMySQLValues(args []driver.Value, paramOrder []int) ([]driver.Value, error) {
	if len(paramOrder) == 0 {
		return args, nil
	}
	rewritten := make([]driver.Value, 0, len(paramOrder))
	for _, paramIndex := range paramOrder {
		if paramIndex < 1 || paramIndex > len(args) {
			return nil, fmt.Errorf("mysql placeholder $%d has no matching argument", paramIndex)
		}
		rewritten = append(rewritten, args[paramIndex-1])
	}
	return rewritten, nil
}

func namedValuesToValues(args []driver.NamedValue) []driver.Value {
	values := make([]driver.Value, 0, len(args))
	for _, arg := range args {
		values = append(values, arg.Value)
	}
	return values
}

func quoteMySQLAPIKeyIdentifier(query string) string {
	var b strings.Builder
	b.Grow(len(query))

	inSingle := false
	inDouble := false
	inBacktick := false
	inLineComment := false
	inBlockComment := false
	lastToken := ""

	for i := 0; i < len(query); i++ {
		ch := query[i]
		next := byte(0)
		if i+1 < len(query) {
			next = query[i+1]
		}

		if inLineComment {
			b.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			b.WriteByte(ch)
			if ch == '*' && next == '/' {
				b.WriteByte(next)
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			b.WriteByte(ch)
			if ch == '\'' {
				if next == '\'' || next == '\\' {
					b.WriteByte(next)
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			b.WriteByte(ch)
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inBacktick {
			b.WriteByte(ch)
			if ch == '`' {
				inBacktick = false
			}
			continue
		}

		switch {
		case ch == '-' && next == '-':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inLineComment = true
		case ch == '/' && next == '*':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inBlockComment = true
		case ch == '\'':
			b.WriteByte(ch)
			inSingle = true
		case ch == '"':
			b.WriteByte(ch)
			inDouble = true
		case ch == '`':
			b.WriteByte(ch)
			inBacktick = true
		case isSQLIdentifierStart(ch):
			start := i
			for i+1 < len(query) && isSQLIdentifierPart(query[i+1]) {
				i++
			}
			token := query[start : i+1]
			lower := strings.ToLower(token)
			if lower == "key" {
				if _, skip := mysqlKeywordBeforeKey[lastToken]; skip {
					b.WriteString(token)
				} else {
					b.WriteString("`key`")
				}
			} else {
				b.WriteString(token)
			}
			lastToken = lower
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isSQLIdentifierStart(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_'
}

func isSQLIdentifierPart(ch byte) bool {
	return isSQLIdentifierStart(ch) || (ch >= '0' && ch <= '9')
}

// 2026-09-03 coder(lq): Identify upsert keywords outside literals/comments and across statement boundaries so MySQL migration SQL is not corrupted by text values.
func rewritePostgresUpsertForMySQL(query string) string {
	tokens := scanMySQLSQLTokens(query)
	onConflict := findMySQLSQLTokenSequence(tokens, 0, "on", "conflict")
	if onConflict < 0 {
		return query
	}

	if doNothing := findMySQLSQLTokenSequence(tokens, onConflict+2, "do", "nothing"); doNothing >= 0 {
		end := tokens[doNothing+1].end
		if returning := findMySQLSQLToken(tokens, doNothing+2, "returning"); returning >= 0 {
			// MySQL has no RETURNING clause. The MySQL call sites that need the
			// inserted ID use LastInsertId instead of relying on this fallback.
			statementEnd := findMySQLSQLStatementEnd(query, tokens[returning].end)
			suffix := query[statementEnd:]
			prefix := query[:tokens[onConflict].start]
			if strings.TrimSpace(suffix) == "" {
				prefix = strings.TrimRight(prefix, " \t\r\n")
				suffix = ""
			}
			query = prefix + suffix
		} else {
			suffix := query[end:]
			prefix := query[:tokens[onConflict].start]
			if strings.TrimSpace(suffix) == "" {
				prefix = strings.TrimRight(prefix, " \t\r\n")
				suffix = ""
			}
			query = prefix + suffix
		}
		return replaceFirstMySQLInsert(query)
	}

	if doUpdate := findMySQLSQLTokenSequence(tokens, onConflict+2, "do", "update", "set"); doUpdate >= 0 {
		setEnd := tokens[doUpdate+2].end
		query = query[:tokens[onConflict].start] + "ON DUPLICATE KEY UPDATE" + query[setEnd:]
		return rewriteMySQLExcludedValues(query)
	}

	return query
}

type mysqlSQLToken struct {
	value      string
	start, end int
	statement  int
}

func scanMySQLSQLTokens(query string) []mysqlSQLToken {
	tokens := make([]mysqlSQLToken, 0)
	statement := 0
	for i := 0; i < len(query); {
		ch := query[i]
		next := byte(0)
		if i+1 < len(query) {
			next = query[i+1]
		}
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			quote := ch
			i++
			for i < len(query) {
				if query[i] == '\\' && i+1 < len(query) {
					i += 2
					continue
				}
				if query[i] == quote {
					if i+1 < len(query) && query[i+1] == quote {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case ch == '-' && next == '-':
			i += 2
			for i < len(query) && query[i] != '\n' {
				i++
			}
		case ch == '#':
			i++
			for i < len(query) && query[i] != '\n' {
				i++
			}
		case ch == '/' && next == '*':
			i += 2
			for i+1 < len(query) && !(query[i] == '*' && query[i+1] == '/') {
				i++
			}
			if i+1 < len(query) {
				i += 2
			}
		case isSQLIdentifierStart(ch):
			start := i
			for i+1 < len(query) && isSQLIdentifierPart(query[i+1]) {
				i++
			}
			tokens = append(tokens, mysqlSQLToken{value: strings.ToLower(query[start : i+1]), start: start, end: i + 1, statement: statement})
			i++
		default:
			if ch == ';' {
				statement++
			}
			i++
		}
	}
	return tokens
}

func findMySQLSQLToken(tokens []mysqlSQLToken, start int, value string) int {
	if start >= len(tokens) {
		return -1
	}
	statement := tokens[start].statement
	for i := start; i < len(tokens); i++ {
		if tokens[i].statement != statement {
			return -1
		}
		if tokens[i].value == value {
			return i
		}
	}
	return -1
}

func findMySQLSQLTokenSequence(tokens []mysqlSQLToken, start int, values ...string) int {
	if len(values) == 0 {
		return -1
	}
	for i := start; i+len(values) <= len(tokens); i++ {
		statement := tokens[i].statement
		match := true
		for j, value := range values {
			if tokens[i+j].statement != statement || tokens[i+j].value != value {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func findMySQLSQLStatementEnd(query string, start int) int {
	inSingle := false
	inDouble := false
	inBacktick := false
	inLineComment := false
	inBlockComment := false
	for i := start; i < len(query); i++ {
		ch := query[i]
		next := byte(0)
		if i+1 < len(query) {
			next = query[i+1]
		}

		if inLineComment {
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && next == '/' {
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			if ch == '\\' && i+1 < len(query) {
				i++
				continue
			}
			if ch == '\'' {
				if next == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < len(query) {
				i++
				continue
			}
			if ch == '"' {
				if next == '"' {
					i++
					continue
				}
				inDouble = false
			}
			continue
		}
		if inBacktick {
			if ch == '`' {
				if next == '`' {
					i++
					continue
				}
				inBacktick = false
			}
			continue
		}

		switch {
		case ch == '-' && next == '-':
			i++
			inLineComment = true
		case ch == '#':
			inLineComment = true
		case ch == '/' && next == '*':
			i++
			inBlockComment = true
		case ch == '\'':
			inSingle = true
		case ch == '"':
			inDouble = true
		case ch == '`':
			inBacktick = true
		case ch == ';':
			return i
		}
	}
	return len(query)
}

func replaceFirstMySQLInsert(query string) string {
	tokens := scanMySQLSQLTokens(query)
	insert := findMySQLSQLTokenSequence(tokens, 0, "insert", "into")
	if insert < 0 {
		return query
	}
	return query[:tokens[insert].start] + "INSERT IGNORE INTO" + query[tokens[insert+1].end:]
}

// 2026-08-20 coder(lq): Rewrite PostgreSQL's EXCLUDED references without touching literals or comments.
func rewriteMySQLExcludedValues(query string) string {
	var b strings.Builder
	b.Grow(len(query))

	inSingle := false
	inDouble := false
	inBacktick := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(query); i++ {
		ch := query[i]
		next := byte(0)
		if i+1 < len(query) {
			next = query[i+1]
		}

		if inLineComment {
			b.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			b.WriteByte(ch)
			if ch == '*' && next == '/' {
				b.WriteByte(next)
				i++
				inBlockComment = false
			}
			continue
		}
		if inSingle {
			b.WriteByte(ch)
			if ch == '\'' {
				if next == '\'' || next == '\\' {
					b.WriteByte(next)
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			b.WriteByte(ch)
			if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inBacktick {
			b.WriteByte(ch)
			if ch == '`' {
				inBacktick = false
			}
			continue
		}

		switch {
		case ch == '-' && next == '-':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inLineComment = true
		case ch == '/' && next == '*':
			b.WriteByte(ch)
			b.WriteByte(next)
			i++
			inBlockComment = true
		case ch == '\'':
			b.WriteByte(ch)
			inSingle = true
		case ch == '"':
			b.WriteByte(ch)
			inDouble = true
		case ch == '`':
			b.WriteByte(ch)
			inBacktick = true
		case isSQLIdentifierStart(ch):
			start := i
			for i+1 < len(query) && isSQLIdentifierPart(query[i+1]) {
				i++
			}
			if !strings.EqualFold(query[start:i+1], "excluded") {
				b.WriteString(query[start : i+1])
				continue
			}

			j := i + 1
			for j < len(query) && (query[j] == ' ' || query[j] == '\t' || query[j] == '\r' || query[j] == '\n') {
				j++
			}
			if j >= len(query) || query[j] != '.' {
				b.WriteString(query[start : i+1])
				continue
			}
			j++
			for j < len(query) && (query[j] == ' ' || query[j] == '\t' || query[j] == '\r' || query[j] == '\n') {
				j++
			}
			if j >= len(query) || !isSQLIdentifierStart(query[j]) {
				b.WriteString(query[start : i+1])
				continue
			}
			end := j + 1
			for end < len(query) && isSQLIdentifierPart(query[end]) {
				end++
			}
			b.WriteString("VALUES(")
			b.WriteString(query[j:end])
			b.WriteByte(')')
			i = end - 1
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// 2026-08-17 coder(lq): Force CLIENT_FOUND_ROWS so unchanged UPDATE still reports a match.
func ensureMySQLClientFoundRows(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" || strings.Contains(strings.ToLower(dsn), "clientfoundrows=") {
		return dsn
	}
	if strings.Contains(dsn, "?") {
		return dsn + "&clientFoundRows=true"
	}
	return dsn + "?clientFoundRows=true"
}

// 2026-10-10 coder(lq): MySQL 5.6/8.0 CAST uses SIGNED, not BIGINT.
// Reuse the SQL tokenizer so comments and quoted error messages stay untouched.
func rewriteMySQLBigintCasts(query string) string {
	tokens := scanMySQLSQLTokens(query)
	for i := len(tokens) - 1; i > 0; i-- {
		t := tokens[i]
		if t.value == "bigint" && tokens[i-1].value == "as" &&
			tokens[i-1].statement == t.statement &&
			strings.HasPrefix(strings.TrimSpace(query[t.end:]), ")") {
			query = query[:t.start] + "SIGNED" + query[t.end:]
		}
	}
	return query
}
