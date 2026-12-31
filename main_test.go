package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckState(t *testing.T) {
	cases := map[string]string{
		"https://safe.liepin.com/captcha":      "captcha",
		"https://h.liepin.com/login":           "login",
		"":                                     "blank",
		"about:blank":                          "blank",
		"https://h.liepin.com/search/results":  "ok",
		"https://h.liepin.com/resume/detail/1": "ok",
	}
	for u, want := range cases {
		if got := checkState(u); got != want {
			t.Errorf("checkState(%q) = %q, want %q", u, got, want)
		}
	}
}

func TestSessionKey(t *testing.T) {
	cases := map[string]string{
		"张先生 10:20": "张先生",
		"王女士 昨天":    "王女士",
		"12:30 李先生": "李先生",
		"10:20 赵钱":  "赵钱",
	}
	for head, want := range cases {
		if got := sessionKey(head); got != want {
			t.Errorf("sessionKey(%q) = %q, want %q", head, got, want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"../../evil.pdf":     "evil.pdf",
		`C:\temp\resume.pdf`: "resume.pdf",
		`..\..\x.pdf`:        "x.pdf",
		"回传简历_123.pdf":       "回传简历_123.pdf",
		"a\x00b.pdf":         "a_b.pdf",
		"..":                 "",
		"   ":                "",
		"a/b/c.jpg":          "c.jpg",
		`bad:name*?.pdf`:     "bad_name__.pdf",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeDownloadPath(t *testing.T) {
	dir := t.TempDir()
	target, err := safeDownloadPath(dir, "../../evil.pdf")
	if err != nil {
		t.Fatalf("safeDownloadPath returned error: %v", err)
	}
	if filepath.Base(target) != "evil.pdf" {
		t.Fatalf("unexpected base name: %s", target)
	}
	rel, err := filepath.Rel(dir, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("target escaped download dir: %s", target)
	}
	for _, bad := range []string{"", "..", "   ", "."} {
		if _, err := safeDownloadPath(dir, bad); err == nil {
			t.Errorf("expected error for filename %q", bad)
		}
	}
}

func TestJsLitRoundTrip(t *testing.T) {
	in := "hello \"world\"\n第二行\\路径"
	lit := jsLit(in)
	var out string
	if err := json.Unmarshal([]byte(lit), &out); err != nil {
		t.Fatalf("jsLit produced invalid JSON %q: %v", lit, err)
	}
	if out != in {
		t.Fatalf("jsLit round trip mismatch: got %q want %q", out, in)
	}
}

func TestSection(t *testing.T) {
	text := "教育经历\n本科\n工作经历\n工程师\n"
	got := section(text, "教育经历")
	if !strings.Contains(got, "本科") || strings.Contains(got, "工程师") {
		t.Fatalf("unexpected section: %q", got)
	}
	if section(text, "不存在的章节") != "" {
		t.Fatal("missing section should return empty string")
	}
}

func TestDefaultsParse(t *testing.T) {
	c := &Cfg{}
	if err := json.Unmarshal([]byte(defaultsJSON), c); err != nil {
		t.Fatalf("defaultsJSON invalid: %v", err)
	}
	if c.Browser.DebugPort != 9333 {
		t.Fatalf("unexpected debug_port: %d", c.Browser.DebugPort)
	}
	if c.Browser.ProfileDir == "" || c.Browser.HomeURL == "" {
		t.Fatal("browser defaults incomplete")
	}
	if c.Guard.PageLoadWait != [2]float64{5, 9} {
		t.Fatalf("unexpected page_load_wait: %v", c.Guard.PageLoadWait)
	}
}

func TestBaseDirFallback(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wd); err != nil {
		t.Fatalf("working directory unavailable: %v", err)
	}
}
