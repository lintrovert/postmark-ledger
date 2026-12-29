package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed postgres.sql
var postgresSchema string

var postgresMemberPrefix = regexp.MustCompile(`^u_[a-z2-7]{26}_$`)

func postgresStatements(prefix string) ([]string, error) {
	if prefix != "" && !postgresMemberPrefix.MatchString(prefix) {
		return nil, errors.New("成员表前缀无效")
	}
	accounts, platform, ok := strings.Cut(postgresSchema, "-- platform-only")
	if !ok {
		return nil, errors.New("PostgreSQL 表定义不完整")
	}
	source := strings.ReplaceAll(accounts, "{{p}}", prefix)
	if prefix == "" {
		source += platform
	}
	var result []string
	for _, s := range strings.Split(source, ";") {
		if s = strings.TrimSpace(s); s != "" {
			result = append(result, s)
		}
	}
	return result, nil
}

// 业务 SQL 的标识符均来自程序，值始终经 database/sql 绑定。
// 共享 ? 占位符在驱动边界编号，字面量内的字符保持原样。
type pgConnector struct{ *pq.Connector }
type pgConn struct{ driver.Conn }
type pgRows struct {
	driver.Rows
	types []string
}
type pgMarker struct{}

func (pgMarker) Open(string) (driver.Conn, error) {
	return nil, errors.New("请使用 PostgreSQL 连接器")
}
func (c pgConnector) Driver() driver.Driver { return pgMarker{} }
func (c pgConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &pgConn{conn}, nil
}
func isPostgres(db *sql.DB) bool {
	if db == nil {
		return false
	}
	_, ok := db.Driver().(pgMarker)
	return ok
}
func (s *Server) postgres() bool { return isPostgres(s.accounts) }
func postgresError(err error, code string) bool {
	var e *pq.Error
	return errors.As(err, &e) && string(e.Code) == code
}
func openPostgres(dsn string) (*sql.DB, error) {
	invalid := errors.New("请使用包含主机、用户名和专用库名的 PostgreSQL 连接地址")
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil || u.User.Username() == "" || u.Hostname() == "" || u.Scheme != "postgresql" && u.Scheme != "postgres" || u.Fragment != "" || strings.Contains(u.Host, ",") {
		return nil, invalid
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" || strings.Contains(name, "/") || reservedDatabase(name) {
		return nil, invalid
	}
	options, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, invalid
	}
	for k, v := range options {
		if (k != "sslmode" && k != "sslrootcert") || len(v) != 1 {
			return nil, invalid
		}
	}
	switch options.Get("sslmode") {
	case "":
		options.Set("sslmode", "verify-full")
	case "verify-full", "disable":
	default:
		return nil, errors.New("PostgreSQL TLS 仅支持 verify-full 或显式 disable")
	}
	options.Set("connect_timeout", "6")
	options.Set("timezone", "UTC")
	options.Set("search_path", "public")
	options.Set("application_name", "postmark-ledger")
	options.Set("lock_timeout", "12000")
	u.RawQuery = options.Encode()
	connector, err := pq.NewConnector(u.String())
	if err != nil {
		return nil, invalid
	}
	db := sql.OpenDB(pgConnector{connector})
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(3 * time.Minute)
	return db, nil
}

var pgEmptyText = regexp.MustCompile(`(?i)\bcoalesce\(([a-z0-9_.]+),\s*''\)`)

func bindPostgres(q string) string {
	ignore := strings.HasPrefix(q, "INSERT IGNORE INTO ")
	if ignore {
		q = "INSERT INTO " + strings.TrimPrefix(q, "INSERT IGNORE INTO ") + " ON CONFLICT DO NOTHING"
	}
	q = pgEmptyText.ReplaceAllString(q, "COALESCE(CAST($1 AS TEXT),'')")
	q = strings.ReplaceAll(q, "instr(", "strpos(")
	q = strings.ReplaceAll(q, " LIKE ?", " ILIKE ?")
	var b strings.Builder
	b.Grow(len(q) + 12)
	var quote byte
	number := 0
	for i := 0; i < len(q); i++ {
		c := q[i]
		if quote != 0 {
			if c == quote {
				if quote == 96 {
					b.WriteByte('"')
				} else {
					b.WriteByte(c)
				}
				if i+1 < len(q) && q[i+1] == quote {
					b.WriteByte(c)
					i++
					continue
				}
				quote = 0
			} else {
				b.WriteByte(c)
			}
			continue
		}
		switch c {
		case 39, 34, 96:
			quote = c
			if c == 96 {
				b.WriteByte('"')
			} else {
				b.WriteByte(c)
			}
		case '?':
			number++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(number))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
func pgValues(args []driver.NamedValue) []driver.NamedValue {
	for i := range args {
		if val, ok := args[i].Value.(bool); ok {
			args[i].Value = int64(0)
			if val {
				args[i].Value = int64(1)
			}
		}
	}
	return args
}
func (c *pgConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, bindPostgres(query), pgValues(args))
}
func (c *pgConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, bindPostgres(query), pgValues(args))
	if err != nil {
		return nil, err
	}
	return normalizeRows(rows), nil
}
func normalizeRows(rows driver.Rows) driver.Rows {
	types := make([]string, len(rows.Columns()))
	if typed, ok := rows.(driver.RowsColumnTypeDatabaseTypeName); ok {
		for i := range types {
			types[i] = typed.ColumnTypeDatabaseTypeName(i)
		}
	}
	return &pgRows{rows, types}
}
func (r *pgRows) ColumnTypeDatabaseTypeName(i int) string { return r.types[i] }
func (r *pgRows) Next(dst []driver.Value) error {
	if err := r.Rows.Next(dst); err != nil {
		return err
	}
	for i, v := range dst {
		if t, ok := v.(time.Time); ok {
			if r.types[i] == "DATE" {
				dst[i] = t.Format(time.DateOnly)
			} else {
				dst[i] = t.Format(time.DateTime)
			}
		}
	}
	return nil
}
func (c *pgConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}
func (c *pgConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	st, err := c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, bindPostgres(q))
	if err != nil {
		return nil, err
	}
	return &pgStmt{st}, nil
}

