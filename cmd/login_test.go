package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestBrowserPlan(t *testing.T) {
	for _, browser := range []string{"iab", "chrome"} {
		for _, service := range []string{"google", "apple", "alimail", "alimail-sso"} {
			p, e := planLogin("", browser, []string{service, "SH"}, "")
			if e != nil || p.Browser != browser || !strings.HasPrefix(p.Origin, "https://") || p.Source != "apple" {
				t.Fatal(service)
			}
		}
	}
	for _, a := range [][]string{{"https://wrong.invalid", "SH"}, {"apple", "a@b"}, {"google", "../"}} {
		if _, e := planLogin("", "iab", a, ""); e == nil {
			t.Fatal("accepted")
		}
	}
}
func TestAuditReport(t *testing.T) {
	rows, e := auditRows([]byte(`[["1","<script>","泄露","1"],["2","x","复用","1"]]`))
	if e != nil || rows[1].DuplicateOf != "1" || rows[0].Advice != "优先换密" {
		t.Fatal(e)
	}
	path := t.TempDir() + "/out.html"
	if saveAudit(path, rows) != nil || saveAudit(path, rows) == nil {
		t.Fatal("exclusive output")
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "<script>") {
		t.Fatal("html injection")
	}
	if _, e = auditRows([]byte("[]")); e == nil {
		t.Fatal("empty")
	}
}
func TestTitlePreview(t *testing.T) {
	if v, e := titlePreview("apple", "666", "美区"); e != nil || v != "Apple 美区 666" {
		t.Fatal(v)
	}
	if _, e := titlePreview("google", "a@b", ""); e == nil {
		t.Fatal("raw identity accepted")
	}
}
