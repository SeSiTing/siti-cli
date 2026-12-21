package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// evalKey is the context key for the per-invocation eval buffer.
type evalKey struct{}

// evalBuffer accumulates shell statements queued by Eval().
type evalBuffer struct {
	path     string
	lines    []string
	prepared bool
}

// Eval queues one or more shell statement strings to be evaluated by the
// parent shell wrapper (exit-code-10 protocol).
//
// Call this from any RunE instead of returning an error-typed directive.
// The command should return nil afterwards; Execute() will detect the buffer
// and exit with code 10 after writing the private wrapper file.
//
// Example:
//
//	cmd.Eval(c, shell.Export("http_proxy", proxyURL))
//	return nil
func Eval(c *cobra.Command, lines ...string) {
	if buf, ok := c.Context().Value(evalKey{}).(*evalBuffer); ok {
		buf.lines = append(buf.lines, lines...)
	}
}

var rootCmd = &cobra.Command{
	Use:   "siti",
	Short: "个人 CLI 工具集",
	Long:  "siti — 个人命令行助手，支持 AI 切换、代理管理、端口清理等便捷操作。",
}

// Execute runs the root command and returns an exit code.
// os.Exit is called exactly once, in main.go.
func Execute(ver string) int {
	rootCmd.Version = ver

	// Do not expose the parent shell’s source file to external tools.
	buf := &evalBuffer{path: os.Getenv("SITI_EVAL_FILE")}
	_ = os.Unsetenv("SITI_EVAL_FILE")
	ctx := context.WithValue(context.Background(), evalKey{}, buf)

	started := false
	rootCmd.PersistentPreRun = func(*cobra.Command, []string) { started = true }
	cmd, err := rootCmd.ExecuteContextC(ctx)
	if err != nil {
		return reportCLIError(cmd, err, !started)
	}

	if len(buf.lines) > 0 {
		if err := prepareEval(rootCmd); err != nil {
			return reportCLIError(cmd, err, false)
		}
		return 10
	}
	return 0
}

// Prepare the private file before durable writes. It is sourced only on exit 10.
func prepareEval(c *cobra.Command) error {
	buf, ok := c.Context().Value(evalKey{}).(*evalBuffer)
	if !ok || len(buf.lines) == 0 || buf.prepared {
		return nil
	}
	path := buf.path
	if path == "" {
		if !wantsJSON(c) {
			printWrapperHint()
		}
		return fmt.Errorf("请先加载 shell wrapper")
	}
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() != 0 || stat.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("无效的 shell wrapper 临时文件")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(stat, info) {
		f.Close()
		return fmt.Errorf("shell wrapper 临时文件已改变")
	}
	if _, err = f.WriteString(strings.Join(buf.lines, "\n") + "\n"); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	buf.prepared = true
	return nil
}

// printWrapperHint shows an actionable message when the shell wrapper
// is not loaded (e.g. siti ai switch / proxy on was called directly).
func printWrapperHint() {
	shellType := detectShell()
	rc := shellRCPath(shellType)

	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "! shell wrapper 未加载，环境变量不会生效")
	fmt.Fprintln(os.Stderr)
	if shellType == "fish" {
		fmt.Fprintln(os.Stderr, "  当前会话生效:")
		fmt.Fprintln(os.Stderr, "    siti init fish | source")
	} else {
		fmt.Fprintln(os.Stderr, "  当前会话生效:")
		fmt.Fprintf(os.Stderr, "    eval \"$(siti init %s)\"\n", shellType)
	}
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "  永久生效:")
	fmt.Fprintf(os.Stderr, "    siti init %s --auto\n", shellType)
	if rc != "" {
		fmt.Fprintf(os.Stderr, "    source %s\n", rc)
	}
	fmt.Fprintln(os.Stderr)
}

// detectShell returns the current shell type (zsh, bash, or fish).
func detectShell() string {
	sh := os.Getenv("SHELL")
	base := filepath.Base(sh)
	switch base {
	case "fish":
		return "fish"
	case "bash":
		return "bash"
	default:
		return "zsh"
	}
}

// shellRCPath returns the typical config file path for the given shell.
func shellRCPath(shellType string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch shellType {
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish")
	case "bash":
		// prefer .bashrc over .bash_profile
		if p := filepath.Join(home, ".bashrc"); fileExists(p) {
			return p
		}
		return filepath.Join(home, ".bash_profile")
	default:
		return filepath.Join(home, ".zshrc")
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func init() {
	rootCmd.SilenceErrors = true // handled in Execute()
	rootCmd.SilenceUsage = true  // don't dump usage on every error
	rootCmd.CompletionOptions.DisableDefaultCmd = false
}

// printErr writes a formatted message to stderr (human-visible output).
func printErr(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}
