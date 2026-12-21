package cmd

import (
	"fmt"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{Use: "version", Short: "显示版本号，可选查询 GitHub 正式版本和更新内容", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
	current := c.Root().Version
	if !flagOn(c, "check") {
		if wantsJSON(c) {
			return writeJSON(c, map[string]string{"version": current})
		}
		fmt.Fprintf(c.OutOrStdout(), "siti version %s\n", current)
		return nil
	}
	r, err := tools.LatestRelease(c.Context(), current)
	if err != nil {
		return err
	}
	if wantsJSON(c) {
		return writeJSON(c, r)
	}
	fmt.Fprintf(c.OutOrStdout(), "siti %s  latest %s  update_available=%t\n%s\n", current, r.Latest, r.Available, r.URL)
	if r.Available {
		fmt.Fprintln(c.OutOrStdout(), r.Notes)
	}
	return nil
}}

func init() {
	versionCmd.Flags().Bool("check", false, "仅联网查询版本及更新说明")
	addJSON(versionCmd)
	rootCmd.AddCommand(versionCmd)
}
