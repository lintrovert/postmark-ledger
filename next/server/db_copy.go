package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 迁移范围仅来自应用维护的表定义及经过校验的成员登记。名录 SQLite 单独保留。
type copyTable struct {
	Source, Target, Base string
	Keys                 []string
	Count                int64
	NextID               int64
}
type databasePlan struct {
	Tables   int   `json:"tables"`
	Members  int   `json:"members"`
	Rows     int64 `json:"rows"`
	Legacy   int   `json:"legacy_members"`
	tables   []copyTable
	prefixes []string
}
type schemaReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type moveProgress func(phase string, completed int, rows int64)

var copyUnsupported = errors.New("源库包含未识别的表、视图或成员结构，已停止。请先核对源库和版本。")
var copyMismatch = errors.New("源库与目标库的记录数或内容不一致，未切换。")
var copyChanged = errors.New("复制期间源库发生变化，未切换。请暂停其他写入后重试。")
var tableDDL = regexp.MustCompile(`(?i)CREATE TABLE IF NOT EXISTS ([a-z_]+)\s+`)
var pkDDL = regexp.MustCompile(`(?i)PRIMARY KEY\s*\(([a-z_, ]+)\)`)
var singlePKDDL = regexp.MustCompile(`(?im)^\s*([a-z_]+)\s+[^,\n]+PRIMARY KEY`)

type tableDefinition struct {
	name     string
	keys     []string
	identity bool
}

