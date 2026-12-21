package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/shell"
	"github.com/spf13/cobra"
)

const historyVar = "SITI_AI_HISTORY"

type switchRecord struct {
	At     time.Time `json:"time"`
	Client string    `json:"client"`
	From   string    `json:"previous"`
	To     string    `json:"selected,omitempty"`
}

func shellHistory() []switchRecord {
	var records []switchRecord
	if json.Unmarshal([]byte(os.Getenv(historyVar)), &records) != nil || len(records) > 20 {
		return nil
	}
	return records
}

func currentShellProvider(pp config.ProviderList, client string) string {
	if client == "grok" {
		id := os.Getenv("SITI_GROK_MODEL_ID")
		if id == "" {
			return "unmanaged"
		}
		for _, p := range pp {
			if config.GrokModelID(p) == id {
				return p.DisplayName()
			}
		}
	} else {
		if name := config.CurrentProvider(pp); name != "" {
			return name
		}
		if os.Getenv("ANTHROPIC_BASE_URL") == "" && os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" && os.Getenv("ANTHROPIC_MODEL") == "" {
			return "unmanaged"
		}
	}
	return "custom"
}

type switchPlan struct {
	changes []config.ClientChange
	records []switchRecord
}

func (plan *switchPlan) addShell(c *cobra.Command, p config.Provider, clients aiClients) error {
	pp, err := config.ReadProviders()
	if err != nil {
		return err
	}
	if !flagOn(c, "dry-run") {
		if p.Name != "" {
			applyShellSwitch(c, p, clients)
		} else {
			if clients.claude {
				Eval(c, shell.Unset(append([]string{"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL"}, anthropicModelKeys...)...))
			}
			if clients.grok {
				Eval(c, shell.Unset(grokEnvKeys...))
			}
		}
	}
	now := time.Now().UTC()
	if len(plan.records) > 0 {
		now = plan.records[0].At
	}
	for _, name := range []string{"claude", "grok"} {
		if name == "grok" && !clients.grok || name == "claude" && !clients.claude {
			continue
		}
		prev := currentShellProvider(pp, name)
		next := firstNonEmpty(p.DisplayName(), "unmanaged")
		if prev != next {
			plan.records = append(plan.records, switchRecord{now, name, prev, next})
		}
	}
	return nil
}

func (plan switchPlan) execute(c *cobra.Command) error {
	if flagOn(c, "dry-run") {
		if wantsJSON(c) {
			return writeJSON(c, map[string]any{"dry_run": true, "shell": plan.records, "files": plan.paths()})
		}
		for _, r := range plan.records {
			printErr("→ %s: %s → %s", r.Client, r.From, r.To)
		}
		for _, path := range plan.paths() {
			printErr("→ %s", path)
		}
		if len(plan.records) == 0 && len(plan.paths()) == 0 {
			printErr("→ 服务商和配置文件无变化")
		}
		return nil
	}
	if err := plan.prepare(c); err != nil {
		return err
	}
	if err := plan.apply(); err != nil {
		return err
	}
	if wantsJSON(c) {
		return writeJSON(c, map[string]any{"dry_run": false, "shell": plan.records, "files": plan.paths()})
	}
	for _, r := range plan.records {
		printErr("✓ %s: %s → %s", r.Client, r.From, r.To)
	}
	if len(plan.records) == 0 && len(plan.paths()) == 0 {
		printErr("✓ 服务商和配置文件无变化")
	}
	return nil
}

func (plan switchPlan) prepare(c *cobra.Command) error {
	if len(plan.records) > 0 {
		history := append(plan.records, shellHistory()...)
		data, err := json.Marshal(history[:min(len(history), 20)])
		if err != nil {
			return err
		}
		Eval(c, shell.Export(historyVar, string(data)))
	}
	return prepareEval(c)
}

func (plan switchPlan) apply() error {
	for i, change := range plan.changes {
		backup, err := change.Apply()
		if err != nil {
			for j := i - 1; j >= 0; j-- {
				err = errors.Join(err, plan.changes[j].Undo())
			}
			return err
		}
		if backup != "" {
			printErr("✓ 已更新 Codex 全局配置，重启后生效。备份: %s", backup)
		}
	}

	return nil
}

func (plan switchPlan) paths() []string {
	paths := []string{}
	for _, change := range plan.changes {
		if change.Changed() {
			paths = append(paths, change.Path)
		}
	}
	return paths
}

