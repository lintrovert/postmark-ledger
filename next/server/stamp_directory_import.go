package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// 公开版仅支持项目随附的 XLSX 派生名录，原始数据与管理员修订单独存储。
const directorySchema = `CREATE TABLE offices(id TEXT PRIMARY KEY,name TEXT NOT NULL,region TEXT NOT NULL,address TEXT NOT NULL,postal_code TEXT NOT NULL);
CREATE TABLE edits(id TEXT PRIMARY KEY,name TEXT,address TEXT,postal_code TEXT);
CREATE TABLE office_meta(id TEXT PRIMARY KEY,updated INTEGER DEFAULT 0,revision INTEGER DEFAULT 0,source_path TEXT DEFAULT '');
CREATE INDEX office_region ON offices(region);
CREATE VIEW catalog AS SELECT o.id,COALESCE(e.name,o.name) AS name,o.region,COALESCE(e.address,o.address) AS address,
 COALESCE(e.postal_code,o.postal_code) AS postal_code,COALESCE(m.revision,0) AS revision,(e.id IS NOT NULL) AS edited,'' AS source_path
 FROM offices o LEFT JOIN edits e ON e.id=o.id LEFT JOIN office_meta m ON m.id=o.id;
CREATE VIRTUAL TABLE office_fts USING fts5(body,postal,tokenize='unicode61',prefix='2 3 4 5');
CREATE VIEW office_search_input AS SELECT o.rowid AS rid,o.id,COALESCE(e.name,o.name)||' '||o.region||' '||COALESCE(e.address,o.address) AS body,COALESCE(e.postal_code,o.postal_code) AS postal FROM offices o LEFT JOIN edits e ON e.id=o.id;
PRAGMA user_version=11;`

const directoryCount = 54653

var directoryIDPattern = regexp.MustCompile(`^xls-[0-9a-f]{64}$`)
var directoryPostal = regexp.MustCompile(`^[0-9]{6}$`)

// 保持与 PHP 默认 json_encode 一致的 Unicode 和斜杠转义，复用同一网点编号。
func directoryID(region, name, address string) string {
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode([]string{region, name, address})
	var b strings.Builder
	for _, r := range strings.TrimSuffix(raw.String(), "\n") {
		switch {
		case r == '/':
			b.WriteString(`\/`)
		case r >= 128:
			if r < 0x10000 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				a, z := utf16.EncodeRune(r)
				fmt.Fprintf(&b, `\u%04x\u%04x`, a, z)
			}
		default:
			b.WriteRune(r)
		}
	}
	digest := sha256.Sum256([]byte(b.String()))
	return "xls-" + hex.EncodeToString(digest[:])
}

