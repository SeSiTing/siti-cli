package cmd

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

func majorChange(a, b string) bool {
	major := func(v string) (int, bool) {
		head, _, dot := strings.Cut(strings.TrimPrefix(v, "v"), ".")
		n, err := strconv.Atoi(head)
		return n, dot && err == nil && n >= 0
	}
	x, ok := major(a)
	y, valid := major(b)
	return ok && valid && x != y
}

func printUpgradeItems(out io.Writer, items []upgradeItem, verbose bool) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(out, "\n  计划变更 %d 项\n", len(items))
	const row = "  %-7s  %-20s  %-12s  %s%s\n"
	fmt.Fprintf(out, row, "Type", "Package", "Current", "Target", "")
	shortened := false
	for _, p := range items {
		kind := p.Kind
		if kind == "" {
			kind = "tool"
		}
		a, b := p.Current, p.Latest
		if kind == "cask" && !verbose {
			x, _, _ := strings.Cut(a, ",")
			y, _, _ := strings.Cut(b, ",")
			if x != "" && y != "" && x != y && (x != a || y != b) {
				a, b = x, y
				shortened = true
			}
		}
		note := ""
		if majorChange(a, b) {
			note = "  ! 跨主版本"
		}
		if len(a) > 12 || len(b) > 18 || len(p.Name) > 20 {
			fmt.Fprintf(out, "  %-7s  %s%s\n    当前 %s\n    目标 %s\n", kind, p.Name, note, a, b)
			continue
		}
		fmt.Fprintf(out, row, kind, p.Name, a, b, note)
	}
	if shortened {
		fmt.Fprintln(out, "  构建标识已省略，使用 --verbose 查看完整版本")
	}
}

func printUpgradeSummary(out io.Writer, stages []upgradeStage, deferred []string, preview bool, elapsed time.Duration) {
	labels := map[string]string{"current": "✓ 已是最新", "updated": "✓ 已更新", "planned": "→ 待更新", "failed": "✗ 失败", "skipped": "↷ 已跳过", "partial": "! 部分更新", "managed_externally": "↷ 其他渠道管理", "not_installed": "↷ 未安装"}
	total := 0
	counts := map[string]int{}
	var failed []string
	for _, s := range stages {
		total += len(s.Packages)
		counts[s.Status]++
		if s.Status == "failed" {
			failed = append(failed, s.Target)
		}
	}
	fmt.Fprintf(out, "\n── %d 个阶段 · 计划变更 %d 项 ──\n", len(stages), total)
	for _, s := range stages {
		label := labels[s.Status]
		if label == "" {
			label = s.Status
		}
		fmt.Fprintf(out, "  %-10s %s", s.Target, label)
		if len(s.Packages) > 0 {
			fmt.Fprintf(out, "（计划 %d 项）", len(s.Packages))
		}
		if s.Channel != "" {
			fmt.Fprintf(out, "  [%s]", s.Channel)
		}
		fmt.Fprintln(out)
		if len(s.Excluded) > 0 {
			fmt.Fprintln(out, "    已排除", strings.Join(s.Excluded, ", "))
		}
	}
	if !preview {
		fmt.Fprintf(out, "  阶段结果 · 成功 %d · 失败 %d · 跳过 %d", counts["updated"]+counts["current"], counts["failed"], counts["skipped"]+counts["managed_externally"]+counts["not_installed"])
		if counts["partial"] > 0 {
			fmt.Fprintf(out, " · 部分更新 %d", counts["partial"])
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "  总耗时 %s\n", elapsed.Round(time.Millisecond))
	if len(deferred) > 0 {
		fmt.Fprintln(out, "↷ 未执行", strings.Join(deferred, ", "))
	}
	if len(failed) > 0 {
		fmt.Fprintln(out, "! 请复查", strings.Join(failed, ", "))
		if !preview {
			fmt.Fprintln(out, "→ 复查失败阶段: siti upgrade --only-failed --dry-run")
		}
	}
}
