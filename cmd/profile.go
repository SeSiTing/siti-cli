package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/profile"
	"github.com/SeSiTing/siti-cli/internal/shell"
	"github.com/spf13/cobra"
)

type undoStep func() error

type profileStep struct {
	Target string `json:"target"`
	Before string `json:"before"`
	After  string `json:"after"`
	run    func() (undoStep, error)
}

type profilePlan struct {
	Name    string        `json:"profile"`
	Applied bool          `json:"applied"`
	Steps   []profileStep `json:"steps"`
	Files   []string      `json:"files"`
	ai      switchPlan
}

func (plan *profilePlan) addAI(c *cobra.Command, p profile.Profile, apply bool) error {
	pp, err := config.ReadProviders()
	if err != nil {
		return err
	}
	client, _ := c.Flags().GetString("client")
	chosen, err := parseAIClients(client, aiClients{claude: true, grok: true})
	if err != nil {
		return err
	}
	for _, name := range []string{"claude", "grok", "codex"} {
		if name == "claude" && !chosen.claude || name == "grok" && !chosen.grok || name == "codex" && !chosen.codex {
			if name == "codex" && p.AI.Codex != "" {
				plan.Steps = append(plan.Steps, profileStep{"ai.codex.global", "unselected", "skipped", nil})
			}
			continue
		}
		provider := map[string]string{"claude": p.AI.Claude, "grok": p.AI.Grok, "codex": p.AI.Codex}[name]
		if provider == "" {
			continue
		}
		selected, ok := pp.Find(provider)
		if !ok {
			return fmt.Errorf("服务商 %s 不存在", provider)
		}
		clients, _ := parseAIClients(name, aiClients{})
		if err := preflightSwitch(selected, clients); err != nil {
			return err
		}
		var prev string
		if clients.codex {
			status, err := config.ReadCodexStatus()
			if err != nil {
				return err
			}
			prev = firstNonEmpty(status.ProviderName, "unmanaged")
			change, err := prepareCodexSwitch(selected)
			if err != nil {
				return err
			}
			if len(plan.ai.changes) > 0 && change.Path == plan.ai.changes[0].Path {
				return fmt.Errorf("Grok 与 Codex 指向同一文件")
			}
			plan.ai.changes = append(plan.ai.changes, change)
			name = "codex.global"
		} else {
			prev = currentShellProvider(pp, name)
			if clients.grok {
				change, err := config.PrepareGrok(selected)
				if err != nil {
					return err
				}
				plan.ai.changes = append(plan.ai.changes, change)
			}
			if apply {
				if err := plan.ai.addShell(c, selected, clients); err != nil {
					return err
				}
			}
		}
		plan.Steps = append(plan.Steps, profileStep{"ai." + name, prev, selected.DisplayName(), nil})
	}
	plan.Files = plan.ai.paths()
	return nil
}

func (plan *profilePlan) execute(c *cobra.Command) error {
	Eval(c, shell.Export("SITI_PROFILE", plan.Name))
	if err := plan.ai.prepare(c); err != nil {
		return err
	}
	var undo []undoStep
	rollback := func(err error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			if e := undo[i](); e != nil {
				err = errors.Join(err, fmt.Errorf("恢复失败: %w", e))
			}
		}
		return err
	}
	for _, step := range plan.Steps {
		if step.run == nil {
			continue
		}
		revert, err := step.run()
		if revert != nil {
			undo = append(undo, revert)
		}
		if err != nil {
			return rollback(fmt.Errorf("%s: %w", step.Target, err))
		}
	}
	if err := plan.ai.apply(); err != nil {
		return rollback(err)
	}
	plan.Applied = true
	return nil
}

func scene(c *cobra.Command, args []string) error {
	dir, err := profile.DefaultConfigDir()
	if err != nil {
		return err
	}
	p, err := profile.ReadProfile(dir, args[0])
	if err != nil {
		return err
	}
	if err = p.ValidateReferences(); err != nil {
		return err
	}
	apply := flagOn(c, "apply")
	plan := profilePlan{Name: p.Name}
	if err = plan.addNetwork(p); err != nil {
		return err
	}
	if err = plan.addTunnels(p); err != nil {
		return err
	}
	if p.Proxy.Git != "" {
		if err = plan.addGit(p.Proxy.Git); err != nil {
			return err
		}
	}
	if terminal := p.Proxy.Terminal; terminal != "" {
		plan.Steps = append(plan.Steps, profileStep{"proxy.terminal", onOff(terminalProxyActive()), terminal, nil})
		if apply {
			if terminal == "on" {
				setTerminalProxy(c)
			} else {
				unsetTerminalProxy(c)
			}
		}
	}
	if err = plan.addAI(c, p, apply); err != nil {
		return err
	}
	if !wantsJSON(c) {
		for _, step := range plan.Steps {
			fmt.Fprintf(c.OutOrStdout(), "%-22s %s → %s\n", step.Target, step.Before, step.After)
		}
		for _, path := range plan.Files {
			fmt.Fprintln(c.OutOrStdout(), "  →", path)
		}
	}
	if apply {
		err = plan.execute(c)
	}
	if wantsJSON(c) {
		return errors.Join(err, writeJSON(c, plan))
	}
	if err != nil {
		return err
	}
	if !apply {
		printErr("→ 仅预览，确认后运行 siti profile apply %s --apply", p.Name)
	} else {
		printErr("✓ 已应用场景 %s", p.Name)
	}
	return nil
}

func init() {
	parent := &cobra.Command{Use: "profile", Short: "按场景组合网络、代理、AI 和隧道"}
	list := &cobra.Command{Use: "list", Short: "列出本机场景", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		dir, err := profile.DefaultConfigDir()
		if err != nil {
			return err
		}
		names, err := profile.ListProfiles(dir)
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			return writeJSON(c, names)
		}
		for _, name := range names {
			fmt.Fprintln(c.OutOrStdout(), name)
		}
		return nil
	}}
	current := &cobra.Command{Use: "current", Short: "显示当前 shell 最后应用的场景，使用 diff 核对实际配置", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		name := os.Getenv("SITI_PROFILE")
		if !profile.ValidName(name) {
			name = ""
		}
		if wantsJSON(c) {
			return writeJSON(c, map[string]string{"last_applied": name})
		}
		fmt.Fprintln(c.OutOrStdout(), firstNonEmpty(name, "unmanaged"))
		return nil
	}}
	diff := &cobra.Command{Use: "diff <name>", Short: "预检并显示配置差异", Args: cobra.ExactArgs(1), RunE: scene}
	apply := &cobra.Command{Use: "apply <name>", Short: "默认预览，显式 --apply 后应用场景", Args: cobra.ExactArgs(1), RunE: scene}
	for _, cmd := range []*cobra.Command{diff, apply} {
		cmd.Flags().String("client", "default", "default、claude、grok、codex 或 all，仅显式选择 codex 或 all 时更改 Codex 全局设置")
	}
	apply.Flags().Bool("apply", false, "确认写入，可能影响系统网络、Git 和 Codex 全局配置")
	apply.Flags().BoolP("dry-run", "n", false, "仅预览（默认）")
	apply.MarkFlagsMutuallyExclusive("apply", "dry-run")
	addJSON(list, current, diff, apply)
	parent.AddCommand(list, current, diff, apply)
	rootCmd.AddCommand(parent)
}
