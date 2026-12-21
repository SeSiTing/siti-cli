package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

type brewPackage struct {
	Name      string   `json:"name"`
	Installed []string `json:"installed_versions"`
	Current   string   `json:"current_version"`
	Pinned    bool     `json:"pinned"`
}

func scanBrew(c *cobra.Command) ([]upgradeItem, error) {
	cmd := exec.CommandContext(c.Context(), "brew", "outdated", "--json=v2", "--greedy")
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("brew outdated: %w", err)
	}
	var result struct {
		Formulae []brewPackage `json:"formulae"`
		Casks    []brewPackage `json:"casks"`
	}
	if json.Unmarshal(out, &result) != nil || result.Formulae == nil || result.Casks == nil {
		return nil, fmt.Errorf("无效的 brew outdated 结果")
	}
	var items []upgradeItem
	for _, kind := range []string{"formula", "cask"} {
		pkgs := result.Formulae
		if kind == "cask" {
			pkgs = result.Casks
		}
		for _, p := range pkgs {
			if p.Pinned || c.Name() == "upgrade" && filepath.Base(p.Name) == "siti-cli" {
				continue
			}
			if p.Name == "" || strings.HasPrefix(p.Name, "-") || len(p.Installed) == 0 || p.Current == "" {
				return nil, fmt.Errorf("无法识别 Homebrew 包信息")
			}
			items = append(items, upgradeItem{Name: p.Name, Current: strings.Join(p.Installed, ","), Latest: p.Current, Kind: kind})
		}
	}
	return items, nil
}
