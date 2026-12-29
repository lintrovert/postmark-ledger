package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 独立测试实例覆盖归档和两类目标库。绝不接入已有服务或生产 DSN。
func TestVolumeAndArchiveMySQL8(t *testing.T) {
	t.Setenv("POSTMARK_SCHEMA_DIR", "../../database")
	t.Setenv("POSTMARK_SITE_HOST", "")
	pg, _ := isolatedPostgres(t)
	mysql8, target := isolatedMySQL8(t)
	cfg := pgInstallOptions()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(initializeDatabase(pg, cfg))
	const size = 12000
	ctx := context.Background()
	_, e := pg.ExecContext(ctx, `INSERT INTO postmark_letters(letter_no,institution_name,address,requested_postmark,sent_date,returned_date,return_address,notes,visitor_message,public_token) SELECT 'PM-'||i::text,'模拟邮局'||(i%85)::text,'测试区'||(i%85)::text,'合成风景日戳',DATE '2020-01-01',CASE WHEN i%4=0 THEN NULL ELSE DATE '2020-01-15' END,'','合成数据','',lpad(i::text,32,'0') FROM generate_series(1,12000) i`)
	must(e)
	photo := bytes.Repeat([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 256*1024)
	_, e = pg.ExecContext(ctx, "INSERT INTO postmark_images(letter_id,image_data,thumbnail,width,height) VALUES(1,?,?,1,1)", photo, photo[:16])
	must(e)
	service := newMySQLServer(pg, cfg.username, cfg.version)
	defer service.Close()
	owner := coreLogin(t, service, cfg.username, cfg.password)
	coreRequest(t, service, owner, "POST", "/api/stamp-book", `{"entry":{"type":"wish","stamp_name":"示例风景日戳","state":"wanted"}}`, 200)
	info, _ := coreRequest(t, service, owner, "GET", "/api/office-stats", "", 200)
	if info["total"] != float64(85) {
		t.Fatalf("统计数量 %v", info["total"])
	}
	list, _ := coreRequest(t, service, owner, "POST", "/api/receipt-match", `{"stamp":"风景"}`, 200)
	if len(list["rows"].([]any)) != 3 {
		t.Fatal("候选超过上限或缺失")
	}
	dir := t.TempDir()
	start := time.Now()
	pass := sessionToken()
	file := filepath.Join(dir, "site.age")
	must(newPrivateFile(file, func(out *os.File) error {
		return writeArchive(ctx, pg, out, pass, map[string]string{"POSTMARK_ROOT_VERSION": cfg.version}, nil)
	}))
	backup := time.Since(start)
	src, e := os.Open(file)
	must(e)
	defer src.Close()
	start = time.Now()
	must(readArchive(ctx, src, pass, mysql8, target.Name, filepath.Join(dir, "restore")))
	restore := time.Since(start)
	var count int
	must(mysql8.QueryRow("SELECT COUNT(*) FROM postmark_letters").Scan(&count))
	if count != size {
		t.Fatal(count)
	}
	var saved []byte
	must(mysql8.QueryRow("SELECT image_data FROM postmark_images WHERE letter_id=1").Scan(&saved))
	if !bytes.Equal(saved, photo) {
		t.Fatal("归档图片不一致")
	}
	back := newMySQLServer(mysql8, cfg.username, cfg.version)
	defer back.Close()
	admin := coreLogin(t, back, cfg.username, cfg.password)
	mine, _ := coreRequest(t, back, admin, "GET", "/api/stamp-book", "", 200)
	if !strings.Contains(fmt.Sprint(mine), "示例风景日戳") {
		t.Fatal("收藏未恢复")
	}

	// 第二个独立实例提供空库，测试账号不需要创建其他数据库的权限。
	copyDB, _ := isolatedMySQL8(t)
	start = time.Now()
	_, e = copyDatabase(ctx, pg, copyDB, nil)
	must(e)
	migrated := time.Since(start)
	must(copyDB.QueryRow("SELECT COUNT(*) FROM postmark_letters").Scan(&count))
	if count != size {
		t.Fatal("迁移后数量不一致")
	}
	t.Log("合成信件", size, "归档", backup, "恢复并对账", restore, "跨库迁移", migrated)
}
