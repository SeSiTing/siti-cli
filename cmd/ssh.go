package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/SeSiTing/siti-cli/internal/tunnel"
	"github.com/spf13/cobra"
)

func viaFlag(c *cobra.Command) {
	c.Flags().String("via", "auto", "Studio 路线 auto、feilian 或 tailscale")
	_ = c.RegisterFlagCompletionFunc("via", cobra.FixedCompletions([]string{"auto", "feilian", "tailscale"}, cobra.ShellCompDirectiveNoFileComp))
}

func routeArgs(c *cobra.Command, args []string) error {
	if err := cobra.ExactArgs(1)(c, args); err != nil {
		return err
	}
	if args[0] != "studio" && (c.Name() == "ssh" || c.Flags().Changed("via")) {
		return fmt.Errorf("仅支持 studio 选路")
	}
	via, _ := c.Flags().GetString("via")
	_, err := tunnel.StudioTarget(via)
	return err
}

func init() {
	c := &cobra.Command{Use: "ssh studio", Short: "自动选路登录 Studio，或检查 SSH 连接速度", Args: routeArgs, RunE: func(c *cobra.Command, _ []string) error {
		via, _ := c.Flags().GetString("via")
		check := flagOn(c, "check") || wantsJSON(c)
		r, err := tunnel.Select(c.Context(), via, check)
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			return writeJSON(c, r)
		}
		w := c.ErrOrStderr()
		if check {
			w = c.OutOrStdout()
		}
		for _, host := range []string{tunnel.Feilian, tunnel.Tailscale} {
			if ms, ok := r.Latency[host]; ok {
				if ms < 0 {
					fmt.Fprintf(w, "%s 未收到 SSH 标识\n", host)
				} else {
					fmt.Fprintf(w, "%s %d ms\n", host, ms)
				}
			}
		}
		fmt.Fprintf(w, "选择 %s\n", r.Target)
		if check {
			return nil
		}
		path, err := exec.LookPath("ssh")
		if err != nil {
			return err
		}
		return syscall.Exec(path, []string{"ssh", "-o", "StrictHostKeyChecking=yes", r.Target}, os.Environ())
	}}
	viaFlag(c)
	c.Flags().Bool("check", false, "仅探测 SSH 标识耗时，不登录")
	c.Flags().Bool("json", false, "仅探测，输出 JSON，不登录")
	rootCmd.AddCommand(c)
}
