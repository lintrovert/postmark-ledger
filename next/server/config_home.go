package main

import (
	"os"
	"path/filepath"
)

// 改名前的站点把数据库配置和证书放在旧目录，已有旧目录时继续使用，不移动文件。
func configHome(root string) string {
	dir, old := filepath.Join(root, "postrace"), filepath.Join(root, "postmark-ledger")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if info, err := os.Stat(old); err == nil && info.IsDir() {
			return old
		}
	}
	return dir
}
