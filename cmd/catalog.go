package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type commandInfo struct {
	Schema        string            `json:"schema_version"`
	Name          string            `json:"name"`
	Usage         string            `json:"usage"`
	Description   string            `json:"description"`
	Effects       []string          `json:"effects"`
	RequiresAuth  bool              `json:"requires_auth"`
	Interactive   bool              `json:"interactive"`
	Idempotent    bool              `json:"idempotent"`
	RequiresApply bool              `json:"requires_apply"`
	Confirmation  string            `json:"confirmation_flag,omitempty"`
	DryRun        bool              `json:"supports_dry_run"`
	Output        string            `json:"output"`
	Flags         []string          `json:"flags"`
	Required      []string          `json:"required_flags,omitempty"`
	Options       map[string]string `json:"options,omitempty"`
}

func effects(name string) []string {
	switch name {
	case "passwords title", "auth plan", "auth list", "auth doctor", "auth search", "auth resolve", "commands", "schema", "ai list", "ai doctor", "ai current", "ai credential status", "ai recommend", "ai history", "net list", "net diff", "net status", "tunnel list", "tools doctor", "tools which", "port list", "port who", "port watch", "skills list", "skills read", "config check", "profile list", "profile current", "profile diff", "statusline":
		return []string{"read"}
	case "auth login":
		return []string{"local_execution", "remote_execution", "local_write"}
	case "auth status", "auth browsers":
		return []string{"local_probe", "local_execution"}
	case "ai test", "ai health":
		return []string{"network_read", "remote_execution"}
	case "version", "doctor":
		return []string{"read", "local_probe", "network_read"}
	case "ip", "net diagnose", "net check", "tunnel status", "tunnel check", "tools list":
		return []string{"read", "network_read"}
	case "proxy status", "status", "port next", "port free":
		return []string{"read", "local_probe"}
	case "passwords audit":
		return []string{"local_probe", "local_write"}
	case "init", "ai setup", "ai credential import", "skills install", "proxy git on", "proxy git off", "config edit":
		return []string{"local_write"}
	case "ai credential remove", "logs clean", "tools clean-links":
		return []string{"local_write", "destructive"}
	case "ai switch", "ai clear", "ai rollback":
		return []string{"shell_write", "local_write"}
	case "ai usage":
		return []string{"read", "local_execution"}
	case "proxy on", "proxy off":
		return []string{"shell_write"}
	case "net apply", "net reset":
		return []string{"system_write", "local_write", "network_read"}
	case "ssh":
		return []string{"network_read", "local_execution", "remote_execution"}
	case "tunnel up", "tunnel down":
		return []string{"local_write", "network_read", "local_execution"}
	case "run":
		return []string{"local_execution"}
	case "port kill":
		return []string{"local_execution", "destructive"}
	case "upgrade", "brew up":
		return []string{"network_read", "local_execution", "local_write", "destructive"}
	case "profile apply":
		return []string{"system_write", "shell_write", "local_write", "network_read", "local_execution"}
	default:
		return []string{"unknown"}
	}
}

func commandCatalog() []commandInfo {
	var result []commandInfo
	var visit func(*cobra.Command)
	visit = func(parent *cobra.Command) {
		for _, child := range parent.Commands() {
			if child.Hidden || child.Name() == "help" || child.Name() == "completion" {
				continue
			}
			if child.Runnable() && !child.HasAvailableSubCommands() {
				name := strings.TrimPrefix(child.CommandPath(), "siti ")
				child.InitDefaultHelpFlag()
				d := commandInfo{Schema: "1", Name: name, Usage: child.UseLine(), Description: child.Short, Effects: effects(name), Output: "text", Flags: []string{}, Options: map[string]string{}}
				d.Interactive = slices.Contains([]string{"ssh", "auth login", "auth status", "auth browsers", "ai switch", "port kill", "logs clean", "config edit", "upgrade", "brew up", "net apply", "net reset", "tunnel up", "profile apply", "run"}, name)
				d.RequiresAuth = slices.Contains([]string{"ssh", "auth login", "auth status", "ai switch", "ai credential import", "ai credential remove", "ai credential status", "ai test", "ai health", "ai rollback", "profile apply", "net apply", "net reset", "tunnel up"}, name)
				d.Idempotent = !slices.Contains(d.Effects, "destructive") && !slices.Contains(d.Effects, "remote_execution") && !slices.Contains(d.Effects, "local_execution") && !slices.Contains(d.Effects, "local_write") && !slices.Contains(d.Effects, "system_write")
				child.Flags().VisitAll(func(f *pflag.Flag) {
					if f.Hidden || f.Name == "help" {
						return
					}
					d.Flags = append(d.Flags, f.Name)
					if len(f.Annotations[cobra.BashCompOneRequiredFlag]) > 0 {
						d.Required = append(d.Required, f.Name)
					}
					d.Options[f.Name] = f.Value.Type() + " " + f.Usage
				})
				d.DryRun = slices.Contains(d.Flags, "dry-run")
				d.RequiresApply = slices.Contains(d.Flags, "apply")
				if slices.Contains(d.Flags, "yes") {
					d.Confirmation = "--yes"
				}
				if slices.Contains(d.Flags, "json") {
					d.Output = "text|json"
				}
				switch name {
				case "schema", "commands", "skills list":
					d.Output = "json"
				case "run":
					d.Output = "passthrough"
				case "port watch":
					d.Output = "text|jsonl"
				}
				result = append(result, d)
			}
			visit(child)
		}
	}
	visit(rootCmd)
	return result
}

func init() {
	catalog := &cobra.Command{Use: "commands", Short: "离线列出命令和可能影响", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		entries := commandCatalog()
		if flagOn(c, "markdown") {
			fmt.Fprintln(c.OutOrStdout(), "# siti 命令目录\n\n由 siti commands --markdown 生成。影响列包含可选参数可能触发的操作。\n\n| 命令 | 说明 | 影响 |\n|---|---|---|")
			for _, d := range entries {
				fmt.Fprintf(c.OutOrStdout(), "| `%s` | %s | %s |\n", d.Name, strings.ReplaceAll(d.Description, "|", "\\|"), strings.Join(d.Effects, ", "))
			}
			return nil
		}
		return writeJSON(c, entries)
	}}
	catalog.Flags().Bool("markdown", false, "生成 Markdown 命令表")
	schema := &cobra.Command{Use: "schema <command...>", Short: "离线查看指定命令的影响及参数", Args: cobra.MinimumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		for _, d := range commandCatalog() {
			if d.Name == strings.Join(args, " ") {
				return writeJSON(c, d)
			}
		}
		return fmt.Errorf("未知或隐藏的命令，请用 siti commands 查看")
	}}
	rootCmd.AddCommand(catalog, schema)
}
