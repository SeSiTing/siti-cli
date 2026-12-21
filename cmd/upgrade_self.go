package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const sitiBrewFormula = "SeSiTing/tap/siti-cli"

func selfUpgrade(c *cobra.Command, stage *upgradeStage, preview bool) error {
	switch method := os.Getenv("INSTALL_METHOD"); method {
	case "standalone":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir := filepath.Join(home, ".siti-cli")
		head := func() (string, error) {
			data, e := exec.CommandContext(c.Context(), "git", "-C", dir, "rev-parse", "HEAD").Output()
			return strings.TrimSpace(string(data)), e
		}
		before, err := head()
		if err != nil {
			return fmt.Errorf("读取独立安装版本: %w", err)
		}
		stage.Status = "planned"
		stage.Packages = []upgradeItem{{Name: "git pull --ff-only", Current: before, Latest: "origin/main"}}
		if preview {
			return nil
		}
		if err := preflightUpgradeProxy(); err != nil {
			return err
		}
		if err := runUpdate(c.Context(), dir, "git", "pull", "--ff-only", "origin", "main"); err != nil {
			return err
		}
		after, err := head()
		if err != nil {
			return err
		}
		stage.Packages[0].Latest = after
		stage.Status = "current"
		if before != after {
			stage.Status = "updated"
		}
		return nil
	case "homebrew", "":
		outdated, err := brewFormulaOutdated(sitiBrewFormula)
		if err != nil {
			return err
		}
		if !outdated {
			return nil
		}
		stage.Status = "planned"
		stage.Packages = []upgradeItem{{Name: sitiBrewFormula, Current: c.Root().Version, Latest: "Homebrew"}}
		if preview {
			return nil
		}
		if err := runUpdate(c.Context(), "", "brew", "upgrade", sitiBrewFormula); err != nil {
			return err
		}
		outdated, err = brewFormulaOutdated(sitiBrewFormula)
		if err != nil {
			return err
		}
		if outdated {
			return fmt.Errorf("siti-cli 仍需升级")
		}
		stage.Status = "updated"
		return nil
	default:
		return fmt.Errorf("未知安装方式 %q", method)
	}
}

func brewFormulaOutdated(formula string) (bool, error) {
	c := exec.Command("brew", "outdated", "--formula", formula)
	c.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1")
	out, err := c.Output()
	var exitErr *exec.ExitError
	if err != nil && (!errors.As(err, &exitErr) || exitErr.ExitCode() != 1) {
		return false, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.EqualFold(filepath.Base(fields[0]), filepath.Base(formula)) {
			return true, nil
		}
	}
	if exitErr != nil {
		if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
			return false, errors.New(detail)
		}
		return false, err
	}
	if strings.TrimSpace(string(out)) != "" {
		return false, fmt.Errorf("无法识别 Homebrew 检查结果")
	}
	return false, nil
}