type pgStmt struct{ driver.Stmt }

func (st *pgStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return st.Stmt.(driver.StmtExecContext).ExecContext(ctx, pgValues(args))
}
func (st *pgStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := st.Stmt.(driver.StmtQueryContext).QueryContext(ctx, pgValues(args))
	if err != nil {
		return nil, err
	}
	return normalizeRows(rows), nil
}
func (c *pgConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
}
func (c *pgConn) Ping(ctx context.Context) error { return c.Conn.(driver.Pinger).Ping(ctx) }
func (c *pgConn) ResetSession(ctx context.Context) error {
	return c.Conn.(driver.SessionResetter).ResetSession(ctx)
}
func (c *pgConn) IsValid() bool { return c.Conn.(driver.Validator).IsValid() }

func reservedDatabase(name string) bool {
	switch strings.ToLower(name) {
	case "", "postgres", "template0", "template1", "sys", "mysql", "information_schema", "performance_schema", "phpmyadmin":
		return true
	}
	return strings.HasPrefix(strings.ToLower(name), "postmark_u_")
}
func databaseEmpty(ctx context.Context, conn *sql.Conn, pg bool) error {
	var objects int
	query := `SELECT
    (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE())+
    (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE())+
    (SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())`
	if pg {
		query = `SELECT (SELECT count(*) FROM pg_catalog.pg_class t JOIN pg_catalog.pg_namespace n ON t.relnamespace=n.oid
    WHERE n.nspname NOT IN ('information_schema','pg_catalog') AND n.nspname NOT LIKE 'pg_%' AND t.relkind IN ('r','p','S','v','m','f'))+
    (SELECT count(*) FROM pg_catalog.pg_proc r JOIN pg_catalog.pg_namespace n ON n.oid=r.pronamespace WHERE n.nspname='public')`
	}
	if err := conn.QueryRowContext(ctx, query).Scan(&objects); err != nil {
		return installFailure
	}
	if objects != 0 {
		return installNotEmpty
	}
	return nil
}

func acquireDBLock(ctx context.Context, conn *sql.Conn, pg bool, key string) (func(), error) {
	var held int
	acquire, release := "SELECT GET_LOCK(?,5)", "SELECT RELEASE_LOCK(?)"
	if pg {
		acquire = "SELECT pg_try_advisory_lock(hashtextextended(?,0))::int"
		release = "SELECT pg_advisory_unlock(hashtextextended(?,0))"
	}
	if err := conn.QueryRowContext(ctx, acquire, key).Scan(&held); err != nil || held != 1 {
		return nil, apiError(409, "数据库正在执行其他安装或迁移操作。")
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(ctx, release, key); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}, nil
}
func databaseName(ctx context.Context, conn *sql.Conn, pg bool) (string, error) {
	q := "SELECT DATABASE()"
	if pg {
		q = "SELECT current_database()"
	}
	var name string
	if err := conn.QueryRowContext(ctx, q).Scan(&name); err != nil {
		return "", errors.New("读取数据库名称失败")
	}
	if reservedDatabase(name) {
		return "", installNotEmpty
	}
	return name, nil
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func businessDDL(pg bool, prefix string) ([]string, error) {
	if pg {
		return postgresStatements(prefix)
	}
	ddl, err := projectSchema(prefix)
	if err == nil && prefix == "" {
		ddl = append(ddl, preferencesDDL, journalMySQL)
	}
	return ddl, err
}
func insertRecordID(c *RequestContext, tx *sql.Tx, q string, args ...any) (int64, error) {
	if c.Server.postgres() {
		var id int64
		err := tx.QueryRowContext(c.Context(), q+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	res, err := tx.ExecContext(c.Context(), q, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