func directorySeed(ctx context.Context, db *sql.DB, source io.Reader, count int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, directorySchema); err != nil {
		return err
	}
	put, err := tx.PrepareContext(ctx, "INSERT INTO offices(id,name,region,address,postal_code) VALUES(?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer put.Close()
	index, err := tx.PrepareContext(ctx, "INSERT INTO office_fts(rowid,body,postal) VALUES(?,?,?)")
	if err != nil {
		return err
	}
	defer index.Close()
	scanner := bufio.NewScanner(source)
	n := 0
	for scanner.Scan() {
		n++
		var data []string
		if n > count || !utf8.Valid(scanner.Bytes()) || json.Unmarshal(scanner.Bytes(), &data) != nil || len(data) != 6 {
			return errors.New("名录行格式错误")
		}
		parts := agentUnique(data[:3])
		region, name, street, postal := strings.Join(parts, ""), data[3], data[4], data[5]
		if region == "" || name == "" || !agentText(name, 160) || !agentText(region, 160) || !agentText(street, 2000) || postal != "" && !directoryPostal.MatchString(postal) {
			return errors.New("名录网点字段无效")
		}
		for _, part := range parts {
			street = strings.TrimLeft(strings.TrimPrefix(street, part), " \t")
		}
		address := region + street
		added, err := put.ExecContext(ctx, directoryID(region, name, address), name, region, address, postal)
		if err != nil {
			return err
		}
		rid, err := added.LastInsertId()
		if err != nil {
			return err
		}
		body := strings.Join(strings.Split(name+" "+region+" "+address, ""), " ")
		if _, err = index.ExecContext(ctx, rid, body, postal); err != nil {
			return err
		}
	}
	if err = scanner.Err(); err != nil {
		return err
	}
	if n != count {
		return errors.New("名录数据不完整")
	}
	reindex := `INSERT OR REPLACE INTO office_fts(rowid,body,postal)
        SELECT rid,(WITH RECURSIVE offsets(i,n) AS (SELECT 1,length(body) UNION ALL SELECT i+1,n FROM offsets WHERE i<n)
        SELECT group_concat(substr(body,i,1),' ') FROM offsets),postal FROM office_search_input WHERE id=`
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		query := "CREATE TRIGGER office_fts_edits_" + event + " AFTER " + event + " ON edits BEGIN "
		if event != "INSERT" {
			query += reindex + "OLD.id;"
		}
		if event != "DELETE" {
			query += reindex + "NEW.id;"
		}
		if _, err = tx.ExecContext(ctx, query+" END"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func directoryInstall(ctx context.Context, path string, compressed io.Reader, count int) error {
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return apiError(409, "名录文件已存在，不会覆盖。")
	}
	zip, err := gzip.NewReader(compressed)
	if err != nil {
		return apiError(422, "名录初始化文件不是有效的 gzip 数据。")
	}
	defer zip.Close()
	f, err := os.CreateTemp(filepath.Dir(path), ".office-seed-*.sqlite")
	if err != nil {
		return apiError(503, "请检查名录目录权限。")
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Close(); err != nil {
		return err
	}
	db, err := stampOpenSQLite(temp, true)
	if err != nil {
		return err
	}
	err = directorySeed(ctx, db, zip, count)
	closeErr := db.Close()
	if err != nil || closeErr != nil {
		return apiError(422, "名录导入失败，请检查数据完整性和目录权限。")
	}
	// 同目录硬链接一次性发布，目标已存在时绝不覆盖旧文件。
	if err = os.Link(temp, path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return apiError(409, "名录已由其他操作初始化。")
		}
		return apiError(503, "当前目录不支持原子安装，请核对文件系统和权限。")
	}
	return nil
}

type directoryDemo struct {
	once sync.Once
	db   *sql.DB
	err  error
}

func (d *directoryDemo) Close() error {
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}

func directoryDemoDB(s *Server) (*sql.DB, error) {
	item, _ := s.State.LoadOrStore("offices.demo", &directoryDemo{})
	data := item.(*directoryDemo)
	data.once.Do(func() {
		data.db, data.err = sql.Open("sqlite", ":memory:")
		if data.err != nil {
			return
		}
		data.db.SetMaxOpenConns(1)
		rows := `["江西省","南昌市","东湖区","胜利路邮政所","胜利路144号","330008"]
["江西省","南昌市","西湖区","广场邮政支局","孺子路36号","330003"]
["示例市","示例市","东区","样例路邮政所","样例路1号","000001"]
["示例市","示例市","西区","样例路邮政所","样例路2号","000002"]`
		data.err = directorySeed(context.Background(), data.db, strings.NewReader(rows), 4)
	})
	return data.db, data.err
}

// 仅供离线演示与回归测试。正式站点只加载管理员提供的线索文件。
const guideDemoExamples = `[{"region":"南昌","keywords":["滕王阁"],"stamp_kind":"风景日戳","office_name":"胜利路邮政所","title":"2026 年 8 月游记中的滕王阁风景戳线索（胜利路）","url":"https://post.smzdm.com/p/ad79prdz/","source":"公开游记"},{"region":"南昌","keywords":["八一起义纪念馆","八一南昌起义纪念馆","南昌八一起义纪念馆","八一馆"],"stamp_kind":"风景日戳","office_name":"广场邮政支局","title":"广场邮政支局 · 地址与邮编","url":"https://www.chashudi.com/youju/26995.html","source":"邮友线索"}]`
