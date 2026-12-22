package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

func packageUpgrade(c *cobra.Command, s *upgradeStage, preview bool) error {
	scan := scanNpm
	if s.Target == "brew" {
		scan = scanBrew
	}
	before, err := scan(c)
	if err != nil {
		return fmt.Errorf("扫描待升级包: %w", err)
	}
	exclude, _ := c.Flags().GetStringSlice("exclude")
	before = slices.DeleteFunc(before, func(p upgradeItem) bool {
		for _, entry := range exclude {
			target, name, ok := strings.Cut(entry, ":")
			if ok && target == s.Target && (name == p.Name || target == "brew" && name == filepath.Base(p.Name)) {
				s.Excluded = append(s.Excluded, p.Name)
				return true
			}
		}
		return false
	})
	s.Packages = before
	if len(before) == 0 {
		if len(s.Excluded) > 0 {
			s.Status = "skipped"
		}
		return nil
	}
	s.Status = "planned"
	s.Cleanup = s.Target == "brew" && flagOn(c, "cleanup")
	if preview {
		return nil
	}
	input := bufio.NewReader(c.InOrStdin())
	interactive := flagOn(c, "interactive")
	var applied []upgradeItem
	var failures []error
	for _, kind := range []string{"formula", "cask", "npm"} {
		var group []upgradeItem
		var names []string
		for _, p := range before {
			if p.Kind == kind {
				group = append(group, p)
				names = append(names, p.Name)
			}
		}
		if len(names) == 0 {
			continue
		}
		if !wantsJSON(c) {
			printUpgradeItems(c.OutOrStdout(), group, flagOn(c, "verbose"))
		}
		if interactive {
			if !confirm(c, input, "升级以上 "+kind+"？") {
				continue
			}
		}
		args := []string{"upgrade", "--formula"}
		switch kind {
		case "cask":
			args = []string{"upgrade", "--cask", "--greedy"}
		case "npm":
			args = []string{"update", "-g", "--"}
		}
		if err := runUpdate(c.Context(), "", s.Target, append(args, names...)...); err != nil {
			failures = append(failures, err)
		} else {
			applied = append(applied, group...)
		}
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	if len(applied) == 0 {
		if len(failures) > 0 {
			return errors.Join(failures...)
		}
		s.Status = "skipped"
		return nil
	}
	after, err := scan(c)
	if err != nil {
		return fmt.Errorf("升级后验证失败: %w", err)
	}
	for _, p := range applied {
		if slices.ContainsFunc(after, func(n upgradeItem) bool { return p.Name == n.Name && p.Kind == n.Kind }) {
			failures = append(failures, fmt.Errorf("%s 仍在待升级列表中", p.Name))
		}
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	if s.Cleanup {
		for _, step := range [][]string{{"autoremove"}, {"cleanup", "--prune=all"}} {
			if interactive && !confirm(c, input, "执行 brew "+step[0]+"？") {
				continue
			}
			if err := runUpdate(c.Context(), "", "brew", step...); err != nil {
				failures = append(failures, err)
			}
		}
	}
	s.Status = "updated"
	if len(applied) != len(before) {
		s.Status = "partial"
	}
	return errors.Join(failures...)
}

func init() {
	brew := &cobra.Command{Use: "brew", Short: "Homebrew 辅助命令"}
	up := &cobra.Command{Use: "up", Short: "Homebrew 更新、升级、验证，可选清理", Args: cobra.NoArgs, RunE: runUpgrade}
	up.Flags().Bool("cleanup", false, "升级并验证成功后额外执行 autoremove 与 cleanup --prune=all")
	up.Flags().Bool("verbose", false, "显示完整版本和构建标识")
	up.Flags().BoolP("interactive", "i", false, "逐步确认升级和清理")
	up.Flags().BoolP("dry-run", "n", false, "使用本地索引预览，不执行更新")
	addJSON(up)
	brew.AddCommand(up)
	rootCmd.AddCommand(brew)
}
