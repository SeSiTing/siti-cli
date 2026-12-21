package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/SeSiTing/siti-cli/internal/network"
	"github.com/spf13/cobra"
)

var netCmd = &cobra.Command{
	Use:   "net",
	Short: "管理 macOS 网络配置",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var netApplyCmd = &cobra.Command{
	Use:   "apply <profile>",
	Short: "应用指定的固定网络配置",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := network.NewManager()
		if err != nil {
			return err
		}
		if flagOn(cmd, "dry-run") {
			return showNetPlan(cmd, args)
		}
		result, err := manager.Apply(args[0])
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		if result.AlreadyApplied {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ network profile %s 已生效\n", result.State.Profile)
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ 已应用 network profile %s\n", result.State.Profile)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "  service: %s (%s)\n", result.State.Service, result.State.Device)
		if result.State.SSID != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "  Wi-Fi: %s\n", result.State.SSID)
		}
		printNetworkTransition(cmd.OutOrStdout(), result.Before, result.Live)
		fmt.Fprintf(cmd.OutOrStdout(), "  IPv4: %s/%s\n", result.Live.Address, result.Live.SubnetMask)
		fmt.Fprintf(cmd.OutOrStdout(), "  gateway: %s (verified)\n", result.Checks.Gateway)
		fmt.Fprintf(cmd.OutOrStdout(), "  DNS: %s (verified)\n", strings.Join(result.Live.DNS, ", "))
		fmt.Fprintf(cmd.OutOrStdout(), "  internet: %s reachable\n", result.Checks.Internet)
		return nil
	},
}

var netResetCmd = &cobra.Command{
	Use:   "reset",
	Short: "强制恢复 DHCP 和自动 DNS",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := network.NewManager()
		if err != nil {
			return err
		}
		if flagOn(cmd, "dry-run") {
			return showNetPlan(cmd, args)
		}
		result, err := manager.Reset()
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "✓ 已强制恢复自动网络配置")
		fmt.Fprintf(cmd.OutOrStdout(), "  service: %s (%s)\n", result.Service, result.Device)
		printNetworkTransition(cmd.OutOrStdout(), result.Before, result.Live)
		fmt.Fprintln(cmd.OutOrStdout(), "  IPv4: DHCP")
		if result.Live.Address != "" {
			address := result.Live.Address
			if result.Live.SubnetMask != "" {
				address += "/" + result.Live.SubnetMask
			}
			fmt.Fprintf(cmd.OutOrStdout(), "  address: %s\n", address)
		}
		if result.Live.Gateway != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "  gateway: %s\n", result.Live.Gateway)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "  DNS: Automatic")
		return nil
	},
}

func printNetworkTransition(w io.Writer, before, after network.LiveStatus) {
	fmt.Fprintln(w, "  changes:")
	fmt.Fprintf(w, "    mode: %s -> %s\n", networkValue(before.Mode), networkValue(after.Mode))
	fmt.Fprintf(w, "    address: %s -> %s\n", networkValue(before.Address), networkValue(after.Address))
	fmt.Fprintf(w, "    subnet mask: %s -> %s\n", networkValue(before.SubnetMask), networkValue(after.SubnetMask))
	fmt.Fprintf(w, "    gateway: %s -> %s\n", networkValue(before.Gateway), networkValue(after.Gateway))
	fmt.Fprintf(w, "    DNS: %s -> %s\n", networkDNS(before.DNS), networkDNS(after.DNS))
}

func networkValue(value string) string {
	if value == "" {
		return "<unknown>"
	}
	return value
}

func networkDNS(servers []string) string {
	if len(servers) == 0 {
		return "Automatic"
	}
	return strings.Join(servers, ", ")
}

var netStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "查看当前 siti 管理的网络配置",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := network.NewManager()
		if err != nil {
			return err
		}
		result, err := manager.Status()
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "当前网络配置:")
		if !result.Active {
			fmt.Fprintln(cmd.OutOrStdout(), "  managed: none")
			return nil
		}
		fmt.Fprintf(cmd.OutOrStdout(), "  profile: %s\n", result.State.Profile)
		fmt.Fprintf(cmd.OutOrStdout(), "  service: %s (%s)\n", result.Service, result.State.Device)
		if result.State.SSID != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "  Wi-Fi: %s\n", result.State.SSID)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "  mode: %s\n", result.Live.Mode)
		fmt.Fprintf(cmd.OutOrStdout(), "  IPv4: %s/%s\n", result.Live.Address, result.Live.SubnetMask)
		fmt.Fprintf(cmd.OutOrStdout(), "  gateway: %s\n", result.Live.Gateway)
		fmt.Fprintf(cmd.OutOrStdout(), "  DNS: %s\n", strings.Join(result.Live.DNS, ", "))
		return nil
	},
}

var netListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出可用的 network profile",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := network.DefaultConfigDir()
		if err != nil {
			return err
		}
		profiles, err := network.ListProfiles(dir)
		if err != nil {
			return err
		}
		active, hasActive, err := network.ReadActive(dir)
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, map[string]any{"profiles": profiles, "active": active.Profile})
		}
		if len(profiles) == 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "未找到 network profile: %s\n", dir)
			return nil
		}
		for _, profile := range profiles {
			if hasActive && active.Profile == profile {
				fmt.Fprintf(cmd.OutOrStdout(), "%s [active]\n", profile)
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), profile)
			}
		}
		return nil
	},
}

var netCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "检查网络连接状态（ping baidu/google/github）",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var failures []error
		targets := []string{"baidu.com", "google.com", "github.com"}
		for _, target := range targets {
			fmt.Printf("→ ping %s\n", target)
			ctx, cancel := context.WithTimeout(cmd.Context(), 6*time.Second)
			c := exec.CommandContext(ctx, "ping", "-c", "2", target)
			c.Stdout = cmd.OutOrStdout()
			c.Stderr = cmd.ErrOrStderr()
			if e := c.Run(); e != nil {
				failures = append(failures, fmt.Errorf("%s: %w", target, e))
			}
			cancel()
			fmt.Println()
		}
		return errors.Join(failures...)
	},
}

func showNetPlan(c *cobra.Command, args []string) error {
	m, err := network.NewManager()
	if err != nil {
		return err
	}
	var before, target network.LiveStatus
	if len(args) == 0 {
		p, e := m.PlanReset()
		if e != nil {
			return e
		}
		before, target = p.Before, p.Live
	} else {
		p, e := m.Plan(args[0])
		if e != nil {
			return e
		}
		before, target = p.Before, p.Live
	}
	if wantsJSON(c) {
		return writeJSON(c, map[string]any{"dry_run": true, "before": before, "target": target})
	}
	fmt.Fprintln(c.OutOrStdout(), "→ 预览，未修改 Wi-Fi 设置")
	printNetworkTransition(c.OutOrStdout(), before, target)
	return nil
}

func init() {
	diff := &cobra.Command{Use: "diff <profile>", Short: "预览 Wi-Fi 变更", Args: cobra.ExactArgs(1), RunE: showNetPlan}
	netCmd.AddCommand(diff)
	for _, c := range []*cobra.Command{netApplyCmd, netResetCmd} {
		c.Flags().BoolP("dry-run", "n", false, "只读预览")
	}
	addJSON(diff, netApplyCmd, netResetCmd, netStatusCmd, netListCmd)
	netCmd.AddCommand(netApplyCmd, netResetCmd, netStatusCmd, netListCmd, netCheckCmd)
	rootCmd.AddCommand(netCmd)
}
