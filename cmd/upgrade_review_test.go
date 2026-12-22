package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestUpgradeReview(t *testing.T) {
	var out bytes.Buffer
	items := []upgradeItem{{"sample", "1.0", "2.0", "formula"}, {"desktop", strings.Repeat("a", 60), "3", "cask"}}
	printUpgradeItems(&out, items, false)
	printUpgradeSummary(&out, []upgradeStage{{Target: "brew", Status: "failed", Packages: items, Excluded: []string{"skip-me"}}}, []string{"npm"}, false, 0)
	for _, s := range []string{"sample", "formula", "1.0", "2.0", items[1].Current, "计划变更 2 项", "成功 0 · 失败 1 · 跳过 0", "跨主版本", "总耗时", "skip-me", "未执行 npm", "--only-failed"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("missing %s in %s", s, out.String())
		}
	}
}
func TestUpgradeAllCommandsFailed(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "npm"), []byte(`#!/bin/sh
if [ "$1" = outdated ]; then
 echo '{"demo":{"current":"1","wanted":"2","latest":"2"}}'
 exit 1
fi
exit 2
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d)
	c := &cobra.Command{Use: "upgrade"}
	c.SetContext(context.Background())
	var out bytes.Buffer
	c.SetOut(&out)
	stage := upgradeStage{Target: "npm"}
	if err := packageUpgrade(c, &stage, false); err == nil || stage.Status == "skipped" {
		t.Fatalf("failure lost: %+v", stage)
	}
}

func TestReviewBuilds(t *testing.T) {
	var out bytes.Buffer
	items := []upgradeItem{{"app", "1.0,abc", "1.1,def", "cask"}, {"same", "2.0,old", "2.0,new", "cask"}}
	printUpgradeItems(&out, items, false)
	if strings.Contains(out.String(), "abc") || !strings.Contains(out.String(), "2.0,new") || strings.Contains(out.String(), "跨主版本") {
		t.Fatal(out.String())
	}
	out.Reset()
	printUpgradeItems(&out, items, true)
	if !strings.Contains(out.String(), "1.0,abc") {
		t.Fatal(out.String())
	}
}
