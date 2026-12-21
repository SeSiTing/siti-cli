package cmd

import (
	"fmt"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{Use: "version", Short: "显示本机版本，--check 优先通过 gh 查询 GitHub 正式版", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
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
	versionCmd.Flags().Bool("check", false, "仅查询版本和更新说明，优先复用 gh 登录态，未登录时匿名查询")
	addJSON(versionCmd)
	rootCmd.AddCommand(versionCmd)
}
