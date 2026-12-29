package main

import (
	"context"
	"database/sql"
	"regexp"
	"time"
)

// 仅向站点管理员报告当前数据库会话协商的结果，不从连接字符串推测。
// 代理或限制权限的服务可能没有相应状态，此时不显示未经证实的结果。
type dbTransport struct {
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Cipher  string `json:"cipher,omitempty"`
}

var dbCipherName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var dbProtocol = regexp.MustCompile(`^TLSv1(?:[.][0-9])?$`)

func observedTransport(version, cipher string, complete bool) dbTransport {
	if complete && version == "" && cipher == "" {
		return dbTransport{State: "plain"}
	}
	if !complete || !dbCipherName.MatchString(cipher) || !dbProtocol.MatchString(version) {
		return dbTransport{State: "unknown"}
	}
	return dbTransport{State: "tls", Version: version, Cipher: cipher}
}
func mysqlSessionState(ctx context.Context, db *sql.DB) dbTransport {
	rows, err := db.QueryContext(ctx, "SHOW SESSION STATUS WHERE Variable_name IN ('Ssl_version','Ssl_cipher')")
	if err != nil {
		return dbTransport{State: "unknown"}
	}
	defer rows.Close()
	var version, cipher string
	var hasVersion, hasCipher bool
	for rows.Next() {
		var name, value string
		if rows.Scan(&name, &value) != nil {
			return dbTransport{State: "unknown"}
		}
		switch name {
		case "Ssl_version":
			version, hasVersion = value, true
		case "Ssl_cipher":
			cipher, hasCipher = value, true
		}
	}
	return observedTransport(version, cipher, rows.Err() == nil && hasVersion && hasCipher)
}
func activeDBTransport(ctx context.Context, db *sql.DB, driver string) dbTransport {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	switch driver {
	case "mysql", "mariadb":
		return mysqlSessionState(ctx, db)
	case "postgresql":
		var secure bool
		var version, cipher string
		err := db.QueryRowContext(ctx, `SELECT ssl,COALESCE(version,''),COALESCE(cipher,'') FROM pg_catalog.pg_stat_ssl WHERE pid=pg_backend_pid()`).Scan(&secure, &version, &cipher)
		if err != nil || secure != (version != "" && cipher != "") {
			return dbTransport{State: "unknown"}
		}
		return observedTransport(version, cipher, true)
	}
	return dbTransport{State: "unknown"}
}
