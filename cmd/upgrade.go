package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/spf13/cobra"
)

var upgradeTargets = []string{"self", "brew", "npm", "bl-ops", "coder-cli"}

type upgradeItem struct {
	Name    string `json:"name"`
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Kind    string `json:"kind,omitempty"`
}

type upgradeStage struct {
	Target   string        `json:"target"`
	Status   string        `json:"status"`
	Packages []upgradeItem `json:"packages,omitempty"`
	Channel  string        `json:"channel,omitempty"`
	Excluded []string      `json:"excluded_packages,omitempty"`
	Cleanup  bool          `json:"cleanup,omitempty"`
	Error    string        `json:"error,omitempty"`
}

func failurePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".siti", "upgrade-failed.json"), nil
}

func previousFailures() ([]string, error) {
	p, err := failurePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, n := range names {
		if !slices.Contains(upgradeTargets, n) || seen[n] {
			return nil, fmt.Errorf("上次失败记录无效")
		}
		seen[n] = true
	}
	return names, nil
}

func selectTargets(c *cobra.Command) ([]string, error) {
	var names []string
	if c.Name() == "up" {
		return []string{"brew"}, nil
	}
	for _, name := range upgradeTargets {
		if flagOn(c, name) || flagOn(c, "all") || flagOn(c, "tools") && slices.Contains(tools.Native, name) {
			names = append(names, name)
		}
	}
	if flagOn(c, "only-failed") {
		if len(names) > 0 {
			return nil, fmt.Errorf("--only-failed 不可与其他目标组合")
		}
		previous, err := previousFailures()
		if err != nil {
			return nil, err
		}
		names = previous
	} else if len(names) == 0 {
		names = []string{"self", "brew", "npm"}
	}
	exclude, _ := c.Flags().GetStringSlice("exclude")
	for _, n := range exclude {
		if channel, pkg, ok := strings.Cut(n, ":"); ok && (channel == "brew" || channel == "npm") && pkg != "" && !strings.HasPrefix(pkg, "-") && !strings.ContainsAny(pkg, " \t\n:") {
			if channel == "brew" && filepath.Base(pkg) == "siti-cli" {
				return nil, fmt.Errorf("排除自身升级请使用 --exclude self")
			}
			continue
		}
		if !slices.Contains(upgradeTargets, n) {
			return nil, fmt.Errorf("无效的排除目标 %q", n)
		}
	}
	return slices.DeleteFunc(names, func(s string) bool { return slices.Contains(exclude, s) }), nil
}

