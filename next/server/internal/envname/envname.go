// Package envname 让改名前的配置变量继续有效。导入后即在读取配置之前生效。
package envname

import (
	"os"
	"strings"
)

func init() { adopt() }

// 新名称已设置时以新名称为准，包括明确设为空值。
func adopt() {
	for _, item := range os.Environ() {
		name, value, _ := strings.Cut(item, "=")
		rest, ok := strings.CutPrefix(name, "POSTMARK_")
		if !ok || rest == "" {
			continue
		}
		if _, set := os.LookupEnv("POSTRACE_" + rest); !set {
			_ = os.Setenv("POSTRACE_"+rest, value)
		}
	}
}
