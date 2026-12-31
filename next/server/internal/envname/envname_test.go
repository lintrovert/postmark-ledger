package envname

import (
	"os"
	"testing"
)

func TestAdopt(t *testing.T) {
	t.Setenv("POSTMARK_SAMPLE_OLD", "旧值=1")
	t.Setenv("POSTMARK_SAMPLE_BOTH", "旧值")
	t.Setenv("POSTRACE_SAMPLE_BOTH", "")
	t.Cleanup(func() { os.Unsetenv("POSTRACE_SAMPLE_OLD") })
	adopt()
	if os.Getenv("POSTRACE_SAMPLE_OLD") != "旧值=1" {
		t.Fatal("旧变量未生效")
	}
	if v, ok := os.LookupEnv("POSTRACE_SAMPLE_BOTH"); !ok || v != "" {
		t.Fatal("旧变量覆盖了新变量")
	}
}
