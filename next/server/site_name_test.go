package main

import "testing"

func TestSiteNameFor(t *testing.T) {
	t.Setenv("POSTRACE_SITE_NAME", "")
	for lang, want := range map[string]string{"": "邮迹", "zh": "邮迹", "zh-Hans": "邮迹", "en": "Postrace", "ja": "Postrace"} {
		if got := siteNameFor(lang); got != want {
			t.Fatalf("%q 应显示 %s，实际为 %s", lang, want, got)
		}
	}
	t.Setenv("POSTRACE_SITE_NAME", "集邮小站")
	if siteNameFor("en") != "集邮小站" {
		t.Fatal("自定义名称不应改变")
	}
}
