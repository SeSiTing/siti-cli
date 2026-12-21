package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

func linkHint(reason string) string {
	switch reason {
	case "protected":
		return "目录权限或链接归属不符合清理条件，请核对安装来源"
	case "unreadable_dir":
		return "无法读取目录，已跳过"
	case "unverified":
		return "目标无法核实，检查权限或链接循环"
	case "invalid_encoding":
		return "名称或目标不是有效的 UTF-8"
	case "move_failed":
		return "复查或移动失败，请重新预览"
	}
	return ""
}

func (r *report) linkChecks(details bool) {
	broken, skipped := 0, 0
	for _, item := range tools.InspectLinks(os.Getenv("PATH")) {
		if !item.Broken {
			if details {
				skipped++
				r.add(fmt.Sprintf("path.link_skipped.%d", skipped), "skipped", displayPath(item.Path), linkHint(item.Reason))
			}
			continue
		}
		broken++
		hint := linkHint(item.Reason)
		if hint == "" {
			hint = "siti tools clean-links"
		}
		r.add(fmt.Sprintf("path.broken_link.%d", broken), "warning", displayPath(item.Path)+" → "+displayPath(item.Target), hint)
	}
	if broken == 0 {
		r.add("path.links", "ok", "未发现失效软链接", "")
	}
}

func selectLinks(items []tools.LinkIssue, args []string) ([]tools.LinkIssue, error) {
	if len(args) == 0 {
		return items, nil
	}
	wanted := map[string]bool{}
	for _, arg := range args {
		if !filepath.IsAbs(arg) {
			return nil, fmt.Errorf("请指定 PATH 中软链接的绝对路径 %q", arg)
		}
		dir, name := filepath.Split(arg)
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || name == "" || name == "." || name == ".." {
			return nil, fmt.Errorf("无效的软链接路径 %q", arg)
		}
		wanted[filepath.Join(real, name)] = true
	}
	var selected []tools.LinkIssue
	for _, item := range items {
		if wanted[item.Path] && item.Status == "planned" {
			selected = append(selected, item)
			delete(wanted, item.Path)
		}
	}
	for p := range wanted {
		return nil, fmt.Errorf("%q 不在可清理范围内，请先运行 siti tools clean-links", p)
	}
	return selected, nil
}

func cleanLinks(c *cobra.Command, args []string) error {
	apply := flagOn(c, "apply")
	items, err := selectLinks(tools.InspectLinks(os.Getenv("PATH")), args)
	if err != nil {
		return err
	}
	planned, moved := 0, 0
	for _, item := range items {
		if item.Status == "planned" {
			planned++
		}
	}
	if apply {
		err = tools.MoveLinks(items)
	}
	for _, item := range items {
		if item.Status == "moved" {
			moved++
		}
		if wantsJSON(c) {
			continue
		}
		out := c.OutOrStdout()
		switch item.Status {
		case "planned":
			fmt.Fprintf(out, "→ %s → %s\n", displayPath(item.Path), displayPath(item.Target))
		case "moved":
			fmt.Fprintf(out, "✓ %s 已备份到 %s\n", displayPath(item.Path), displayPath(item.Backup))
		case "failed":
			fmt.Fprintf(out, "✗ %s  %s\n", displayPath(item.Path), linkHint(item.Reason))
		default:
			fmt.Fprintf(out, "↷ %s  %s\n", displayPath(item.Path), linkHint(item.Reason))
		}
	}
	if wantsJSON(c) {
		if e := writeJSON(c, map[string]any{"schema_version": "1", "ok": err == nil, "dry_run": !apply, "planned": planned, "moved": moved, "items": items}); e != nil {
			return e
		}
	} else if apply {
		fmt.Fprintf(c.OutOrStdout(), "已移走 %d 个失效软链接\n", moved)
	} else {
		fmt.Fprintf(c.OutOrStdout(), "可清理 %d 个失效软链接，仅预览。加 --apply 移入备份\n", planned)
	}
	return err
}

func cleanLinksCommand() *cobra.Command {
	c := &cobra.Command{Use: "clean-links [绝对路径...]", Short: "预览 PATH 失效软链接，显式 --apply 后移入备份", RunE: cleanLinks}
	c.Flags().BoolP("dry-run", "n", false, "仅预览（默认）")
	c.Flags().Bool("apply", false, "复查并移入 ~/.siti/link-backups，保留链接目标")
	c.MarkFlagsMutuallyExclusive("dry-run", "apply")
	// Validate before PersistentPreRun so conflicting flags return the argument error code.
	c.Args = func(c *cobra.Command, _ []string) error { return c.ValidateFlagGroups() }
	addJSON(c)
	return c
}
