package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/tunnel"
	"github.com/charmbracelet/x/ansi"
	charmterm "github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

var tunnelCmd = &cobra.Command{
	Use:   "tunnel",
	Short: "管理 SSH 本地端口转发",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

func previewTunnel(c *cobra.Command, m *tunnel.Manager, name string, up bool) error {
	running, err := m.MasterRunning(name)
	if err != nil {
		return err
	}
	p, err := m.CurrentProfile(name)
	if err != nil {
		return err
	}
	if up {
		via, err := m.PlanRoute(name, requestedVia(c), p.Target, running)
		if err != nil {
			return err
		}
		if via != "" && !running {
			p.Target, _ = tunnel.StudioTarget(via)
			if p.Target == "" {
				p.Target = "auto"
			}
		}
	}
	var ports []int
	for _, f := range p.Forwards {
		ports = append(ports, f.LocalPort)
	}
	if wantsJSON(c) {
		return writeJSON(c, map[string]any{"dry_run": true, "name": name, "target": p.Target, "local_ports": ports, "running": running, "desired": up, "change": up != running})
	}
	fmt.Fprintf(c.OutOrStdout(), "预览 %s (%s) %s → %s，本地端口 %v\n", name, p.Target, onOff(running), onOff(up), ports)
	return nil
}

func requestedVia(c *cobra.Command) string {
	if !c.Flags().Changed("via") {
		return ""
	}
	v, _ := c.Flags().GetString("via")
	return v
}

var tunnelUpCmd = &cobra.Command{
	Use:   "up <profile>",
	Short: "后台启动 SSH tunnel，内置 studio 默认自动选路",
	Args:  routeArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := tunnel.NewManager()
		if err != nil {
			return err
		}
		if flagOn(cmd, "dry-run") {
			return previewTunnel(cmd, manager, args[0], true)
		}
		result, err := manager.UpVia(cmd.Context(), args[0], requestedVia(cmd))
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		if result.AlreadyRunning {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ tunnel %s 已在运行\n", args[0])
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ 已启动 tunnel %s\n", args[0])
		}
		fmt.Fprintf(cmd.OutOrStdout(), "  SSH 目标: %s\n\n", result.Status.Profile.Target)
		printTunnelForwards(cmd, result.Status)
		return nil
	},
}

var tunnelDownCmd = &cobra.Command{
	Use:   "down <profile>",
	Short: "关闭后台 SSH tunnel",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := tunnel.NewManager()
		if err != nil {
			return err
		}
		if flagOn(cmd, "dry-run") {
			return previewTunnel(cmd, manager, args[0], false)
		}
		result, err := manager.Down(args[0])
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		if result.Stopped {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ 已关闭 tunnel %s\n", args[0])
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "✓ tunnel %s 未运行\n", args[0])
		}
		return nil
	},
}

var tunnelStatusCmd = &cobra.Command{
	Use:   "status <profile>",
	Short: "查看 SSH tunnel 状态",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := tunnel.NewManager()
		if err != nil {
			return err
		}
		result, err := manager.Status(args[0])
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, result)
		}
		fmt.Fprintln(cmd.OutOrStdout(), args[0])
		fmt.Fprintf(cmd.OutOrStdout(), "  SSH 目标: %s\n", result.Profile.Target)
		if result.Running {
			fmt.Fprintln(cmd.OutOrStdout(), "  状态: 运行中")
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), "  状态: 已停止")
		}
		fmt.Fprintln(cmd.OutOrStdout())
		printTunnelForwards(cmd, result)
		return nil
	},
}

var tunnelListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出可用的 tunnel profile",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		manager, err := tunnel.NewManager()
		if err != nil {
			return err
		}
		profiles, err := manager.List()
		if err != nil {
			return err
		}
		if wantsJSON(cmd) {
			return writeJSON(cmd, profiles)
		}
		if len(profiles) == 0 {
			dir, dirErr := tunnel.DefaultConfigDir()
			if dirErr != nil {
				return dirErr
			}
			fmt.Fprintf(cmd.OutOrStdout(), "未找到 tunnel profile: %s\n", dir)
			return nil
		}
		for _, profile := range profiles {
			fmt.Fprintln(cmd.OutOrStdout(), profile)
		}
		return nil
	},
}

func printTunnelForwards(cmd *cobra.Command, result tunnel.StatusResult) {
	writer := cmd.OutOrStdout()
	writeTunnelForwards(writer, result, terminalHyperlinksEnabled(writer))
}

func writeTunnelForwards(writer io.Writer, result tunnel.StatusResult, hyperlinks bool) {
	for _, forward := range result.Forwards {
		state := "本地端口未监听"
		if forward.Reachable {
			state = "SSH 转发就绪"
		}
		fmt.Fprintf(writer, "  %s\n", forward.Name)
		if forward.URL != "" {
			fmt.Fprintf(writer, "    打开: %s\n", formatTerminalURL(forward.URL, hyperlinks))
		}
		fmt.Fprintf(writer, "    转发: 127.0.0.1:%d → %s:%d\n", forward.LocalPort, forward.RemoteHost, forward.RemotePort)
		fmt.Fprintf(writer, "    状态: %s\n", state)
		fmt.Fprintln(writer)
	}
}

func formatTerminalURL(url string, hyperlinks bool) string {
	if !hyperlinks {
		return url
	}
	return ansi.SetHyperlink(url) + url + ansi.ResetHyperlink()
}

func terminalHyperlinksEnabled(writer io.Writer) bool {
	if os.Getenv("CI") != "" || strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	file, ok := writer.(interface{ Fd() uintptr })
	return ok && charmterm.IsTerminal(file.Fd())
}

func init() {
	viaFlag(tunnelUpCmd)
	check := &cobra.Command{Use: "check <profile>", Short: "检测 SSH master、本地监听和已配置的 HTTP 服务", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		m, err := tunnel.NewManager()
		if err != nil {
			return err
		}
		result, err := m.Status(args[0])
		if err != nil {
			return err
		}
		r := report{Schema: "1", Tool: "siti", Version: c.Root().Version, Status: "ok"}
		if result.Running {
			r.add("master", "ok", "running", "")
		} else {
			r.add("master", "failed", "stopped", "siti tunnel up "+args[0])
		}
		for _, f := range result.Forwards {
			if !result.Running || !f.Reachable {
				r.add(f.Name, "failed", "not_forwarding", "")
				continue
			}
			if f.URL == "" {
				r.add(f.Name, "warning", "local_listener_only", "请设置回环 HTTP URL 检查远端服务")
				continue
			}
			code, err := tunnel.CheckHTTP(c.Context(), f.Forward)
			if err != nil {
				r.add(f.Name, "failed", "unreachable", "")
				continue
			}
			level := "ok"
			if code >= 500 || code == 429 {
				level = "failed"
			} else if code >= 300 {
				level = "warning"
			}
			r.add(f.Name, level, fmt.Sprintf("HTTP %d", code), "")
		}
		return r.render(c)
	}}
	check.Flags().Bool("strict", false, "需要 HTTP 2xx 才通过")
	for _, cmd := range []*cobra.Command{tunnelUpCmd, tunnelDownCmd} {
		cmd.Flags().Bool("dry-run", false, "仅查看目标、本地端口和当前 master 状态")
	}
	addJSON(check, tunnelUpCmd, tunnelDownCmd, tunnelStatusCmd, tunnelListCmd)
	tunnelCmd.AddCommand(check, tunnelUpCmd, tunnelDownCmd, tunnelStatusCmd, tunnelListCmd)
	rootCmd.AddCommand(tunnelCmd)
}