func selectClients(c *cobra.Command, p config.Provider, clients aiClients) error {
	plan := switchPlan{records: []switchRecord{}}
	if p.Name != "" {
		if err := preflightSwitch(p, clients); err != nil {
			return err
		}
		if clients.grok {
			change, err := config.PrepareGrok(p)
			if err != nil {
				return err
			}
			plan.changes = append(plan.changes, change)
		}
	}
	if clients.codex {
		var change config.ClientChange
		var err error
		if p.Name == "" {
			change, err = config.PrepareCodex(nil)
		} else {
			change, err = prepareCodexSwitch(p)
		}
		if err != nil {
			return err
		}
		if len(plan.changes) > 0 && change.Path == plan.changes[0].Path {
			return fmt.Errorf("Grok 与 Codex 指向同一个配置文件")
		}
		plan.changes = append(plan.changes, change)
	}
	if clients.claude || clients.grok {
		if err := plan.addShell(c, p, clients); err != nil {
			return err
		}
	}
	return plan.execute(c)
}

func rollbackAI(c *cobra.Command, _ []string) error {
	client, _ := c.Flags().GetString("client")
	plan := switchPlan{records: []switchRecord{}}
	if client == "codex" {
		change, err := config.PrepareCodexRollback()
		if err != nil {
			return err
		}
		plan.changes = append(plan.changes, change)
		return plan.execute(c)
	}
	if client != "default" && client != "claude" && client != "grok" {
		return fmt.Errorf("请指定 claude、grok 或 codex")
	}
	pp, err := config.ReadProviders()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	records := shellHistory()
	for _, record := range records {
		if client == "default" && !records[0].At.Equal(record.At) {
			break
		}
		if client != "default" && record.Client != client || seen[record.Client] {
			continue
		}
		if record.Client != "claude" && record.Client != "grok" || currentShellProvider(pp, record.Client) != record.To {
			return fmt.Errorf("当前 shell 配置已改变，未回退")
		}
		seen[record.Client] = true
		clients := aiClients{claude: record.Client == "claude", grok: record.Client == "grok"}
		var p config.Provider
		if record.From != "unmanaged" {
			selected, ok := pp.Find(record.From)
			if record.From == "custom" || !ok || selected.IsSkipped(config.ReadSkipList()) {
				return fmt.Errorf("原服务商未受管理或已停用，请手动切换")
			}
			if err := preflightSwitch(selected, clients); err != nil {
				return err
			}
			if clients.grok && !config.GrokProviderReady(selected) {
				return fmt.Errorf("原 Grok 模型入口已改变，请先检查配置")
			}
			p = selected
		}
		if err := plan.addShell(c, p, clients); err != nil {
			return err
		}
	}
	if len(seen) == 0 {
		return fmt.Errorf("当前 shell 没有对应切换记录")
	}
	return plan.execute(c)
}

func init() {
	history := &cobra.Command{Use: "history", Short: "查看本 shell 的服务商记录及当前 Codex 配置的备份", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		records := shellHistory()
		backups, err := config.CodexHistory(10)
		if err != nil {
			return err
		}
		for _, b := range backups {
			records = append(records, switchRecord{b.Time, "codex", b.Provider, ""})
		}
		if records == nil {
			records = []switchRecord{}
		}
		if wantsJSON(c) {
			return writeJSON(c, records)
		}
		for _, r := range records {
			fmt.Fprintf(c.OutOrStdout(), "%s  %-8s %s → %s\n", r.At.Local().Format(time.DateTime), r.Client, r.From, firstNonEmpty(r.To, "备份"))
		}
		return nil
	}}
	rollback := &cobra.Command{Use: "rollback", Short: "恢复上次切换的 shell 服务商，或显式回退 Codex 全局配置", Args: cobra.NoArgs, RunE: rollbackAI}
	rollback.Flags().String("client", "default", "default、claude、grok 或 codex")
	for _, c := range []*cobra.Command{aiSwitchCmd, aiClearCmd, rollback} {
		c.Flags().BoolP("dry-run", "n", false, "预检并预览，不写入配置和环境变量")
	}
	addJSON(history, rollback, aiListCmd, aiCurrentCmd, aiDoctorCmd, aiSwitchCmd, aiClearCmd)
	aiCmd.AddCommand(history, rollback)
}
