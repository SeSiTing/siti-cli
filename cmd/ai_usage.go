package cmd

import (
	"fmt"
	"time"

	"github.com/SeSiTing/siti-cli/internal/ai"
	"github.com/spf13/cobra"
)

func usageAI(c *cobra.Command, _ []string) error {
	var opts ai.UsageOptions
	opts.Client, _ = c.Flags().GetString("client")
	opts.Group = "day"
	opts.Top, _ = c.Flags().GetInt("top")
	if flagOn(c, "project") {
		if !c.Flags().Changed("client") {
			opts.Client = "claude"
		}
		opts.Group = "project"
	}
	if flagOn(c, "provider") {
		opts.Group = "provider"
	}
	now := time.Now()
	if flagOn(c, "today") || flagOn(c, "month") {
		opts.Until = now.Format(time.DateOnly)
		opts.Since = opts.Until
		if flagOn(c, "month") {
			opts.Since = now.Format("2006-01") + "-01"
		}
	}
	rows, err := opts.Read(c.Context())
	if err != nil {
		return err
	}
	if wantsJSON(c) {
		return writeJSON(c, rows)
	}
	fmt.Fprintf(c.OutOrStdout(), "ccusage  %s  %s  tokens  估算 USD\n", opts.Client, opts.Group)
	for _, r := range rows.Rows {
		fmt.Fprintf(c.OutOrStdout(), "%-24q %10d  $%.4f\n", r.Name, r.Tokens, r.USD)
	}
	if len(rows.Rows) == 0 {
		fmt.Fprintln(c.OutOrStdout(), "未找到本地用量记录")
	}
	return nil
}

func init() {
	usage := &cobra.Command{Use: "usage", Short: "调用已安装的 ccusage 离线统计本地用量与估算费用", Args: cobra.NoArgs, RunE: usageAI}
	f := usage.Flags()
	f.String("client", "all", "all、claude、codex 或 grok")
	f.Bool("today", false, "仅今天")
	f.Bool("month", false, "本月截至今天")
	f.Bool("project", false, "按 Claude 项目汇总")
	f.Bool("provider", false, "按报告中明确给出的服务商汇总，缺失时显示 unknown")
	f.Int("top", 0, "按估算费用倒序取前 N 项")
	usage.MarkFlagsMutuallyExclusive("today", "month")
	usage.MarkFlagsMutuallyExclusive("provider", "project")
	addJSON(usage)
	aiCmd.AddCommand(usage)
}
