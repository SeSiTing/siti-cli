package cmd

import (
	"errors"
	"fmt"
	"slices"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

func listTools(c *cobra.Command, args []string) error {
	names := tools.Known
	if len(args) > 0 {
		names = args
	}
	var failures []error
	var items []tools.Installation
	for _, name := range names {
		if !slices.Contains(tools.Known, name) {
			return fmt.Errorf("不支持的工具 %q", name)
		}
		i := tools.Detect(name)
		if i.Path == "" {
			if len(args) > 0 {
				failures = append(failures, fmt.Errorf("未安装 %s", name))
			}
		} else if flagOn(c, "check") && i.Channel == "native" {
			if err := i.Check(c.Context()); err != nil {
				i.Status = "failed"
				failures = append(failures, err)
			}
		} else if c.Name() == "list" {
			if err := i.ReadVersion(c.Context()); err != nil {
				i.Status = "failed"
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
			}
		}
		if len(i.Shadowed) > 0 && i.Status != "failed" {
			i.Status = "shadowed"
		}
		items = append(items, i)
		if c.Name() == "doctor" && len(i.Shadowed) > 0 {
			failures = append(failures, fmt.Errorf("%s 存在重复安装", i.Name))
		}
		if !wantsJSON(c) {
			fmt.Fprintf(c.OutOrStdout(), "%-12s %-12s %-10s %-17s %s\n", name, i.Version, i.Channel, i.Status, i.Path)
			for _, p := range i.Shadowed {
				fmt.Fprintln(c.OutOrStdout(), "  ! 被遮蔽:", p)
			}
			if i.Update != nil {
				fmt.Fprintf(c.OutOrStdout(), "  latest %s  update_available=%t\n", i.Update.Latest, i.Update.Available)
			}
		}
	}
	if wantsJSON(c) {
		failures = append(failures, writeJSON(c, items))
	}
	return errors.Join(failures...)
}

func init() {
	parent := &cobra.Command{Use: "tools", Short: "盘点本机开发工具和安装来源"}
	list := &cobra.Command{Use: "list [tool...]", Short: "读取已安装工具版本", RunE: listTools}
	which := &cobra.Command{Use: "which <tool>", Short: "查找生效路径和重复安装", Args: cobra.ExactArgs(1), RunE: listTools}
	doctor := &cobra.Command{Use: "doctor [tool...]", Short: "检查 PATH 冲突", RunE: listTools}
	list.Flags().Bool("check", false, "联网检查 bl-ops 和 coder-cli 的最新版本")
	addJSON(list, which, doctor)
	parent.AddCommand(list, which, doctor, cleanLinksCommand())
	rootCmd.AddCommand(parent)
}
