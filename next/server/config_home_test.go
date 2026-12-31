package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigHome(t *testing.T) {
	root := t.TempDir()
	fresh, old := filepath.Join(root, "postrace"), filepath.Join(root, "postmark-ledger")
	if configHome(root) != fresh {
		t.Fatal("新安装应使用新目录")
	}
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if configHome(root) != old {
		t.Fatal("已有配置应继续使用旧目录")
	}
	if err := os.Mkdir(fresh, 0700); err != nil {
		t.Fatal(err)
	}
	if configHome(root) != fresh {
		t.Fatal("新目录优先")
	}
}
