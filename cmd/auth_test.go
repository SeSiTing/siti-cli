package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthIndex(t *testing.T) {
	home := t.TempDir()
	write := func(path, data string) {
		dest := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	row := `{"env":"TEST","tenant":"001","role":"QA","identity":"0123456789abcdef01234567","license":{},"result":{"v3":"通过","code":"通过"},"factory":"执行SOP","note":"hidden-note"}`
	ledger := ".codex/skills/blacklake-login/references/account-status.json"
	write(ledger, `{"checkedAt":"sample","profiles":[`+row+","+strings.Replace(row, "QA", "OPS", 1)+","+strings.Replace(row, "TEST", "PROD_ALI", 1)+","+strings.Replace(row, `"TEST"`, `"FEATURE","hold":"paused"`, 1)+`]}`)
	if _, e := pickTarget(home, "v3", "00", "test", "", false); e == nil {
		t.Fatal("ambiguous")
	}
	hit, e := pickTarget(home, "v3", "sop", "test", "qa", false)
	if e != nil || hit.Tenant != "001" || hit.Role != "QA" {
		t.Fatal(hit, e)
	}
	if _, e := pickTarget(home, "v3", "001", "feat", "QA", false); e == nil {
		t.Fatal("blocked")
	}
	rows, err := authIndex(home, "v3")
	if err != nil || len(rows) != 4 {
		t.Fatal(err)
	}
	for _, q := range []string{"00", "001", "执行", "sop"} {
		hits := searchFactories(rows, q, "test")
		if len(hits) != 2 || hits[0].Tenant != "001" || hits[0].Factory != "执行SOP" {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"1", " ", "hidden-note"} {
		if len(searchFactories(rows, q, "")) != 0 {
			t.Fatal(q)
		}
	}
	if len(searchFactories(rows, "00", "feat")) != 0 || len(searchFactories(rows, "00", "")) != 3 {
		t.Fatal("scope")
	}
	out, _ := json.Marshal(rows)
	if strings.Contains(string(out), "hidden-note") || strings.Contains(string(out), "0123456789") {
		t.Fatal("private metadata exposed")
	}
	for _, scope := range [][3]string{{"test", "001", ""}, {"test", "1", "QA"}, {"feat", "001", "QA"}, {"hw", "001", "QA"}} {
		if _, err := selectAuth(rows, scope[0], scope[1], scope[2]); err == nil {
			t.Fatal(scope)
		}
	}
	if v, e := selectAuth(rows, "ali", "001", "qa"); e != nil || !v.Review {
		t.Fatal("production review")
	}
	for _, p := range []string{"code", "agent", "usage"} {
		r, e := authIndex(home, p)
		if e != nil || r[2].Status == "candidate" {
			t.Fatal(p)
		}
	}
	appleFile := ".siti/auth/apple-targets.json"
	target := strings.Replace(row, "TEST", "test", 1)
	write(appleFile, "["+target+","+strings.Replace(target, "001", "002", 1)+"]")
	mapped, err := authIndex(home, "v3")
	if err != nil || len(mapped) != 5 || mapped[0].Source != "accounts" || mapped[0].Fallback != "apple" || mapped[4].Fallback != "" || mapped[4].Status != "unverified" {
		t.Fatal("apple merge")
	}
	if _, err := selectAuth(mapped, "test", "002", "QA"); err == nil {
		t.Fatal("unverified accepted")
	}
	write(appleFile, "["+strings.Replace(target, "012345", "112345", 1)+"]")
	if _, err := authIndex(home, "v3"); err == nil {
		t.Fatal("stale identity accepted")
	}
	if err := os.Remove(filepath.Join(home, appleFile)); err != nil {
		t.Fatal(err)
	}
	path := ".siti/auth/profiles.json"
	entry := `{"env":"test","tenant":"001","role":"QA","source":"apple"}`
	write(path, "["+entry+"]")
	rows, err = authIndex(home, "usage")
	v, e := selectAuth(rows, "test", "001", "")
	if err != nil || e != nil || v.Source != "apple" || v.Fallback != "" || rows[1].Status != "blocked" {
		t.Fatal("source isolation")
	}
	for _, data := range []string{"[]", "[", "[" + entry + "," + entry + "]", strings.Replace("["+entry+"]", "001", "002", 1)} {
		write(path, data)
		if _, err := authIndex(home, "v3"); err == nil {
			t.Fatal("invalid bindings accepted")
		}
	}
}