func tableDefinitions() ([]tableDefinition, error) {
	ddl, err := postgresStatements("")
	if err != nil {
		return nil, err
	}
	var list []tableDefinition
	for _, s := range ddl {
		match := tableDDL.FindStringSubmatch(s)
		if len(match) == 0 {
			continue
		}
		def := tableDefinition{name: match[1], identity: strings.Contains(s, "AS IDENTITY")}
		if m := pkDDL.FindStringSubmatch(s); len(m) > 0 {
			def.keys = strings.Split(strings.ReplaceAll(m[1], " ", ""), ",")
		} else if m := singlePKDDL.FindStringSubmatch(s); len(m) > 0 {
			def.keys = []string{m[1]}
		} else if def.name == "postmark_atlas_shared" {
			def.keys = []string{"id"}
		} else {
			return nil, copyUnsupported
		}
		list = append(list, def)
	}
	return list, nil
}
func inventory(ctx context.Context, db schemaReader, pg bool, schema string) (map[string]bool, error) {
	var rows *sql.Rows
	var err error
	if pg {
		rows, err = db.QueryContext(ctx, `SELECT table_name,table_type FROM information_schema.tables WHERE table_schema='public'`)
	} else {
		rows, err = db.QueryContext(ctx, `SELECT table_name, CASE WHEN engine='InnoDB' THEN table_type ELSE 'UNSUPPORTED' END FROM information_schema.tables WHERE table_schema=COALESCE(NULLIF(?,''),DATABASE())`, schema)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]bool{}
	for rows.Next() {
		var name, kind string
		if err = rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		if kind != "BASE TABLE" || !tablePattern.MatchString(name) {
			return nil, copyUnsupported
		}
		result[name] = true
	}
	return result, rows.Err()
}
func makeDatabasePlan(ctx context.Context, db schemaReader, pg bool) (databasePlan, error) {
	plan := databasePlan{}
	definitions, err := tableDefinitions()
	if err != nil {
		return plan, err
	}
	all, err := inventory(ctx, db, pg, "")
	if err != nil {
		return plan, err
	}
	for _, required := range []string{"qsl_admin_accounts", "qsl_platform_users", "qsl_platform_settings", "postmark_letters", "admin_sessions"} {
		if !all[required] {
			return plan, copyUnsupported
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT id,database_name FROM qsl_platform_users WHERE database_name IS NOT NULL ORDER BY id")
	if err != nil {
		return plan, err
	}
	var members []User
	for rows.Next() {
		var u User
		if err = rows.Scan(&u.ID, &u.storage); err != nil || !u.validStorage() {
			rows.Close()
			return plan, copyUnsupported
		}
		members = append(members, u)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return plan, err
	}
	rows.Close()
	plan.Members = len(members)
	add := func(available map[string]bool, from, to, legacy string) error {
		for _, d := range definitions {
			origin, dest := from+d.name, to+d.name
			if !available[origin] {
				continue
			}
			if to != "" && (d.name == "postmark_journal" || d.name == "postmark_preferences" || d.name == "postmark_agent_history" || d.name == "postmark_ai_settings") {
				return copyUnsupported
			}
			q := quoteTable(origin)
			if legacy != "" {
				q = quoteTable(legacy) + "." + q
			}
			table := copyTable{Source: q, Target: dest, Base: d.name, Keys: d.keys}
			// 保留已用编号的高水位，即使最高编号的信件已经删除也不能重新分配。
			if d.identity {
				if pg {
					var sequence string
					if err = db.QueryRowContext(ctx, "SELECT split_part(pg_get_serial_sequence(?,'id'),'.',2)", origin).Scan(&sequence); err != nil || !tablePattern.MatchString(sequence) {
						return copyUnsupported
					}
					// setval(..., false) 预留的号码尚未发出，不能用 max(id)+1 或 pg_sequences 的空值代替。
					err = db.QueryRowContext(ctx, "SELECT last_value+CASE WHEN is_called THEN 1 ELSE 0 END FROM public."+quoteTable(sequence)).Scan(&table.NextID)
				} else {
					err = db.QueryRowContext(ctx, "SELECT COALESCE(AUTO_INCREMENT,1) FROM information_schema.tables WHERE table_schema=COALESCE(NULLIF(?,''),DATABASE()) AND table_name=?", legacy, origin).Scan(&table.NextID)
				}
				if err != nil || table.NextID < 1 {
					return copyUnsupported
				}
			}
			plan.tables = append(plan.tables, table)
			delete(available, origin)
		}
		return nil
	}
	if err = add(all, "", "", ""); err != nil {
		return plan, err
	}
	for _, u := range members {
		prefix := memberPrefix(u.ID)
		plan.prefixes = append(plan.prefixes, prefix)
		if strings.HasPrefix(u.storage, "postmark_u_") {
			if pg {
				return plan, copyUnsupported
			}
			independent, err := inventory(ctx, db, false, u.storage)
			if err != nil {
				return plan, err
			}
			if !independent["qsl_admin_accounts"] {
				return plan, copyUnsupported
			}
			if err = add(independent, "", prefix, u.storage); err != nil || len(independent) != 0 {
				return plan, copyUnsupported
			}
			plan.Legacy++
		} else {
			if !all[prefix+"qsl_admin_accounts"] {
				return plan, copyUnsupported
			}
			if err = add(all, prefix, prefix, ""); err != nil {
				return plan, err
			}
		}
	}
	if len(all) > 0 {
		return plan, copyUnsupported
	}
	// 合并计数查询，减少访问远程数据库的往返次数。
	for i := 0; i < len(plan.tables); i += 24 {
		end := min(i+24, len(plan.tables))
		selects := []string{}
		for j := i; j < end; j++ {
			selects = append(selects, "SELECT "+strconv.Itoa(j)+", COUNT(*) FROM "+plan.tables[j].Source)
		}
		totals, e := db.QueryContext(ctx, strings.Join(selects, " UNION ALL "))
		if e != nil {
			return plan, e
		}
		for totals.Next() {
			var j int
			var count int64
			if e = totals.Scan(&j, &count); e != nil || j < i || j >= end {
				totals.Close()
				return plan, copyUnsupported
			}
			plan.tables[j].Count = count
			plan.Rows += count
		}
		if e = totals.Err(); e != nil {
			totals.Close()
			return plan, e
		}
		totals.Close()
	}
	plan.Tables = len(plan.tables)
	return plan, nil
}
func createCopyTables(ctx context.Context, db sqlExecutor, pg bool, plan databasePlan) error {
	for _, prefix := range append([]string{""}, plan.prefixes...) {
		stmts, err := businessDDL(pg, prefix)
		if err != nil {
			return err
		}
		if prefix == "" && !pg {
			stmts = append(stmts,
				"CREATE TABLE postmark_ai_settings (id TINYINT PRIMARY KEY,encrypted_config BLOB NOT NULL) ENGINE=InnoDB",
				"CREATE TABLE postmark_agent_history (id BIGINT PRIMARY KEY AUTO_INCREMENT,owner VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,conversation CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,created_at BIGINT NOT NULL,payload MEDIUMBLOB NOT NULL,KEY by_owner(owner,install_version,conversation,id)) ENGINE=InnoDB")
		}
		for _, s := range stmts {
			if strings.HasPrefix(s, "INSERT ") {
				continue
			}
			s = strings.ReplaceAll(s, "IF NOT EXISTS ", "")
			if _, err = db.ExecContext(ctx, s); err != nil {
				return err
			}
		}
	}
	return nil
}
func orderedColumns(cols []string) string {
	quoted := make([]string, len(cols))
	for i, name := range cols {
		quoted[i] = quoteTable(name)
	}
	return strings.Join(quoted, ",")
}
func migrationOrder(keys []string, pg bool) string {
	order := make([]string, len(keys))
	for i, name := range keys {
		if pg {
			order[i] = "CAST(" + quoteTable(name) + ` AS text) COLLATE "C"`
		} else {
			order[i] = "BINARY CAST(" + quoteTable(name) + " AS CHAR CHARACTER SET utf8mb4)"
		}
	}
	return " ORDER BY " + strings.Join(order, ",")
}
func columnNames(ctx context.Context, db schemaReader, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT * FROM "+table+" WHERE 1=0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	for _, col := range cols {
		if !tablePattern.MatchString(col) {
			return nil, copyUnsupported
		}
	}
	return cols, err
}

type tableSeal struct {
	cols   []string
	digest [32]byte
	n      int64
	lastID int64
}

func sealValue(h hash.Hash, value any) {
	if value == nil {
		h.Write([]byte{0})
		return
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	case time.Time:
		data = []byte(dbTime(v))
	default:
		data = []byte(fmt.Sprint(v))
	}
	var length [9]byte
	length[0] = 1
	binary.BigEndian.PutUint64(length[1:], uint64(len(data)))
	h.Write(length[:])
	h.Write(data)
}
func readCopyTable(ctx context.Context, src schemaReader, pg bool, table copyTable, cols []string, output *sql.Tx, sink ...func([]any) error) (tableSeal, error) {
	seal := tableSeal{cols: cols}
	names := orderedColumns(cols)
	query := "SELECT " + names + " FROM " + table.Source + migrationOrder(table.Keys, pg)
	rows, err := src.QueryContext(ctx, query)
	if err != nil {
		return seal, err
	}
	defer rows.Close()
	var ins *sql.Stmt
	if output != nil && table.Count > 0 {
		ins, err = output.PrepareContext(ctx, "INSERT INTO "+quoteTable(table.Target)+"("+names+") VALUES(?"+strings.Repeat(",?", len(cols)-1)+")")
		if err != nil {
			return seal, err
		}
		defer ins.Close()
	}
	data := make([]any, len(cols))
	scanner := make([]any, len(cols))
	for i := range data {
		scanner[i] = &data[i]
	}
	digest := sha256.New()
	for rows.Next() {
		if err = rows.Scan(scanner...); err != nil {
			return seal, err
		}
		for i, v := range data {
			if v == nil {
				sealValue(digest, nil)
				continue
			}
			if b, ok := v.([]byte); ok {
				binaryCol := cols[i] == "thumbnail" || cols[i] == "photo" || cols[i] == "image_data" || cols[i] == "encrypted_config" || table.Base == "postmark_agent_history" && cols[i] == "payload"
				if !binaryCol {
					v = string(b)
				}
			}
			if cols[i] == "database_name" && table.Base == "qsl_platform_users" {
				if n, ok := v.(string); ok && strings.HasPrefix(n, "postmark_u_") {
					v = "member_" + strings.TrimPrefix(n, "postmark_u_")
				}
			}
			if cols[i] == "id" {
				if n, e := strconv.ParseInt(fmt.Sprint(v), 10, 64); e == nil && n > seal.lastID {
					seal.lastID = n
				}
			}
			sealValue(digest, v)
			data[i] = v
		}
		if len(sink) > 0 {
			if err = sink[0](data); err != nil {
				return seal, err
			}
		}
		if output != nil {
			if ins == nil {
				return seal, copyChanged
			}
			if _, err = ins.ExecContext(ctx, data...); err != nil {
				return seal, err
			}
		}
		seal.n++
	}
	if err = rows.Err(); err != nil {
		return seal, err
	}
	if seal.n != table.Count {
		return seal, copyChanged
	}
	copy(seal.digest[:], digest.Sum(nil))
	return seal, nil
}

func utcConnection(ctx context.Context, db *sql.DB) (*sql.Conn, func(), error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	if isPostgres(db) {
		return conn, func() { conn.Close() }, nil
	}
	var zone string
	if err = conn.QueryRowContext(ctx, "SELECT @@session.time_zone").Scan(&zone); err == nil {
		_, err = conn.ExecContext(ctx, "SET SESSION time_zone='+00:00'")
	}
	if err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, func() {
		bg, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		if _, e := conn.ExecContext(bg, "SET SESSION time_zone=?", zone); e != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		conn.Close()
	}, nil
}

// 业务写入在站点内暂停。跨实例部署还应先停止其他写入方。源库只读，目标事务提交前核对双端摘要。
func copyDatabase(ctx context.Context, src, dst *sql.DB, progress moveProgress) (databasePlan, error) {
	var plan databasePlan
	if progress == nil {
		progress = func(string, int, int64) {}
	}
	source, done, err := utcConnection(ctx, src)
	if err != nil {
		return plan, err
	}
	defer done()
	target, finish, err := utcConnection(ctx, dst)
	if err != nil {
		return plan, err
	}
	defer finish()
	pgSource, pgTarget := isPostgres(src), isPostgres(dst)
	name, err := databaseName(ctx, target, pgTarget)
	if err != nil {
		return plan, err
	}
	release, err := acquireDBLock(ctx, target, pgTarget, "postmark-init-"+authDigest(name)[:32])
	if err != nil {
		return plan, err
	}
	defer release()
	if err = databaseEmpty(ctx, target, pgTarget); err != nil {
		return plan, err
	}
	tx, err := source.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return plan, err
	}
	defer tx.Rollback()
	plan, err = makeDatabasePlan(ctx, tx, pgSource)
	if err != nil {
		return plan, err
	}
	progress("schema", 0, 0)
	if !pgTarget {
		if err = createCopyTables(ctx, target, false, plan); err != nil {
			return plan, err
		}
		for _, table := range plan.tables {
			if table.NextID > 1 {
				if _, err = target.ExecContext(ctx, "ALTER TABLE "+quoteTable(table.Target)+" AUTO_INCREMENT="+strconv.FormatInt(table.NextID, 10)); err != nil {
					return plan, err
				}
			}
		}
	}
	write, err := target.BeginTx(ctx, nil)
	if err != nil {
		return plan, err
	}
	defer write.Rollback()
	if pgTarget {
		if err = createCopyTables(ctx, write, true, plan); err != nil {
			return plan, err
		}
	}
	records := make([]tableSeal, len(plan.tables))
	var copied int64
	for i, table := range plan.tables {
		cols, err := columnNames(ctx, tx, table.Source)
		if err != nil {
			return plan, err
		}
		expected, err := columnNames(ctx, write, quoteTable(table.Target))
		if err != nil {
			return plan, err
		}
		slices.Sort(cols)
		slices.Sort(expected)
		if !slices.Equal(cols, expected) {
			return plan, copyUnsupported
		}
		item, err := readCopyTable(ctx, tx, pgSource, table, cols, write)
		if err != nil {
			return plan, err
		}
		records[i] = item
		copied += item.n
		progress("copy", i+1, copied)
	}
	if err = tx.Commit(); err != nil {
		return plan, err
	}
	// 不在第一次快照内重读源库，以便识别外部写入造成的变化。
	if err = verifyCopy(ctx, source, pgSource, plan, records, false, progress); err != nil {
		return plan, err
	}
	if err = verifyCopy(ctx, write, pgTarget, plan, records, true, progress); err != nil {
		return plan, err
	}
	for i, table := range plan.tables {
		if pgTarget && table.NextID > 0 {
			next := max(table.NextID, records[i].lastID+1)
			if _, err = write.ExecContext(ctx, "SELECT setval(pg_get_serial_sequence(?, 'id'), ?, false)", table.Target, next); err != nil {
				return plan, err
			}
		}
	}
	if err = write.Commit(); err != nil {
		return plan, err
	}
	return plan, nil
}
func verifyCopy(ctx context.Context, db schemaReader, pg bool, plan databasePlan, seals []tableSeal, target bool, report moveProgress) error {
	var checked int64
	for i, table := range plan.tables {
		phase := "source"
		if target {
			phase = "verify"
			table.Source = quoteTable(table.Target)
		}
		s, err := readCopyTable(ctx, db, pg, table, seals[i].cols, nil)
		if err != nil {
			return err
		}
		if s.n != seals[i].n || s.digest != seals[i].digest {
			if target {
				return copyMismatch
			}
			return copyChanged
		}
		checked += s.n
		report(phase, i+1, checked)
	}
	return nil
}