// A partial run only resolves targets it actually completed. Keep skipped
// or deferred failures eligible for a later --only-failed invocation.
func recordFailed(stages []upgradeStage) error {
	previous, err := previousFailures()
	if err != nil {
		return err
	}
	var names []string
	for _, name := range upgradeTargets {
		unresolved := slices.Contains(previous, name)
		for _, s := range stages {
			if s.Target != name {
				continue
			}
			switch s.Status {
			case "failed":
				unresolved = true
			case "updated", "current":
				if len(s.Excluded) == 0 {
					unresolved = false
				}
			}
		}
		if unresolved {
			names = append(names, name)
		}
	}
	path, err := failurePath()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		err = os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".failed-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(names)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func runUpgrade(c *cobra.Command, _ []string) error {
	start := time.Now()
	names, err := selectTargets(c)
	if err != nil {
		return err
	}
	preview := flagOn(c, "dry-run")
	if wantsJSON(c) && flagOn(c, "interactive") {
		return fmt.Errorf("--json 与 --interactive 不能同时使用")
	}
	stages := []upgradeStage{}
	var failures []error
	refreshed := false
	restart := false
	for _, name := range names {
		s := upgradeStage{Target: name, Status: "current"}
		if !wantsJSON(c) {
			if len(stages) > 0 {
				fmt.Fprintln(c.OutOrStdout())
			}
			fmt.Fprintf(c.OutOrStdout(), "── %s ──\n", name)
		}
		var stageErr error
		if (name == "brew" || name == "self" && (os.Getenv("INSTALL_METHOD") == "" || os.Getenv("INSTALL_METHOD") == "homebrew")) && !preview && !refreshed {
			stageErr = runBrewUpdate()
			refreshed = stageErr == nil
		}
		if stageErr == nil {
			switch name {
			case "self":
				stageErr = selfUpgrade(c, &s, preview)
			case "brew", "npm":
				stageErr = packageUpgrade(c, &s, preview)
			default:
				stageErr = nativeUpgrade(c, &s, preview)
			}
		}
		if stageErr != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, stageErr))
			s.Status = "failed"
			s.Error = "upgrade_failed"
			if preview {
				s.Error = "check_failed"
			}
		}
		stages = append(stages, s)
		if !wantsJSON(c) {
			if s.Status == "current" && len(s.Packages) == 0 {
				fmt.Fprintln(c.OutOrStdout(), "  ✓ 已是最新")
			}
			if preview || (name != "brew" && name != "npm") {
				printUpgradeItems(c.OutOrStdout(), s.Packages, flagOn(c, "verbose"))
			}
			if s.Cleanup {
				fmt.Fprintln(c.OutOrStdout(), "  brew autoremove + cleanup --prune=all（仅在升级并验证成功后）")
			}
		}
		if name == "self" && !preview {
			restart = s.Status == "updated"
			if restart || stageErr != nil {
				break
			}
		}
	}
	if !preview && len(stages) > 0 && c.Name() == "upgrade" {
		if err := recordFailed(stages); err != nil {
			failures = append(failures, fmt.Errorf("保存失败目标: %w", err))
		}
	}
	if wantsJSON(c) {
		failures = append(failures, writeJSON(c, map[string]any{"dry_run": preview, "stages": stages, "restart_required": restart, "deferred_targets": names[len(stages):], "ok": len(failures) == 0}))
		return errors.Join(failures...)
	}
	if len(stages) > 0 {
		printUpgradeSummary(c.OutOrStdout(), stages, names[len(stages):], preview, time.Since(start))
	}
	if restart {
		fmt.Fprintln(c.OutOrStdout(), "→ siti-cli 已更新，建议重新运行: siti upgrade")
	} else if preview {
		fmt.Fprintln(c.OutOrStdout(), "→ 仅预览，未执行更新，Homebrew 使用本地索引")
	} else if len(names) == 0 {
		fmt.Fprintln(c.OutOrStdout(), "↷ 没有待执行的升级目标")
	}
	return errors.Join(failures...)
}

func nativeUpgrade(c *cobra.Command, s *upgradeStage, preview bool) error {
	i := tools.Detect(s.Target)
	s.Channel = i.Channel
	if !flagOn(c, s.Target) && !flagOn(c, "only-failed") && i.Channel != "native" {
		s.Status = "managed_externally"
		if i.Path == "" {
			s.Status = "not_installed"
		}
		return nil
	}
	if err := i.Check(c.Context()); err != nil {
		return err
	}
	if !i.Update.Available {
		return nil
	}
	s.Packages = []upgradeItem{{Name: i.Name, Current: i.Version, Latest: i.Update.Latest}}
	s.Status = "planned"
	if preview {
		return nil
	}
	if err := i.Upgrade(c.Context(), c.ErrOrStderr()); err != nil {
		return err
	}
	s.Status = "updated"
	return nil
}

func runUpdate(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_INSTALL_CLEANUP=1", "SITI_EVAL_FILE=")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func init() {
	c := &cobra.Command{Use: "upgrade", Short: "升级自身、brew、npm 或原生工具", Args: cobra.NoArgs, RunE: runUpgrade}
	for _, name := range upgradeTargets {
		c.Flags().Bool(name, false, "升级 "+name)
	}
	c.Flags().Bool("tools", false, "升级已安装的 bl-ops 和 coder-cli")
	c.Flags().Bool("all", false, "所有目标")
	c.Flags().StringSlice("exclude", nil, "排除目标或指定包，例如 brew,npm:@scope/pkg,brew:node")
	c.Flags().Bool("verbose", false, "显示完整版本和构建标识")
	c.Flags().Bool("cleanup", false, "升级并验证成功后额外执行 brew autoremove 与 cleanup --prune=all")
	c.Flags().Bool("only-failed", false, "只重试上次失败的升级目标")
	c.Flags().BoolP("dry-run", "n", false, "仅读取可用更新，不执行更新")
	addJSON(c)
	rootCmd.AddCommand(c)
}
