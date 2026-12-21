package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

// Keep machine-readable errors independent of stdout and never echo raw
// arguments, configuration, URLs or responses that may contain credentials.
func reportCLIError(c *cobra.Command, err error, usage bool) int {
	if c == nil {
		c = rootCmd
	}
	code, category, hint := 1, "operation_failed", "检查命令结果，使用 --help 查看用法"
	var limit *tools.GitHubRateLimit
	switch {
	case usage:
		code, category, hint = 2, "invalid_arguments", "检查命令名称、参数与选项"
	case errors.As(err, &limit):
		category, hint = "github_rate_limited", limit.Error()
	case errors.Is(err, os.ErrPermission):
		category, hint = "permission_denied", "检查文件或系统权限"
	case errors.Is(err, os.ErrNotExist):
		category, hint = "not_found", "检查工具安装路径或配置文件"
	case errors.Is(err, context.DeadlineExceeded):
		category, hint = "timeout", "检查连接和超时设置"
	}
	jsonMode := wantsJSON(c) || c.Name() == "schema" || c.Name() == "commands" && !flagOn(c, "markdown")
	if usage {
		for _, arg := range os.Args[1:] {
			if arg == "--" {
				break
			}
			if arg == "--json" || arg == "--json=true" {
				jsonMode = true
			}
		}
	}
	if jsonMode {
		result := map[string]any{"schema_version": "1", "command": c.CommandPath(), "code": category, "exit_code": code, "message": hint}
		if limit != nil {
			result["source"] = limit.Source
			if !limit.RetryAt.IsZero() {
				result["retry_at"] = limit.RetryAt.UTC().Format(time.RFC3339)
			}
		}
		_ = json.NewEncoder(c.ErrOrStderr()).Encode(result)
	} else {
		fmt.Fprintf(c.ErrOrStderr(), "✗ %v\n", err)
	}
	return code
}

func addJSON(commands ...*cobra.Command) {
	for _, c := range commands {
		c.Flags().Bool("json", false, "输出 JSON")
	}
}

func wantsJSON(c *cobra.Command) bool { return flagOn(c, "json") }
func flagOn(c *cobra.Command, key string) bool {
	value, _ := c.Flags().GetBool(key)
	return value
}

func writeJSON(c *cobra.Command, value any) error {
	return json.NewEncoder(c.OutOrStdout()).Encode(value)
}

func confirm(c *cobra.Command, input *bufio.Reader, prompt string) bool {
	fmt.Fprintf(c.ErrOrStderr(), "? %s [y/N] ", prompt)
	line, _ := input.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}
